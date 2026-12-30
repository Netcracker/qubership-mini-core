package stomp

import (
	"encoding/json"
	"io"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/gorilla/websocket"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/model"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var (
	defaultTenant = &model.Tenant{
		ExternalID: "38dd47ab-487f-4521-b74f-795fc41d5de0",
		Name:       "default",
		Status:     model.StatusActive,
	}
	probeTenant = &model.Tenant{
		ExternalID: "1eb04a1e-80da-413a-af2d-628960becca7",
		Name:       "probe",
		Namespace:  "junit-in-k8s",
		Status:     model.StatusActive,
	}
	gammaTenant = &model.Tenant{
		ExternalID: "6a1f6f0e-4f0e-4b1f-9f2b-0f8f1d3c9a11",
		Name:       "gamma",
		Status:     model.StatusActive,
	}

	twoTenants   = []*model.Tenant{defaultTenant, probeTenant}
	threeTenants = []*model.Tenant{defaultTenant, probeTenant, gammaTenant}
)

// fakeTenants is the store as the stream sees it: a list to read, and a function it is told about every new list
// through. push does what the store does — store the list, then tell the subscriber.
type fakeTenants struct {
	mu         sync.Mutex
	tenants    []*model.Tenant
	subscriber func([]*model.Tenant)
}

func newFakeTenants(tenants []*model.Tenant) *fakeTenants {
	return &fakeTenants{tenants: tenants}
}

func (f *fakeTenants) List() []*model.Tenant {
	f.mu.Lock()
	defer f.mu.Unlock()

	listed := make([]*model.Tenant, len(f.tenants))
	copy(listed, f.tenants)
	return listed
}

func (f *fakeTenants) Subscribe(subscriber func([]*model.Tenant)) {
	f.mu.Lock()
	f.subscriber = subscriber
	f.mu.Unlock()
}

func (f *fakeTenants) push(tenants []*model.Tenant) {
	f.mu.Lock()
	f.tenants = tenants
	subscriber := f.subscriber
	f.mu.Unlock()

	if subscriber != nil {
		subscriber(tenants)
	}
}

// newStreamApp serves the stream on the same paths lib/runner.go registers.
func newStreamApp(t *testing.T, initial []*model.Tenant) (*fiber.App, *fakeTenants, *Server) {
	t.Helper()

	tenants := newFakeTenants(initial)
	app, stream := newStreamAppOver(tenants)
	return app, tenants, stream
}

// newStreamAppOver serves a stream over tenants on the same paths lib/runner.go registers. The stream subscribes to
// tenants here, so a real store must be started after this, as lib/runner.go starts it.
func newStreamAppOver(tenants TenantsService) (*fiber.App, *Server) {
	stream := New(tenants)

	app := fiber.New()
	api := app.Group("/api/v4/tenant-manager")
	api.Get("/watch/info", stream.Info)
	api.Get("/watch", stream.Handle)
	api.Get("/watch/*", stream.Handle)
	return app, stream
}

func listen(t *testing.T, app *fiber.App) string {
	t.Helper()

	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)

	served := make(chan error, 1)
	go func() { served <- app.Listener(listener) }()

	t.Cleanup(func() {
		_ = app.Shutdown()
		<-served
	})
	return listener.Addr().String()
}

func dial(t *testing.T, addr string) *websocket.Conn {
	t.Helper()

	// The consumers append "<server>/<session>/websocket" to the URL they are configured with.
	conn, _, err := websocket.DefaultDialer.Dial(
		"ws://"+addr+"/api/v4/tenant-manager/watch/000/abcdefghijklmnop/websocket", nil)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

// The payloads below are what qubership-core-lib-go-stomp-websocket puts on the wire: a SockJS array around a STOMP
// frame whose newlines and NUL are already JSON escapes.
func connectPayload() []byte {
	return []byte(`["CONNECT\naccept-version:1.2,1.1,1.0\nheart-beat:1000,1000\n\n\u0000"]`)
}

func subscribePayload(id string) []byte {
	return subscribePayloadTo(id, tenantChannel)
}

func subscribePayloadTo(id, destination string) []byte {
	return []byte(`["SUBSCRIBE\nid:` + id + `\ndestination:` + destination + `\n\n\u0000"]`)
}

func disconnectPayload(receipt string) []byte {
	return []byte(`["DISCONNECT\nreceipt:` + receipt + `\n\n\u0000"]`)
}

func readMessage(t *testing.T, conn *websocket.Conn) string {
	t.Helper()

	require.NoError(t, conn.SetReadDeadline(time.Now().Add(3*time.Second)))
	_, payload, err := conn.ReadMessage()
	require.NoError(t, err)
	return string(payload)
}

// readFrame returns the next STOMP frame, skipping the "h" keep-alive.
func readFrame(t *testing.T, conn *websocket.Conn) string {
	t.Helper()

	for {
		payload := readMessage(t, conn)
		if payload == "h" {
			continue
		}
		require.True(t, len(payload) > 2 && payload[0] == 'a', "unexpected SockJS frame %q", payload)

		var frames []string
		require.NoError(t, json.Unmarshal([]byte(payload[1:]), &frames))
		require.NotEmpty(t, frames)
		return frames[0]
	}
}

func splitFrame(t *testing.T, frame string) (string, map[string]string, string) {
	t.Helper()

	frame = strings.TrimSuffix(frame, "\x00")
	head, body, _ := strings.Cut(frame, "\n\n")
	lines := strings.Split(head, "\n")

	headers := make(map[string]string, len(lines))
	for _, line := range lines[1:] {
		key, value, ok := strings.Cut(line, ":")
		if ok {
			headers[key] = value
		}
	}
	return lines[0], headers, body
}

func writeFrame(t *testing.T, conn *websocket.Conn, payload []byte) {
	t.Helper()
	require.NoError(t, conn.WriteMessage(websocket.TextMessage, payload))
}

func TestStreamRejectsPlainRequest(t *testing.T) {
	app, _, _ := newStreamApp(t, twoTenants)
	addr := listen(t, app)

	resp, err := http.Get("http://" + addr + "/api/v4/tenant-manager/watch")
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

// A client behind the gateway sends the page's Origin, which is never the address it dials, and the stream is upgraded
// for it: tenant-manager does not look at Origin either.
func TestStreamAcceptsAnyOrigin(t *testing.T) {
	app, _, _ := newStreamApp(t, twoTenants)
	addr := listen(t, app)

	header := http.Header{"Origin": []string{"http://console.example"}}
	conn, resp, err := websocket.DefaultDialer.Dial(
		"ws://"+addr+"/api/v4/tenant-manager/watch/000/abcdefghijklmnop/websocket", header)
	require.NoError(t, err)
	require.NotNil(t, resp)
	defer func() { _ = resp.Body.Close() }()
	defer func() { _ = conn.Close() }()

	assert.Equal(t, http.StatusSwitchingProtocols, resp.StatusCode)
	assert.Equal(t, "o", readMessage(t, conn))
}

// Spring's SockJsClient sends this request before it opens the socket and gives up on the connection when it fails, so it
// is answered without the upgrade headers, with the body tenant-manager sends.
func TestStreamAnswersTheSockJSInfoRequest(t *testing.T) {
	app, _, _ := newStreamApp(t, twoTenants)
	addr := listen(t, app)

	resp, err := http.Get("http://" + addr + "/api/v4/tenant-manager/watch/info")
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)

	assert.Equal(t, http.StatusOK, resp.StatusCode)
	assert.Equal(t, fiber.MIMEApplicationJSON, resp.Header.Get(fiber.HeaderContentType))
	assert.JSONEq(t, `{"websocket":true}`, string(body))
}

func TestStreamSendsSnapshotAndModifications(t *testing.T) {
	app, tenants, _ := newStreamApp(t, twoTenants)
	conn := dial(t, listen(t, app))

	assert.Equal(t, "o", readMessage(t, conn), "the upgrade is followed by the SockJS open frame")

	writeFrame(t, conn, connectPayload())
	command, _, _ := splitFrame(t, readFrame(t, conn))
	assert.Equal(t, "CONNECTED", command)

	writeFrame(t, conn, subscribePayload("s-1"))
	command, headers, body := splitFrame(t, readFrame(t, conn))
	require.Equal(t, "MESSAGE", command)
	assert.Equal(t, "s-1", headers["subscription"])
	assert.Equal(t, tenantChannel, headers["destination"])

	var received event
	require.NoError(t, json.Unmarshal([]byte(body), &received))
	assert.Equal(t, typeSubscribed, received.Type)
	assert.Len(t, received.Tenants, 2)
	assert.Equal(t, "default", received.Tenants[0].Name)
	assert.Equal(t, model.StatusActive, received.Tenants[0].Status)

	tenants.push(threeTenants)

	command, headers, body = splitFrame(t, readFrame(t, conn))
	require.Equal(t, "MESSAGE", command)
	assert.Equal(t, "s-1", headers["subscription"])

	require.NoError(t, json.Unmarshal([]byte(body), &received))
	assert.Equal(t, typeModified, received.Type)
	require.Len(t, received.Tenants, 1)
	assert.Equal(t, "gamma", received.Tenants[0].Name)

	writeFrame(t, conn, disconnectPayload("r-1"))
	command, headers, _ = splitFrame(t, readFrame(t, conn))
	assert.Equal(t, "RECEIPT", command)
	assert.Equal(t, "r-1", headers["receipt-id"])
}

// The stream serves one destination; a subscription to another destination gets neither a snapshot nor tenant events.
func TestStreamIgnoresSubscriptionsToOtherDestinations(t *testing.T) {
	app, tenants, _ := newStreamApp(t, twoTenants)
	conn := dial(t, listen(t, app))

	assert.Equal(t, "o", readMessage(t, conn))
	writeFrame(t, conn, connectPayload())
	command, _, _ := splitFrame(t, readFrame(t, conn))
	assert.Equal(t, "CONNECTED", command)

	writeFrame(t, conn, subscribePayloadTo("s-1", "/channels/other"))
	tenants.push(threeTenants)

	assert.NoError(t, conn.SetReadDeadline(time.Now().Add(300*time.Millisecond)))
	_, payload, err := conn.ReadMessage()
	assert.Error(t, err, "a subscription to another destination must not receive tenant events, got %q", payload)
}

// A client that subscribes after a change is sent the list the store holds now, not the one the stream started with.
func TestStreamSendsTheCurrentListToALateSubscriber(t *testing.T) {
	app, tenants, _ := newStreamApp(t, twoTenants)
	addr := listen(t, app)

	tenants.push(threeTenants)

	conn := dial(t, addr)
	readMessage(t, conn) // "o"

	writeFrame(t, conn, connectPayload())
	splitFrame(t, readFrame(t, conn))
	writeFrame(t, conn, subscribePayload("s-1"))

	_, _, body := splitFrame(t, readFrame(t, conn))
	var received event
	require.NoError(t, json.Unmarshal([]byte(body), &received))
	assert.Equal(t, typeSubscribed, received.Type)
	assert.Len(t, received.Tenants, 3)
}

func TestStreamSendsNothingWhenTheListIsUnchanged(t *testing.T) {
	app, tenants, _ := newStreamApp(t, twoTenants)
	conn := dial(t, listen(t, app))

	readMessage(t, conn) // "o"

	writeFrame(t, conn, connectPayload())
	splitFrame(t, readFrame(t, conn))
	writeFrame(t, conn, subscribePayload("s-1"))
	splitFrame(t, readFrame(t, conn))

	tenants.push(twoTenants)

	assert.NoError(t, conn.SetReadDeadline(time.Now().Add(300*time.Millisecond)))
	_, payload, err := conn.ReadMessage()
	assert.Error(t, err, "an unchanged list must not produce a frame, got %q", payload)
}

func TestStreamSendsOneModifiedPerChangedTenant(t *testing.T) {
	app, tenants, _ := newStreamApp(t, twoTenants)
	conn := dial(t, listen(t, app))

	readMessage(t, conn) // "o"

	writeFrame(t, conn, connectPayload())
	splitFrame(t, readFrame(t, conn))
	writeFrame(t, conn, subscribePayload("s-1"))
	splitFrame(t, readFrame(t, conn))

	renamed := *probeTenant
	renamed.Name = "renamed"
	tenants.push([]*model.Tenant{defaultTenant, &renamed})

	_, _, body := splitFrame(t, readFrame(t, conn))
	var received event
	require.NoError(t, json.Unmarshal([]byte(body), &received))
	require.Len(t, received.Tenants, 1)
	assert.Equal(t, "renamed", received.Tenants[0].Name)
}

func TestStreamSkipsATenantWithoutExternalID(t *testing.T) {
	app, tenants, _ := newStreamApp(t, twoTenants)
	conn := dial(t, listen(t, app))

	readMessage(t, conn) // "o"

	writeFrame(t, conn, connectPayload())
	splitFrame(t, readFrame(t, conn))
	writeFrame(t, conn, subscribePayload("s-1"))
	splitFrame(t, readFrame(t, conn))

	tenants.push(append(twoTenants, &model.Tenant{Name: "anonymous"}))

	assert.NoError(t, conn.SetReadDeadline(time.Now().Add(300*time.Millisecond)))
	_, payload, err := conn.ReadMessage()
	assert.Error(t, err, "an entry without an externalId cannot be announced, got %q", payload)
}

func TestStreamAcceptsSeveralFramesInOneMessage(t *testing.T) {
	app, _, _ := newStreamApp(t, twoTenants)
	conn := dial(t, listen(t, app))

	readMessage(t, conn) // "o"

	payload := []byte(`["CONNECT\naccept-version:1.2\n\n\u0000","SUBSCRIBE\nid:s-1\ndestination:/channels/tenants\n\n\u0000"]`)
	writeFrame(t, conn, payload)

	command, _, _ := splitFrame(t, readFrame(t, conn))
	assert.Equal(t, "CONNECTED", command)

	command, headers, _ := splitFrame(t, readFrame(t, conn))
	assert.Equal(t, "MESSAGE", command)
	assert.Equal(t, "s-1", headers["subscription"])
}

func TestStreamAssemblesAFrameSplitAcrossMessages(t *testing.T) {
	app, _, _ := newStreamApp(t, twoTenants)
	conn := dial(t, listen(t, app))

	readMessage(t, conn) // "o"

	writeFrame(t, conn, connectPayload())
	splitFrame(t, readFrame(t, conn))

	// Each SockJS message is still a complete JSON array; the frame inside it is what is split.
	writeFrame(t, conn, []byte(`["SUBSCRIBE\nid:s-1\ndestin"]`))
	writeFrame(t, conn, []byte(`["ation:/channels/tenants\n\n\u0000"]`))

	command, headers, _ := splitFrame(t, readFrame(t, conn))
	assert.Equal(t, "MESSAGE", command)
	assert.Equal(t, "s-1", headers["subscription"])
}

func TestStreamIgnoresSockJSHeartbeatFromClient(t *testing.T) {
	app, _, _ := newStreamApp(t, twoTenants)
	conn := dial(t, listen(t, app))

	readMessage(t, conn) // "o"

	writeFrame(t, conn, []byte("h"))
	writeFrame(t, conn, connectPayload())

	command, _, _ := splitFrame(t, readFrame(t, conn))
	assert.Equal(t, "CONNECTED", command)
}

// The clients declare heart-beats they never send. The engine derives a read deadline from that declaration and writes
// heartbeats of its own; both would break an idle stream, so an idle session must survive and stay intact.
func TestStreamSurvivesAnIdleConnection(t *testing.T) {
	app, tenants, _ := newStreamApp(t, twoTenants)
	conn := dial(t, listen(t, app))

	readMessage(t, conn) // "o"

	writeFrame(t, conn, connectPayload())
	splitFrame(t, readFrame(t, conn))
	writeFrame(t, conn, subscribePayload("s-1"))
	splitFrame(t, readFrame(t, conn))

	time.Sleep(2500 * time.Millisecond) // 2.5 × the declared heart-beat

	tenants.push(threeTenants)

	command, headers, body := splitFrame(t, readFrame(t, conn))
	require.Equal(t, "MESSAGE", command)
	assert.Equal(t, "s-1", headers["subscription"])

	var received event
	require.NoError(t, json.Unmarshal([]byte(body), &received))
	assert.Equal(t, typeModified, received.Type)
}

func TestServerFansOutAndDropsASlowSubscriber(t *testing.T) {
	server := New(newFakeTenants(nil))

	first := &stubSubscriber{}
	second := &stubSubscriber{}
	server.add(first)
	server.add(second)

	server.broadcast(modifiedEvent(&model.Tenant{Name: "one"}))
	assert.Len(t, first.events(), 1)
	assert.Len(t, second.events(), 1)

	second.full = true
	server.broadcast(modifiedEvent(&model.Tenant{Name: "two"}))

	assert.Eventually(t, second.isClosed, time.Second, 10*time.Millisecond, "a subscriber that cannot take the event is dropped")
	assert.Len(t, first.events(), 2, "the other subscriber keeps receiving")

	var left []subscriber
	server.sessions.Range(func(session subscriber) bool {
		left = append(left, session)
		return true
	})
	assert.Equal(t, []subscriber{first}, left, "the dropped subscriber is forgotten")
}

// TestShutdownDisconnectsAnOpenClient proves that stopping the HTTP server tells the client the session is over instead
// of leaving it to wait on a socket the pod is about to drop.
func TestShutdownDisconnectsAnOpenClient(t *testing.T) {
	app, _, _ := newStreamApp(t, twoTenants)
	conn := dial(t, listen(t, app))

	readMessage(t, conn) // "o"

	writeFrame(t, conn, connectPayload())
	splitFrame(t, readFrame(t, conn))
	writeFrame(t, conn, subscribePayload("s-1"))
	splitFrame(t, readFrame(t, conn))

	require.NoError(t, app.Shutdown())

	require.NoError(t, conn.SetReadDeadline(time.Now().Add(3*time.Second)))
	_, _, err := conn.ReadMessage()

	var closed *websocket.CloseError
	require.ErrorAs(t, err, &closed, "the client reads a close frame, not an idle connection")
	assert.Equal(t, websocket.CloseNormalClosure, closed.Code)
}

type stubSubscriber struct {
	mu     sync.Mutex
	got    []event
	full   bool
	closed bool
}

func (s *stubSubscriber) enqueue(item outbound) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.full {
		return false
	}
	if item.sub == nil {
		s.got = append(s.got, item.event)
	}
	return true
}

func (s *stubSubscriber) close() {
	s.mu.Lock()
	s.closed = true
	s.mu.Unlock()
}

func (s *stubSubscriber) events() []event {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]event(nil), s.got...)
}

func (s *stubSubscriber) isClosed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

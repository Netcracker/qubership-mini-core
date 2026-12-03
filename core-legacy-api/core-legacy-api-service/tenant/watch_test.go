package tenant

import (
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gorilla/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const threeTenants = `[
	{"externalId": "38dd47ab-487f-4521-b74f-795fc41d5de0", "name": "default"},
	{"externalId": "1eb04a1e-80da-413a-af2d-628960becca7", "name": "probe",
	 "domainName": "api-spec-probe", "namespace": "junit-in-k8s"},
	{"externalId": "6a1f6f0e-4f0e-4b1f-9f2b-0f8f1d3c9a11", "name": "gamma"}
]`

// newWatchApp returns an app serving the tenant API and the store behind it, so a test can trigger a reload.
func newWatchApp(t *testing.T, content string) (*fiber.App, *Store) {
	t.Helper()

	path := filepath.Join(t.TempDir(), "tenants.json")
	require.NoError(t, os.WriteFile(path, []byte(content), 0o600))

	store := newStore(path)
	require.NoError(t, store.reload())

	app := fiber.New()
	mountTenantRoutes(app, store)
	return app, store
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
	return []byte(`["SUBSCRIBE\nid:` + id + `\ndestination:/channels/tenants\n\n\u0000"]`)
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

func TestWatchRejectsPlainRequest(t *testing.T) {
	app, _ := newWatchApp(t, twoTenants)
	addr := listen(t, app)

	resp, err := http.Get("http://" + addr + "/api/v4/tenant-manager/watch")
	require.NoError(t, err)
	defer func() { _ = resp.Body.Close() }()

	assert.Equal(t, http.StatusBadRequest, resp.StatusCode)
}

func TestWatchSendsSnapshotAndModifications(t *testing.T) {
	app, store := newWatchApp(t, twoTenants)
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
	assert.Equal(t, StatusActive, received.Tenants[0].Status)

	require.NoError(t, os.WriteFile(store.path, []byte(threeTenants), 0o600))
	require.NoError(t, store.reload())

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

func TestWatchSendsNothingWhenTheFileIsUnchanged(t *testing.T) {
	app, store := newWatchApp(t, twoTenants)
	conn := dial(t, listen(t, app))

	readMessage(t, conn) // "o"

	writeFrame(t, conn, connectPayload())
	splitFrame(t, readFrame(t, conn))
	writeFrame(t, conn, subscribePayload("s-1"))
	splitFrame(t, readFrame(t, conn))

	require.NoError(t, store.reload())

	assert.NoError(t, conn.SetReadDeadline(time.Now().Add(300*time.Millisecond)))
	_, payload, err := conn.ReadMessage()
	assert.Error(t, err, "an unchanged reload must not produce a frame, got %q", payload)
}

func TestWatchAcceptsSeveralFramesInOneMessage(t *testing.T) {
	app, _ := newWatchApp(t, twoTenants)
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

func TestWatchAssemblesAFrameSplitAcrossMessages(t *testing.T) {
	app, _ := newWatchApp(t, twoTenants)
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

func TestWatchIgnoresSockJSHeartbeatFromClient(t *testing.T) {
	app, _ := newWatchApp(t, twoTenants)
	conn := dial(t, listen(t, app))

	readMessage(t, conn) // "o"

	writeFrame(t, conn, []byte("h"))
	writeFrame(t, conn, connectPayload())

	command, _, _ := splitFrame(t, readFrame(t, conn))
	assert.Equal(t, "CONNECTED", command)
}

// The clients declare heart-beats they never send. The engine derives a read deadline from that declaration and writes
// heartbeats of its own; both would break an idle stream, so an idle session must survive and stay intact.
func TestWatchSurvivesAnIdleConnection(t *testing.T) {
	app, store := newWatchApp(t, twoTenants)
	conn := dial(t, listen(t, app))

	readMessage(t, conn) // "o"

	writeFrame(t, conn, connectPayload())
	splitFrame(t, readFrame(t, conn))
	writeFrame(t, conn, subscribePayload("s-1"))
	splitFrame(t, readFrame(t, conn))

	time.Sleep(2500 * time.Millisecond) // 2.5 × the declared heart-beat

	require.NoError(t, os.WriteFile(store.path, []byte(threeTenants), 0o600))
	require.NoError(t, store.reload())

	command, headers, body := splitFrame(t, readFrame(t, conn))
	require.Equal(t, "MESSAGE", command)
	assert.Equal(t, "s-1", headers["subscription"])

	var received event
	require.NoError(t, json.Unmarshal([]byte(body), &received))
	assert.Equal(t, typeModified, received.Type)
}

func TestHubFansOutAndDropsASlowSubscriber(t *testing.T) {
	first := &stubSubscriber{}
	second := &stubSubscriber{}
	h := newHub(nil)
	h.add(first)
	h.add(second)

	h.broadcast([]event{modifiedEvent(Tenant{Name: "one"})})
	assert.Len(t, first.events(), 1)
	assert.Len(t, second.events(), 1)

	second.full = true
	h.broadcast([]event{modifiedEvent(Tenant{Name: "two"})})

	assert.True(t, second.isClosed(), "a subscriber that cannot take the event is dropped")
	assert.Len(t, first.events(), 2, "the other subscriber keeps receiving")
	assert.Len(t, h.sessions, 1)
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

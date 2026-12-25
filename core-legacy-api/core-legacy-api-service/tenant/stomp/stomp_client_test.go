package stomp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	stompws "github.com/netcracker/qubership-core-lib-go-stomp-websocket/v3"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/model"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/repository"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/tenantservice"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// consumerDialer is what a consumer passes to the client library: a gorilla dialer.
type consumerDialer struct{}

func (consumerDialer) Dial(u url.URL, dialer websocket.Dialer, headers http.Header) (*websocket.Conn, *http.Response, error) {
	return dialer.Dial(u.String(), headers)
}

// TestStreamWithConsumerClient drives the endpoint with the library the consumers use, so the SockJS envelope, the STOMP
// exchange, the subscription routing and the DISCONNECT receipt are all exercised the way a real client exercises them.
func TestStreamWithConsumerClient(t *testing.T) {
	app, tenants, _ := newStreamApp(t, twoTenants)
	addr := listen(t, app)

	watchURL, err := url.Parse("ws://" + addr + "/api/v4/tenant-manager/watch")
	require.NoError(t, err)

	client, err := stompws.Connect(*watchURL, websocket.Dialer{}, http.Header{}, consumerDialer{})
	require.NoError(t, err)
	defer func() { _ = client.Disconnect() }()

	subscription, err := client.Subscribe(tenantChannel)
	require.NoError(t, err)

	received := receiveEvent(t, subscription)
	assert.Equal(t, typeSubscribed, received.Type)
	require.Len(t, received.Tenants, 2)
	assert.Equal(t, "default", received.Tenants[0].Name)
	assert.Equal(t, model.StatusActive, received.Tenants[0].Status)

	tenants.push(threeTenants)

	received = receiveEvent(t, subscription)
	assert.Equal(t, typeModified, received.Type)
	require.Len(t, received.Tenants, 1)
	assert.Equal(t, "gamma", received.Tenants[0].Name)
}

func receiveEvent(t *testing.T, subscription *stompws.Subscription) event {
	t.Helper()

	select {
	case frame, ok := <-subscription.FrameCh:
		require.True(t, ok, "the subscription was closed")
		require.Equal(t, "MESSAGE", frame.Command)

		var received event
		require.NoError(t, json.Unmarshal([]byte(frame.Body), &received))
		return received
	case <-time.After(3 * time.Second):
		t.Fatal("no tenant event arrived")
		return event{}
	}
}

const (
	twoTenantsFile = `[
	{"externalId": "38dd47ab-487f-4521-b74f-795fc41d5de0", "name": "default"},
	{"externalId": "1eb04a1e-80da-413a-af2d-628960becca7", "name": "probe",
	 "domainName": "api-spec-probe", "namespace": "junit-in-k8s"}
]`
	threeTenantsFile = `[
	{"externalId": "38dd47ab-487f-4521-b74f-795fc41d5de0", "name": "default"},
	{"externalId": "1eb04a1e-80da-413a-af2d-628960becca7", "name": "probe",
	 "domainName": "api-spec-probe", "namespace": "junit-in-k8s"},
	{"externalId": "6a1f6f0e-4f0e-4b1f-9f2b-0f8f1d3c9a11", "name": "gamma"}
]`
)

// TestStreamFollowsTheTenantsFile drives the stream over the real store and file watcher, served on a real port, with
// the tenants file published and replaced the way the kubelet publishes a ConfigMap. A subscriber is sent the tenants of
// the file; a tenant added to the file reaches it as one MODIFIED event; a tenant removed from the file reaches it as
// nothing, while the next subscriber is no longer sent that tenant.
func TestStreamFollowsTheTenantsFile(t *testing.T) {
	mount := newConfigMapMount(t)
	mount.publish(t, twoTenantsFile) // the ConfigMap is in place when the pod starts

	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	store := tenantservice.New(repository.New(mount.file()))
	app, _ := newStreamAppOver(store)
	require.NoError(t, store.Start(ctx))
	watchURL := url.URL{Scheme: "ws", Host: listen(t, app), Path: "/api/v4/tenant-manager/watch"}

	subscription := subscribeConsumer(t, watchURL)

	snapshot := receiveEvent(t, subscription)
	assert.Equal(t, typeSubscribed, snapshot.Type)
	assert.Equal(t, twoTenants, snapshot.Tenants, "every tenant of the file, in file order")

	mount.publish(t, threeTenantsFile)
	added := receiveEvent(t, subscription)
	assert.Equal(t, typeModified, added.Type)
	assert.Equal(t, []*model.Tenant{gammaTenant}, added.Tenants)
	assertNoEvent(t, subscription, "one update of the ConfigMap must reach a subscriber as one event")

	mount.publish(t, twoTenantsFile)
	awaitSnapshot(t, watchURL, twoTenants)
	assertNoEvent(t, subscription, "a removed tenant must not produce an event")
}

// configMapMount is a directory laid out the way the kubelet publishes a ConfigMap volume: each version of the payload
// lives in its own timestamped directory, the ..data link points at the current one, and tenants.json links through
// ..data. An update never writes tenants.json in place; it swaps ..data in one rename, which is why the watcher follows
// the directory rather than the file.
type configMapMount struct {
	dir     string
	current string // the timestamped directory ..data points at; empty until the first publish
}

func newConfigMapMount(t *testing.T) *configMapMount {
	return &configMapMount{dir: t.TempDir()}
}

func (m *configMapMount) file() string {
	return filepath.Join(m.dir, "tenants.json")
}

// publish replaces the payload as the kubelet's atomic writer does: it writes it into a new timestamped directory,
// renames a fresh link to that directory over ..data, creates tenants.json the first time and removes the previous
// directory.
func (m *configMapMount) publish(t *testing.T, content string) {
	t.Helper()

	next, err := os.MkdirTemp(m.dir, time.Now().UTC().Format("..2006_01_02_15_04_05."))
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(next, "tenants.json"), []byte(content), 0o644))

	link := filepath.Join(m.dir, "..data_tmp")
	require.NoError(t, os.Symlink(filepath.Base(next), link))
	require.NoError(t, os.Rename(link, filepath.Join(m.dir, "..data")))

	if m.current == "" {
		require.NoError(t, os.Symlink(filepath.Join("..data", "tenants.json"), m.file()))
	} else {
		require.NoError(t, os.RemoveAll(filepath.Join(m.dir, m.current)))
	}
	m.current = filepath.Base(next)
}

func connectConsumer(t *testing.T, watchURL url.URL) (*stompws.StompClient, *stompws.Subscription) {
	t.Helper()

	client, err := stompws.Connect(watchURL, websocket.Dialer{}, http.Header{}, consumerDialer{})
	require.NoError(t, err)
	subscription, err := client.Subscribe(tenantChannel)
	require.NoError(t, err)
	return client, subscription
}

// subscribeConsumer keeps a subscriber until the test ends. It disconnects before the app shuts down, because cleanups
// run in reverse order.
func subscribeConsumer(t *testing.T, watchURL url.URL) *stompws.Subscription {
	t.Helper()

	client, subscription := connectConsumer(t, watchURL)
	t.Cleanup(func() { disconnect(t, client) })
	return subscription
}

// disconnect ends the client's session, but does not wait forever: the client processes nothing, Disconnect included,
// while a frame it received has not been taken.
func disconnect(t *testing.T, client *stompws.StompClient) {
	t.Helper()

	done := make(chan struct{})
	go func() {
		_ = client.Disconnect()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Log("the client did not finish disconnecting")
	}
}

// assertNoEvent fails when the subscription receives anything within half a second.
func assertNoEvent(t *testing.T, subscription *stompws.Subscription, why string) {
	t.Helper()

	select {
	case frame, ok := <-subscription.FrameCh:
		if !ok {
			t.Fatalf("%s, but the subscription was closed", why)
		}
		t.Fatalf("%s, got %s %s", why, frame.Command, frame.Body)
	case <-time.After(500 * time.Millisecond):
	}
}

// awaitSnapshot subscribes anew until a new subscriber is sent expected: a change that sends no event shows only there.
func awaitSnapshot(t *testing.T, watchURL url.URL, expected []*model.Tenant) {
	t.Helper()

	deadline := time.Now().Add(3 * time.Second)
	for {
		client, subscription := connectConsumer(t, watchURL)
		snapshot := receiveEvent(t, subscription)
		disconnect(t, client)

		require.Equal(t, typeSubscribed, snapshot.Type)
		if assert.ObjectsAreEqual(expected, snapshot.Tenants) {
			return
		}
		if time.Now().After(deadline) {
			require.Equal(t, expected, snapshot.Tenants, "a new subscriber is still sent the previous tenants")
		}
		time.Sleep(50 * time.Millisecond)
	}
}

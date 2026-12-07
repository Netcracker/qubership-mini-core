package stomp

import (
	"encoding/json"
	"net/http"
	"net/url"
	"testing"
	"time"

	"github.com/gorilla/websocket"
	stompws "github.com/netcracker/qubership-core-lib-go-stomp-websocket/v3"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/model"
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

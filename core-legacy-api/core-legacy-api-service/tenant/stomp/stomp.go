package stomp

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/fasthttp/websocket"
	"github.com/go-stomp/stomp/v3/server/client"
	"github.com/gofiber/fiber/v2"
	"github.com/netcracker/qubership-core-lib-go/v3/logging"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/model"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/utils"
	"github.com/valyala/fasthttp"
)

// logger is the package's only logger.
var logger = logging.GetLogger("tenant-stomp")

const (
	// tenantChannel is the only destination the stream serves; it is the one the consumers subscribe to.
	tenantChannel = "/channels/tenants"
	// queueSize is how far one session may fall behind before it is dropped.
	queueSize = 64
	// keepAlive is the SockJS "h" period. An idle watch is the normal state, and an intermediary would otherwise
	// close the connection on its own idle timeout.
	keepAlive = 25 * time.Second
	// closeTimeout is how long the close frame may take to reach a client before the session gives up on it.
	closeTimeout = time.Second
)

// The event types the tenant channel carries. The clients also know CREATED and DELETED; a tenant that appears is
// announced as MODIFIED because the MaaS client drops CREATED, and nothing is deleted here.
const (
	typeSubscribed = "SUBSCRIBED"
	typeModified   = "MODIFIED"
)

// Tenants is what the stream reads: the list a client is sent when it subscribes, and a function that is told about
// every new snapshot.
type TenantsService interface {
	List() []*model.Tenant
	Subscribe(func([]*model.Tenant))
}

// event is one frame body on the tenant channel. It must stay one line of JSON: the clients keep only the last line of
// a body.
type event struct {
	Type    string          `json:"type"`
	Tenants []*model.Tenant `json:"tenants"`
}

func subscribedEvent(tenants []*model.Tenant) event {
	return event{Type: typeSubscribed, Tenants: tenants}
}

func modifiedEvent(tenant *model.Tenant) event {
	return event{Type: typeModified, Tenants: []*model.Tenant{tenant}}
}

// eventBody renders an event as the single line the clients parse.
func eventBody(e event) ([]byte, error) {
	return json.Marshal(e)
}

// changed returns the tenants a subscriber has to be told about: every tenant that appears for the first time and every
// tenant whose name or namespace differs. Tenants are identified by their externalId; an entry without one cannot be
// identified, so it is left out.
func changed(previous, next []*model.Tenant) []*model.Tenant {
	before := make(map[string]*model.Tenant, len(previous))
	for _, tenant := range previous {
		if tenant.ExternalID != "" {
			before[tenantKey(tenant)] = tenant
		}
	}

	result := make([]*model.Tenant, 0, len(next))
	for _, tenant := range next {
		if tenant.ExternalID == "" {
			continue
		}

		old, existed := before[tenantKey(tenant)]
		if !existed || old.Name != tenant.Name || old.Namespace != tenant.Namespace {
			result = append(result, tenant)
		}
	}
	return result
}

func tenantKey(tenant *model.Tenant) string {
	return strings.ToLower(tenant.ExternalID)
}

// subscriber is what the server fans an event out to: a session, or a stub in tests.
type subscriber interface {
	enqueue(outbound) bool
	close()
}

// Server serves the tenant change stream and keeps the sessions it opened. It is told about every new tenant list by the
// store and announces the difference to the open sessions. A session ends itself when the HTTP server stops.
type Server struct {
	tenants TenantsService

	mu       sync.Mutex
	current  []*model.Tenant // the last snapshot, only to know what changed
	sessions utils.SyncSet[subscriber]
}

// New returns the change stream. It subscribes to tenants right away, so every snapshot reaches the open sessions, and
// starts from the list the store holds now; a client that subscribes is sent the whole list at that moment.
func New(tenants TenantsService) *Server {
	stream := &Server{tenants: tenants, current: tenants.List(), sessions: utils.SyncSet[subscriber]{}}
	tenants.Subscribe(stream.update)
	return stream
}

// update announces the tenants that appeared or changed since the previous snapshot. The list kept here is only the
// base for that comparison: a session that subscribes reads the list itself from List.
func (s *Server) update(next []*model.Tenant) {
	s.mu.Lock()
	previous := s.current
	s.current = next
	s.mu.Unlock()

	for _, tenant := range changed(previous, next) {
		s.broadcast(modifiedEvent(tenant))
	}
}

// broadcast queues the event for every open session. The session set is a sync.Map, so the walk takes no lock that add
// or remove wait for, and removing a session from inside it is allowed: a session that is slow or stuck never keeps
// another one from opening or closing.
func (s *Server) broadcast(e event) {
	s.sessions.Range(func(sess subscriber) bool {
		if !sess.enqueue(outbound{event: e}) {
			logger.Warnf("Dropping a tenant watch subscriber that fell behind: %d events queued", queueSize)
			s.sessions.Delete(sess)
			// close sends the close frame to a client that has stopped reading; the others must not wait for it.
			go sess.close()
		}
		return true // false would stop the walk at this session
	})
}

func (s *Server) add(session subscriber) {
	s.sessions.Put(session)
}

func (s *Server) remove(session subscriber) {
	s.sessions.Delete(session)
}

// Handle is the tenant change stream. It has no Swagger entry: the operation is a WebSocket upgrade, not a request a
// Swagger UI can send.
func (s *Server) Handle(c *fiber.Ctx) error {
	if !websocket.FastHTTPIsWebSocketUpgrade(c.Context()) {
		return c.Status(fiber.StatusBadRequest).SendString(`"Connection" header must be "Upgrade"`)
	}

	// The handler runs after this one returns, when Fiber has already released c; the fasthttp context itself lives
	// until the hijacked connection is done, so it is taken here.
	ctx := c.Context()
	// Every origin is accepted, as tenant-manager accepts it: it never looks at the Origin header, and this stream is
	// read-only. Without this the upgrader applies its same-origin default and refuses a client that sits behind the
	// gateway, because the Origin it sends is the page's and never the host it dials.
	upgrader := websocket.FastHTTPUpgrader{
		CheckOrigin: func(*fasthttp.RequestCtx) bool { return true },
	}
	return upgrader.Upgrade(ctx, func(ws *websocket.Conn) { s.serve(ctx, ws) })
}

// sockjsInfo is the SockJS info body as tenant-manager's stomp-ws-server sends it: the clients read only websocket, and
// WebSocket is the only transport this endpoint offers.
const sockjsInfo = `{"websocket":true}`

// Info answers the SockJS info request. A SockJS client such as Spring's SockJsClient sends it before it opens the
// WebSocket and fails the connection when it does not get this answer, so it is served without the upgrade headers that
// Handle requires. Like Handle it has no Swagger entry: it belongs to the SockJS handshake, not to the tenant API.
func (s *Server) Info(c *fiber.Ctx) error {
	c.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
	return c.Status(fiber.StatusOK).SendString(sockjsInfo)
}

// serve runs one connection: the engine reads and writes the socket, the dispatcher turns its requests into
// subscriptions, and the session's writer drains the queue this server fills.
//
// ctx is the request's context, which fasthttp ends when the server starts shutting down. The session closes then, so a
// client sees the close and reconnects to another replica or to the restarted pod instead of waiting on a socket that is
// about to go away. fasthttp does not wait for hijacked connections, so nothing else would end them.
func (s *Server) serve(ctx context.Context, ws *websocket.Conn) {
	sock := newSockJSConn(ws)
	if err := sock.open(); err != nil {
		_ = ws.Close()
		return
	}

	session := newSession(sock)
	client.NewConn(stompConfig{}, sock, session.requests)

	logger.Infof("Tenant watch session opened: %s", ws.RemoteAddr())
	s.add(session)
	// Not context.AfterFunc: fasthttp forgets its done channel once the shutdown completes, so its Err may answer nil
	// after Done has closed, which AfterFunc treats as a broken context. The channel taken here stays closed.
	go func() {
		select {
		case <-ctx.Done():
			session.close()
		case <-session.done:
		}
	}()
	defer func() {
		s.remove(session)
		session.close()
		logger.Infof("Tenant watch session closed: %s", ws.RemoteAddr())
	}()

	go session.writeLoop()

	// CONNECT/CONNECTED, receipts, ERROR, message ids and frame parsing all happen inside the engine; we only dispatch.
	for request := range session.requests {
		switch request.Op {
		case client.SubscribeOp:
			if request.Sub.Destination() != tenantChannel {
				logger.Debugf("Ignoring subscription to unsupported destination: %s", request.Sub.Destination())
				continue
			}
			session.subscribe(request.Sub)
			if !session.enqueue(outbound{sub: request.Sub, event: subscribedEvent(s.tenants.List())}) {
				return
			}

		case client.UnsubscribeOp:
			session.unsubscribe(request.Sub)

		case client.DisconnectedOp:
			return
		}
	}
}

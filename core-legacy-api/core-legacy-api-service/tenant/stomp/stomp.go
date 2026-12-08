package stomp

import (
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/fasthttp/websocket"
	"github.com/go-stomp/stomp/v3/server/client"
	"github.com/gofiber/fiber/v3"
	"github.com/netcracker/qubership-core-lib-go/v3/logging"
	"github.com/netcracker/qubership-mini-core/core-legacy-api/core-legacy-api-service/tenant/model"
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
)

// The event types the tenant channel carries. The clients also know CREATED and DELETED; a tenant that appears is
// announced as MODIFIED because the MaaS client drops CREATED, and nothing is deleted here.
const (
	typeSubscribed = "SUBSCRIBED"
	typeModified   = "MODIFIED"
)

// Tenants is what the stream reads: the list a client is sent when it subscribes, and a function that is told about
// every new snapshot.
type Tenants interface {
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
// tenant whose name, domain name or namespace differs. Tenants are identified by their externalId; an entry without one
// cannot be identified, so it is left out.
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
		if !existed || old.Name != tenant.Name || old.DomainName != tenant.DomainName || old.Namespace != tenant.Namespace {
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
// store, announces the difference to the open sessions, and closes them all when the process stops.
type Server struct {
	tenants Tenants

	mu       sync.Mutex
	current  []*model.Tenant // the last snapshot, only to know what changed
	sessions map[subscriber]struct{}
}

// New returns the change stream. It subscribes to tenants right away, so every snapshot reaches the open sessions, and
// starts from the list the store holds now; a client that subscribes is sent the whole list at that moment.
func New(tenants Tenants) *Server {
	stream := &Server{tenants: tenants, current: tenants.List(), sessions: make(map[subscriber]struct{})}
	tenants.Subscribe(stream.update)
	return stream
}

// update announces the tenants that appeared or changed since the previous snapshot. The list kept here is only the
// base for that comparison: a session that subscribes reads the list itself from List.
func (s *Server) update(next []*model.Tenant) {
	s.mu.Lock()
	previous := s.current
	s.current = clone(next)
	s.mu.Unlock()

	for _, tenant := range changed(previous, next) {
		s.broadcast(modifiedEvent(tenant))
	}
}

func (s *Server) broadcast(e event) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for session := range s.sessions {
		if !session.enqueue(outbound{event: e}) {
			logger.Warnf("Dropping a tenant watch subscriber that fell behind: %d events queued", queueSize)
			session.close()
			delete(s.sessions, session)
		}
	}
}

// Close ends every session, so a client reconnects to another replica or to the restarted pod instead of waiting on a
// socket that is about to go away. The owner calls it while shutting down; a session that has already ended is skipped
// by its own close.
func (s *Server) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()

	for session := range s.sessions {
		session.close()
		delete(s.sessions, session)
	}
}

func (s *Server) add(session subscriber) {
	s.mu.Lock()
	s.sessions[session] = struct{}{}
	s.mu.Unlock()
}

func (s *Server) remove(session subscriber) {
	s.mu.Lock()
	delete(s.sessions, session)
	s.mu.Unlock()
}

func clone(tenants []*model.Tenant) []*model.Tenant {
	result := make([]*model.Tenant, len(tenants))
	copy(result, tenants)
	return result
}

// Handle is the tenant change stream. It has no Swagger entry: the operation is a WebSocket upgrade, not a request a
// Swagger UI can send.
func (s *Server) Handle(c fiber.Ctx) error {
	if !websocket.FastHTTPIsWebSocketUpgrade(c.RequestCtx()) {
		return c.Status(fiber.StatusBadRequest).SendString(`"Connection" header must be "Upgrade"`)
	}

	upgrader := websocket.FastHTTPUpgrader{}
	return upgrader.Upgrade(c.RequestCtx(), s.serve)
}

// serve runs one connection: the engine reads and writes the socket, the dispatcher turns its requests into
// subscriptions, and the session's writer drains the queue this server fills.
func (s *Server) serve(ws *websocket.Conn) {
	sock := newSockJSConn(ws)
	if err := sock.open(); err != nil {
		_ = ws.Close()
		return
	}

	session := newSession(sock)
	client.NewConn(stompConfig{}, sock, session.requests)

	logger.Infof("Tenant watch session opened: %s", ws.RemoteAddr())
	s.add(session)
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

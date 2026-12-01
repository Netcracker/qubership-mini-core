package tenant

import (
	"sync"
	"time"

	"github.com/fasthttp/websocket"
	"github.com/go-stomp/stomp/v3"
	"github.com/go-stomp/stomp/v3/frame"
	"github.com/go-stomp/stomp/v3/server/client"
	"github.com/gofiber/fiber/v2"
)

const (
	// tenantChannel is the only destination the stream serves; it is the one the consumers subscribe to.
	tenantChannel = "/channels/tenants"
	// queueSize is how far one session may fall behind before it is dropped.
	queueSize = 64
	// keepAlive is the SockJS "h" period. An idle watch is the normal state, and an intermediary would otherwise
	// close the connection on its own idle timeout.
	keepAlive = 25 * time.Second
)

// stompConfig answers the three questions the STOMP engine asks the application.
type stompConfig struct{}

func (stompConfig) Authenticate(string, string) bool { return true }
func (stompConfig) HeartBeat() time.Duration         { return 0 } // SockJS "h" is ours, no STOMP heartbeats
func (stompConfig) Logger() stomp.Logger             { return stompLogger{} }

// stompLogger routes the engine's messages to the package logger: the engine has its own small interface.
type stompLogger struct{}

func (stompLogger) Debugf(format string, args ...any)   { logger.Debugf(format, args...) }
func (stompLogger) Infof(format string, args ...any)    { logger.Infof(format, args...) }
func (stompLogger) Warningf(format string, args ...any) { logger.Warnf(format, args...) }
func (stompLogger) Errorf(format string, args ...any)   { logger.Errorf(format, args...) }
func (stompLogger) Debug(message string)                { logger.Debug("%s", message) }
func (stompLogger) Info(message string)                 { logger.Info("%s", message) }
func (stompLogger) Warning(message string)              { logger.Warn("%s", message) }
func (stompLogger) Error(message string)                { logger.Error("%s", message) }

// subscriber is what the hub fans an event out to: a session, or a stub in tests.
type subscriber interface {
	enqueue(outbound) bool
	close()
}

// hub fans tenant events out to the open sessions. It never blocks on a subscriber: one that falls behind is dropped,
// and its client reconnects and receives a fresh snapshot.
type hub struct {
	store *Store

	mu       sync.Mutex
	sessions map[subscriber]struct{}
}

func newHub(store *Store) *hub {
	return &hub{store: store, sessions: make(map[subscriber]struct{})}
}

func (h *hub) broadcast(events []event) {
	if len(events) == 0 {
		return
	}

	h.mu.Lock()
	defer h.mu.Unlock()

	for _, e := range events {
		for s := range h.sessions {
			if !s.enqueue(outbound{event: e}) {
				logger.Warnf("Dropping a tenant watch subscriber that fell behind: %d events queued", queueSize)
				s.close()
				delete(h.sessions, s)
			}
		}
	}
}

// closeAll closes every session, so the clients retry against another replica or a restarted pod.
func (h *hub) closeAll() {
	h.mu.Lock()
	defer h.mu.Unlock()

	for s := range h.sessions {
		s.close()
		delete(h.sessions, s)
	}
}

func (h *hub) add(s subscriber) {
	h.mu.Lock()
	h.sessions[s] = struct{}{}
	h.mu.Unlock()
}

func (h *hub) remove(s subscriber) {
	h.mu.Lock()
	delete(h.sessions, s)
	h.mu.Unlock()
}

// outbound is one queued write: a snapshot for the subscription that just subscribed, or an event for every
// subscription of the session.
type outbound struct {
	sub   *client.Subscription
	event event
}

// session is one WebSocket: the STOMP engine reads and writes the connection, the dispatcher turns its requests into
// subscriptions, and the writer drains the queue the hub fills.
type session struct {
	store    *Store
	sock     *sockjsConn
	requests chan client.Request
	out      chan outbound
	done     chan struct{}
	stopOnce sync.Once

	mu   sync.Mutex
	subs map[string]*client.Subscription
}

func (h *hub) serve(ws *websocket.Conn) {
	sock := newSockJSConn(ws)
	if err := sock.open(); err != nil {
		_ = ws.Close()
		return
	}

	s := &session{
		store:    h.store,
		sock:     sock,
		requests: make(chan client.Request, 8),
		out:      make(chan outbound, queueSize),
		done:     make(chan struct{}),
		subs:     make(map[string]*client.Subscription),
	}
	client.NewConn(stompConfig{}, sock, s.requests)

	logger.Infof("Tenant watch session opened: %s", ws.RemoteAddr())
	h.add(s)
	defer func() {
		h.remove(s)
		s.close()
		logger.Infof("Tenant watch session closed: %s", ws.RemoteAddr())
	}()

	go s.writeLoop()

	// CONNECT/CONNECTED, receipts, ERROR, message ids and frame parsing all happen inside the engine; we only dispatch.
	for req := range s.requests {
		switch req.Op {
		case client.SubscribeOp:
			s.mu.Lock()
			s.subs[req.Sub.Id()] = req.Sub
			s.mu.Unlock()
			if !s.enqueue(outbound{sub: req.Sub}) {
				return
			}

		case client.UnsubscribeOp:
			s.mu.Lock()
			delete(s.subs, req.Sub.Id())
			s.mu.Unlock()

		case client.DisconnectedOp:
			return
		}
	}
}

func (s *session) enqueue(item outbound) bool {
	select {
	case s.out <- item:
		return true
	default:
		return false
	}
}

func (s *session) close() {
	s.stopOnce.Do(func() {
		close(s.done)
		_ = s.sock.Close()
	})
}

func (s *session) writeLoop() {
	heartbeat := time.NewTicker(keepAlive)
	defer heartbeat.Stop()

	for {
		select {
		case <-s.done:
			return

		case <-heartbeat.C:
			if err := s.sock.heartbeat(); err != nil {
				s.close()
				return
			}

		case item := <-s.out:
			if item.sub != nil {
				item.sub.SendTopicFrame(s.messageFrame(subscribedEvent(s.store.List())))
				continue
			}
			for _, sub := range s.subscriptions() {
				sub.SendTopicFrame(s.messageFrame(item.event))
			}
		}
	}
}

func (s *session) subscriptions() []*client.Subscription {
	s.mu.Lock()
	defer s.mu.Unlock()

	subs := make([]*client.Subscription, 0, len(s.subs))
	for _, sub := range s.subs {
		subs = append(subs, sub)
	}
	return subs
}

// messageFrame builds the MESSAGE the engine writes out; it adds `subscription` and the message id itself.
func (s *session) messageFrame(e event) *frame.Frame {
	f := frame.New(frame.MESSAGE, frame.Destination, tenantChannel)
	f.Body = eventBody(e)
	return f
}

// Watch godoc
// @Summary Tenant change stream
// @Description WebSocket carrying SockJS frames around STOMP: SUBSCRIBED with the tenant list on subscribe, then a
// @Description MODIFIED event per tenant that appears or changes. Tenants are never deleted, so a removal is visible
// @Description only in the next snapshot.
// @Tags Tenant Manager
// @Router /api/v4/tenant-manager/watch [get]
func (ctrl *Controller) Watch(c *fiber.Ctx) error {
	if !websocket.FastHTTPIsWebSocketUpgrade(c.Context()) {
		return c.Status(fiber.StatusBadRequest).SendString(`"Connection" header must be "Upgrade"`)
	}

	upgrader := websocket.FastHTTPUpgrader{}
	return upgrader.Upgrade(c.Context(), ctrl.store.hub.serve)
}

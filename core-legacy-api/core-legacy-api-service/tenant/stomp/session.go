package stomp

import (
	"sync"
	"time"

	"github.com/go-stomp/stomp/v3"
	"github.com/go-stomp/stomp/v3/frame"
	"github.com/go-stomp/stomp/v3/server/client"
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

// outbound is one queued write: a snapshot for the subscription that just subscribed, or an event for every subscription
// of the session.
type outbound struct {
	sub   *client.Subscription
	event event
}

// session is one WebSocket: the engine reads and writes the connection, the dispatcher turns its requests into
// subscriptions, and the writer drains the queue the server fills.
type session struct {
	sock     *sockjsConn
	requests chan client.Request
	out      chan outbound
	done     chan struct{}
	stopOnce sync.Once

	mu   sync.Mutex
	subs map[string]*client.Subscription
}

func newSession(sock *sockjsConn) *session {
	return &session{
		sock:     sock,
		requests: make(chan client.Request, 8),
		out:      make(chan outbound, queueSize),
		done:     make(chan struct{}),
		subs:     make(map[string]*client.Subscription),
	}
}

func (s *session) subscribe(sub *client.Subscription) {
	s.mu.Lock()
	s.subs[sub.Id()] = sub
	s.mu.Unlock()
}

func (s *session) unsubscribe(sub *client.Subscription) {
	s.mu.Lock()
	delete(s.subs, sub.Id())
	s.mu.Unlock()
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
		// The close frame is what tells the client the session is over. Closing the connection itself would do nothing
		// here: fasthttp closes a hijacked connection only when the upgrade handler returns, and this runs next to it.
		if err := s.sock.shutdown(); err != nil {
			logger.Debugf("Cannot send the close frame to %s: %v", s.sock.RemoteAddr(), err)
		}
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
				s.send(item.sub, item.event)
				continue
			}
			for _, sub := range s.subscriptions() {
				s.send(sub, item.event)
			}
		}
	}
}

// send encodes one event and hands it to the engine. The encoder cannot fail for the event shape, but a failure must not
// turn into a frame with a null body, so it drops that frame and says so.
func (s *session) send(sub *client.Subscription, e event) {
	body, err := eventBody(e)
	if err != nil {
		logger.Errorf("Cannot encode a tenant event, dropping the frame: %v", err)
		return
	}

	f := frame.New(frame.MESSAGE, frame.Destination, tenantChannel)
	f.Body = body
	sub.SendTopicFrame(f)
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

package stomp

import (
	"bytes"
	"encoding/json"
	"net"
	"strings"
	"sync"
	"time"

	"github.com/fasthttp/websocket"
)

// sockjsConn presents a SockJS WebSocket as the NUL-delimited byte stream the STOMP engine reads and writes.
type sockjsConn struct {
	ws *websocket.Conn

	// writes come from the engine's processing goroutine and from the keep-alive ticker, so they are serialised here.
	writeMutex sync.Mutex

	read  []byte // frame bytes the engine has not consumed yet
	write []byte // frame bytes without their closing NUL yet
}

func newSockJSConn(ws *websocket.Conn) *sockjsConn {
	return &sockjsConn{ws: ws}
}

func (c *sockjsConn) Read(p []byte) (int, error) {
	for len(c.read) == 0 {
		_, payload, err := c.ws.ReadMessage()
		if err != nil {
			return 0, err
		}
		if string(payload) == "h" { // SockJS heartbeat: no STOMP frame inside
			continue
		}

		var frames []string
		if err := json.Unmarshal(payload, &frames); err != nil {
			return 0, err
		}
		c.read = []byte(strings.Join(frames, ""))
	}

	n := copy(p, c.read)
	c.read = c.read[n:]
	return n, nil
}

func (c *sockjsConn) Write(p []byte) (int, error) {
	if len(p) == 1 && (p[0] == '\n' || p[0] == '\r') {
		// The engine's STOMP heartbeat. SockJS has its own "h" and the clients never read these, so it must not
		// reach the envelope: it would prefix the next frame and the client would drop that frame.
		return 1, nil
	}

	c.write = append(c.write, p...)
	for {
		end := bytes.IndexByte(c.write, 0)
		if end < 0 {
			return len(p), nil
		}

		frame := string(c.write[:end+1])
		c.write = c.write[end+1:]

		if err := c.sendFrame(frame); err != nil {
			return 0, err
		}
	}
}

// sendFrame wraps one STOMP frame in the SockJS "a[...]" envelope.
func (c *sockjsConn) sendFrame(frame string) error {
	quoted, _ := json.Marshal(frame)
	return c.writeMessage(append(append([]byte("a["), quoted...), ']'))
}

// open sends the "o" frame SockJS expects right after the upgrade.
func (c *sockjsConn) open() error {
	return c.writeMessage([]byte("o"))
}

// heartbeat sends the "h" keep-alive, so an idle stream is not closed by an intermediary.
func (c *sockjsConn) heartbeat() error {
	return c.writeMessage([]byte("h"))
}

// shutdown sends the WebSocket close frame, which is how a client learns the server is done with the session. SockJS has
// no payload of its own for this, and no supported client treats a silent socket as a finished stream.
//
// It is a control write with a deadline: it does not wait for a data write stuck on a client that has stopped reading,
// and it gives up on such a client instead of blocking the caller.
func (c *sockjsConn) shutdown() error {
	return c.ws.WriteControl(websocket.CloseMessage, websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""),
		time.Now().Add(closeTimeout))
}

func (c *sockjsConn) writeMessage(payload []byte) error {
	c.writeMutex.Lock()
	defer c.writeMutex.Unlock()
	return c.ws.WriteMessage(websocket.TextMessage, payload)
}

func (c *sockjsConn) Close() error         { return c.ws.Close() }
func (c *sockjsConn) LocalAddr() net.Addr  { return c.ws.LocalAddr() }
func (c *sockjsConn) RemoteAddr() net.Addr { return c.ws.RemoteAddr() }

// The engine derives a read deadline from the heartbeat the client declares. These clients declare heart-beats they
// never send, so a deadline here would drop every idle stream; SockJS liveness is the "h" frame instead.
func (c *sockjsConn) SetDeadline(time.Time) error        { return nil }
func (c *sockjsConn) SetReadDeadline(time.Time) error    { return nil }
func (c *sockjsConn) SetWriteDeadline(t time.Time) error { return c.ws.SetWriteDeadline(t) }

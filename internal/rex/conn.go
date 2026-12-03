// Package rex talks to a Rex server over its control connection, a WebSocket
// documented at /llms.txt on the server's socket.
package rex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"

	"github.com/coder/websocket"
)

const (
	subprotocol = "rex.control.v1"
	apiRevision = 24
)

// Error is a failed call, as the server reports it.
type Error struct {
	Code    string `json:"code"`
	Message string `json:"message"`
	Status  int    `json:"status"`
}

func (e *Error) Error() string { return fmt.Sprintf("%s (%s)", e.Message, e.Code) }

// Event is one server event. Seq counts events on the connection without gaps.
type Event struct {
	Seq     int64
	Type    string
	Payload json.RawMessage
}

type reply struct {
	seq     int64
	payload json.RawMessage
	err     error
}

type Conn struct {
	ws *websocket.Conn

	mu      sync.Mutex
	nextID  uint64
	pending map[string]chan reply
	queue   []Event
	ready   chan struct{}
	done    chan struct{}
	err     error
}

// Socket returns the Unix socket of the current account's Rex server.
func Socket() (string, error) {
	if address := os.Getenv("REX_SERVER"); address != "" {
		u, err := url.Parse(address)
		if err != nil || u.Scheme != "unix" || u.Path == "" {
			return "", fmt.Errorf("REX_SERVER %q is not a unix:// address", address)
		}
		return u.Path, nil
	}
	if runtime.GOOS == "darwin" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		return filepath.Join(home, "Library", "Application Support", "rex", "server.sock"), nil
	}
	dir := os.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		return "", errors.New("XDG_RUNTIME_DIR is not set, so the Rex socket can't be found")
	}
	return filepath.Join(dir, "rex", "server.sock"), nil
}

// Dial opens a control connection and completes the hello. It never starts a server.
func Dial(ctx context.Context, socketPath, name, version string) (*Conn, error) {
	httpClient := &http.Client{Transport: &http.Transport{
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			return (&net.Dialer{}).DialContext(ctx, "unix", socketPath)
		},
	}}
	ws, _, err := websocket.Dial(ctx, "ws://localhost/api/control", &websocket.DialOptions{
		HTTPClient:      httpClient,
		Subprotocols:    []string{subprotocol},
		CompressionMode: websocket.CompressionDisabled,
	})
	if err != nil {
		return nil, err
	}
	welcome, err := handshake(ctx, ws, name, version)
	if err != nil {
		ws.CloseNow()
		return nil, err
	}
	ws.SetReadLimit(welcome.Limits.MaxMessageBytes)
	c := &Conn{
		ws:      ws,
		pending: make(map[string]chan reply),
		ready:   make(chan struct{}, 1),
		done:    make(chan struct{}),
	}
	go c.read()
	return c, nil
}

type welcomeMessage struct {
	Type     string `json:"type"`
	Protocol string `json:"protocol"`
	Limits   struct {
		MaxMessageBytes int64 `json:"max_message_bytes"`
	} `json:"limits"`
}

func handshake(ctx context.Context, ws *websocket.Conn, name, version string) (welcomeMessage, error) {
	if got := ws.Subprotocol(); got != subprotocol {
		return welcomeMessage{}, fmt.Errorf("rex server chose subprotocol %q, want %q", got, subprotocol)
	}
	hello, err := json.Marshal(map[string]any{
		"type":             "hello",
		"api_revision":     apiRevision,
		"api_min_revision": apiRevision,
		"client":           map[string]string{"kind": "other", "name": name, "version": version},
	})
	if err != nil {
		return welcomeMessage{}, err
	}
	if err := ws.Write(ctx, websocket.MessageText, hello); err != nil {
		return welcomeMessage{}, err
	}
	ws.SetReadLimit(1 << 20)
	_, data, err := ws.Read(ctx)
	if err != nil {
		return welcomeMessage{}, err
	}
	var welcome welcomeMessage
	if err := json.Unmarshal(data, &welcome); err != nil {
		return welcomeMessage{}, fmt.Errorf("reading rex welcome: %w", err)
	}
	if welcome.Type != "welcome" || welcome.Protocol != subprotocol || welcome.Limits.MaxMessageBytes <= 0 {
		return welcomeMessage{}, fmt.Errorf("unexpected rex welcome: %s", data)
	}
	return welcome, nil
}

func (c *Conn) read() {
	for {
		_, data, err := c.ws.Read(context.Background())
		if err != nil {
			c.fail(err)
			return
		}
		var m struct {
			Type    string          `json:"type"`
			ID      string          `json:"id"`
			Seq     int64           `json:"seq"`
			Payload json.RawMessage `json:"payload"`
			Error   *Error          `json:"error"`
		}
		if err := json.Unmarshal(data, &m); err != nil {
			c.fail(fmt.Errorf("reading rex message: %w", err))
			return
		}
		switch m.Type {
		case "response":
			r := reply{seq: m.Seq, payload: m.Payload}
			if m.Error != nil {
				r.err = m.Error
			}
			c.deliver(m.ID, r)
		case "event":
			var inner struct {
				Type    string          `json:"type"`
				Payload json.RawMessage `json:"payload"`
			}
			if err := json.Unmarshal(m.Payload, &inner); err != nil {
				c.fail(fmt.Errorf("reading rex event: %w", err))
				return
			}
			c.push(Event{Seq: m.Seq, Type: inner.Type, Payload: inner.Payload})
		}
	}
}

func (c *Conn) deliver(id string, r reply) {
	c.mu.Lock()
	ch := c.pending[id]
	delete(c.pending, id)
	c.mu.Unlock()
	if ch != nil {
		ch <- r
	}
}

func (c *Conn) push(e Event) {
	c.mu.Lock()
	c.queue = append(c.queue, e)
	c.mu.Unlock()
	select {
	case c.ready <- struct{}{}:
	default:
	}
}

func (c *Conn) fail(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.err != nil {
		return
	}
	c.err = fmt.Errorf("rex connection closed: %w", err)
	for id, ch := range c.pending {
		ch <- reply{err: c.err}
		delete(c.pending, id)
	}
	close(c.done)
}

func (c *Conn) forget(id string) {
	c.mu.Lock()
	delete(c.pending, id)
	c.mu.Unlock()
}

// Call runs a method and decodes its result into result unless it is nil. It
// returns the response's seq: events up to it are already in the result.
func (c *Conn) Call(ctx context.Context, method string, payload, result any) (int64, error) {
	c.mu.Lock()
	if c.err != nil {
		err := c.err
		c.mu.Unlock()
		return 0, err
	}
	c.nextID++
	id := strconv.FormatUint(c.nextID, 10)
	ch := make(chan reply, 1)
	c.pending[id] = ch
	c.mu.Unlock()

	data, err := json.Marshal(struct {
		Type    string `json:"type"`
		ID      string `json:"id"`
		Method  string `json:"method"`
		Payload any    `json:"payload,omitempty"`
	}{"request", id, method, payload})
	if err == nil {
		err = c.ws.Write(ctx, websocket.MessageText, data)
	}
	if err != nil {
		c.forget(id)
		return 0, err
	}
	select {
	case r := <-ch:
		if r.err != nil {
			return r.seq, r.err
		}
		if result != nil {
			if err := json.Unmarshal(r.payload, result); err != nil {
				return r.seq, fmt.Errorf("reading %s result: %w", method, err)
			}
		}
		return r.seq, nil
	case <-ctx.Done():
		c.forget(id)
		return 0, ctx.Err()
	}
}

// CallBlock runs a method that a block provides, such as a terminal's process.
func (c *Conn) CallBlock(ctx context.Context, sessionID, blockID, method string, args, result any) error {
	if args == nil {
		args = struct{}{}
	}
	_, err := c.Call(ctx, method, map[string]any{"session_id": sessionID, "block_id": blockID, "args": args}, result)
	return err
}

// NextEvent returns the oldest event not yet returned. Events wait in memory,
// so a slow reader never holds up responses. It has a single consumer.
func (c *Conn) NextEvent(ctx context.Context) (Event, error) {
	for {
		c.mu.Lock()
		if len(c.queue) > 0 {
			e := c.queue[0]
			c.queue[0] = Event{}
			c.queue = c.queue[1:]
			c.mu.Unlock()
			return e, nil
		}
		c.mu.Unlock()
		select {
		case <-c.ready:
		case <-c.done:
			c.mu.Lock()
			empty := len(c.queue) == 0
			err := c.err
			c.mu.Unlock()
			if empty {
				return Event{}, err
			}
		case <-ctx.Done():
			return Event{}, ctx.Err()
		}
	}
}

// dropQueuedEvents forgets every event received but not yet returned.
func (c *Conn) dropQueuedEvents() {
	c.mu.Lock()
	c.queue = nil
	c.mu.Unlock()
}

func (c *Conn) Close() error {
	return c.ws.Close(websocket.StatusNormalClosure, "")
}

package rex

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
)

type fakeServer struct {
	t  *testing.T
	ws *websocket.Conn
}

func serve(t *testing.T, script func(s fakeServer)) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "rex-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	path := filepath.Join(dir, "s.sock")
	listener, err := net.Listen("unix", path)
	if err != nil {
		t.Fatal(err)
	}
	var handlers sync.WaitGroup
	srv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		handlers.Add(1)
		defer handlers.Done()
		if r.URL.Path != "/api/control" {
			http.NotFound(w, r)
			return
		}
		ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{subprotocol}})
		if err != nil {
			return
		}
		defer ws.CloseNow()
		script(fakeServer{t: t, ws: ws})
	})}
	go srv.Serve(listener)
	t.Cleanup(func() {
		srv.Close()
		handlers.Wait()
	})
	return path
}

func (s fakeServer) read() map[string]any {
	_, data, err := s.ws.Read(context.Background())
	if err != nil {
		s.t.Errorf("fake server read: %v", err)
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		s.t.Errorf("fake server got %s: %v", data, err)
	}
	return m
}

// next returns the client's next message, or nil once the client closes.
func (s fakeServer) next() map[string]any {
	_, data, err := s.ws.Read(context.Background())
	if err != nil {
		return nil
	}
	var m map[string]any
	if err := json.Unmarshal(data, &m); err != nil {
		s.t.Errorf("fake server got %s: %v", data, err)
	}
	return m
}

// untilClosed keeps the connection open until the client closes it.
func (s fakeServer) untilClosed() {
	for {
		if _, _, err := s.ws.Read(context.Background()); err != nil {
			return
		}
	}
}

func (s fakeServer) send(v any) {
	if err := s.write(v); err != nil {
		s.t.Errorf("fake server write: %v", err)
	}
}

func (s fakeServer) write(v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return s.ws.Write(context.Background(), websocket.MessageText, data)
}

func (s fakeServer) welcome() {
	s.send(s.greeting(s.read()))
}

func (s fakeServer) greeting(hello map[string]any) map[string]any {
	if hello["type"] != "hello" || hello["api_revision"] != float64(24) || hello["api_min_revision"] != float64(24) {
		s.t.Errorf("hello = %v", hello)
	}
	return map[string]any{"type": "welcome", "protocol": subprotocol, "limits": map[string]any{"max_message_bytes": 1 << 20}}
}

func (s fakeServer) event(seq int, typ string, payload any) {
	s.send(map[string]any{"type": "event", "seq": seq, "payload": map[string]any{"type": typ, "payload": payload}})
}

func dial(t *testing.T, path string) *Conn {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := Dial(ctx, path, "test", "0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { c.Close() })
	return c
}

func testContext(t *testing.T) context.Context {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	t.Cleanup(cancel)
	return ctx
}

func TestCallReturnsResultAndSeq(t *testing.T) {
	path := serve(t, func(s fakeServer) {
		s.welcome()
		req := s.read()
		if req["type"] != "request" || req["method"] != "session.attach_all" {
			t.Errorf("request = %v", req)
		}
		if payload, _ := req["payload"].(map[string]any); payload["event_scope"] != "all" {
			t.Errorf("payload = %v", req["payload"])
		}
		s.send(map[string]any{"type": "response", "id": req["id"], "seq": 7, "payload": map[string]any{"sessions": []any{}}})
		s.untilClosed()
	})
	c := dial(t, path)
	var result struct {
		Sessions []any `json:"sessions"`
	}
	seq, err := c.Call(testContext(t), "session.attach_all", map[string]string{"event_scope": "all"}, &result)
	if err != nil || seq != 7 || result.Sessions == nil {
		t.Fatalf("Call = %d, %v, %+v", seq, err, result)
	}
}

func TestCallReturnsServerError(t *testing.T) {
	path := serve(t, func(s fakeServer) {
		s.welcome()
		req := s.read()
		s.send(map[string]any{"type": "response", "id": req["id"], "seq": 0,
			"error": map[string]any{"code": "not_found", "message": "block not found", "status": 404}})
		s.untilClosed()
	})
	c := dial(t, path)
	_, err := c.Call(testContext(t), "block.close", nil, nil)
	var rexErr *Error
	if !errors.As(err, &rexErr) || rexErr.Code != "not_found" || rexErr.Status != 404 {
		t.Fatalf("Call error = %v", err)
	}
}

func TestCallBlockWrapsArguments(t *testing.T) {
	path := serve(t, func(s fakeServer) {
		s.welcome()
		req := s.read()
		payload, _ := req["payload"].(map[string]any)
		if req["method"] != "com.superlogical.terminal.process" || payload["session_id"] != "session:1" ||
			payload["block_id"] != "block:1" || payload["args"] == nil {
			t.Errorf("request = %v", req)
		}
		s.send(map[string]any{"type": "response", "id": req["id"], "seq": 0,
			"payload": map[string]any{"foreground": map[string]any{"pid": 3, "name": "node", "argv0": "pi"}}})
		s.untilClosed()
	})
	c := dial(t, path)
	var result struct {
		Foreground *Process `json:"foreground"`
	}
	if err := c.CallBlock(testContext(t), "session:1", "block:1", TerminalCreator+".process", nil, &result); err != nil {
		t.Fatal(err)
	}
	if result.Foreground == nil || result.Foreground.Argv0 != "pi" {
		t.Fatalf("result = %+v", result)
	}
}

func TestEventsWaitWithoutHoldingUpResponses(t *testing.T) {
	path := serve(t, func(s fakeServer) {
		s.welcome()
		req := s.read()
		for seq := 1; seq <= 3; seq++ {
			s.event(seq, "session_event", map[string]any{"session_id": "session:1"})
		}
		s.send(map[string]any{"type": "response", "id": req["id"], "seq": 3, "payload": map[string]any{}})
		s.untilClosed()
	})
	c := dial(t, path)
	ctx := testContext(t)
	if _, err := c.Call(ctx, "server.status", nil, nil); err != nil {
		t.Fatal(err)
	}
	for want := int64(1); want <= 3; want++ {
		e, err := c.NextEvent(ctx)
		if err != nil || e.Seq != want || e.Type != "session_event" || string(e.Payload) != `{"session_id":"session:1"}` {
			t.Fatalf("event %d = %+v, %v", want, e, err)
		}
	}
}

func TestConnectionLossEndsCallsAfterQueuedEvents(t *testing.T) {
	path := serve(t, func(s fakeServer) {
		s.welcome()
		s.read()
		s.event(1, "session_created", map[string]any{})
		s.ws.Close(websocket.StatusGoingAway, "bye")
	})
	c := dial(t, path)
	ctx := testContext(t)
	if _, err := c.Call(ctx, "server.status", nil, nil); err == nil {
		t.Fatal("Call succeeded after the server closed")
	}
	if e, err := c.NextEvent(ctx); err != nil || e.Type != "session_created" {
		t.Fatalf("queued event = %+v, %v", e, err)
	}
	if _, err := c.NextEvent(ctx); err == nil {
		t.Fatal("NextEvent succeeded after the server closed")
	}
	if _, err := c.Call(ctx, "server.status", nil, nil); err == nil {
		t.Fatal("Call succeeded on a closed connection")
	}
}

func TestDialRejectsUnexpectedWelcome(t *testing.T) {
	path := serve(t, func(s fakeServer) {
		s.read()
		s.send(map[string]any{"type": "response", "id": "1"})
		s.untilClosed()
	})
	if c, err := Dial(testContext(t), path, "test", "0"); err == nil {
		c.Close()
		t.Fatal("Dial accepted a response as the welcome")
	}
}

func TestDialFailsWithoutServer(t *testing.T) {
	if _, err := Dial(testContext(t), filepath.Join(t.TempDir(), "missing.sock"), "test", "0"); err == nil {
		t.Fatal("Dial succeeded without a server")
	}
}

func TestSocket(t *testing.T) {
	t.Setenv("REX_SERVER", "unix:///Users/me/Library/Application%20Support/rex/server.sock")
	if got, err := Socket(); err != nil || got != "/Users/me/Library/Application Support/rex/server.sock" {
		t.Fatalf("Socket from REX_SERVER = %q, %v", got, err)
	}
	t.Setenv("REX_SERVER", "tcp://127.0.0.1:7000")
	if _, err := Socket(); err == nil {
		t.Fatal("Socket accepted a TCP address")
	}
	t.Setenv("REX_SERVER", "")
	t.Setenv("HOME", "/home/me")
	t.Setenv("XDG_RUNTIME_DIR", "/run/user/1000")
	want := "/run/user/1000/rex/server.sock"
	if runtime.GOOS == "darwin" {
		want = "/home/me/Library/Application Support/rex/server.sock"
	}
	if got, err := Socket(); err != nil || got != want {
		t.Fatalf("default Socket = %q, %v; want %q", got, err, want)
	}
}

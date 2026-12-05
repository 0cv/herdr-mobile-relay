package rex

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"sync"
	"testing"
	"time"

	"github.com/0cv/herdr-mobile-relay/internal/herdr"
)

func TestCapabilityVersionRefresh(t *testing.T) {
	f, path := newFakeRex(t)
	version := "0.1.0-preview.25"
	f.operation = func(method string, _ map[string]any) (any, string) {
		if method != "server.version" {
			t.Errorf("unexpected method %s", method)
		}
		if version == "" {
			return nil, "unavailable"
		}
		return map[string]string{"rex_version": version}, ""
	}
	c := New(path)
	if s := c.CapabilityStatus(); s.Product != "rex" || s.ServerVersion != "" {
		t.Fatalf("initial status: %+v", s)
	}
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	defer func() { cancel(); <-done }()
	updates := make(chan herdr.ServerStatus, 4)
	c.SetCapabilityChangeCallback(func(s herdr.ServerStatus) {
		select {
		case updates <- s:
		case <-ctx.Done():
		}
	})
	go func() { defer close(done); c.RunCapabilityRefresh(ctx, time.Millisecond) }()
	for i, want := range []string{version, "0.2.0", ""} {
		f.update(func() { version = want })
		select {
		case s := <-updates:
			if s.ServerVersion != want || s.Generation != uint64(i+1) || !reflect.DeepEqual(s, c.CapabilityStatus()) {
				t.Fatalf("update: %+v", s)
			}
		case <-time.After(time.Second):
			t.Fatalf("no update for %q", want)
		}
	}
}

type fakeWindow struct{ id, label string }

type fakeSession struct {
	id, label    string
	activeWindow string
	windows      []fakeWindow
}

type fakeBlock struct {
	sessionID, windowID, label, creator, placement string
	foreground                                     *Process
	records                                        []StatusRecord
	resume                                         []resumeRecord
	closedDuringRead                               bool
}

// fakeRex answers the control methods the backend uses from in-memory state
// and sends events to connections attached with event_scope "all".
type fakeRex struct {
	t         *testing.T
	mu        sync.Mutex
	sessions  []fakeSession
	blocks    map[string]*fakeBlock
	watchers  []*fakeWatcher
	dials     int
	scans     int
	operation func(string, map[string]any) (any, string)
}

type fakeWatcher struct {
	s   fakeServer
	seq int
}

func newFakeRex(t *testing.T) (*fakeRex, string) {
	t.Setenv("HOME", t.TempDir())
	f := &fakeRex{t: t, blocks: map[string]*fakeBlock{}}
	return f, serve(t, f.handle)
}

func (f *fakeRex) handle(s fakeServer) {
	f.mu.Lock()
	f.dials++
	f.mu.Unlock()
	// Clients here may cancel at any point, so a hang-up ends the connection quietly.
	hello := s.next()
	if hello == nil || s.write(s.greeting(hello)) != nil {
		return
	}
	for {
		req := s.next()
		if req == nil {
			return
		}
		payload, _ := req["payload"].(map[string]any)
		method := req["method"].(string)
		result, code := f.answer(s, method, payload)
		response := map[string]any{"type": "response", "id": req["id"], "seq": 0}
		if code != "" {
			response["error"] = map[string]any{"code": code, "message": code, "status": 404}
		} else {
			response["payload"] = result
		}
		if s.write(response) != nil {
			return
		}
	}
}

func (f *fakeRex) answer(s fakeServer, method string, payload map[string]any) (any, string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	sessionID, _ := payload["session_id"].(string)
	switch method {
	case "session.attach":
		f.watchers = append(f.watchers, &fakeWatcher{s: s})
		return map[string]string{"client_id": "relay"}, ""
	case "session.attach_all":
		if payload["event_scope"] == "all" {
			f.watchers = append(f.watchers, &fakeWatcher{s: s})
		}
		return map[string]any{"sessions": f.sessionList()}, ""
	case "session.list":
		return map[string]any{"sessions": f.sessionList()}, ""
	case "session.view":
		session := f.session(sessionID)
		if session == nil {
			return nil, "session_not_found"
		}
		windows := []map[string]any{}
		for _, w := range session.windows {
			windows = append(windows, map[string]any{"window_id": w.id, "label": w.label})
		}
		return map[string]any{"active_window_id": session.activeWindow, "windows": windows}, ""
	case "session.list_blocks":
		f.scans++
		if f.session(sessionID) == nil {
			return nil, "session_not_found"
		}
		blocks := []map[string]any{}
		for _, id := range f.blockIDs() {
			b := f.blocks[id]
			if b.sessionID == sessionID {
				blocks = append(blocks, map[string]any{
					"block_id": id, "label": b.label, "creator_name": b.creator,
					"placement": b.placement, "window_id": b.windowID,
				})
			}
		}
		return map[string]any{"blocks": blocks}, ""
	case TerminalCreator + ".process", TerminalCreator + ".program_status", TerminalCreator + ".program_resume_records":
		b := f.blocks[payload["block_id"].(string)]
		if b == nil || b.sessionID != sessionID || b.closedDuringRead {
			return nil, "not_found"
		}
		if method == TerminalCreator+".process" {
			return map[string]any{"foreground": b.foreground}, ""
		}
		if method == TerminalCreator+".program_resume_records" {
			return map[string]any{"records": b.resume}, ""
		}
		return map[string]any{"records": b.records}, ""
	}
	if f.operation != nil {
		return f.operation(method, payload)
	}
	f.t.Errorf("unexpected method %s", method)
	return nil, "method_not_found"
}

func (f *fakeRex) sessionList() []sessionInfo {
	list := []sessionInfo{}
	for _, s := range f.sessions {
		list = append(list, sessionInfo{SessionID: s.id, Label: s.label})
	}
	return list
}

func (f *fakeRex) session(id string) *fakeSession {
	for i := range f.sessions {
		if f.sessions[i].id == id {
			return &f.sessions[i]
		}
	}
	return nil
}

func (f *fakeRex) blockIDs() []string {
	ids := make([]string, 0, len(f.blocks))
	for id := range f.blocks {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func (f *fakeRex) update(change func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	change()
}

// emit sends a session event to every watching connection.
func (f *fakeRex) emit(sessionID, typ string, payload any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, w := range f.watchers {
		w.seq++
		w.s.event(w.seq, "session_event", map[string]any{
			"session_id": sessionID, "event": map[string]any{"type": typ, "payload": payload},
		})
	}
}

func (f *fakeRex) dialCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.dials
}

func ReconciliationFixture(t *testing.T) (socket string, scans func() int, setStatus func(string), emitStatusChange func()) {
	t.Helper()
	f, path := newFakeRex(t)
	f.update(func() { apiSession(f) })
	scans = func() int {
		f.mu.Lock()
		defer f.mu.Unlock()
		return f.scans
	}
	setStatus = func(status string) {
		f.update(func() {
			r := &f.blocks["block:1"].records[0]
			r.State = status
			r.UpdatedAt = r.UpdatedAt.Add(time.Second)
		})
	}
	emitStatusChange = func() {
		f.emit("session:1", "block_event", map[string]string{"name": "program_status_changed"})
	}
	return path, scans, setStatus, emitStatusChange
}

var reportedAt = time.Date(2026, 12, 3, 16, 0, 0, 0, time.UTC)

// apiSession holds one Claude Code terminal, one Codex terminal waiting on an
// approval and a shell in a named window, plus blocks the relay must skip.
func apiSession(f *fakeRex) {
	f.sessions = []fakeSession{{
		id: "session:1", label: "api", activeWindow: "window:0000aaaa",
		windows: []fakeWindow{{"window:0000aaaa", "review"}, {"window:0000bbbb", "Window 0000bbbb"}},
	}}
	f.blocks = map[string]*fakeBlock{
		"block:1": {
			sessionID: "session:1", windowID: "window:0000aaaa", label: "shell", creator: TerminalCreator, placement: "placed",
			foreground: &Process{PID: 10, Name: "2.1.335", Argv0: "claude", Cwd: "/src/api"},
			records:    []StatusRecord{{State: "working", App: "claude-code", UpdatedAt: reportedAt}},
		},
		"block:2": {
			sessionID: "session:1", windowID: "window:0000bbbb", label: "codex review", creator: TerminalCreator, placement: "placed",
			foreground: &Process{PID: 11, Name: "codex", Argv0: "codex", Cwd: "/src/api"},
			records: []StatusRecord{
				{State: "working", App: "codex", UpdatedAt: reportedAt},
				{ID: "tool", State: "blocked", UpdatedAt: reportedAt.Add(time.Second)},
			},
		},
		"block:3": {
			sessionID: "session:1", windowID: "window:0000aaaa", label: "shell", creator: TerminalCreator, placement: "placed",
			foreground: &Process{PID: 12, Name: "zsh", Argv0: "-zsh", Cwd: "/src"},
		},
		"block:4": {
			sessionID: "session:1", label: "shell", creator: TerminalCreator, placement: "detached",
			foreground: &Process{PID: 13, Name: "2.1.335", Argv0: "claude"},
		},
		"block:5": {sessionID: "session:1", windowID: "window:0000aaaa", label: "tunnel", creator: "com.superlogical.tunnel", placement: "placed"},
	}
}

func TestInventoryListsAgentTerminals(t *testing.T) {
	f, path := newFakeRex(t)
	f.update(func() { apiSession(f) })
	client := New(path)
	ctx := testContext(t)

	inventory, err := client.GetInventory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := []herdr.Pane{
		{
			ID: "block:1", TerminalID: "block:1", WorkspaceID: "session:1", TabID: "window:0000aaaa",
			Agent: "claude", Status: "working", Cwd: "/src/api", ForegroundCwd: "/src/api",
			StateChangeSeq: reportedAt.UnixMilli(),
		},
		{
			ID: "block:2", TerminalID: "block:2", WorkspaceID: "session:1", TabID: "window:0000bbbb",
			Agent: "codex", Name: "codex review", Status: "blocked", Cwd: "/src/api", ForegroundCwd: "/src/api",
			StateChangeSeq: reportedAt.Add(time.Second).UnixMilli(),
		},
	}
	if !reflect.DeepEqual(inventory.Panes, want) {
		t.Fatalf("inventory = %+v\nwant %+v", inventory.Panes, want)
	}

	panes, err := client.PaneList(ctx)
	if err != nil || len(panes) != 3 || panes[2].ID != "block:3" || panes[2].Agent != "" {
		t.Fatalf("PaneList = %+v, %v; want both agents and the shell", panes, err)
	}
	workspaces, err := client.WorkspaceList(ctx)
	wantWorkspaces := []herdr.Workspace{{ID: "session:1", Label: "api", Number: 1, TabCount: 2, PaneCount: 3, ActiveTabID: "window:0000aaaa"}}
	if err != nil || !reflect.DeepEqual(workspaces, wantWorkspaces) {
		t.Fatalf("WorkspaceList = %+v, %v", workspaces, err)
	}
	tabs, err := client.TabList(ctx)
	wantTabs := []herdr.Tab{
		{ID: "window:0000aaaa", WorkspaceID: "session:1", Label: "review", Number: 1},
		{ID: "window:0000bbbb", WorkspaceID: "session:1", Label: "", Number: 2},
	}
	if err != nil || !reflect.DeepEqual(tabs, wantTabs) {
		t.Fatalf("TabList = %+v, %v", tabs, err)
	}
	pane, err := client.PaneGet(ctx, "block:2")
	if err != nil || pane.Status != "blocked" {
		t.Fatalf("PaneGet = %+v, %v", pane, err)
	}
	if _, err := client.PaneGet(ctx, "block:9"); !herdr.IsPaneNotFound(err) {
		t.Fatalf("PaneGet of a missing block = %v, want pane_not_found", err)
	}
}

func TestInventorySkipsTerminalsThatCloseWhileRead(t *testing.T) {
	f, path := newFakeRex(t)
	f.update(func() {
		apiSession(f)
		f.blocks["block:1"].closedDuringRead = true
	})
	inventory, err := New(path).GetInventory(testContext(t))
	if err != nil || len(inventory.Panes) != 1 || inventory.Panes[0].ID != "block:2" {
		t.Fatalf("inventory = %+v, %v; want only the terminal still open", inventory, err)
	}
}

func TestEventsReturnTheTopologyAfterAStatusReport(t *testing.T) {
	f, path := newFakeRex(t)
	f.update(func() { apiSession(f) })
	ctx := testContext(t)
	snapshot, stream, err := New(path).Events(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	if len(snapshot.Panes) != 3 || len(snapshot.Workspaces) != 1 || len(snapshot.Tabs) != 2 {
		t.Fatalf("initial snapshot = %+v", snapshot)
	}

	f.update(func() {
		f.blocks["block:1"].records = []StatusRecord{{State: "done", App: "claude-code", UpdatedAt: reportedAt}}
	})
	f.emit("session:1", "block_event", map[string]any{"block_id": "block:1", "name": "title_changed", "payload": map[string]any{"title": "x"}})
	quiet, cancel := context.WithTimeout(ctx, 200*time.Millisecond)
	_, err = stream.Next(quiet)
	cancel()
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Next after a title change = %v, want no snapshot", err)
	}

	f.emit("session:1", "block_event", map[string]any{"block_id": "block:1", "name": "program_status_changed", "payload": map[string]any{}})
	snapshot, err = stream.Next(ctx)
	if err != nil || snapshot.Panes[0].Status != "done" {
		t.Fatalf("snapshot after a status report = %+v, %v", snapshot.Panes, err)
	}
}

func TestChangesTopology(t *testing.T) {
	sessionEvent := func(typ, payload string) Event {
		return Event{Type: "session_event", Payload: []byte(`{"session_id":"session:1","event":{"type":"` + typ + `","payload":` + payload + `}}`)}
	}
	tests := []struct {
		name  string
		event Event
		want  bool
	}{
		{"a new session", Event{Type: "session_created"}, true},
		{"a dropped event", Event{Type: "event_dropped"}, true},
		{"a client joining", Event{Type: "client_joined"}, false},
		{"a layout change", sessionEvent("session_view_changed", `{"revision":3}`), true},
		{"a closed terminal", sessionEvent("block_closed", `{"block_id":"block:1"}`), true},
		{"a foreground change", sessionEvent("block_event", `{"block_id":"block:1","name":"process_changed"}`), true},
		{"removed status records", sessionEvent("block_event", `{"block_id":"block:1","name":"program_status_removed"}`), true},
		{"a bell", sessionEvent("block_event", `{"block_id":"block:1","name":"bell"}`), false},
		{"an owner change", sessionEvent("block_owner_changed", `{"block_id":"block:1"}`), false},
		{"an unreadable session event", Event{Type: "session_event", Payload: []byte(`[`)}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := changesTopology(tt.event); got != tt.want {
				t.Fatalf("changesTopology = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestUnreachableServerIsNotRunning(t *testing.T) {
	dir, err := os.MkdirTemp("", "rex-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	missing := filepath.Join(dir, "missing.sock")
	if _, err := New(missing).GetInventory(testContext(t)); !errors.Is(err, herdr.ErrServerNotRunning) {
		t.Fatalf("missing socket: %v, want ErrServerNotRunning", err)
	}
	stale := filepath.Join(dir, "stale.sock")
	listener, err := net.Listen("unix", stale)
	if err != nil {
		t.Fatal(err)
	}
	listener.(*net.UnixListener).SetUnlinkOnClose(false)
	listener.Close()
	if _, err := New(stale).GetInventory(testContext(t)); !errors.Is(err, herdr.ErrServerNotRunning) {
		t.Fatalf("socket nobody listens on: %v, want ErrServerNotRunning", err)
	}
	if _, err := os.Stat(missing); !os.IsNotExist(err) {
		t.Fatal("the client created a server socket")
	}
}

func TestUnsupportedActionsNeverReachRex(t *testing.T) {
	f, path := newFakeRex(t)
	client := New(path)
	ctx := testContext(t)
	errs := []error{
		func() error { _, err := client.WorktreeCreate(ctx, "session:1", "feature", "main", ""); return err }(),
		func() error { _, err := client.StartAgent(ctx, "claude", "claude", "", 0); return err }(),
		client.WorkspaceClose(ctx, "session:1", true),
	}
	for _, err := range errs {
		if !herdr.IsRefused(err) || herdr.RefusalCode(err) != "unsupported_method" {
			t.Fatalf("error = %v, want an unsupported refusal", err)
		}
	}
	if f.dialCount() != 0 {
		t.Fatal("an unsupported action connected to Rex")
	}
}

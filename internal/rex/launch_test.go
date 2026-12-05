package rex

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/0cv/herdr-mobile-relay/internal/herdr"
)

func TestCreateTerminalRequests(t *testing.T) {
	for _, tc := range []struct {
		name, method, workspace, tab string
		shell                        bool
	}{{"launch workspace", "session.create", "", "", false}, {"launch tab", "session.new_window", "s", "", false}, {"launch split", "session.new_split", "s", "w", false}, {"plain workspace", "session.create", "", "", true}, {"plain tab", "session.new_window", "s", "", true}} {
		t.Run(tc.name, func(t *testing.T) {
			f, path := newFakeRex(t)
			options := map[string]any{"cwd": "/tmp"}
			block := map[string]any{"flavor": TerminalCreator + ".shell", "options": options}
			if !tc.shell {
				block["label"] = "work"
				options["interactive"] = true
				options["command"] = []any{"/bin/sh", "-i"}
			}
			layout := map[string]any{"block": block}
			window := map[string]any{"window_label": "work", "layout": layout}
			want := map[string]any{}
			result := map[string]any{"block_ids": []string{"b"}}
			switch tc.method {
			case "session.create":
				if tc.shell {
					window = map[string]any{"layout": layout}
				}
				want = map[string]any{"initial_windows": []any{window}, "label": "work"}
				result = map[string]any{"session_id": "s", "initial_windows": []any{map[string]any{"window_id": "w", "block_ids": []string{"b"}}}}
			case "session.new_window":
				want = window
				want["focus"] = false
				want["session_id"] = "s"
				result["window_id"] = "w"
			default:
				want = map[string]any{"focus": false, "window_id": "w", "session_id": "s", "direction": "horizontal", "side": "after", "layout": layout}
			}
			f.operation = func(method string, p map[string]any) (any, string) {
				if method != tc.method || !reflect.DeepEqual(p, want) {
					t.Errorf("got %s %+v; want %s %+v", method, p, tc.method, want)
				}
				return result, ""
			}
			c := New(path)
			ctx := testContext(t)
			var r *herdr.CreateResult
			var err error
			switch {
			case !tc.shell:
				p, ready, e := c.LaunchTerminal(ctx, []string{"/bin/sh", "-i"}, "/tmp", "work", tc.workspace, tc.tab, false)
				if e != nil || ready || p.TerminalID != "b" {
					t.Fatalf("launch %+v %t %v", p, ready, e)
				}
				r = &herdr.CreateResult{WorkspaceID: p.WorkspaceID, TabID: p.TabID, PaneID: p.ID}
			case tc.workspace == "":
				r, err = c.WorkspaceCreate(ctx, "/tmp", "work")
			default:
				r, err = c.TabCreate(ctx, "s", "/tmp", "work")
			}
			if err != nil || *r != (herdr.CreateResult{WorkspaceID: "s", TabID: "w", PaneID: "b"}) {
				t.Fatalf("created %+v %v", r, err)
			}
		})
	}
}

func TestLaunchWaitReady(t *testing.T) {
	for _, tc := range []struct {
		name, root, child string
		ready             bool
	}{
		{"idle", "idle", "idle", true},
		{"child only", "", "idle", false},
		{"blocked child", "idle", "blocked", false},
		{"thinking root", "thinking", "idle", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, path := newFakeRex(t)
			records := []StatusRecord{{ID: "child", State: tc.child}}
			if tc.root != "" {
				records = append(records, StatusRecord{State: tc.root})
			}
			f.blocks["b"] = &fakeBlock{sessionID: "s", records: records}
			f.operation = func(string, map[string]any) (any, string) { return map[string]any{"block_ids": []string{"b"}}, "" }
			ctx, cancel := context.WithTimeout(t.Context(), 400*time.Millisecond)
			defer cancel()
			p, got, err := New(path).LaunchTerminal(ctx, []string{"/bin/sh"}, "/tmp", "shell", "s", "w", true)
			if err != nil || p.ID != "b" || got != tc.ready || (!tc.ready && ctx.Err() == nil) {
				t.Fatalf("ready=%t pane=%+v err=%v", got, p, err)
			}
		})
	}
}

func TestCloseRequests(t *testing.T) {
	f, path := newFakeRex(t)
	apiSession(f)
	c := New(path)
	ctx := testContext(t)
	for _, method := range []string{"block.close", "session.destroy"} {
		want := map[string]any{"session_id": "session:1"}
		if method == "block.close" {
			want["block_id"] = "block:1"
		}
		f.update(func() {
			f.operation = func(m string, p map[string]any) (any, string) {
				if method != m || !reflect.DeepEqual(p, want) {
					t.Errorf("%s %+v", m, p)
				}
				return struct{}{}, ""
			}
		})
		var err error
		if method == "block.close" {
			err = c.StopPane(ctx, "block:1")
		} else {
			err = c.WorkspaceClose(ctx, "session:1", false)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
}

func TestLaunchDispatchErrors(t *testing.T) {
	f, path := newFakeRex(t)
	f.operation = func(string, map[string]any) (any, string) { return struct{}{}, "" }
	c := New(path)
	for _, tc := range []struct {
		ctx  context.Context
		want error
	}{{herdr.WithDispatchCheck(testContext(t), func() error { return errors.New("revoked") }), herdr.ErrNotStarted}, {testContext(t), herdr.ErrDispatchedUnknown}} {
		p, _, err := c.LaunchTerminal(tc.ctx, []string{"/bin/sh"}, "/tmp", "shell", "s", "w", false)
		if !errors.Is(err, tc.want) || p != nil {
			t.Fatalf("launch %+v %v, want %v", p, err, tc.want)
		}
	}
}

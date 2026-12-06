package rex

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/0cv/herdr-mobile-relay/internal/herdr"
)

func TestLayoutCalls(t *testing.T) {
	f, path := newFakeRex(t)
	c := New(path)
	ctx := t.Context()
	var calls []string
	f.update(func() {
		f.sessions = []fakeSession{{id: "a"}, {id: "b", windows: []fakeWindow{{id: "x"}, {id: "y"}, {id: "z"}}}, {id: "c"}, {id: "d"}}
		f.operation = func(method string, p map[string]any) (any, string) {
			msg := method
			for _, key := range []string{"session_id", "window_id", "before_session_id", "before_window_id", "label"} {
				if value, ok := p[key].(string); ok {
					msg += " " + value
				}
			}
			calls = append(calls, msg)
			if p["label"] == "bad" || method == "session.move" && p["session_id"] == "c" && p["before_session_id"] == "d" {
				return nil, "bad_request"
			}
			return struct{}{}, ""
		}
	})
	check := func(err error, refused bool, want ...string) {
		t.Helper()
		if refused && !herdr.IsRefused(err) || !refused && err != nil {
			t.Fatalf("error %v", err)
		}
		f.update(func() {
			if !slices.Equal(calls, want) {
				t.Errorf("calls %v want %v", calls, want)
			}
			calls = nil
		})
	}
	check(c.WorkspaceRename(ctx, "a", "backend"), false, "session.set_label a backend")
	check(c.TabRename(ctx, "z", "reviewer"), false, "session.set_window_label b z reviewer")
	check(c.WorkspaceRename(ctx, "a", "bad"), true, "session.set_label a bad")
	check(c.WorkspaceMove(ctx, "c", 0), false, "session.move c a")
	check(c.WorkspaceMove(ctx, "a", 4), false, "session.move a")
	check(c.WorkspaceMove(ctx, "a", 2), false, "session.move a c")
	check(c.WorkspaceMove(ctx, "b", 1), false)
	check(c.WorkspaceMove(ctx, "b", 5), true)
	check(c.TabMove(ctx, "y", 0), false, "session.move_window b y x")
	check(c.TabMove(ctx, "x", 3), false, "session.move_window b x")
	check(c.TabMove(ctx, "z", 2), false)
	check(c.WorkspaceMoveBlock(ctx, []string{"c", "a"}, "b"), false, "session.move a b", "session.move c b")
	t.Run("partial move", func(t *testing.T) {
		err := c.WorkspaceMoveBlock(ctx, []string{"b", "c", "a"}, "d")
		check(err, true, "session.move a d", "session.move b d", "session.move c d")
		if !errors.Is(err, herdr.ErrPartiallyApplied) || herdr.RefusalCode(err) != "invalid_params" {
			t.Fatalf("error = %v, want partial application and invalid_params", err)
		}
	})
	check(c.WorkspaceMoveBlock(ctx, []string{"a", "missing"}, "b"), true)
	t.Run("authorization", func(t *testing.T) {
		revoked := errors.New("revoked")
		denied := herdr.WithDispatchCheck(ctx, func() error { return revoked })
		for _, write := range []func(context.Context) error{
			func(ctx context.Context) error { return c.WorkspaceRename(ctx, "a", "new") },
			func(ctx context.Context) error { return c.TabRename(ctx, "z", "new") },
			func(ctx context.Context) error { return c.WorkspaceMove(ctx, "c", 0) },
			func(ctx context.Context) error { return c.TabMove(ctx, "y", 0) },
			func(ctx context.Context) error { return c.WorkspaceMoveBlock(ctx, []string{"a", "c"}, "b") },
		} {
			if err := write(denied); !errors.Is(err, herdr.ErrNotStarted) || !errors.Is(err, revoked) {
				t.Errorf("error = %v, want not started and revoked", err)
			}
		}
		f.update(func() {
			if len(calls) != 0 {
				t.Errorf("writes after revocation: %v", calls)
			}
		})
	})
}

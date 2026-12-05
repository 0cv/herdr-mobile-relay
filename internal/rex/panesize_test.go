package rex

import (
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/0cv/herdr-mobile-relay/internal/herdr"
	"github.com/0cv/herdr-mobile-relay/internal/panesize"
)

func TestResizeLeases(t *testing.T) {
	for _, end := range []string{"release", "grace", "expiry", "disconnect", "shutdown", "closed", "drop", "authorization"} {
		t.Run(end, func(t *testing.T) {
			f, path := newFakeRex(t)
			apiSession(f)
			var calls []string
			f.operation = func(method string, p map[string]any) (any, string) {
				switch method {
				case TerminalCreator + ".size":
					return map[string]int{"columns": 100, "rows": 39}, ""
				case "session.own_block", "session.disown_block":
					calls = append(calls, fmt.Sprint(method, " ", p["block_ids"], " ", p["mode"]))
				case TerminalCreator + ".resize":
					a := p["args"].(map[string]any)
					calls = append(calls, fmt.Sprintf("%v x %v", a["columns"], a["rows"]))
				default:
					t.Errorf("unexpected %s", method)
				}
				return nil, ""
			}
			m := NewPaneSizer(New(path))
			ctx := t.Context()
			defer m.Shutdown(ctx)
			now := time.Now()
			m.now = func() time.Time { return now }
			id := "block:1"
			check := func(want ...string) {
				t.Helper()
				f.update(func() {
					if !slices.Equal(calls, want) {
						t.Fatalf("calls %v, want %v", calls, want)
					}
					calls = nil
				})
			}
			take := "session.own_block [block:1] take"
			disown := "session.disown_block [block:1] <nil>"
			lease := func(client string, cols, rows int) {
				t.Helper()
				if _, _, err := m.Acquire(ctx, client, id, cols, rows); err != nil {
					t.Fatal(err)
				}
			}
			if end == "authorization" {
				revoked := errors.New("revoked")
				denied := herdr.WithDispatchCheck(ctx, func() error { return revoked })
				if _, _, err := m.Acquire(denied, "a", id, 65, 0); !errors.Is(err, revoked) {
					t.Errorf("denied acquisition = %v, want revoked", err)
				}
				check()
				if m.Leased(id, id) {
					t.Fatal("denied acquisition installed a lease")
				}

				lease("a", 65, 0)
				check(take, "65 x 39")
				lease("b", 80, 25)
				check(take, "65 x 25")
				if err := m.Release(denied, "b", id, true); !errors.Is(err, revoked) {
					t.Errorf("denied release = %v, want revoked", err)
				}
				check()
				if _, r, ok := m.ReadGeometry("b", id); !ok || r != 25 {
					t.Fatalf("denied release changed the lease: rows=%d, present=%t", r, ok)
				}
				if err := m.ReleaseClient(ctx, "b"); err != nil {
					t.Fatal(err)
				}
				check(take, "65 x 39")
				if err := m.Shutdown(denied); err != nil {
					t.Fatal(err)
				}
				check(disown)
				return
			}
			lease("a", 65, 0)
			check(take, "65 x 39")
			f.emit("session:1", "block_owner_changed", map[string]string{"block_id": id, "owner": "desktop"})
			lease("a", 65, 0)
			m.sweep(ctx)
			check()
			lease("a", 61, 0)
			check(take, "61 x 39")
			lease("b", 80, 25)
			check(take, "61 x 25")
			if c, r, ok := m.ReadGeometry("b", id); !ok || c != 61 || r != 25 {
				t.Fatal(c, r, ok)
			}
			if err := m.ReleaseClient(ctx, "b"); err != nil {
				t.Fatal(err)
			}
			check(take, "61 x 39")
			switch end {
			case "release":
				if err := m.Release(ctx, "a", id, true); err != nil {
					t.Fatal(err)
				}
			case "grace":
				if err := m.Release(ctx, "a", id, false); err != nil {
					t.Fatal(err)
				}
				m.sweep(ctx)
				check()
				now = now.Add(panesize.ReleaseGrace)
				m.sweep(ctx)
			case "expiry":
				now = now.Add(panesize.LeaseTTL)
				m.sweep(ctx)
			case "disconnect":
				if err := m.ReleaseClient(ctx, "a"); err != nil {
					t.Fatal(err)
				}
			case "shutdown":
				id = "block:2"
				lease("a", 70, 30)
				check("session.own_block [block:2] take", "70 x 30")
				if err := m.Shutdown(ctx); err != nil {
					t.Fatal(err)
				}
				f.update(func() { slices.Sort(calls) })
				check(disown, "session.disown_block [block:2] <nil>")
				return
			case "closed", "drop":
				if end == "closed" {
					f.emit("session:1", "block_closed", map[string]string{"block_id": id})
				} else {
					f.update(func() { f.watchers[0].s.ws.CloseNow() })
				}
				deadline := time.Now().Add(time.Second)
				for m.Leased(id, id) && time.Now().Before(deadline) {
					time.Sleep(time.Millisecond)
				}
				if err := m.Release(ctx, "a", id, true); !errors.Is(err, panesize.ErrTerminalGone) {
					t.Fatal(err)
				}
				check()
				return
			}
			check(disown)
			if m.Leased(id, id) {
				t.Fatal("lease survived", end)
			}
		})
	}
}

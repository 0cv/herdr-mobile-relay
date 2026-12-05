package rex_test

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"

	"github.com/0cv/herdr-mobile-relay/internal/coordinator"
	"github.com/0cv/herdr-mobile-relay/internal/rex"
)

func TestReconciliationScanCount(t *testing.T) {
	for _, mode := range []string{"poll", "event"} {
		t.Run(mode, func(t *testing.T) {
			path, scans, setStatus, emitStatusChange := rex.ReconciliationFixture(t)
			logger := slog.New(slog.NewTextHandler(io.Discard, nil))
			state := coordinator.NewState(logger)
			poller := coordinator.NewPoller(rex.New(path), state, time.Hour, logger)
			poller.SetEventStatuses(true)
			ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
			defer cancel()

			check := func(wantScans int, wantStatus string) {
				t.Helper()
				if got := scans(); got != wantScans {
					t.Errorf("scans = %d, want %d", got, wantScans)
				}
				snapshot := state.InventorySnapshot()
				agent, ok := state.Agent("block:1")
				if len(snapshot.Agents) != 2 || !ok || agent.Status != wantStatus || agent.TabLabel != "review" {
					t.Fatalf("agents = %d, block:1 = %+v, want %s agent in review tab", len(snapshot.Agents), agent, wantStatus)
				}
			}
			if mode == "poll" {
				poller.SetOnInventoryChange(func() error { cancel(); return nil })
				poller.Run(ctx)
				check(1, "working")
				return
			}

			published := make(chan struct{}, 1)
			poller.SetOnInventoryChange(func() error { published <- struct{}{}; return nil })
			done := make(chan struct{})
			go func() { defer close(done); poller.RunEvents(ctx) }()
			defer func() { cancel(); <-done }()
			awaitReconciliation(t, ctx, published)
			check(2, "working")
			setStatus("done")
			emitStatusChange()
			awaitReconciliation(t, ctx, published)
			check(4, "done")
		})
	}
}

func awaitReconciliation(t *testing.T, ctx context.Context, signal <-chan struct{}) {
	t.Helper()
	select {
	case <-signal:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}

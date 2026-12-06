package coordinator

import (
	"context"
	"testing"
	"time"

	"github.com/0cv/herdr-mobile-relay/internal/herdr"
	"github.com/0cv/herdr-mobile-relay/internal/protocol"
)

func TestStopTopologyBeforeReturn(t *testing.T) {
	for _, action := range []string{"agent_stop", "agent_clear"} {
		for _, replaced := range []bool{false, true} {
			name := action + "/removed"
			if replaced {
				name = action + "/replaced"
			}
			t.Run(name, func(t *testing.T) {
				f, old := newClearFixture(t, launchFixtureOptions{})
				d := f.dispatcher
				f.client.enableOneStepLaunch()
				f.client.update(func(b *fakeBackend) { b.workspaces = []herdr.Workspace{{ID: old.WorkspaceID}} })
				active := map[string]bool{old.PaneID: true}
				d.PruneSlots(active)
				baseline := d.state.Generation(old.PaneID)
				f.client.setHook("StopPane", func(ctx context.Context, _ fakeCall) error {
					if replaced {
						replacement := old
						replacement.TerminalID = "other"
						reportAgent(f, replacement, "claude")
					} else {
						d.state.CommitInventory(nil, d.state.RevisionCounter())
						delete(active, old.PaneID)
					}
					d.PruneSlots(active)
					return ctx.Err()
				})
				msg := clearMessage()
				msg.Type = action
				result := d.Handle(f.ctx, msg)
				if replaced {
					if result.OK {
						t.Fatalf("replacement accepted: %+v", result)
					}
					return
				}
				if !result.OK || result.Phase != "completed" || d.state.Generation(old.PaneID) != baseline+1 || d.profiles.OwnsTarget(old, "claude") {
					t.Fatalf("result=%+v generation=%d owned=%v", result, d.state.Generation(old.PaneID), d.profiles.OwnsTarget(old, "claude"))
				}
			})
		}
	}
}

func TestLaunchPromptQueuedBeforeDiscovery(t *testing.T) {
	for _, mode := range []string{"discovery", "session change", "terminal replacement", "two bumps"} {
		t.Run(mode, func(t *testing.T) {
			f := newLaunchFixture(t)
			d := f.dispatcher
			pane := f.target.PaneID
			f.client.enableOneStepLaunch()
			f.client.update(func(b *fakeBackend) { b.ready = true })
			agent := AgentState{PaneID: pane, RawPaneID: pane, TerminalID: f.target.TerminalID, Agent: "claude", Status: "idle"}
			if mode == "session change" {
				agent.SessionID = "first"
			}
			commit := func() {
				snapshot := agent
				d.state.CommitInventory([]*AgentState{&snapshot}, d.state.RevisionCounter())
				d.PruneSlots(map[string]bool{pane: true})
			}
			commit()
			gate := newReleaseGate()
			defer gate.open()
			go d.scheduler.Execute(f.ctx, ScheduleOptions{Command: Command{PaneID: pane, Deadline: time.Now().Add(10 * time.Second)}}, EffectFunc(func(ctx context.Context, _ WorkerToken) EffectResult {
				// Hold the pane slot until both commits can run, even if topology cancels the blocker.
				gate.hook(nil)(context.WithoutCancel(ctx), fakeCall{})
				return EffectResult{}
			}))
			select {
			case <-gate.entered:
			case <-f.ctx.Done():
				t.Fatal("blocker did not enter")
			}
			launch := newReleaseGate()
			defer launch.open()
			f.client.setHook("LaunchTerminal", launch.hook(nil))
			done := make(chan *CommandResult, 1)
			go func() {
				done <- d.Handle(f.ctx, protocol.Inbound{Type: "agent_start", RequestID: "late", ProfileID: "claude", Name: "proj", Cwd: f.cwd, Prompt: "hello"})
			}()
			select {
			case <-launch.entered:
			case <-f.ctx.Done():
				t.Fatal("launch did not enter")
			}
			d.PruneSlots(map[string]bool{pane: true})
			launch.open()
			for {
				m := d.Metrics()
				if m.Dispatched == 2 && m.HerdrInUse == 1 {
					break
				}
				select {
				case r := <-done:
					t.Fatalf("launch returned before continuation: %+v", r)
				case <-f.ctx.Done():
					t.Fatal("continuation not queued")
				case <-time.After(time.Millisecond):
				}
			}
			agent.SessionID = "second"
			if mode == "terminal replacement" {
				agent.TerminalID = "replacement"
			}
			commit()
			if mode == "two bumps" {
				agent.SessionID = "third"
				commit()
			}
			gate.open()
			result := <-done
			phase, count := "completed_with_warning", 0
			if mode == "discovery" {
				phase, count = "completed", 1
			}
			if !result.OK || result.Phase != phase || f.client.count("Prompt") != count {
				t.Fatalf("result=%+v calls=%v", result, f.client.recorded())
			}
		})
	}
}

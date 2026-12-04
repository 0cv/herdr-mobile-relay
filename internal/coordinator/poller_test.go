package coordinator

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/0cv/herdr-mobile-relay/internal/herdr"
)

func TestTopologyStaleRepollsAreBounded(t *testing.T) {
	state := testState()
	state.CommitInventory([]*AgentState{{PaneID: "pane-1", Status: "working"}}, 0)
	poller := NewPoller(nil, state, time.Second, testLogger())

	for retry := 0; retry < maxImmediateTopologyPolls; retry++ {
		poller.handleTopologyStale()
		select {
		case <-poller.wakeup:
		default:
			t.Fatalf("retry %d did not request an immediate repoll", retry+1)
		}
	}
	poller.handleTopologyStale()
	select {
	case <-poller.wakeup:
		t.Fatal("topology churn requested an unbounded immediate repoll")
	default:
	}
	status := state.InventoryStatus()
	if status["state"] != "error" || status["error_code"] != "topology_churn" {
		t.Fatalf("inventory status = %+v, want topology degradation", status)
	}
}

// While the event stream is healthy the poll is only a reconcile backstop, but
// when events are unavailable it is the sole freshness source and must honour
// the operator-configured interval again.
func TestPollerIntervalTracksEventStreamHealth(t *testing.T) {
	state := testState()
	state.CommitInventory([]*AgentState{{PaneID: "pane-1", Status: "working"}}, 0)
	poller := NewPoller(nil, state, time.Second, testLogger())

	if got := poller.currentInterval(); got != time.Second {
		t.Fatalf("interval with events down = %v, want the configured 1s", got)
	}

	poller.eventsActive.Store(true)
	if got := poller.currentInterval(); got != idlePollInterval {
		t.Fatalf("interval with events up = %v, want %v", got, idlePollInterval)
	}

	poller.eventsActive.Store(false)
	if got := poller.currentInterval(); got != time.Second {
		t.Fatalf("interval after events dropped = %v, want the configured 1s", got)
	}
}

func TestPollerIntervalClampsToReconcileCeiling(t *testing.T) {
	poller := NewPoller(nil, testState(), time.Hour, testLogger())
	if got := poller.currentInterval(); got != idlePollInterval {
		t.Fatalf("interval = %v, want it clamped to %v", got, idlePollInterval)
	}
}

func TestPollerInventoryChangePublishesCurrentState(t *testing.T) {
	state := testState()
	poller := NewPoller(nil, state, time.Second, testLogger())
	var statuses []string
	poller.SetOnInventoryChange(func() error {
		statuses = append(statuses, state.InventoryStatus()["state"].(string))
		return nil
	})
	state.CommitInventory([]*AgentState{{PaneID: "pane-1", Status: "idle"}}, 0)
	poller.notifyInventoryChange()
	state.MarkInventoryFailure(fmt.Errorf("temporary failure"))
	poller.notifyInventoryChange()
	state.CommitInventory([]*AgentState{{PaneID: "pane-1", Status: "idle"}}, state.RevisionCounter())
	poller.notifyInventoryChange()
	poller.notifyInventoryChange()
	if got, want := fmt.Sprint(statuses), "[ready error ready ready]"; got != want {
		t.Fatalf("publication states = %s, want %s", got, want)
	}
}

func TestPollerReportsStoppedHerdrAndRecovers(t *testing.T) {
	client := newFakeBackend()
	client.panes = []herdr.Pane{{ID: "pane-1", Agent: "codex", Status: "idle"}}
	client.setHook("GetInventory", func(context.Context, fakeCall) error {
		return fmt.Errorf("herdr inventory: %w", herdr.ErrServerNotRunning)
	})
	state := testState()
	poller := NewPoller(client, state, time.Second, testLogger())

	poller.poll(context.Background())
	status := state.InventoryStatus()
	if status["state"] != "error" || status["error_code"] != "server_not_running" ||
		status["message"] != "Herdr is not running on this computer. Start it with `herdr`." {
		t.Fatalf("inventory status = %+v, want actionable server-not-running error", status)
	}

	client.setHook("GetInventory", nil)
	poller.poll(context.Background())
	snapshot := state.InventorySnapshot()
	if status := snapshot.Status; status["state"] != "ready" || status["error_code"] != "" || status["message"] != "" {
		t.Fatalf("inventory status = %+v, want ready without an error", status)
	}
	if len(snapshot.Agents) != 1 || snapshot.Agents[0].PaneID != "pane-1" {
		t.Fatalf("inventory agents = %+v, want pane-1", snapshot.Agents)
	}
}

func TestAgentsFromTopologyPreservesForegroundCwd(t *testing.T) {
	state := testState()
	poller := NewPoller(nil, state, time.Second, testLogger())
	pane := herdr.Pane{
		ID: "pane-1", Agent: "claude", Cwd: "/work/pane", ForegroundCwd: "/work/foreground",
	}
	agents := poller.agentsFromTopology([]herdr.Pane{pane}, nil)
	if len(agents) != 1 || agents[0].Cwd != pane.Cwd || agents[0].Project != "pane" || agents[0].ForegroundCwd != pane.ForegroundCwd {
		t.Fatalf("topology agent = %#v, want pane project/cwd=%q foreground=%q", agents, pane.Cwd, pane.ForegroundCwd)
	}
	state.CommitInventory(agents, state.RevisionCounter())
	stored, ok := state.Agent("pane-1")
	if !ok || stored.Cwd != pane.Cwd || stored.ForegroundCwd != pane.ForegroundCwd {
		t.Fatalf("stored agent = %#v, want both directories preserved", stored)
	}

	cleared := pane
	cleared.ForegroundCwd = ""
	state.CommitInventory(poller.agentsFromTopology([]herdr.Pane{cleared}, nil), state.RevisionCounter())
	stored, ok = state.Agent("pane-1")
	if !ok || stored.ForegroundCwd != "" {
		t.Fatalf("cleared foreground cwd = %#v, want empty", stored)
	}
}

func TestPollerEventCommitPublishesRecoveryAfterPausedEnrichment(t *testing.T) {
	state := testState()
	state.CommitInventory([]*AgentState{{PaneID: "pane-1", Status: "idle"}}, 0)
	socket := startSocketFixture(t, func(string) (any, string) {
		return map[string]any{"type": "agent_list", "agents": []herdr.Pane{{ID: "pane-1", Agent: "codex", Status: "idle"}}}, ""
	})
	client := herdr.NewClient("unused", socket)
	t.Cleanup(func() { _ = client.Close() })
	poller := NewPoller(client, state, time.Second, testLogger())
	entered := make(chan struct{})
	release := make(chan struct{})
	poller.SetEnrich(func(context.Context, []*AgentState) {
		close(entered)
		<-release
	})
	var mu sync.Mutex
	var statuses []string
	poller.SetOnInventoryChange(func() error {
		status, _ := state.InventoryStatus()["state"].(string)
		mu.Lock()
		statuses = append(statuses, status)
		mu.Unlock()
		return nil
	})
	topology := herdr.TopologySnapshot{Panes: []herdr.Pane{{ID: "pane-1", Agent: "codex", Status: "idle"}}}
	eventDone := make(chan struct{})
	go func() {
		poller.commitEventTopology(context.Background(), topology, state.RevisionCounter())
		close(eventDone)
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("event enrichment did not pause")
	}
	state.MarkInventoryFailure(fmt.Errorf("event recovery schedule failure"))
	poller.notifyInventoryChange()
	close(release)
	select {
	case <-eventDone:
	case <-time.After(time.Second):
		t.Fatal("paused event commit did not complete")
	}
	mu.Lock()
	got := append([]string(nil), statuses...)
	mu.Unlock()
	if fmt.Sprint(got) != "[error ready]" {
		t.Fatalf("event recovery publications = %v, want [error ready]", got)
	}
	if state.InventoryStatus()["state"] != "ready" {
		t.Fatalf("event recovery state = %#v, want ready", state.InventoryStatus())
	}
}

func TestPollerInventoryPublicationSerializesOvertakingChanges(t *testing.T) {
	state := testState()
	state.CommitInventory([]*AgentState{{PaneID: "pane-1", Status: "idle"}}, 0)
	poller := NewPoller(nil, state, time.Second, testLogger())
	entered := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseFirst := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(releaseFirst)
	secondDone := make(chan struct{})
	var mu sync.Mutex
	var statuses []string
	calls := 0
	poller.SetOnInventoryChange(func() error {
		status, _ := state.InventoryStatus()["state"].(string)
		mu.Lock()
		statuses = append(statuses, status)
		calls++
		call := calls
		mu.Unlock()
		if call == 1 {
			close(entered)
			<-release
		} else if call == 2 {
			close(secondDone)
		}
		return nil
	})
	go poller.notifyInventoryChange()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("first inventory publication did not enter")
	}
	state.MarkInventoryFailure(fmt.Errorf("overtaking failure"))
	go poller.notifyInventoryChange()
	select {
	case <-secondDone:
		t.Fatal("inventory publication overtook the first callback")
	case <-time.After(20 * time.Millisecond):
	}
	releaseFirst()
	select {
	case <-secondDone:
	case <-time.After(time.Second):
		t.Fatal("second inventory publication did not complete")
	}
	mu.Lock()
	got := append([]string(nil), statuses...)
	mu.Unlock()
	if fmt.Sprint(got) != "[ready error]" {
		t.Fatalf("serialized publication states = %v, want [ready error]", got)
	}
}

func TestInventorySnapshotIsCoherentAndOwned(t *testing.T) {
	state := testState()
	state.CommitInventory([]*AgentState{{PaneID: "pane-1", Status: "blocked", Options: []string{"one"}}}, 0)
	state.CommitWorkspaces([]herdr.Workspace{{ID: "w1", Label: "One", Worktree: &herdr.WorkspaceWorktree{CheckoutPath: "/work"}}})
	snapshot := state.InventorySnapshot()
	if len(snapshot.Agents) != 1 || len(snapshot.Agents[0].Options) != 1 {
		t.Fatalf("snapshot agents = %#v", snapshot.Agents)
	}
	snapshot.Status["state"] = "error"
	snapshot.Agents[0].Options[0] = "mutated"
	snapshot.Workspaces[0].Worktree.CheckoutPath = "/mutated"
	fresh := state.InventorySnapshot()
	if fresh.Status["state"] != "ready" || fresh.Agents[0].Options[0] != "one" || fresh.Workspaces[0].Worktree.CheckoutPath != "/work" {
		t.Fatalf("state snapshot was not independently owned: %#v", fresh)
	}
}

func TestHydrateWorkspaceCwdsKeepsShellOnlyWorkspaceLaunchable(t *testing.T) {
	workspaces := []herdr.Workspace{{ID: "w1", Label: "Shell only"}}
	hydrateWorkspaceCwds(workspaces, nil, []herdr.Pane{{
		ID: "p1", WorkspaceID: "w1", Cwd: "/home/user/project",
	}})
	if workspaces[0].Cwd != "/home/user/project" {
		t.Fatalf("workspace cwd = %q", workspaces[0].Cwd)
	}
}

func TestRunEventsRefreshesSnapshotAfterDroppedStream(t *testing.T) {
	subscriptions := 0
	snapshots := 0
	var requests socketRequestLog
	socketPath := startSocketFixture(t, func(method string) (any, string) {
		switch method {
		case "events.subscribe":
			subscriptions++
			return map[string]any{"type": "subscription_started"}, ""
		case "agent.list":
			return pollerSuccessResult(method), ""
		case "session.snapshot":
			snapshots++
			workspaces := []any{
				map[string]any{"workspace_id": "w1", "label": "Project"},
			}
			if snapshots == 2 {
				workspaces = append(workspaces,
					map[string]any{"workspace_id": "w3", "label": "Created Offline"},
				)
			}
			return map[string]any{
				"type":     "session_snapshot",
				"snapshot": map[string]any{"workspaces": workspaces},
			}, ""
		default:
			return nil, "unexpected_method"
		}
	}, withRequestLog(&requests), withExtraLines(func(method string) []any {
		if method != "events.subscribe" || subscriptions != 1 {
			return nil
		}
		return []any{map[string]any{
			"event": "workspace.created",
			"data": map[string]any{
				"workspace": map[string]any{"workspace_id": "w2", "label": "Buffered"},
			},
		}}
	}))

	state := testState()
	client := herdr.NewClient("missing-herdr", socketPath)
	t.Cleanup(func() { _ = client.Close() })
	poller := NewPoller(client, state, time.Second, testLogger())
	reconnects := 0
	poller.eventReconnectWait = func(context.Context) bool {
		reconnects++
		return reconnects == 1
	}
	updates := make(chan InventorySnapshot, 8)
	poller.SetOnInventoryChange(func() error {
		updates <- state.InventorySnapshot()
		return nil
	})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	runDone := make(chan struct{})
	go func() {
		poller.RunEvents(ctx)
		close(runDone)
	}()

	var final InventorySnapshot
	deadline := time.NewTimer(2 * time.Second)
	defer deadline.Stop()
	for final.Workspaces == nil {
		select {
		case snapshot := <-updates:
			if len(snapshot.Workspaces) == 2 && snapshot.Workspaces[1].ID == "w3" {
				final = snapshot
			}
		case <-deadline.C:
			t.Fatal("event reconnect did not converge on the current snapshot")
		}
	}
	<-runDone
	if len(final.Workspaces) != 2 || final.Workspaces[0].ID != "w1" || final.Workspaces[1].ID != "w3" {
		t.Fatalf("final workspaces = %+v, want w1 and w3", final.Workspaces)
	}
	if reconnects != 2 {
		t.Fatalf("reconnect waits = %d, want 2", reconnects)
	}
	if got := requests.recorded(); len(got) != 7 {
		t.Fatalf("requests = %v, want 7", got)
	}
}

func TestEventStatusesApplyOnlyWhenEnabled(t *testing.T) {
	for _, enabled := range []bool{false, true} {
		t.Run(fmt.Sprint(enabled), func(t *testing.T) {
			client := newFakeBackend()
			client.panes = []herdr.Pane{{ID: "pane-1", TabID: "tab-1", WorkspaceID: "w1", Agent: "claude", Status: "working"}}
			state := testState()
			poller := NewPoller(client, state, time.Second, testLogger())
			poller.SetEventStatuses(enabled)
			ctx := context.Background()
			poller.commitEventTopology(ctx, herdr.TopologySnapshot{}, state.RevisionCounter())

			client.update(func(b *fakeBackend) { b.panes[0].Status = "blocked" })
			poller.commitEventTopology(ctx, herdr.TopologySnapshot{}, state.RevisionCounter())
			agent, _ := state.Agent("pane-1")
			want := "working"
			if enabled {
				want = "blocked"
			}
			if agent.Status != want {
				t.Fatalf("status after an event read = %q, want %q", agent.Status, want)
			}
		})
	}
}

package coordinator

import (
	"testing"

	"github.com/0cv/herdr-mobile-relay/internal/herdr"
)

func TestInflightPollCannotLowerDesktopSeen(t *testing.T) {
	state := NewState(testLogger())
	working := AgentState{PaneID: "t7", TerminalID: "term", SessionID: "session", Agent: "codex",
		Status: "working", ActivitySeq: 7, terminalTurn: new(int64(7)), desktopSeen: new(int64(6))}
	state.CommitInventory([]*AgentState{&working}, 0)
	stale := working
	stale.Status = "idle"
	state.CommitInventory([]*AgentState{&stale}, state.RevisionCounter())
	if got := state.DisplayedStatus("t7"); got != "done" {
		t.Fatalf("status before desktop acknowledgement = %q, want done", got)
	}
	token := state.BeginPoll()

	seen := stale
	seen.desktopSeen = new(int64(7))
	state.CommitEventInventory([]*AgentState{&seen}, nil, state.RevisionCounter())
	if got := state.DisplayedStatus("t7"); got != "idle" {
		t.Fatalf("status after desktop acknowledgement = %q, want idle", got)
	}
	if _, committed := state.CommitPoll([]*AgentState{&stale}, nil, token); !committed {
		t.Fatal("same-topology poll was rejected")
	}
	if got := state.DisplayedStatus("t7"); got != "idle" {
		t.Fatalf("status after stale poll = %q, want idle", got)
	}
}

func TestDesktopSeenResetsForReplacementTarget(t *testing.T) {
	for _, tc := range []struct {
		name, terminal, session string
	}{
		{"new terminal", "term2", "session1"},
		{"new session", "term1", "session2"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := NewState(testLogger())
			previous := &AgentState{PaneID: "t7", TerminalID: "term1", SessionID: "session1", Agent: "codex",
				Status: "idle", terminalTurn: new(int64(7)), desktopSeen: new(int64(7))}
			state.CommitInventory([]*AgentState{previous}, 0)

			next := &AgentState{PaneID: "t7", TerminalID: tc.terminal, SessionID: tc.session, Agent: "codex",
				Status: "working", terminalTurn: new(int64(7))}
			state.CommitInventory([]*AgentState{next}, state.RevisionCounter())
			next.Status = "idle"
			state.CommitInventory([]*AgentState{next}, state.RevisionCounter())
			if got := state.DisplayedStatus("t7"); got != "done" {
				t.Fatalf("status for replacement target = %q, want done", got)
			}
		})
	}
}

func TestDesktopSeenProjectsUnseenCompletion(t *testing.T) {
	for _, tc := range []struct {
		name, before, after string
		turn, desktopSeen   *int64
		want                string
	}{
		{"desktop saw idle result", "working", "idle", new(int64(7)), new(int64(7)), "idle"},
		{"desktop saw explicit result", "working", "done", new(int64(7)), new(int64(8)), "idle"},
		{"desktop has not seen result", "working", "idle", new(int64(7)), new(int64(6)), "done"},
		{"missing or invalid label", "working", "idle", new(int64(7)), nil, "done"},
		{"missing turn", "working", "idle", nil, new(int64(7)), "done"},
		{"missed short turn", "idle", "idle", new(int64(7)), new(int64(6)), "idle"},
		{"no observed core completion", "idle", "done", new(int64(7)), new(int64(6)), "idle"},
		{"non-core idle completion", "working", "idle", nil, nil, "done"},
		{"non-core explicit done", "idle", "done", nil, nil, "done"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := NewState(testLogger())
			poller := NewPoller(nil, state, 0, testLogger())
			commit := func(status string) {
				panes := []herdr.Pane{{ID: "t7", Agent: "codex", Status: status, TerminalTurn: tc.turn, DesktopSeen: tc.desktopSeen}}
				state.CommitInventory(poller.agentsFromTopology(panes, nil), state.RevisionCounter())
			}
			check := func(want string) {
				t.Helper()
				if got := state.Snapshot()[0].Status; got != want {
					t.Fatalf("displayed status = %q, want %q", got, want)
				}
			}

			commit(tc.before)
			check(tc.before)
			commit(tc.after)
			check(tc.want)
			if a := state.Snapshot()[0]; a.LastSeenAt != 0 {
				t.Fatalf("desktop projection changed LastSeenAt to %d", a.LastSeenAt)
			}

			if tc.want == "done" {
				update, ok := state.AcknowledgePane("t7")
				if !ok || update == nil || update.Status != "idle" || update.LastSeenAt == 0 {
					t.Fatalf("phone acknowledgement = %+v, found = %t", update, ok)
				}
				commit(tc.after)
				check("idle")
			}
		})
	}
}

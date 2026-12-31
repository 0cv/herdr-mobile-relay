package app

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/0cv/herdr-mobile-relay/internal/activity"
	"github.com/0cv/herdr-mobile-relay/internal/conversation"
	"github.com/0cv/herdr-mobile-relay/internal/coordinator"
	"github.com/0cv/herdr-mobile-relay/internal/transport"
	"github.com/coder/websocket"
)

// slowReplyServer has one finished activity whose transcript read blocks until
// release is called. started is closed when the read begins.
func slowReplyServer(t *testing.T) (server *Server, started chan struct{}, release func()) {
	t.Helper()
	server, agent, _ := kimiE2dDuplicateSource(t)
	server.historyTasks = newLifecycleTasks(t.Context())
	server.activityView = []activity.Entry{{
		ID: "finished-1", Kind: "finished", Status: "completed", PaneID: agent.PaneID, Agent: "kimi", Session: agent.SessionID,
	}}
	started = make(chan struct{})
	gate := make(chan struct{})
	begin := sync.OnceFunc(func() { close(started) })
	server.conversationHistoryReadObserver = func() {
		begin()
		<-gate
	}
	release = sync.OnceFunc(func() { close(gate) })
	t.Cleanup(server.historyTasks.Stop)
	t.Cleanup(release)
	server.hub.SetOnConnect(server.sendConnectionSnapshot)
	return server, started, release
}

func readConnectionSnapshot(t *testing.T, conn *websocket.Conn) {
	t.Helper()
	for index, want := range []string{"push_config", "agents", "workspaces", "activity_history", "inventory_status"} {
		if got := readFrame(t, conn)["type"]; got != want {
			t.Fatalf("snapshot frame %d = %v, want %s", index, got, want)
		}
	}
}

func TestSlowTranscriptDoesNotDelayConnectionOrBroadcast(t *testing.T) {
	server, started, release := slowReplyServer(t)
	conn := dialHub(t, server)
	readConnectionSnapshot(t, conn)
	waitProbe(t, started)

	added := activity.NewEntry("prompt", "sent", "hello", "pane", "kimi", "", "request-1")
	go server.broadcastCommitted(map[string]any{"type": "activity", "activity": added})
	if got := readFrame(t, conn)["type"]; got != "activity" {
		t.Fatalf("frame during the transcript read = %v, want the broadcast", got)
	}

	release()
	message := readFrame(t, conn)
	activities, _ := message["activities"].([]any)
	if message["type"] != "activity_history" || len(activities) != 2 ||
		activities[0].(map[string]any)["extract"] != "SELECTED_ROOT_ANSWER" ||
		activities[1].(map[string]any)["id"] != added.ID {
		t.Fatalf("frame after the transcript read = %#v, want both activities and the reply", message)
	}
}

func TestLateActivityRepliesKeepClearedActivitiesCleared(t *testing.T) {
	server, started, release := slowReplyServer(t)
	conn := dialHub(t, server)
	readConnectionSnapshot(t, conn)
	waitProbe(t, started)

	go server.broadcastCommitted(map[string]any{"type": "activity_history", "activities": []activity.Entry{}})
	if message := readFrame(t, conn); message["type"] != "activity_history" {
		t.Fatalf("clear frame = %#v", message)
	}
	release()
	message := readFrame(t, conn)
	if activities, _ := message["activities"].([]any); message["type"] != "activity_history" || len(activities) != 0 {
		t.Fatalf("late frame = %#v, want no cleared activity", message)
	}
}

const (
	replySessionA = "123e4567-e89b-12d3-a456-426614174397"
	replySessionB = "123e4567-e89b-12d3-a456-426614174396"
)

// settledAt is one second after the answers of writeClaudeTranscriptAnswering.
var settledAt = time.Date(2026, time.August, 12, 10, 0, 2, 0, time.UTC)

// claudeReplyServer has one Claude pane at /work with a transcript per session.
func claudeReplyServer(t *testing.T, answers map[string]string) (s *Server, transcript func(session string) string, usePaneSession func(session string)) {
	t.Helper()
	home := t.TempDir()
	transcript = func(session string) string {
		return filepath.Join(home, ".claude", "projects", "-work", session+".jsonl")
	}
	for session, answer := range answers {
		writeClaudeTranscriptAnswering(t, transcript(session), "Work", answer)
	}
	s = testServer()
	s.conversationM = conversation.NewReader(home)
	usePaneSession = func(session string) {
		s.state.CommitInventory([]*coordinator.AgentState{{
			PaneID: "pane-1", Agent: "claude", Cwd: "/work", SessionID: session,
		}}, s.state.RevisionCounter())
	}
	usePaneSession(replySessionA)
	return s, transcript, usePaneSession
}

func finishedActivity(id string, at time.Time) activity.Entry {
	return activity.Entry{
		ID: id, Timestamp: activity.MilliTimestamp(at.UnixMilli()), Kind: "finished", Status: "completed",
		Agent: "claude", PaneID: "pane-1", Session: replySessionA,
	}
}

func extracts(entries []activity.Entry) string {
	var texts []string
	for _, entry := range entries {
		texts = append(texts, entry.Extract)
	}
	return strings.Join(texts, "|")
}

func TestSettledActivityReplyIsReadOnce(t *testing.T) {
	s, transcript, _ := claudeReplyServer(t, map[string]string{replySessionA: "first answer"})
	s.activityView = []activity.Entry{
		finishedActivity("settled", settledAt),
		finishedActivity("fresh", time.Now()),
	}
	if got := extracts(s.recentActivities(t.Context(), 500)); got != "first answer|first answer" {
		t.Fatalf("first read = %q", got)
	}

	writeClaudeTranscriptAnswering(t, transcript(replySessionA), "Work", "second answer")
	if got := extracts(s.recentActivities(t.Context(), 500)); got != "first answer|second answer" {
		t.Fatalf("read after the transcript changed = %q", got)
	}
	if err := os.Remove(transcript(replySessionA)); err != nil {
		t.Fatal(err)
	}
	if got := extracts(s.committedActivities(500)); got != "first answer|" {
		t.Fatalf("replies without the transcript = %q", got)
	}

	s.broadcastCommitted(map[string]any{"type": "activity_history", "activities": []activity.Entry{}})
	if len(s.activityReplies) != 0 {
		t.Fatalf("replies kept after a clear: %v", s.activityReplies)
	}
}

func TestMissingActivityReplyIsReadAgain(t *testing.T) {
	s, transcript, _ := claudeReplyServer(t, map[string]string{replySessionA: ""})
	s.activityView = []activity.Entry{finishedActivity("finished-1", settledAt)}
	if got := extracts(s.recentActivities(t.Context(), 500)); got != "" {
		t.Fatalf("reply of a transcript without one = %q", got)
	}
	writeClaudeTranscriptAnswering(t, transcript(replySessionA), "Work", "answer")
	if got := extracts(s.recentActivities(t.Context(), 500)); got != "answer" {
		t.Fatalf("reply after it reached the transcript = %q", got)
	}
}

func TestKeptActivityReplyBelongsToTheSessionOfThePane(t *testing.T) {
	s, _, usePaneSession := claudeReplyServer(t, map[string]string{replySessionA: "answer A", replySessionB: "answer B"})
	s.activityView = []activity.Entry{finishedActivity("finished-1", settledAt)}

	usePaneSession(replySessionB)
	if got := extracts(s.recentActivities(t.Context(), 500)); got != "answer B" {
		t.Fatalf("reply of the current session = %q", got)
	}
	usePaneSession(replySessionA)
	if got := extracts(s.committedActivities(500)); got != "" {
		t.Fatalf("reply before session A is read = %q, want none of session B", got)
	}
	if got := extracts(s.recentActivities(t.Context(), 500)); got != "answer A" {
		t.Fatalf("reply after the pane returned to session A = %q", got)
	}
}

// slowEntries makes every activity take 40 seconds.
type slowEntries struct{ context.Context }

func (c slowEntries) Err() error {
	time.Sleep(40 * time.Second)
	return c.Context.Err()
}

func TestActivityReplyReadBeforeItSettledIsReadAgain(t *testing.T) {
	s, transcript, _ := claudeReplyServer(t, map[string]string{replySessionA: "early answer"})
	synctest.Test(t, func(t *testing.T) {
		time.Sleep(time.Until(time.Date(2026, time.August, 12, 10, 1, 0, 0, time.UTC)))
		s.activityView = []activity.Entry{finishedActivity("finished-1", time.Now()), finishedActivity("finished-2", time.Now())}
		// Both share the read at 40 seconds; the other one is handled at 80 seconds.
		s.recentActivities(slowEntries{t.Context()}, 500)

		writeClaudeTranscriptAnswering(t, transcript(replySessionA), "Work", "late answer")
		if got := extracts(s.recentActivities(t.Context(), 500)); got != "late answer|late answer" {
			t.Fatalf("replies after the transcript changed = %q", got)
		}
	})
}

// oneEntry is a client that leaves after one activity.
type oneEntry struct {
	context.Context
	handled int
}

func (c *oneEntry) Err() error {
	c.handled++
	if c.handled > 1 {
		return context.Canceled
	}
	return nil
}

func TestNewestActivityReplyIsReadFirst(t *testing.T) {
	s, _, _ := claudeReplyServer(t, map[string]string{replySessionA: "answer"})
	s.activityView = []activity.Entry{finishedActivity("older", settledAt), finishedActivity("newer", settledAt)}
	if got := extracts(s.recentActivities(&oneEntry{Context: t.Context()}, 500)); got != "|answer" {
		t.Fatalf("replies after one activity = %q, want the newest", got)
	}
}

func TestTwoActivityHistoriesFitInOneSendBuffer(t *testing.T) {
	entries := make([]activity.Entry, 500)
	for index := range entries {
		entries[index] = finishedActivity("finished", time.Now())
		entries[index].Extract = strings.Repeat("<b>\n", 3000)
	}
	data, err := json.Marshal(activityHistoryMessage(limitActivityExtracts(entries)))
	if err != nil {
		t.Fatal(err)
	}
	if 2*len(data) > transport.MaxOutboundMessageBytes {
		t.Fatalf("activity history has %d bytes", len(data))
	}
	if entries[0].Extract != "" || entries[499].Extract == "" {
		t.Fatal("want the newest extracts and not the oldest")
	}
}

func TestActivityRepliesAreNotReadForAClientThatLeft(t *testing.T) {
	s, _, _ := claudeReplyServer(t, map[string]string{replySessionA: "answer"})
	s.historyTasks = newLifecycleTasks(t.Context())
	t.Cleanup(s.historyTasks.Stop)
	s.activityView = []activity.Entry{finishedActivity("finished-1", settledAt)}
	s.hub.SetOnConnect(s.sendConnectionSnapshot)
	left := make(chan struct{})
	s.hub.SetOnDisconnect(func(*transport.ClientConn) { close(left) })

	// The client leaves while its replies wait for another client's read.
	s.activityReadMu.Lock()
	unlock := sync.OnceFunc(s.activityReadMu.Unlock)
	t.Cleanup(unlock)
	conn := dialHub(t, s)
	readConnectionSnapshot(t, conn)
	conn.CloseNow()
	waitProbe(t, left)
	unlock()
	s.historyTasks.Stop()
	if len(s.activityReplies) != 0 {
		t.Fatalf("replies read for a client that left: %v", s.activityReplies)
	}
}

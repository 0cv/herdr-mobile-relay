package app

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/0cv/herdr-mobile-relay/internal/activity"
	"github.com/0cv/herdr-mobile-relay/internal/conversation"
	"github.com/0cv/herdr-mobile-relay/internal/coordinator"
	"github.com/0cv/herdr-mobile-relay/internal/transport"
)

// The reply of a turn that just finished can reach the transcript late.
const activityReplySettle = time.Minute

// The list of the connection snapshot and the late one can wait together in a
// client's send buffer, and a client that overflows it is disconnected.
const activityExtractBytes = transport.MaxOutboundMessageBytes / 4

type activitySource struct {
	agent   string
	session string
	project conversation.ProjectContext
}

// activityReply is the text that a settled read of source found for an activity.
type activityReply struct {
	source activitySource
	text   string
}

// activitySourceOf returns the transcript to read for entry: the current
// session of its pane, else the session recorded with the entry.
func activitySourceOf(entry activity.Entry, current *coordinator.AgentState) activitySource {
	source := activitySource{agent: strings.TrimSpace(entry.Agent), session: strings.TrimSpace(entry.Session)}
	if current == nil {
		return source
	}
	if strings.TrimSpace(current.Agent) != "" {
		source.agent = current.Agent
	}
	if strings.TrimSpace(current.SessionID) != "" {
		source.session = current.SessionID
		source.project = projectContextForAgent(current)
	}
	return source
}

func agentsByPane(agents []*coordinator.AgentState) map[string]*coordinator.AgentState {
	byPane := make(map[string]*coordinator.AgentState, len(agents))
	for _, agent := range agents {
		byPane[agent.PaneID] = agent
	}
	return byPane
}

// committedActivities returns the newest activities with the replies already
// read, without opening a transcript.
func (s *Server) committedActivities(limit int) []activity.Entry {
	agents := agentsByPane(s.state.Snapshot())
	s.activityMu.RLock()
	defer s.activityMu.RUnlock()
	if limit <= 0 || limit > len(s.activityView) {
		limit = len(s.activityView)
	}
	entries := append([]activity.Entry(nil), s.activityView[len(s.activityView)-limit:]...)
	for index, entry := range entries {
		reply := s.activityReplies[entry.ID]
		if reply.text != "" && reply.source == activitySourceOf(entry, agents[entry.PaneID]) {
			entries[index].Extract = reply.text
		}
	}
	return entries
}

func (s *Server) recentActivities(ctx context.Context, limit int) []activity.Entry {
	return s.enrichActivityResponses(ctx, s.committedActivities(limit))
}

func activityHistoryMessage(entries []activity.Entry) map[string]any {
	return map[string]any{"type": "activity_history", "activities": entries}
}

// limitActivityExtracts empties, in place, the oldest extracts of a list that is
// too large.
func limitActivityExtracts(entries []activity.Entry) []activity.Entry {
	left := activityExtractBytes
	for index := len(entries) - 1; index >= 0; index-- {
		if left > 0 {
			encoded, _ := json.Marshal(entries[index].Extract)
			left -= len(encoded)
		}
		if left <= 0 {
			entries[index].Extract = ""
		}
	}
	return entries
}

// startActivityReplies reads the replies missing from a connection snapshot
// after the client is connected, and sends the list again when it found any.
func (s *Server) startActivityReplies(client *transport.ClientConn, sent []activity.Entry) {
	if s.historyTasks == nil {
		return
	}
	s.historyTasks.Start(func(context.Context) {
		entries := limitActivityExtracts(s.enrichActivityResponses(client.Context(), slices.Clone(sent)))
		if client.Context().Err() != nil || slices.EqualFunc(entries, sent, func(a, b activity.Entry) bool { return a.Extract == b.Extract }) {
			return
		}
		s.sendActivityReplies(client, 500, entries)
	})
}

// sendActivityReplies sends the activities committed now, so an entry cleared
// or added while the replies were read is right.
func (s *Server) sendActivityReplies(client *transport.ClientConn, limit int, read []activity.Entry) {
	replies := make(map[string]string, len(read))
	for _, entry := range read {
		replies[entry.ID] = entry.Extract
	}
	s.hub.SendBatchPrepared(client, func() []any {
		entries := s.committedActivities(limit)
		for index := range entries {
			if reply := replies[entries[index].ID]; reply != "" {
				entries[index].Extract = reply
			}
		}
		return []any{activityHistoryMessage(limitActivityExtracts(entries))}
	})
}

func (s *Server) activityReply(id string) activityReply {
	s.activityMu.RLock()
	defer s.activityMu.RUnlock()
	return s.activityReplies[id]
}

func (s *Server) rememberActivityReply(id string, reply activityReply) {
	s.activityMu.Lock()
	defer s.activityMu.Unlock()
	if !slices.ContainsFunc(s.activityView, func(current activity.Entry) bool { return current.ID == id }) {
		return
	}
	s.activityReplies[id] = reply
}

// enrichActivityResponses can read transcripts for many seconds: do not call it
// under the hub's registration barrier.
func (s *Server) enrichActivityResponses(ctx context.Context, entries []activity.Entry) []activity.Entry {
	if s.conversationM == nil || len(entries) == 0 {
		return entries
	}
	// A second client waits here, then finds the settled replies already read.
	s.activityReadMu.Lock()
	defer s.activityReadMu.Unlock()
	agents := agentsByPane(s.state.Snapshot())
	type page struct {
		entries       []conversation.Entry
		settledBefore int64
	}
	pages := make(map[activitySource]page)
	for index, entry := range slices.Backward(entries) {
		if ctx.Err() != nil {
			return entries
		}
		if strings.ToLower(strings.TrimSpace(entry.Kind)) != "finished" {
			continue
		}
		current := agents[entry.PaneID]
		source := activitySourceOf(entry, current)
		if source.agent == "" || source.session == "" || !conversation.Supported(source.agent) {
			continue
		}
		if conversation.IsKimi(source.agent) && current == nil {
			continue
		}
		if reply := s.activityReply(entry.ID); reply.source == source {
			entries[index].Extract = reply.text
			continue
		}
		var read page
		if current != nil && conversation.IsKimi(current.Agent) {
			var err error
			read.entries, err = s.readAgentConversation(ctx, current, 200)
			if err != nil {
				continue
			}
		} else {
			var loaded bool
			read, loaded = pages[source]
			if !loaded {
				read.settledBefore = time.Now().Add(-activityReplySettle).UnixMilli()
				read.entries, _ = s.conversationM.ReadLatest(source.agent, source.project, source.session, 200)
				pages[source] = read
			}
		}
		at := int64(entry.Timestamp)
		response := conversationResponseAt(read.entries, at)
		if response == "" {
			continue
		}
		entries[index].Extract = response
		if at > 0 && at < read.settledBefore {
			// The response can be a piece of a much larger record.
			s.rememberActivityReply(entry.ID, activityReply{source: source, text: strings.Clone(response)})
		}
	}
	return entries
}

func conversationResponseAt(entries []conversation.Entry, activityTimestamp int64) string {
	for index := len(entries) - 1; index >= 0; index-- {
		entry := entries[index]
		if entry.Role != "assistant" || strings.TrimSpace(entry.Text) == "" {
			continue
		}
		if activityTimestamp <= 0 {
			return entry.Text
		}
		timestamp, err := time.Parse(time.RFC3339Nano, entry.Timestamp)
		if err != nil || timestamp.UnixMilli() > activityTimestamp {
			continue
		}
		return entry.Text
	}
	return ""
}

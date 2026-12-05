package coordinator

import (
	"crypto/rand"
	"encoding/base64"
	"errors"
	"log/slog"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/0cv/herdr-mobile-relay/internal/herdr"
	"github.com/0cv/herdr-mobile-relay/internal/protocol"
	"github.com/0cv/herdr-mobile-relay/internal/question"
)

type AgentState struct {
	PaneID                       string                 `json:"pane_id"`
	RawPaneID                    string                 `json:"raw_pane_id"`
	TerminalID                   string                 `json:"terminal_id"`
	ServerSessionID              string                 `json:"server_session_id,omitempty"`
	Generation                   int64                  `json:"generation"`
	AgentSessionID               string                 `json:"agent_session_id,omitempty"`
	TabID                        string                 `json:"tab_id"`
	TabLabel                     string                 `json:"tab_label"`
	TabNumber                    int                    `json:"tab_number"`
	TabOrder                     int                    `json:"tab_order,omitempty"`
	WorkspaceID                  string                 `json:"workspace_id"`
	Agent                        string                 `json:"agent"`
	Name                         string                 `json:"name"`
	Status                       string                 `json:"status"`
	ScreenAttention              string                 `json:"screen_attention,omitempty"`
	RawStatus                    string                 `json:"raw_status"`
	ProbeEnabled                 bool                   `json:"-"`
	ProbePending                 bool                   `json:"-"`
	StrictAttention              bool                   `json:"-"`
	LiveIdentity                 string                 `json:"-"`
	Focused                      bool                   `json:"_focused"`
	Cwd                          string                 `json:"cwd"`
	Project                      string                 `json:"project"`
	Host                         string                 `json:"host"`
	Session                      string                 `json:"session"`
	SessionName                  string                 `json:"session_name"`
	UpdatedAt                    int64                  `json:"updated_at"`
	LastActiveAt                 int64                  `json:"last_active_at,omitempty"`
	LastSeenAt                   int64                  `json:"last_seen_at,omitempty"`
	StatusSinceAt                int64                  `json:"status_since_at,omitempty"`
	ActivitySeq                  int64                  `json:"activity_seq,omitempty"`
	BlockedEventID               string                 `json:"event_id,omitempty"`
	AttentionKind                question.AttentionKind `json:"attention_kind,omitempty"`
	Prompt                       string                 `json:"prompt,omitempty"`
	Command                      string                 `json:"command,omitempty"`
	Options                      []string               `json:"options,omitempty"`
	ApprovalFingerprint          string                 `json:"approval_fingerprint,omitempty"`
	Interaction                  *question.Interaction  `json:"interaction,omitempty"`
	InteractionID                string                 `json:"-"`
	SessionID                    string                 `json:"-"`
	SessionKind                  string                 `json:"-"`
	ConversationProcess          string                 `json:"-"`
	ConversationSource           string                 `json:"-"`
	ConversationInferred         bool                   `json:"-"`
	ConversationInferredOwner    string                 `json:"conversation_inferred_owner,omitempty"`
	ConversationReason           string                 `json:"-"`
	ConversationHistoryAvailable bool                   `json:"conversation_history_available,omitempty"`
	PaneRevision                 int                    `json:"-"`
	StateRevision                int64                  `json:"pane_revision,omitempty"`
	ScrollMaxOffset              int                    `json:"-"`
	ForegroundCwd                string                 `json:"-"`

	terminalTurn *int64
	desktopSeen  *int64
}

type paneRecord struct {
	agent            *AgentState
	rawRevision      int64
	probe            idleProbeState
	blockedRevision  int64
	workingRevision  int64
	clock            statusClock
	revision         int64
	contentRev       int64
	attentionRev     int64
	completion       completionState
	sessionDiscovery *sessionDiscovery
}

type statusClock struct {
	target protocol.TargetRef
	group  string
	since  int64
}

type completionState struct {
	unseenDone    bool
	ackDone       bool
	finishedNotif bool
	completionRev int64
}

type TransitionCallback func(paneID, agent, project, status string, revision int64)

type State struct {
	mu                 sync.RWMutex
	panes              map[string]*paneRecord
	workspaces         []herdr.Workspace
	topologyGen        int64
	revCounter         int64
	generation         map[string]int64
	triage             map[string]triageRecord
	triagePath         string
	inventoryReady     bool
	inventoryErrorCode string
	inventoryMessage   string
	lastAttemptAt      time.Time
	lastSuccessAt      time.Time
	logger             *slog.Logger
	onTransition       TransitionCallback
	idleProbeEnabled   bool
	onInventory        func([]*AgentState)
	notifyMu           sync.Mutex
	pendingInventory   []*AgentState
	pendingEvents      map[string]pendingEvent
	topologyRetries    uint64
	customAnswers      map[string]map[string]string
	product            string
	startHint          string
}

type pendingEvent struct {
	tabID       string
	workspaceID string
	status      string
	updatedAt   int64
	expiresAt   time.Time
}

type PollToken struct {
	BaseRevision       int64
	TopologyGeneration int64
}

// InventorySnapshot is a coherent copy of the public inventory. Agents,
// workspaces, and readiness are captured while holding the same State lock so
// callers never publish a tuple assembled from different commits.
type InventorySnapshot struct {
	Status     map[string]any
	Agents     []*AgentState
	Workspaces []herdr.Workspace
}

func NewState(logger *slog.Logger) *State {
	return &State{
		panes:         make(map[string]*paneRecord),
		generation:    make(map[string]int64),
		pendingEvents: make(map[string]pendingEvent),
		logger:        logger,
		triage:        make(map[string]triageRecord),
		customAnswers: make(map[string]map[string]string),
		product:       "Herdr",
		startHint:     "Start it with `herdr`.",
	}
}

// SetProduct names the program whose agents the relay reads, and how to start
// it, for inventory errors shown on the phone.
func (s *State) SetProduct(name, startHint string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.product = name
	s.startHint = startHint
}

// RecordCustomAnswer remembers the free text typed for a question so review
// summaries can show it instead of the terminal's placeholder. Memory is
// process-local; a relay restart falls back to the placeholder.
func (s *State) RecordCustomAnswer(paneID, questionText, text string) {
	key := question.SummaryKey(questionText)
	text = strings.TrimSpace(text)
	if paneID == "" || key == "" || text == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	answers := s.customAnswers[paneID]
	if answers == nil {
		answers = make(map[string]string)
		s.customAnswers[paneID] = answers
	}
	if _, exists := answers[key]; !exists && len(answers) >= 32 {
		return
	}
	answers[key] = text
}

// CustomAnswers returns a copy of the recorded free-text answers for a pane.
func (s *State) CustomAnswers(paneID string) map[string]string {
	s.mu.RLock()
	defer s.mu.RUnlock()
	answers := s.customAnswers[paneID]
	if len(answers) == 0 {
		return nil
	}
	copied := make(map[string]string, len(answers))
	for key, value := range answers {
		copied[key] = value
	}
	return copied
}
func (s *State) SetOnTransition(fn TransitionCallback) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.onTransition = fn
}

var attentionStatuses = map[string]bool{
	"working": true,
	"blocked": true,
}

var doneStatuses = map[string]bool{
	"done":      true,
	"complete":  true,
	"completed": true,
	"finished":  true,
	"success":   true,
	"succeeded": true,
	"unread":    true,
}

// RevisionCounter returns the current global revision counter. The poller
// captures this before starting a poll; CommitInventory uses it to determine
// which panes received events during the poll's lifetime (§10.3).
func (s *State) RevisionCounter() int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.revCounter
}

func (s *State) BeginPoll() PollToken {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return PollToken{BaseRevision: s.revCounter, TopologyGeneration: s.topologyGen}
}

func (s *State) InventoryReady() bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.inventoryReady
}

func (s *State) MarkInventoryFailure(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastAttemptAt = time.Now().UTC()
	s.inventoryReady = false
	var cliErr *herdr.CLIError
	if errors.Is(err, herdr.ErrServerNotRunning) ||
		(errors.As(err, &cliErr) && cliErr.Code == "server_not_running") {
		s.inventoryErrorCode = "server_not_running"
		s.inventoryMessage = s.product + " is not running on this computer. " + s.startHint
		return
	}
	s.inventoryErrorCode = "command_failed"
	s.inventoryMessage = "Unable to read the current " + s.product + " agent inventory."
}

func (s *State) MarkTopologyDegraded() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastAttemptAt = time.Now().UTC()
	s.inventoryReady = false
	s.inventoryErrorCode = "topology_churn"
	s.inventoryMessage = "Agent inventory is changing too quickly to produce a stable snapshot."
}

func (s *State) InventoryStatus() map[string]any {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.inventoryStatusLocked()
}

func (s *State) inventoryStatusLocked() map[string]any {
	state := "starting"
	if s.inventoryReady {
		state = "ready"
	} else if s.inventoryErrorCode != "" {
		state = "error"
	}
	var lastAttempt, lastSuccess int64
	if !s.lastAttemptAt.IsZero() {
		lastAttempt = s.lastAttemptAt.Unix()
	}
	if !s.lastSuccessAt.IsZero() {
		lastSuccess = s.lastSuccessAt.Unix()
	}
	return map[string]any{
		"state":           state,
		"error_code":      s.inventoryErrorCode,
		"message":         s.inventoryMessage,
		"last_attempt_at": lastAttempt,
		"last_success_at": lastSuccess,
		"stale":           state != "ready" && !s.lastSuccessAt.IsZero(),
	}
}

// InventorySnapshot returns one independently owned view of the inventory.
// Keep the lock-held helpers private: calling the public getters while the
// read lock is held would attempt to acquire the same RWMutex recursively.
func (s *State) InventorySnapshot() InventorySnapshot {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return InventorySnapshot{
		Status:     s.inventoryStatusLocked(),
		Agents:     s.snapshotLocked(),
		Workspaces: cloneWorkspaces(s.workspaces),
	}
}

func (s *State) Generation(paneID string) int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.generation[paneID]
}

func (s *State) PaneSession(paneID string) (int64, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.generation[paneID], s.panes[paneID] != nil
}

func (s *State) PaneSessionCurrent(paneID string, generation int64) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.panes[paneID] != nil && s.generation[paneID] == generation
}

func (s *State) BumpGeneration(paneID string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.bumpGenerationLocked(paneID)
}

func (s *State) bumpCurrentGeneration(paneID string, generation int64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.generation[paneID] == generation {
		s.bumpGenerationLocked(paneID)
	}
}

func (s *State) bumpGenerationLocked(paneID string) {
	s.generation[paneID]++
	rec := s.panes[paneID]
	if rec != nil {
		rec.workingRevision = 0
	}
	if rec != nil && rec.agent.ProbeEnabled {
		s.topologyGen++
		s.revCounter++
		rec.revision = s.revCounter
		rec.contentRev++
		rec.attentionRev++
		rec.probe = idleProbeState{}
		rec.completion = completionState{}
		rec.agent.Status = rec.agent.RawStatus
		rec.agent.ScreenAttention = ""
		clearBlockedDetails(rec.agent)
		delete(s.customAnswers, paneID)
	}
}

func (s *State) BlockedTransitionAgent(paneID string, revision int64) (*AgentState, int64, int64, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec := s.panes[paneID]
	if rec == nil || rec.blockedRevision != revision || rec.agent.Status != "blocked" || rec.probe.stop != 0 || rec.agent.BlockedEventID == "" {
		return nil, 0, 0, false
	}
	return s.cloneAgentLocked(rec), rec.contentRev, rec.attentionRev, true
}

func (s *State) TransitionCurrent(paneID, status string, revision int64) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec := s.panes[paneID]
	return rec != nil && rec.agent.Status == status && rec.revision == revision
}

func (s *State) WorkingTransitionCurrent(paneID string, revision int64) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec := s.panes[paneID]
	return rec != nil && rec.agent.Status == "working" && revision != 0 && rec.workingRevision == revision
}

func (s *State) BlockedTransitionCurrent(paneID, eventID string, generation int64) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec := s.panes[paneID]
	return rec != nil &&
		rec.agent.Status == "blocked" &&
		rec.agent.BlockedEventID == eventID &&
		s.generation[paneID] == generation
}

func (s *State) AttentionTransitionCurrent(
	paneID, eventID string,
	generation int64,
	attentionKind string,
	attentionRevision int64,
) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec := s.panes[paneID]
	return rec != nil &&
		rec.agent.Status == "blocked" &&
		rec.agent.BlockedEventID == eventID &&
		s.generation[paneID] == generation &&
		string(rec.agent.AttentionKind) == attentionKind &&
		rec.attentionRev == attentionRevision
}

func TargetMatchesAgent(target protocol.TargetRef, agent *AgentState, generation int64) bool {
	return target.TerminalID != "" && agent.matchesTarget(target, generation)
}

func (s *State) WaitingRequestCurrent(target protocol.TargetRef, eventID string, revision int64, isQuestion bool) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec := s.panes[target.PaneID]
	return rec != nil &&
		TargetMatchesAgent(target, rec.agent, s.generation[target.PaneID]) &&
		rec.agent.Status == "blocked" &&
		rec.agent.BlockedEventID == eventID &&
		rec.attentionRev == revision &&
		rec.agent.AttentionKind != question.AttentionChat &&
		(rec.agent.AttentionKind == question.AttentionQuestion) == isQuestion
}

func (s *State) CompletionRevision(paneID string) int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if rec := s.panes[paneID]; rec != nil {
		return rec.completion.completionRev
	}
	return 0
}

func (s *State) CompletionCurrent(paneID string, revision int64) bool {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec := s.panes[paneID]
	return rec != nil &&
		(!attentionStatuses[rec.agent.Status] ||
			rec.agent.Status == "blocked" && rec.agent.AttentionKind == question.AttentionChat) &&
		rec.completion.completionRev == revision
}

func (s *State) MarkTopologyChanged() {
	s.mu.Lock()
	s.topologyGen++
	s.mu.Unlock()
}

// CommitInventory reconciles a full inventory snapshot from herdr. baseRev is
// the revision counter captured at poll start. Per §10.3, if a pane's revision
// advanced past baseRev (an event landed mid-poll), the event's status is
// preserved. A poll that starts after the event has baseRev >= the event's
// revision, so the fresh poll wins cleanly.
func (s *State) CommitInventory(agents []*AgentState, baseRev int64) {
	s.mu.Lock()
	s.commitInventoryLocked(agents, baseRev, false)
	s.mu.Unlock()
	s.notifyInventory()
}

// notifyInventory runs the inventory observer after State.mu is released. The
// observer writes the profile ownership file, and no reader of the published
// state may wait for that disk write. notifyMu keeps deliveries serialized and
// ordered: each delivery takes the newest staged snapshot, so a slow observer
// can never publish an older snapshot after a newer one.
func (s *State) notifyInventory() {
	s.notifyMu.Lock()
	defer s.notifyMu.Unlock()
	s.mu.Lock()
	pending := s.pendingInventory
	s.pendingInventory = nil
	observer := s.onInventory
	s.mu.Unlock()
	if observer != nil && pending != nil {
		observer(pending)
	}
}

// CommitTopology applies an event topology snapshot without allowing its
// sampled agent status to overwrite the current status stream for an existing
// pane. Workspace and agent topology commit under the same lock, and a
// workspace change advances topologyGen so an older reconcile poll is rejected.
func (s *State) CommitTopology(
	agents []*AgentState,
	workspaces []herdr.Workspace,
	baseRev int64,
) bool {
	return s.commitTopology(agents, workspaces, baseRev, true)
}

// CommitEventInventory commits an event read that is as current as a poll, so
// unlike CommitTopology it also applies the agents' statuses.
func (s *State) CommitEventInventory(
	agents []*AgentState,
	workspaces []herdr.Workspace,
	baseRev int64,
) bool {
	return s.commitTopology(agents, workspaces, baseRev, false)
}

func (s *State) commitTopology(
	agents []*AgentState,
	workspaces []herdr.Workspace,
	baseRev int64,
	topologyOnly bool,
) bool {
	s.mu.Lock()
	workspaceChanged := s.commitWorkspacesLocked(workspaces)
	if workspaceChanged {
		s.topologyGen++
	}
	s.commitInventoryLocked(agents, baseRev, topologyOnly)
	s.mu.Unlock()
	s.notifyInventory()
	return workspaceChanged
}

// CommitPoll validates its token and commits both inventories while holding one
// lock. No workspace event can land between the topology-generation check and
// the workspace replacement.
func (s *State) CommitPoll(
	agents []*AgentState,
	workspaces []herdr.Workspace,
	token PollToken,
) (workspaceChanged, committed bool) {
	s.mu.Lock()
	if s.topologyGen != token.TopologyGeneration {
		s.topologyRetries++
		s.mu.Unlock()
		return false, false
	}
	workspaceChanged = s.commitWorkspacesLocked(workspaces)
	s.commitInventoryLocked(agents, token.BaseRevision, false)
	s.mu.Unlock()
	s.notifyInventory()
	return workspaceChanged, true
}

func (s *State) commitInventoryLocked(agents []*AgentState, baseRev int64, topologyOnly bool) {
	initialSnapshot := !s.inventoryReady
	topologyChanged := len(agents) != len(s.panes)
	if !topologyChanged {
		for _, agent := range agents {
			rec := s.panes[agent.PaneID]
			if rec == nil || paneSessionReplaced(rec.agent, agent) || s.probeSessionChanged(rec.agent, agent) {
				topologyChanged = true
				break
			}
		}
	}
	if topologyChanged {
		s.topologyGen++
	}
	s.revCounter++
	s.inventoryReady = true
	s.inventoryErrorCode = ""
	s.inventoryMessage = ""
	s.lastAttemptAt = time.Now().UTC()
	s.lastSuccessAt = s.lastAttemptAt

	seen := make(map[string]bool, len(agents))
	triageDirty := false
	for _, incoming := range agents {
		seen[incoming.PaneID] = true

		cp := *incoming
		rec := s.panes[incoming.PaneID]
		exists := rec != nil
		var existing *AgentState
		if exists {
			existing = rec.agent
		}
		replaced := exists && paneSessionReplaced(existing, incoming)
		sessionChanged := exists && existing.SessionID != incoming.SessionID
		if exists && !sessionChanged && cp.TerminalID == existing.TerminalID && existing.desktopSeen != nil &&
			(cp.desktopSeen == nil || *existing.desktopSeen > *cp.desktopSeen) {
			cp.desktopSeen = existing.desktopSeen
		}
		if sessionChanged && !replaced {
			rec.sessionDiscovery = nil
			if existing.SessionID == "" && incoming.SessionID != "" && existing.TerminalID != "" && existing.TerminalID == incoming.TerminalID {
				rec.sessionDiscovery = &sessionDiscovery{
					generation: s.generation[incoming.PaneID],
					terminalID: incoming.TerminalID,
					sessionID:  incoming.SessionID,
				}
			}
			s.generation[incoming.PaneID]++
			rec.workingRevision = 0
		}
		if replaced {
			rec.workingRevision = 0
			rec.sessionDiscovery = nil
			s.generation[incoming.PaneID]++
		}
		if replaced || s.probeSessionChanged(existing, incoming) {
			rec.completion = completionState{}
			rec.probe = idleProbeState{}
			rec.blockedRevision = 0
			if s.idleProbeEnabled && question.Supports(incoming.Agent) {
				delete(s.customAnswers, incoming.PaneID)
			}
			existing = nil
			exists = false
		}
		if exists {
			cp.LastActiveAt = existing.LastActiveAt
			cp.LastSeenAt = existing.LastSeenAt
		} else {
			s.applyTriageLocked(&cp)
		}
		if rec == nil && !initialSnapshot && s.generation[incoming.PaneID] > 0 {
			// Disappearance already ended the previous epoch. Reappearance must
			// establish another one so work admitted during the absence cannot
			// target the replacement session.
			s.generation[incoming.PaneID]++
		}

		if rec == nil {
			rec = &paneRecord{}
			s.panes[incoming.PaneID] = rec
		}
		preserveRaw := exists && (topologyOnly || rec.rawRevision > baseRev && cp.Status != existing.RawStatus)
		if preserveRaw {
			cp.Status = existing.RawStatus
			copyBlockedDetails(&cp, existing)
		} else {
			rec.rawRevision = s.revCounter
		}

		pendingTimestamp := false
		if pending, ok := s.pendingEvents[incoming.PaneID]; ok {
			if time.Now().Before(pending.expiresAt) &&
				eventIdentityMatches(incoming, pending.tabID, pending.workspaceID) {
				cp.Status = pending.status
				cp.UpdatedAt = pending.updatedAt
				pendingTimestamp = true
			}
			delete(s.pendingEvents, incoming.PaneID)
		}

		s.applyRawStatusLocked(rec, &cp, existing, !preserveRaw && !pendingTimestamp)
		if !exists {
			switch {
			case pendingTimestamp:
			case initialSnapshot:
				cp.UpdatedAt = 0
			default:
				cp.UpdatedAt = time.Now().UnixMilli()
			}
		} else if existing.Status == cp.Status && existing.Name == cp.Name && existing.Cwd == cp.Cwd && existing.Agent == cp.Agent &&
			existing.ActivitySeq == cp.ActivitySeq &&
			existing.PaneRevision == cp.PaneRevision && existing.ScrollMaxOffset == cp.ScrollMaxOffset && existing.ForegroundCwd == cp.ForegroundCwd {
			cp.UpdatedAt = existing.UpdatedAt
		} else {
			cp.UpdatedAt = time.Now().UnixMilli()
		}
		activityAdvanced := pendingTimestamp || (exists &&
			(existing.Status != cp.Status || existing.ActivitySeq != cp.ActivitySeq))
		if activityAdvanced && cp.UpdatedAt > cp.LastActiveAt {
			cp.LastActiveAt = cp.UpdatedAt
		}

		s.applyBlockedCycleLocked(&cp, existing)
		attentionChanged := !blockedDetailsEqual(existing, &cp)

		if !exists || existing.Status != cp.Status || existing.Name != cp.Name || existing.Cwd != cp.Cwd ||
			existing.Agent != cp.Agent || existing.ActivitySeq != cp.ActivitySeq ||
			(cp.ProbeEnabled && (existing.PaneRevision != cp.PaneRevision || existing.ScreenAttention != cp.ScreenAttention)) || attentionChanged {
			rec.contentRev++
		}
		if attentionChanged {
			rec.attentionRev++
		}

		prev := ""
		previousAttention := question.AttentionKind("")
		if existing != nil {
			prev = existing.Status
			previousAttention = existing.AttentionKind
		}
		rec.revision = s.revCounter
		rec.agent = &cp
		s.registerTransition(incoming.PaneID, prev, cp.Status, previousAttention)
		if !exists && (doneStatuses[cp.Status] || cp.Status == "idle") {
			if cp.LastActiveAt > cp.LastSeenAt {
				rec.completion.unseenDone = true
				rec.completion.ackDone = false
			} else if doneStatuses[cp.Status] && (cp.LastActiveAt > 0 || cp.LastSeenAt > 0) {
				rec.completion.ackDone = true
			}
		}
		s.updateStatusClockLocked(rec, s.lastAttemptAt.UnixMilli())
		triageDirty = s.syncTriageLocked(&cp) || triageDirty
		if !preservesChatCompletion(prev, cp.Status, previousAttention) {
			s.syncAttentionCompletionLocked(incoming.PaneID, previousAttention, cp.AttentionKind)
		}
		if prev == "blocked" && cp.Status == "blocked" &&
			(previousAttention != cp.AttentionKind ||
				attentionChanged && cp.AttentionKind == question.AttentionApproval &&
					(!cp.StrictAttention || cp.BlockedEventID != existing.BlockedEventID)) {
			s.fireTransition(cp.PaneID, cp.Status)
		}
	}

	for id := range s.panes {
		if !seen[id] {
			s.generation[id]++
			delete(s.panes, id)
			delete(s.customAnswers, id)
		}
	}
	now := time.Now()
	for paneID, pending := range s.pendingEvents {
		if !now.Before(pending.expiresAt) {
			delete(s.pendingEvents, paneID)
		}
	}
	if triageDirty {
		s.persistTriageLocked()
	}
	if s.onInventory != nil {
		s.pendingInventory = s.snapshotLocked()
	}
}

func (s *State) probeSessionChanged(existing, incoming *AgentState) bool {
	return s.idleProbeEnabled && existing != nil && existing.SessionID != incoming.SessionID && question.Supports(incoming.Agent)
}

func paneSessionReplaced(existing, incoming *AgentState) bool {
	if existing == nil || incoming == nil {
		return false
	}
	if existing.ConversationProcess != incoming.ConversationProcess || existing.ConversationSource != incoming.ConversationSource {
		return true
	}
	for _, identity := range [][2]string{
		{existing.RawPaneID, incoming.RawPaneID},
		{existing.TerminalID, incoming.TerminalID},
		{existing.TabID, incoming.TabID},
		{existing.WorkspaceID, incoming.WorkspaceID},
	} {
		if identity[0] != "" && identity[1] != "" && identity[0] != identity[1] {
			return true
		}
	}
	return false
}

// CommitEvent applies an authoritative status update from a UDP event. These
// take precedence over in-flight inventory polls (§10.3).
func (s *State) CommitEvent(paneID, status string, updatedAt int64) bool {
	return s.CommitEventForSession(paneID, "", "", status, updatedAt)
}

// CommitEventForSession applies an event only when any supplied stable
// tab/workspace identity matches the current pane session. Empty identity is
// accepted for compatibility with older event-hook senders.
func (s *State) CommitEventForSession(
	paneID, tabID, workspaceID, status string,
	updatedAt int64,
) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	rec := s.panes[paneID]
	if rec == nil {
		if len(s.pendingEvents) >= 128 {
			var oldestID string
			var oldest time.Time
			for id, event := range s.pendingEvents {
				if oldestID == "" || event.expiresAt.Before(oldest) {
					oldestID, oldest = id, event.expiresAt
				}
			}
			delete(s.pendingEvents, oldestID)
		}
		s.pendingEvents[paneID] = pendingEvent{
			tabID:       tabID,
			workspaceID: workspaceID,
			status:      status,
			updatedAt:   updatedAt,
			expiresAt:   time.Now().Add(30 * time.Second),
		}
		return false
	}
	if !eventIdentityMatches(rec.agent, tabID, workspaceID) {
		return false
	}
	s.revCounter++
	rec.revision = s.revCounter
	rec.rawRevision = s.revCounter

	before := rec.agent
	next := *before
	a := &next
	prev := before.Status
	previousAttention := before.AttentionKind
	a.Status = status
	s.applyRawStatusLocked(rec, a, before, false)
	a.UpdatedAt = updatedAt
	if updatedAt > a.LastActiveAt {
		a.LastActiveAt = updatedAt
	} else if updatedAt <= 0 {
		a.LastActiveAt = time.Now().UnixMilli()
	}
	if a.Status == "blocked" && prev != "blocked" {
		clearBlockedDetails(a)
	}
	s.applyBlockedCycleLocked(a, before)
	if prev != a.Status || before.ScreenAttention != a.ScreenAttention || !blockedDetailsEqual(before, a) {
		rec.contentRev++
	}
	if !blockedDetailsEqual(before, a) {
		rec.attentionRev++
	}
	rec.agent = a
	observedAt := updatedAt
	if observedAt <= 0 {
		observedAt = a.LastActiveAt
	}
	s.registerTransition(paneID, prev, a.Status, previousAttention)
	s.updateStatusClockLocked(rec, observedAt)
	if !preservesChatCompletion(prev, a.Status, previousAttention) {
		s.syncAttentionCompletionLocked(paneID, previousAttention, a.AttentionKind)
	}
	if s.syncTriageLocked(a) {
		s.persistTriageLocked()
	}
	return true
}

func eventIdentityMatches(agent *AgentState, tabID, workspaceID string) bool {
	if agent == nil {
		return false
	}
	if tabID != "" && agent.TabID != "" && tabID != agent.TabID {
		return false
	}
	if workspaceID != "" && agent.WorkspaceID != "" && workspaceID != agent.WorkspaceID {
		return false
	}
	return true
}

func (s *State) applyBlockedCycleLocked(agent, existing *AgentState) {
	if agent.Status != "blocked" {
		clearBlockedDetails(agent)
		return
	}
	if agent.AttentionKind == "" {
		agent.AttentionKind = question.AttentionUnknown
	}
	if agent.BlockedEventID != "" {
		return
	}
	if existing != nil && existing.Status == "blocked" && existing.BlockedEventID != "" {
		agent.BlockedEventID = existing.BlockedEventID
		return
	}
	agent.BlockedEventID = s.newBlockedEventIDLocked()
}

func (s *State) newBlockedEventIDLocked() string {
	var value [12]byte
	rand.Read(value[:])
	return base64.RawURLEncoding.EncodeToString(value[:])
}

func clearBlockedDetails(agent *AgentState) {
	agent.BlockedEventID = ""
	agent.AttentionKind = ""
	agent.Prompt = ""
	agent.Command = ""
	agent.Options = nil
	agent.ApprovalFingerprint = ""
	agent.Interaction = nil
	agent.InteractionID = ""
	agent.LiveIdentity = ""
	agent.StrictAttention = false
}

func copyBlockedDetails(destination, source *AgentState) {
	destination.BlockedEventID = source.BlockedEventID
	destination.AttentionKind = source.AttentionKind
	destination.Prompt = source.Prompt
	destination.Command = source.Command
	destination.Options = append([]string(nil), source.Options...)
	destination.ApprovalFingerprint = source.ApprovalFingerprint
	destination.Interaction = source.Interaction
	destination.InteractionID = source.InteractionID
	destination.LiveIdentity = source.LiveIdentity
	destination.StrictAttention = source.StrictAttention
}

func (s *State) fireTransition(paneID, status string) {
	rec := s.panes[paneID]
	switch status {
	case "blocked":
		rec.blockedRevision = rec.revision
	case "working":
		rec.workingRevision = rec.revision
	}
	if s.onTransition == nil {
		return
	}
	s.onTransition(paneID, rec.agent.Agent, rec.agent.Project, status, rec.revision)
}

// registerTransition implements the once-per-cycle notification state machine.
// Blocked notifications fire only on actual transitions into "blocked" (§16.13).
// Completion (working/blocked → idle) marks the pane as unseen-done (§9.8).
func (s *State) registerTransition(paneID, prev, status string, previousAttention question.AttentionKind) {
	rec := s.panes[paneID]
	started := attentionStatuses[status] && prev != status
	finished := attentionStatuses[prev] && (doneStatuses[status] ||
		status == "idle" && !(prev == "blocked" && previousAttention == question.AttentionChat))
	if started {
		rec.completion = completionState{}
	} else if finished {
		rec.completion.ackDone = false
		rec.completion.unseenDone = true
		rec.completion.completionRev = rec.revision
	}

	if started || finished {
		s.fireTransition(paneID, status)
	}
}

func (s *State) updateStatusClockLocked(rec *paneRecord, observedAt int64) {
	target := rec.agent.TargetRef()
	target.Generation = s.generation[target.PaneID]
	group := rec.displayedStatusGroup()
	if rec.clock.target != target {
		rec.clock = statusClock{target: target, group: group}
		return
	}
	if rec.clock.group == group {
		return
	}
	rec.clock.group = group
	rec.clock.since = 0
	if group != "ready" && group != "other" {
		rec.clock.since = observedAt
	}
}

func (rec *paneRecord) displayedStatusGroup() string {
	status := strings.ToLower(strings.TrimSpace(rec.displayedStatus()))
	switch {
	case strings.Contains(status, "blocked"):
		switch rec.agent.AttentionKind {
		case question.AttentionApproval, question.AttentionQuestion:
			return "blocked"
		case question.AttentionChat:
			return "ready"
		default:
			return "attention"
		}
	case strings.Contains(status, "working"), strings.Contains(status, "running"),
		strings.Contains(status, "progress"), strings.Contains(status, "busy"):
		return "working"
	case strings.Contains(status, "done"), strings.Contains(status, "complete"),
		strings.Contains(status, "finish"), strings.Contains(status, "success"),
		strings.Contains(status, "succeeded"), strings.Contains(status, "unread"):
		return "done"
	case status == "idle", status == "ready":
		return "ready"
	default:
		return "other"
	}
}

func (s *State) syncAttentionCompletionLocked(
	paneID string,
	previous, current question.AttentionKind,
) {
	rec := s.panes[paneID]
	if current == question.AttentionChat {
		if previous != question.AttentionChat {
			rec.completion.finishedNotif = false
			rec.completion.completionRev = rec.revision
		}
		return
	}
	if previous == question.AttentionChat {
		rec.completion.finishedNotif = false
		rec.completion.completionRev = 0
	}
}

func preservesChatCompletion(
	previousStatus, currentStatus string,
	previousAttention question.AttentionKind,
) bool {
	return previousStatus == "blocked" &&
		currentStatus == "idle" &&
		previousAttention == question.AttentionChat
}

// CommitAttentionClassification persists pane controls only while the blocked
// event and pane generation that were read remain current.
func (s *State) CommitAttentionClassification(
	paneID, eventID string,
	generation int64,
	contentRevision int64,
	classification question.Classification,
	liveIdentity string,
) (*AgentState, int64, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec := s.panes[paneID]
	if rec == nil || rec.agent.Status != "blocked" || rec.probe.stop != 0 || rec.agent.StrictAttention ||
		rec.agent.BlockedEventID != eventID ||
		s.generation[paneID] != generation ||
		rec.contentRev != contentRevision {
		return nil, 0, false
	}
	agent := rec.agent
	if classification.Kind == "" {
		classification.Kind = question.AttentionUnknown
	}
	previous := agent.AttentionKind
	agent.LiveIdentity = liveIdentity
	changed := applyAttentionClassification(agent, classification)
	if changed {
		s.revCounter++
		rec.revision = s.revCounter
		rec.contentRev++
		rec.attentionRev++
		s.updateStatusClockLocked(rec, time.Now().UnixMilli())
		s.syncAttentionCompletionLocked(paneID, previous, agent.AttentionKind)
	}
	return s.cloneAgentLocked(rec), rec.attentionRev, true
}

func applyAttentionClassification(
	agent *AgentState,
	classification question.Classification,
) bool {
	options := append([]string(nil), classification.Options...)
	nextInteraction := classification.Interaction
	nextInteractionID := ""
	nextApprovalFingerprint := question.ApprovalFingerprint(classification)
	if classification.Kind != question.AttentionApproval {
		options = nil
		nextApprovalFingerprint = ""
	}
	if classification.Kind != question.AttentionQuestion {
		nextInteraction = nil
	}
	if nextInteraction != nil {
		nextInteractionID = nextInteraction.ID
	}
	changed := agent.AttentionKind != classification.Kind ||
		agent.Prompt != classification.Prompt ||
		agent.Command != classification.Command ||
		!slices.Equal(agent.Options, options) ||
		agent.ApprovalFingerprint != nextApprovalFingerprint ||
		!interactionsEqual(agent.Interaction, nextInteraction) ||
		agent.InteractionID != nextInteractionID
	agent.AttentionKind = classification.Kind
	agent.Prompt = classification.Prompt
	agent.Command = classification.Command
	agent.Options = options
	agent.ApprovalFingerprint = nextApprovalFingerprint
	agent.Interaction = nextInteraction
	agent.InteractionID = nextInteractionID
	return changed
}

func blockedDetailsEqual(left, right *AgentState) bool {
	if left == nil || right == nil {
		return left == right
	}
	return left.BlockedEventID == right.BlockedEventID &&
		left.AttentionKind == right.AttentionKind &&
		left.Prompt == right.Prompt &&
		left.Command == right.Command &&
		slices.Equal(left.Options, right.Options) &&
		left.ApprovalFingerprint == right.ApprovalFingerprint &&
		interactionsEqual(left.Interaction, right.Interaction) &&
		left.InteractionID == right.InteractionID
}

func interactionsEqual(left, right *question.Interaction) bool {
	if left == nil || right == nil {
		return left == right
	}
	return left.ID == right.ID
}

func (s *State) AcknowledgePane(paneID string) (update *AgentState, found bool) {
	s.mu.Lock()
	defer s.mu.Unlock()

	rec := s.panes[paneID]
	if paneID == "" || rec == nil {
		return nil, false
	}
	before := rec.displayedStatus()
	agent := rec.agent
	now := time.Now().UnixMilli()
	agent.LastSeenAt = max(now, agent.LastActiveAt)
	if rec.completion.unseenDone || doneStatuses[agent.Status] {
		rec.completion.unseenDone = false
		rec.completion.ackDone = true
		s.updateStatusClockLocked(rec, now)
	}
	if s.syncTriageLocked(agent) {
		s.persistTriageLocked()
	}
	if before != rec.displayedStatus() {
		return s.displayedAgentLocked(rec), true
	}
	return nil, true
}

func (s *State) DisplayedStatus(paneID string) string {
	s.mu.RLock()
	defer s.mu.RUnlock()

	rec := s.panes[paneID]
	if rec == nil {
		return ""
	}
	return rec.displayedStatus()
}

func (rec *paneRecord) displayedStatus() string {
	status := rec.agent.Status
	if seen, turn := rec.agent.desktopSeen, rec.agent.terminalTurn; seen != nil && turn != nil &&
		(status == "idle" || doneStatuses[status]) && (*seen >= *turn || !rec.completion.unseenDone) {
		return "idle"
	}
	if doneStatuses[status] && rec.completion.ackDone {
		status = "idle"
	}
	if status == "idle" && rec.completion.unseenDone {
		return "done"
	}
	return status
}

func (s *State) DisplayedAgent(paneID string) (*AgentState, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec := s.panes[paneID]
	if rec == nil {
		return nil, false
	}
	return s.displayedAgentLocked(rec), true
}

func (s *State) displayedAgentLocked(rec *paneRecord) *AgentState {
	agent := s.cloneAgentLocked(rec)
	agent.Status = rec.displayedStatus()
	agent.StatusSinceAt = 0
	if agent.TargetRef() == rec.clock.target {
		agent.StatusSinceAt = rec.clock.since
	}
	return agent
}

func (s *State) Snapshot() []*AgentState {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.snapshotLocked()
}

func (s *State) snapshotLocked() []*AgentState {
	result := make([]*AgentState, 0, len(s.panes))
	for _, rec := range s.panes {
		result = append(result, s.displayedAgentLocked(rec))
	}
	// s.panes is a map; without an explicit order every snapshot serializes
	// differently, which defeats broadcast dedupe and hands clients a
	// re-shuffled payload each poll.
	sort.Slice(result, func(i, j int) bool { return result[i].PaneID < result[j].PaneID })
	return result
}

func (s *State) CommitWorkspaces(workspaces []herdr.Workspace) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.commitWorkspacesLocked(workspaces)
}

func (s *State) commitWorkspacesLocked(workspaces []herdr.Workspace) bool {
	merged := cloneWorkspaces(workspaces)
	previousByID := make(map[string]herdr.Workspace, len(s.workspaces))
	for _, workspace := range s.workspaces {
		previousByID[workspace.ID] = workspace
	}
	for index := range merged {
		if merged[index].Cwd == "" {
			merged[index].Cwd = previousByID[merged[index].ID].Cwd
		}
	}
	if workspacesEqual(s.workspaces, merged) {
		return false
	}
	s.workspaces = merged
	return true
}

func (agent *AgentState) Clone() *AgentState {
	if agent == nil {
		return nil
	}
	copy := *agent
	copy.Options = append([]string(nil), agent.Options...)
	if agent.Interaction != nil {
		interaction := *agent.Interaction
		interaction.Options = append([]question.Option(nil), agent.Interaction.Options...)
		for index := range interaction.Options {
			interaction.Options[index].Summary = append([]question.SummaryEntry(nil), interaction.Options[index].Summary...)
		}
		copy.Interaction = &interaction
	}
	return &copy
}

func (s *State) Workspace(workspaceID string) (herdr.Workspace, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	workspace, ok := workspaceByID(s.workspaces, workspaceID)
	if !ok {
		return herdr.Workspace{}, false
	}
	if workspace.Worktree != nil {
		worktree := *workspace.Worktree
		workspace.Worktree = &worktree
	}
	return workspace, true
}

func cloneWorkspaces(workspaces []herdr.Workspace) []herdr.Workspace {
	result := append([]herdr.Workspace(nil), workspaces...)
	for index := range result {
		if result[index].Worktree != nil {
			worktree := *result[index].Worktree
			result[index].Worktree = &worktree
		}
	}
	return result
}

func workspacesEqual(left, right []herdr.Workspace) bool {
	if len(left) != len(right) {
		return false
	}
	for index := range left {
		if left[index].ID != right[index].ID || left[index].Number != right[index].Number ||
			left[index].Label != right[index].Label || left[index].Focused != right[index].Focused ||
			left[index].PaneCount != right[index].PaneCount || left[index].TabCount != right[index].TabCount ||
			left[index].ActiveTabID != right[index].ActiveTabID ||
			left[index].AgentStatus != right[index].AgentStatus || left[index].Cwd != right[index].Cwd {
			return false
		}
		if left[index].Worktree == nil || right[index].Worktree == nil {
			if left[index].Worktree != nil || right[index].Worktree != nil {
				return false
			}
			continue
		}
		if *left[index].Worktree != *right[index].Worktree {
			return false
		}
	}
	return true
}

func (s *State) Agent(paneID string) (*AgentState, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec := s.panes[paneID]
	if rec == nil {
		return nil, false
	}
	return s.cloneAgentLocked(rec), true
}

func (a *AgentState) TargetRef() protocol.TargetRef {
	return protocol.TargetRef{
		ServerSessionID: protocol.PrimaryServerSessionID, PaneID: a.PaneID, TerminalID: a.TerminalID,
		Generation: a.Generation, AgentSessionID: a.SessionID,
	}
}

func (a *AgentState) matchesTarget(target protocol.TargetRef, generation int64) bool {
	current := a.TargetRef()
	current.Generation = generation
	return target == current
}

func (s *State) cloneAgentLocked(rec *paneRecord) *AgentState {
	copy := rec.agent.Clone()
	copy.StateRevision = rec.revision
	copy.Generation = s.generation[copy.PaneID]
	copy.ProbePending = rec.probe.stop != 0
	return copy
}

func (s *State) TopologyGeneration() int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.topologyGen
}

func (s *State) Revision(paneID string) int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if rec := s.panes[paneID]; rec != nil {
		return rec.revision
	}
	return 0
}

func (s *State) ContentRevision(paneID string) int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if rec := s.panes[paneID]; rec != nil {
		return rec.contentRev
	}
	return 0
}

func (s *State) AttentionRevision(paneID string) int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	if rec := s.panes[paneID]; rec != nil {
		return rec.attentionRev
	}
	return 0
}

func (s *State) AgentCount() int {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return len(s.panes)
}

func (s *State) TopologyRetryCount() uint64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.topologyRetries
}

func (s *State) RegisterFinishedNotificationForTransition(
	paneID string,
	revision int64,
) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec := s.panes[paneID]
	if rec == nil ||
		(attentionStatuses[rec.agent.Status] &&
			!(rec.agent.Status == "blocked" && rec.agent.AttentionKind == question.AttentionChat)) ||
		rec.completion.completionRev != revision || rec.completion.finishedNotif {
		return false
	}
	rec.completion.finishedNotif = true
	return true
}

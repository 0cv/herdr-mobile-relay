package rex

import (
	"context"
	"errors"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/0cv/herdr-mobile-relay/internal/herdr"
)

// StartHint tells the phone user how to start the Rex server.
const StartHint = "Open Rex or run `rex server start`."

const defaultCallTimeout = 15 * time.Second

// Client is the relay's backend for a Rex server. Each operation opens its own
// control connection, so the Client holds no connection state.
type Client struct {
	memoryMu   sync.Mutex
	working    map[string]int
	statusMu   sync.Mutex
	version    string
	generation uint64
	onChange   func(herdr.ServerStatus)
	socketPath string
	inputMu    sync.Mutex
	inputs     map[string]*paneQueue
}

func New(socketPath string) *Client {
	return &Client{socketPath: socketPath, working: make(map[string]int)}
}

type sessionInfo struct {
	SessionID string `json:"session_id"`
	Label     string `json:"label"`
}

// connect opens a control connection that may use every session, and returns
// the sessions it can see.
func (c *Client) connect(ctx context.Context, eventScope string) (*Conn, []sessionInfo, int64, error) {
	conn, err := Dial(ctx, c.socketPath, "herdr-mobile-relay", "")
	if err != nil {
		if errors.Is(err, syscall.ENOENT) || errors.Is(err, syscall.ECONNREFUSED) {
			err = errors.Join(herdr.ErrServerNotRunning, err)
		}
		return nil, nil, 0, err
	}
	var attached struct {
		Sessions []sessionInfo `json:"sessions"`
	}
	seq, err := conn.Call(ctx, "session.attach_all", map[string]string{"event_scope": eventScope}, &attached)
	if err != nil {
		conn.Close()
		return nil, nil, 0, err
	}
	return conn, attached.Sessions, seq, nil
}

func withDefaultTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if _, ok := ctx.Deadline(); ok {
		return context.WithCancel(ctx)
	}
	return context.WithTimeout(ctx, defaultCallTimeout)
}

type topology struct {
	workspaces []herdr.Workspace
	tabs       []herdr.Tab
	panes      []herdr.Pane
}

func (t topology) snapshot() herdr.TopologySnapshot {
	return herdr.TopologySnapshot{Workspaces: t.workspaces, Tabs: t.tabs, Panes: t.panes}
}

func (c *Client) read(ctx context.Context) (topology, error) {
	ctx, cancel := withDefaultTimeout(ctx)
	defer cancel()
	conn, sessions, _, err := c.connect(ctx, "session")
	if err != nil {
		return topology{}, err
	}
	defer conn.Close()
	return c.readTopology(ctx, conn, sessions)
}

// gone reports a session or block that closed while it was being read.
func gone(err error) bool {
	var rexErr *Error
	return errors.As(err, &rexErr) && (rexErr.Code == "not_found" || rexErr.Code == "session_not_found")
}

type block struct {
	BlockID     string `json:"block_id"`
	Label       string `json:"label"`
	CreatorName string `json:"creator_name"`
	Placement   string `json:"placement"`
	WindowID    string `json:"window_id"`
}

// readTopology maps sessions to workspaces, windows to tabs and every
// terminal placed in a window to a pane.
func (c *Client) readTopology(ctx context.Context, conn *Conn, sessions []sessionInfo) (topology, error) {
	t := topology{workspaces: []herdr.Workspace{}, tabs: []herdr.Tab{}, panes: []herdr.Pane{}}
	live := make(map[string]bool)
	for _, s := range sessions {
		var view struct {
			ActiveWindowID string `json:"active_window_id"`
			Windows        []struct {
				WindowID string `json:"window_id"`
				Label    string `json:"label"`
			} `json:"windows"`
		}
		_, err := conn.Call(ctx, "session.view", map[string]string{"session_id": s.SessionID}, &view)
		if gone(err) {
			continue
		}
		if err != nil {
			return topology{}, err
		}
		var blocks struct {
			Blocks []block `json:"blocks"`
		}
		_, err = conn.Call(ctx, "session.list_blocks", map[string]string{"session_id": s.SessionID}, &blocks)
		if gone(err) {
			continue
		}
		if err != nil {
			return topology{}, err
		}
		workspace := herdr.Workspace{
			ID: s.SessionID, Label: s.Label, Number: len(t.workspaces) + 1,
			TabCount: len(view.Windows), ActiveTabID: view.ActiveWindowID,
		}
		for i, w := range view.Windows {
			t.tabs = append(t.tabs, herdr.Tab{ID: w.WindowID, WorkspaceID: s.SessionID, Label: windowLabel(w.WindowID, w.Label), Number: i + 1})
		}
		for _, b := range blocks.Blocks {
			live[b.BlockID] = true
			if b.CreatorName != TerminalCreator || b.Placement != "placed" {
				continue
			}
			pane, err := c.readPane(ctx, conn, s.SessionID, b)
			if gone(err) {
				delete(live, b.BlockID)
				continue
			}
			if err != nil {
				return topology{}, err
			}
			workspace.PaneCount++
			t.panes = append(t.panes, pane)
		}
		t.workspaces = append(t.workspaces, workspace)
	}
	c.pruneWorking(live)
	cleanSessionRecords(live)
	return t, nil
}

func (c *Client) readPane(ctx context.Context, conn *Conn, sessionID string, b block) (herdr.Pane, error) {
	var process struct {
		Foreground *Process `json:"foreground"`
	}
	if err := conn.CallBlock(ctx, sessionID, b.BlockID, TerminalCreator+".process", nil, &process); err != nil {
		return herdr.Pane{}, err
	}
	var status struct {
		Records []StatusRecord `json:"records"`
	}
	if err := conn.CallBlock(ctx, sessionID, b.BlockID, TerminalCreator+".program_status", nil, &status); err != nil {
		return herdr.Pane{}, err
	}
	p := terminalPane(sessionID, b, process.Foreground, status.Records)
	c.rememberWorking(&p, process.Foreground, status.Records)
	if p.Agent == "" || process.Foreground == nil || process.Foreground.PID <= 1 {
		return p, nil
	}
	p.Session.Value = hookSession(b.BlockID, process.Foreground.PID)
	if p.Session.Value != "" || (p.Agent != "claude" && p.Agent != "pi") {
		return p, nil
	}
	var resume struct{ Records []resumeRecord }
	if err := conn.CallBlock(ctx, sessionID, b.BlockID, TerminalCreator+".program_resume_records", nil, &resume); err != nil {
		return herdr.Pane{}, err
	}
	p.Session.Value = resumeSession(p.Agent, process.Foreground.PID, resume.Records)
	return p, nil
}

func (c *Client) pruneWorking(live map[string]bool) {
	c.memoryMu.Lock()
	defer c.memoryMu.Unlock()
	for id := range c.working {
		if !live[id] {
			delete(c.working, id)
		}
	}
}

func (c *Client) rememberWorking(p *herdr.Pane, f *Process, records []StatusRecord) {
	c.memoryMu.Lock()
	defer c.memoryMu.Unlock()
	if f != nil && f.PID > 1 && p.Agent != "" {
		if len(records) == 0 && c.working[p.ID] == f.PID {
			p.Status = "working"
			return
		}
		if p.Status == "working" {
			c.working[p.ID] = f.PID
			return
		}
	}
	delete(c.working, p.ID)
}

// terminalPane describes one Rex terminal as a relay pane. A block stays the
// same terminal for its whole life, so its ID is also the terminal ID.
func terminalPane(sessionID string, b block, foreground *Process, records []StatusRecord) herdr.Pane {
	kind, _ := AgentKind(foreground, records)
	status, _ := Status(records)
	p := herdr.Pane{
		ID: b.BlockID, TerminalID: b.BlockID, WorkspaceID: sessionID, TabID: b.WindowID,
		Agent: kind, Status: status,
	}
	if b.Label != "shell" {
		p.Name = b.Label
	}
	if foreground != nil {
		p.Cwd = foreground.Cwd
		p.ForegroundCwd = foreground.Cwd
	}
	for _, r := range records {
		p.StateChangeSeq = max(p.StateChangeSeq, r.UpdatedAt.UnixMilli())
	}
	return p
}

// windowLabel drops the label Rex gives a window nobody named, such as
// "Window b69ed2bf" for an ID ending in b69ed2bf.
func windowLabel(windowID, label string) string {
	if len(windowID) >= 8 && label == "Window "+windowID[len(windowID)-8:] {
		return ""
	}
	return strings.TrimSpace(label)
}

func (c *Client) PaneList(ctx context.Context) ([]herdr.Pane, error) {
	t, err := c.read(ctx)
	return t.panes, err
}

func (c *Client) GetInventory(ctx context.Context) (*herdr.Inventory, error) {
	t, err := c.read(ctx)
	if err != nil {
		return nil, err
	}
	inventory := &herdr.Inventory{Panes: []herdr.Pane{}}
	for _, p := range t.panes {
		if p.Agent != "" {
			inventory.Panes = append(inventory.Panes, p)
		}
	}
	return inventory, nil
}

func (c *Client) WorkspaceList(ctx context.Context) ([]herdr.Workspace, error) {
	t, err := c.read(ctx)
	return t.workspaces, err
}

func (c *Client) TabList(ctx context.Context) ([]herdr.Tab, error) {
	t, err := c.read(ctx)
	return t.tabs, err
}

func (c *Client) PaneGet(ctx context.Context, paneID string) (*herdr.Pane, error) {
	t, err := c.read(ctx)
	if err != nil {
		return nil, err
	}
	for _, p := range t.panes {
		if p.ID == paneID {
			return &p, nil
		}
	}
	return nil, &herdr.CLIError{Code: "pane_not_found"}
}

func (c *Client) PaneProcessInfoFresh(ctx context.Context, paneID string) (*herdr.PaneProcessInfo, error) {
	ctx, cancel := withDefaultTimeout(ctx)
	defer cancel()
	t, err := c.openTerminal(ctx, paneID)
	if err != nil {
		return nil, err
	}
	defer t.conn.Close()
	var process struct {
		Foreground *Process `json:"foreground"`
	}
	if err := t.call(ctx, "process", nil, &process); err != nil {
		return nil, err
	}
	info := &herdr.PaneProcessInfo{PaneID: paneID}
	if f := process.Foreground; f != nil {
		info.ForegroundProcessGroupID = f.PID
		info.ForegroundProcesses = []herdr.PaneProcess{{PID: f.PID, Name: f.Name, Cwd: f.Cwd}}
	}
	return info, nil
}

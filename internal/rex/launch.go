package rex

import (
	"context"
	"errors"
	"path/filepath"
	"time"

	"github.com/0cv/herdr-mobile-relay/internal/herdr"
)

func lifecycleCall(ctx context.Context, conn *Conn, method string, args, result any) error {
	if err := herdr.CheckDispatch(ctx); err != nil {
		return errors.Join(herdr.ErrNotStarted, err)
	}
	if err := ctx.Err(); err != nil {
		return errors.Join(herdr.ErrNotStarted, err)
	}
	_, err := conn.Call(ctx, method, args, result)
	var rejection *Error
	if err != nil && !errors.As(err, &rejection) {
		return errors.Join(herdr.ErrDispatchedUnknown, err)
	}
	return err
}

type createdWindow struct {
	WindowID string   `json:"window_id"`
	BlockIDs []string `json:"block_ids"`
}

func (c *Client) createTerminal(ctx context.Context, argv []string, cwd, label, session, window string) (*herdr.CreateResult, error) {
	ctx, cancel := withDefaultTimeout(ctx)
	defer cancel()
	conn, _, _, err := c.connect(ctx, "session")
	if err != nil {
		return nil, errors.Join(herdr.ErrNotStarted, err)
	}
	defer conn.Close()
	options := map[string]any{"cwd": cwd}
	block := map[string]any{"flavor": TerminalCreator + ".shell", "options": options}
	if len(argv) > 0 {
		options["command"] = argv
		options["interactive"] = true
		block["label"] = label
	}
	layout := map[string]any{"block": block}
	var w createdWindow
	switch {
	case session == "":
		var r struct {
			Session string          `json:"session_id"`
			Windows []createdWindow `json:"initial_windows"`
		}
		initial := map[string]any{"layout": layout}
		// A new workspace's plain shell tab stays unnamed; a launched agent names its tab.
		if len(argv) > 0 {
			initial["window_label"] = label
		}
		err = lifecycleCall(ctx, conn, "session.create", map[string]any{"label": label, "initial_windows": []map[string]any{initial}}, &r)
		session = r.Session
		if len(r.Windows) == 1 {
			w = r.Windows[0]
		}
	case window == "":
		err = lifecycleCall(ctx, conn, "session.new_window", map[string]any{"session_id": session, "window_label": label, "layout": layout, "focus": false}, &w)
	default:
		err = lifecycleCall(ctx, conn, "session.new_split", map[string]any{"session_id": session, "window_id": window, "direction": "horizontal", "side": "after", "layout": layout, "focus": false}, &w)
		w.WindowID = window
	}
	if err != nil {
		return nil, err
	}
	if session == "" || w.WindowID == "" || len(w.BlockIDs) != 1 || w.BlockIDs[0] == "" {
		return nil, errors.Join(herdr.ErrDispatchedUnknown, errors.New("Rex did not identify the created terminal"))
	}
	return &herdr.CreateResult{WorkspaceID: session, TabID: w.WindowID, PaneID: w.BlockIDs[0]}, nil
}

func (c *Client) LaunchTerminal(ctx context.Context, argv []string, cwd, name, workspaceID, tabID string, waitReady bool) (*herdr.Pane, bool, error) {
	if len(argv) == 0 || !filepath.IsAbs(argv[0]) || !filepath.IsAbs(cwd) {
		return nil, false, errors.New("launch requires an absolute executable and cwd")
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	r, err := c.createTerminal(ctx, argv, cwd, name, workspaceID, tabID)
	if err != nil {
		return nil, false, err
	}
	p := &herdr.Pane{ID: r.PaneID, TerminalID: r.PaneID, WorkspaceID: r.WorkspaceID, TabID: r.TabID, Name: name, Cwd: cwd}
	if !waitReady {
		return p, false, nil
	}
	conn, _, _, err := c.connect(ctx, "session")
	if err != nil {
		return p, false, nil
	}
	defer conn.Close()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()
	for {
		var status struct {
			Records []StatusRecord `json:"records"`
		}
		if err := conn.CallBlock(ctx, p.WorkspaceID, p.ID, TerminalCreator+".program_status", nil, &status); err != nil {
			return p, false, nil
		}
		for _, r := range status.Records {
			if r.ID == "" && r.State == "idle" {
				return p, true, nil
			}
		}
		select {
		case <-ctx.Done():
			return p, false, nil
		case <-ticker.C:
		}
	}
}
func (c *Client) WorkspaceCreate(ctx context.Context, cwd, label string) (*herdr.CreateResult, error) {
	return c.createTerminal(ctx, nil, cwd, label, "", "")
}
func (c *Client) TabCreate(ctx context.Context, workspaceID, cwd, label string) (*herdr.CreateResult, error) {
	if workspaceID == "" {
		return nil, errors.New("tab requires a workspace")
	}
	return c.createTerminal(ctx, nil, cwd, label, workspaceID, "")
}
func (c *Client) StopPane(ctx context.Context, pane string) error {
	ctx, cancel := withDefaultTimeout(ctx)
	defer cancel()
	t, err := c.openTerminal(ctx, pane)
	if err != nil {
		return errors.Join(herdr.ErrNotStarted, err)
	}
	defer t.conn.Close()
	return lifecycleCall(ctx, t.conn, "block.close", map[string]string{"session_id": t.session, "block_id": pane}, nil)
}
func (c *Client) WorkspaceClose(ctx context.Context, workspaceID string, closeGroup bool) error {
	if closeGroup {
		return unsupported()
	}
	ctx, cancel := withDefaultTimeout(ctx)
	defer cancel()
	conn, _, _, err := c.connect(ctx, "session")
	if err != nil {
		return errors.Join(herdr.ErrNotStarted, err)
	}
	defer conn.Close()
	return lifecycleCall(ctx, conn, "session.destroy", map[string]string{"session_id": workspaceID}, nil)
}

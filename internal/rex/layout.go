package rex

import (
	"context"
	"errors"
	"slices"

	"github.com/0cv/herdr-mobile-relay/internal/herdr"
)

type layoutConn struct {
	ctx context.Context
	*Conn
}

func (c *Client) editLayout(ctx context.Context, edit func(layoutConn) error) error {
	ctx, cancel := withDefaultTimeout(ctx)
	defer cancel()
	conn, _, _, err := c.connect(ctx, "session")
	if err != nil {
		return err
	}
	defer conn.Close()
	err = edit(layoutConn{ctx, conn})
	var re *Error
	if errors.As(err, &re) {
		code := "invalid_request"
		switch re.Code {
		case "bad_request", "not_found":
			code = "invalid_params"
		case "session_not_found":
			code = "workspace_not_found"
		case "conflict":
			code = "layout_conflict"
		}
		refusal := &herdr.CLIError{Code: code, Message: re.Message}
		if errors.Is(err, herdr.ErrPartiallyApplied) {
			return errors.Join(herdr.ErrPartiallyApplied, refusal)
		}
		return refusal
	}
	return err
}

func (l layoutConn) call(method string, p map[string]string, out any) error {
	_, err := l.Call(l.ctx, "session."+method, p, out)
	return err
}

func (l layoutConn) write(method string, p map[string]string) error {
	return lifecycleCall(l.ctx, l.Conn, "session."+method, p, nil)
}

func (l layoutConn) sessions() ([]string, error) {
	var list struct{ Sessions []sessionInfo }
	if err := l.call("list", nil, &list); err != nil {
		return nil, err
	}
	var ids []string
	for _, s := range list.Sessions {
		ids = append(ids, s.SessionID)
	}
	return ids, nil
}

func (l layoutConn) window(id string) (string, []string, error) {
	sessions, err := l.sessions()
	if err != nil {
		return "", nil, err
	}
	for _, s := range sessions {
		var view struct {
			Windows []struct {
				ID string `json:"window_id"`
			}
		}
		if err := l.call("view", map[string]string{"session_id": s}, &view); gone(err) {
			continue
		} else if err != nil {
			return "", nil, err
		}
		var ids []string
		for _, w := range view.Windows {
			ids = append(ids, w.ID)
		}
		if slices.Contains(ids, id) {
			return s, ids, nil
		}
	}
	return "", nil, &herdr.CLIError{Code: "invalid_params", Message: "Window not found"}
}

func (c *Client) WorkspaceRename(ctx context.Context, id, label string) error {
	return c.editLayout(ctx, func(l layoutConn) error {
		return l.write("set_label", map[string]string{"session_id": id, "label": label})
	})
}

func (c *Client) TabRename(ctx context.Context, id, label string) error {
	return c.editLayout(ctx, func(l layoutConn) error {
		s, _, err := l.window(id)
		if err != nil {
			return err
		}
		return l.write("set_window_label", map[string]string{"session_id": s, "window_id": id, "label": label})
	})
}

func gapAnchor(ids []string, id string, index int) (string, error) {
	if index < 0 || index > len(ids) || !slices.Contains(ids, id) {
		return "", &herdr.CLIError{Code: "invalid_params"}
	}
	if index == len(ids) {
		return "", nil
	}
	return ids[index], nil
}

func (l layoutConn) moveSession(id, before string) error {
	if id == before {
		return nil
	}
	p := map[string]string{"session_id": id}
	if before != "" {
		p["before_session_id"] = before
	}
	return l.write("move", p)
}

func (c *Client) WorkspaceMove(ctx context.Context, id string, index int) error {
	return c.editLayout(ctx, func(l layoutConn) error {
		ids, err := l.sessions()
		if err != nil {
			return err
		}
		before, err := gapAnchor(ids, id, index)
		if err != nil {
			return err
		}
		return l.moveSession(id, before)
	})
}

func (c *Client) TabMove(ctx context.Context, id string, index int) error {
	return c.editLayout(ctx, func(l layoutConn) error {
		s, ids, err := l.window(id)
		if err != nil {
			return err
		}
		before, err := gapAnchor(ids, id, index)
		if err != nil || before == id {
			return err
		}
		p := map[string]string{"session_id": s, "window_id": id}
		if before != "" {
			p["before_window_id"] = before
		}
		return l.write("move_window", p)
	})
}

func (c *Client) WorkspaceMoveBlock(ctx context.Context, ids []string, before string) error {
	return c.editLayout(ctx, func(l layoutConn) error {
		order, err := l.sessions()
		if err != nil {
			return err
		}
		selected := map[string]bool{}
		if len(ids) == 0 || before != "" && !slices.Contains(order, before) {
			return &herdr.CLIError{Code: "invalid_params"}
		}
		for _, id := range ids {
			if selected[id] || id == before || !slices.Contains(order, id) {
				return &herdr.CLIError{Code: "invalid_params"}
			}
			selected[id] = true
		}
		moved := false
		for _, id := range order {
			if !selected[id] {
				continue
			}
			if err := l.moveSession(id, before); err != nil {
				if moved {
					return errors.Join(herdr.ErrPartiallyApplied, err)
				}
				return err
			}
			moved = true
		}
		return nil
	})
}

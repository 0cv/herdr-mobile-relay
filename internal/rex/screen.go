package rex

import (
	"context"
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/0cv/herdr-mobile-relay/internal/herdr"
)

type terminal struct {
	conn          *Conn
	session, pane string
}

func (t terminal) call(ctx context.Context, method string, args, result any) error {
	return t.conn.CallBlock(ctx, t.session, t.pane, TerminalCreator+"."+method, args, result)
}

func (c *Client) openTerminal(ctx context.Context, pane string) (terminal, error) {
	conn, sessions, _, err := c.connect(ctx, "session")
	if err != nil {
		return terminal{}, err
	}
	for _, s := range sessions {
		t := terminal{conn, s.SessionID, pane}
		err = t.call(ctx, "process", nil, nil)
		if gone(err) {
			continue
		}
		if err != nil {
			conn.Close()
			return terminal{}, err
		}
		return t, nil
	}
	conn.Close()
	return terminal{}, &herdr.CLIError{Code: "pane_not_found"}
}

func (c *Client) ReadPane(ctx context.Context, pane string, lines int, format string) (herdr.PaneRead, error) {
	return c.screen(ctx, pane, lines, format, true, false)
}

func (c *Client) ReadPaneRecent(ctx context.Context, pane string, lines int, format string) (herdr.PaneRead, error) {
	return c.screen(ctx, pane, lines, format, false, false)
}

func (c *Client) ReadPaneVisible(ctx context.Context, pane string, lines int, format string) (herdr.PaneRead, error) {
	return c.screen(ctx, pane, lines, format, false, true)
}

func (c *Client) ProbePaneVisible(ctx context.Context, pane string, lines int, format string) ([]byte, error) {
	r, e := c.ReadPaneVisible(ctx, pane, lines, format)
	return r.Content, e
}

func (c *Client) screen(ctx context.Context, pane string, lines int, format string, unwrap, visible bool) (herdr.PaneRead, error) {
	ctx, cancel := withDefaultTimeout(ctx)
	defer cancel()
	t, err := c.openTerminal(ctx, pane)
	if err != nil {
		return herdr.PaneRead{}, err
	}
	defer t.conn.Close()
	lines = max(1, lines)
	if visible {
		var size struct{ Rows int }
		if err := t.call(ctx, "size", nil, &size); err != nil {
			return herdr.PaneRead{}, err
		}
		lines = max(1, min(lines, size.Rows))
	}
	if format == "ansi" {
		format = "vt"
	} else {
		format = "text"
	}
	blankRows := 0
	if visible && format == "text" {
		// Rex text omits empty rows at the bottom, even with trim disabled.
		// Count them in VT so a cleared screen never pulls old history into view.
		vt, err := t.tail(ctx, "vt", false, false, lines)
		if err != nil {
			return herdr.PaneRead{}, err
		}
		vt = strings.ReplaceAll(vt, "\r\n", "\n")
		blankRows = min(lines, len(vt)-len(strings.TrimRight(vt, "\n")))
		if blankRows == lines {
			return herdr.PaneRead{Content: []byte(strings.Repeat("\n", lines-1))}, nil
		}
		lines -= blankRows
	}
	data, err := t.tail(ctx, format, unwrap, !visible, lines)
	if err != nil {
		return herdr.PaneRead{}, err
	}
	end := len(data)
	limited := false
	for remaining := lines; remaining > 0; remaining-- {
		end = strings.LastIndexByte(data[:end], '\n')
		if end < 0 {
			break
		}
		if remaining == 1 {
			data = data[end+1:]
			limited = true
		}
	}
	data = strings.ReplaceAll(data, "\r\n", "\n") + strings.Repeat("\n", blankRows)
	if format == "vt" {
		data = expandCursorForward(data)
	}
	return herdr.PaneRead{Content: []byte(data), Truncated: limited && !visible}, nil
}

var cursorForward = regexp.MustCompile(`\x1b\[[0-9]*C`)

func expandCursorForward(data string) string {
	return cursorForward.ReplaceAllStringFunc(data, func(seq string) string {
		if len(seq) == 3 {
			return " "
		}
		n, err := strconv.Atoi(seq[2 : len(seq)-1])
		if err != nil {
			return seq
		}
		return strings.Repeat(" ", max(n, 1))
	})
}

func (t terminal) tail(ctx context.Context, format string, unwrap, trim bool, lines int) (string, error) {
	const chunk = 8192
	var r struct {
		Content   string
		ID, Total int
	}
	if err := t.call(ctx, "format", map[string]any{"format": format, "unwrap": unwrap, "trim": trim, "max_bytes": chunk}, &r); err != nil {
		return "", err
	}
	if r.ID == 0 {
		return r.Content, nil
	}
	for window := chunk; ; window *= 2 {
		start := max(0, r.Total-window)
		data, err := t.blobTail(ctx, r.ID, start, r.Total)
		if err != nil {
			return "", err
		}
		if start == 0 || strings.Count(data, "\n") >= lines {
			return data, nil
		}
	}
}

func (t terminal) blobTail(ctx context.Context, id, start, total int) (string, error) {
	var b strings.Builder
	for off := start; off < total; {
		var part struct {
			Data string
			EOF  bool
		}
		args := map[string]int{"id": id, "offset": off, "max_bytes": min(983040, total-off+16)}
		if err := t.call(ctx, "blob_read", args, &part); err != nil {
			return "", err
		}
		if part.Data == "" {
			return "", errors.New("empty Rex blob chunk")
		}
		// A read that starts inside a UTF-8 character returns U+FFFD, which is longer
		// than the bytes it stands for and would throw off the next offset.
		if !part.EOF && off != 0 && b.Len() == 0 && strings.HasPrefix(part.Data, "\uFFFD") {
			if off-start >= 3 {
				return "", nil
			}
			off++
			continue
		}
		b.WriteString(part.Data)
		if part.EOF {
			break
		}
		off += len(part.Data)
	}
	return b.String(), nil
}

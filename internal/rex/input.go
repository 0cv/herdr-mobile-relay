package rex

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/0cv/herdr-mobile-relay/internal/herdr"
)

type paneQueue struct {
	gate  chan struct{}
	users int
}

func (c *Client) lockInput(ctx context.Context, pane string) (func(), error) {
	c.inputMu.Lock()
	if c.inputs == nil {
		c.inputs = make(map[string]*paneQueue)
	}
	q := c.inputs[pane]
	if q == nil {
		q = &paneQueue{gate: make(chan struct{}, 1)}
		c.inputs[pane] = q
	}
	q.users++
	c.inputMu.Unlock()
	drop := func() {
		c.inputMu.Lock()
		defer c.inputMu.Unlock()
		q.users--
		if q.users == 0 {
			delete(c.inputs, pane)
		}
	}
	select {
	case q.gate <- struct{}{}:
		return func() { <-q.gate; drop() }, nil
	case <-ctx.Done():
		drop()
		return nil, ctx.Err()
	}
}

type keyEvent struct {
	Key       string `json:"key"`
	Mods      string `json:"mods"`
	Consumed  string `json:"consumed_mods"`
	Text      string `json:"text"`
	Code      rune   `json:"unshifted_codepoint"`
	Composing bool   `json:"composing"`
	Action    string `json:"action"`
}

var namedKeys = map[string]string{
	"enter":     "enter",
	"escape":    "escape",
	"esc":       "escape",
	"tab":       "tab",
	"backspace": "backspace",
	"up":        "arrow_up",
	"down":      "arrow_down",
	"left":      "arrow_left",
	"right":     "arrow_right",
	"pageup":    "page_up",
	"pagedown":  "page_down",
	"home":      "home",
	"end":       "end",
	"delete":    "delete",
	"insert":    "insert",
	"space":     "space",
}

func encodeKey(name string) (keyEvent, error) {
	k := keyEvent{Action: "press"}
	mods := map[string]bool{}
	base := name
	for len(base) > 1 && strings.Contains(base, "+") {
		m, rest, _ := strings.Cut(base, "+")
		m = strings.ToLower(m)
		if mods[m] || (m != "ctrl" && m != "alt" && m != "shift") {
			return k, herdr.ErrUnsupportedInputKey
		}
		mods[m] = true
		base = rest
	}
	lower := strings.ToLower(base)
	switch {
	case len(base) == 1 && lower >= "a" && lower <= "z":
		k.Key = "key_" + lower
		k.Code = rune(lower[0])
		if base != lower && len(mods) == 0 {
			mods["shift"] = true
		}
		if !mods["ctrl"] {
			k.Text = lower
			if mods["shift"] {
				k.Text = strings.ToUpper(lower)
				k.Consumed = "shift"
			}
		}
	case len(base) == 1 && base >= "0" && base <= "9":
		k.Key = "digit_" + base
		k.Code = rune(base[0])
		k.Text = base
	case namedKeys[lower] != "":
		k.Key = namedKeys[lower]
		if k.Key == "space" {
			k.Text = " "
			k.Code = ' '
		}
	case strings.HasPrefix(lower, "f"):
		n, e := strconv.Atoi(lower[1:])
		if e != nil || n < 1 || n > 24 || lower != "f"+strconv.Itoa(n) {
			return k, herdr.ErrUnsupportedInputKey
		}
		k.Key = lower
	default:
		return k, herdr.ErrUnsupportedInputKey
	}
	var ms []string
	for _, m := range []string{"shift", "ctrl", "alt"} {
		if mods[m] {
			ms = append(ms, m)
		}
	}
	k.Mods = strings.Join(ms, "+")
	return k, nil
}

func (c *Client) send(ctx context.Context, pane, text string, paste bool, keys []string) error {
	ctx, cancel := withDefaultTimeout(ctx)
	defer cancel()
	unlock, err := c.lockInput(ctx, pane)
	if err != nil {
		return err
	}
	defer unlock()
	ks := make([]keyEvent, len(keys))
	for i, key := range keys {
		k, e := encodeKey(key)
		if e != nil {
			return e
		}
		ks[i] = k
	}
	t, err := c.openTerminal(ctx, pane)
	if err != nil {
		return errors.Join(herdr.ErrNotStarted, err)
	}
	defer t.conn.Close()
	event := func(kind string, payload any) error {
		_, err := t.conn.Call(ctx, "block.event", map[string]any{"session_id": t.session, "block_id": pane, "event": map[string]any{"type": kind, "payload": payload}}, nil)
		return err
	}
	if err := herdr.CheckDispatch(ctx); err != nil {
		return err
	}
	sent := false
	failed := func(err error) error {
		if sent {
			return errors.Join(herdr.ErrDispatchedUnknown, herdr.ErrPartiallyApplied, err)
		}
		return errors.Join(herdr.ErrDispatchedUnknown, err)
	}
	if text != "" {
		if paste {
			err = event("paste", map[string]string{"text": text})
		} else {
			err = t.call(ctx, "write", map[string]string{"data": text}, nil)
		}
		if err != nil {
			return failed(err)
		}
		sent = true
	}
	for _, k := range ks {
		if err := event("key", k); err != nil {
			return failed(err)
		}
		sent = true
	}
	return nil
}

func (c *Client) Prompt(ctx context.Context, pane, text string) error {
	return c.send(ctx, pane, text, true, []string{"Enter"})
}

func (c *Client) SendText(ctx context.Context, pane, text string) error {
	return c.send(ctx, pane, text, true, nil)
}

func (c *Client) SendLiteralKey(ctx context.Context, pane, key string) error {
	if len(key) != 1 || !strings.Contains("abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789.-_/+:()[] ", key) {
		return herdr.ErrUnsupportedLiteralKey
	}
	return c.send(ctx, pane, key, false, nil)
}

func (c *Client) SendKeys(ctx context.Context, pane string, keys []string) error {
	return c.send(ctx, pane, "", false, keys)
}

func (c *Client) SendInput(ctx context.Context, pane string, in herdr.PaneInput) error {
	in, e := herdr.ValidatePaneInput(in)
	if e != nil {
		return e
	}
	return c.send(ctx, pane, in.Text, true, in.Keys)
}

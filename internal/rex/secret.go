package rex

import (
	"context"
	"errors"

	"github.com/0cv/herdr-mobile-relay/internal/herdr"
)

func (c *Client) SendSecret(ctx context.Context, pane, text string) error {
	ctx, cancel := withDefaultTimeout(ctx)
	defer cancel()
	unlock, err := c.lockInput(ctx, pane)
	if err != nil {
		return errors.Join(herdr.ErrNotStarted, err)
	}
	defer unlock()
	t, err := c.openTerminal(ctx, pane)
	if err != nil {
		return errors.Join(herdr.ErrNotStarted, err)
	}
	defer t.conn.Close()
	var mode struct{ Echo *bool }
	if err := t.call(ctx, "input_mode", nil, &mode); err != nil || mode.Echo == nil || *mode.Echo {
		return errors.Join(herdr.ErrNotStarted, &herdr.CLIError{Code: "invalid_request", Message: "Cannot verify that terminal echo is off"})
	}
	if err := herdr.CheckDispatch(ctx); err != nil {
		return err
	}
	if err := t.call(ctx, "write", map[string]string{"data": text + "\r"}, nil); err != nil {
		return errors.Join(herdr.ErrDispatchedUnknown, err)
	}
	return nil
}

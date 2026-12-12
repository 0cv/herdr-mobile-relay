package hc

import (
	"context"
	"strconv"
)

const sessionLabelPrefix = "herdr-mobile-relay.session."
const sessionPIDLabelPrefix = "herdr-mobile-relay.pid."

func (c *Client) ReportSession(ctx context.Context, terminal, agent, session string, pid int) error {
	_, err := c.call(ctx, "terminal.label", map[string]any{
		"terminal": terminal,
		"labels": map[string]string{
			sessionLabelPrefix + agent:    session,
			sessionPIDLabelPrefix + agent: strconv.Itoa(pid),
		},
	})
	return err
}

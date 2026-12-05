package hc

import (
	"context"

	"github.com/0cv/herdr-mobile-relay/internal/herdr"
)

func (c *Client) TabCreate(context.Context, string, string, string) (*herdr.CreateResult, error) {
	return nil, c.Unsupported()
}

func (c *Client) WorkspaceCreate(context.Context, string, string) (*herdr.CreateResult, error) {
	return nil, c.Unsupported()
}

func (c *Client) WorkspaceClose(context.Context, string, bool) error { return c.Unsupported() }

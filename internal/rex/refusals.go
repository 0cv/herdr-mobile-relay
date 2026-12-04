package rex

import (
	"context"

	"github.com/0cv/herdr-mobile-relay/internal/herdr"
)

func unsupported() error {
	return &herdr.CLIError{Code: "unsupported_method", Message: "Not available on Rex"}
}

func (c *Client) LaunchTerminal(context.Context, []string, string, string, string, string, bool) (*herdr.Pane, bool, error) {
	return nil, false, unsupported()
}

func (c *Client) WorkspaceCreate(context.Context, string, string) (*herdr.CreateResult, error) {
	return nil, unsupported()
}

func (c *Client) WorkspaceRename(context.Context, string, string) error { return unsupported() }

func (c *Client) WorkspaceMove(context.Context, string, int) error { return unsupported() }

func (c *Client) WorkspaceMoveBlock(context.Context, []string, string) error { return unsupported() }

func (c *Client) WorkspaceClose(context.Context, string, bool) error { return unsupported() }

func (c *Client) WorktreeList(context.Context, string) (*herdr.WorktreeListResult, error) {
	return nil, unsupported()
}

func (c *Client) WorktreeCreate(context.Context, string, string, string, string) (*herdr.WorktreeMutationResult, error) {
	return nil, unsupported()
}

func (c *Client) WorktreeOpen(context.Context, string, string, string, string) (*herdr.WorktreeMutationResult, error) {
	return nil, unsupported()
}

func (c *Client) WorktreeRemove(context.Context, string, bool) (*herdr.WorktreeRemoveResult, error) {
	return nil, unsupported()
}

func (c *Client) TabCreate(context.Context, string, string, string) (*herdr.CreateResult, error) {
	return nil, unsupported()
}

func (c *Client) TabRename(context.Context, string, string) error { return unsupported() }

func (c *Client) TabMove(context.Context, string, int) error { return unsupported() }

func (c *Client) PaneRun(context.Context, string, []string) error { return unsupported() }

func (c *Client) AgentGet(context.Context, string) (*herdr.AgentInfo, error) {
	return nil, unsupported()
}

func (c *Client) StartAgent(context.Context, string, string, string, int, ...string) (string, error) {
	return "", unsupported()
}

func (c *Client) RenameAgent(context.Context, string, string) error { return unsupported() }

func (c *Client) StopPane(context.Context, string) error { return unsupported() }

func (c *Client) SendSecret(context.Context, string, string) error { return unsupported() }

func (c *Client) IntegrationStatus(context.Context) ([]byte, error) { return []byte("{}"), nil }

func (c *Client) Close() error { return nil }

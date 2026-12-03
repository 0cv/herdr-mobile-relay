package rex

import (
	"context"
	"time"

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

func (c *Client) ReadPane(context.Context, string, int, string) (herdr.PaneRead, error) {
	return herdr.PaneRead{}, unsupported()
}

func (c *Client) ReadPaneRecent(context.Context, string, int, string) (herdr.PaneRead, error) {
	return herdr.PaneRead{}, unsupported()
}

func (c *Client) ReadPaneVisible(context.Context, string, int, string) (herdr.PaneRead, error) {
	return herdr.PaneRead{}, unsupported()
}

func (c *Client) ProbePaneVisible(context.Context, string, int, string) ([]byte, error) {
	return nil, unsupported()
}

func (c *Client) SendKeys(context.Context, string, []string) error { return unsupported() }

func (c *Client) SendText(context.Context, string, string) error { return unsupported() }

func (c *Client) SendSecret(context.Context, string, string) error { return unsupported() }

func (c *Client) Prompt(context.Context, string, string) error { return unsupported() }

func (c *Client) SendInput(context.Context, string, herdr.PaneInput) error { return unsupported() }

func (c *Client) SendLiteralKey(context.Context, string, string) error { return unsupported() }

func (c *Client) IntegrationStatus(context.Context) ([]byte, error) { return []byte("{}"), nil }

func (c *Client) Close() error { return nil }

// CapabilityStatus supports no optional feature, so the phone offers none of
// their actions.
func (c *Client) CapabilityStatus() herdr.ServerStatus {
	return herdr.ServerStatus{Features: map[string]herdr.FeatureEvidence{}}
}

func (c *Client) SetCapabilityChangeCallback(func(herdr.ServerStatus)) {}

func (c *Client) RunCapabilityRefresh(ctx context.Context, _ time.Duration) { <-ctx.Done() }

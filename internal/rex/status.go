package rex

import (
	"context"
	"time"

	"github.com/0cv/herdr-mobile-relay/internal/herdr"
)

func (c *Client) CapabilityStatus() herdr.ServerStatus {
	c.statusMu.Lock()
	defer c.statusMu.Unlock()
	return c.statusLocked()
}

func (c *Client) statusLocked() herdr.ServerStatus {
	return herdr.ServerStatus{Product: "rex", OneStepLaunch: true, ServerVersion: c.version, Generation: c.generation, Features: map[string]herdr.FeatureEvidence{
		herdr.FeatureAgentLaunch:         {State: herdr.FeatureSupported, Reason: "Terminal launch available"},
		herdr.FeatureWorkspaceManagement: {State: herdr.FeatureSupported, Reason: "Session and window management available"},
		herdr.FeatureWorkspaceRename:     {State: herdr.FeatureSupported},
		herdr.FeatureWorkspaceReorder:    {State: herdr.FeatureSupported},
		herdr.FeatureWorkspaceMoveBlock:  {State: herdr.FeatureSupported},
		herdr.FeatureTabRename:           {State: herdr.FeatureSupported},
		herdr.FeatureTabMove:             {State: herdr.FeatureSupported},
		herdr.FeatureSecretInput:         {State: herdr.FeatureSupported},
		herdr.FeatureSemanticInput:       {State: herdr.FeatureSupported},
		herdr.FeaturePaneRead:            {State: herdr.FeatureSupported, Reason: "Screen reads available"},
		herdr.FeatureManualTerminalInput: {State: herdr.FeatureSupported, Reason: "Terminal input available"},
	}}
}

func (c *Client) SetCapabilityChangeCallback(fn func(herdr.ServerStatus)) {
	c.statusMu.Lock()
	defer c.statusMu.Unlock()
	c.onChange = fn
}

func (c *Client) serverVersion(ctx context.Context) string {
	ctx, cancel := withDefaultTimeout(ctx)
	defer cancel()
	conn, err := Dial(ctx, c.socketPath, "herdr-mobile-relay", "")
	if err != nil {
		return ""
	}
	defer conn.Close()
	var result struct {
		Version string `json:"rex_version"`
	}
	if _, err := conn.Call(ctx, "server.version", nil, &result); err != nil {
		return ""
	}
	return result.Version
}

func (c *Client) RunCapabilityRefresh(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = 30 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for ctx.Err() == nil {
		version := c.serverVersion(ctx)
		if ctx.Err() != nil {
			return
		}
		c.statusMu.Lock()
		if version != c.version {
			c.version = version
			c.generation++
			status, notify := c.statusLocked(), c.onChange
			c.statusMu.Unlock()
			if notify != nil {
				notify(status)
			}
		} else {
			c.statusMu.Unlock()
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

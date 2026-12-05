package hc

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/0cv/herdr-mobile-relay/internal/herdr"
)

func (c *Client) terminalCall(ctx context.Context, method, paneID string, params map[string]any) (json.RawMessage, error) {
	if strings.Contains(paneID, "/") {
		return nil, &herdr.CLIError{Code: "pane_not_found"}
	}
	params["terminal"] = paneID
	return c.call(ctx, method, params)
}

func (c *Client) ReadPane(ctx context.Context, paneID string, lines int, format string) (herdr.PaneRead, error) {
	raw, err := c.terminalCall(ctx, "terminal.read", paneID, map[string]any{"lines": min(max(lines, 0), 10000)})
	if err != nil {
		return herdr.PaneRead{}, err
	}
	var result struct {
		Text     string `json:"text"`
		Complete bool   `json:"complete"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return herdr.PaneRead{}, err
	}
	return herdr.PaneRead{Content: []byte(result.Text), Truncated: !result.Complete}, nil
}

func (c *Client) ReadPaneRecent(ctx context.Context, paneID string, lines int, format string) (herdr.PaneRead, error) {
	return c.ReadPane(ctx, paneID, lines, format)
}

func (c *Client) ReadPaneVisible(ctx context.Context, paneID string, lines int, format string) (herdr.PaneRead, error) {
	return c.ReadPane(ctx, paneID, 0, format)
}

func (c *Client) ProbePaneVisible(ctx context.Context, paneID string, lines int, format string) ([]byte, error) {
	read, err := c.ReadPaneVisible(ctx, paneID, lines, format)
	return read.Content, err
}

func (c *Client) Prompt(ctx context.Context, paneID, text string) error {
	_, err := c.PromptStarted(ctx, paneID, text)
	return err
}

func (c *Client) PromptStarted(ctx context.Context, paneID, text string) (*bool, error) {
	raw, err := c.terminalCall(ctx, "terminal.send", paneID, map[string]any{"text": text, "force": true})
	if err != nil {
		return nil, err
	}
	var result struct {
		Started *bool `json:"started"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return nil, errors.Join(herdr.ErrDispatchedUnknown, err)
	}
	return result.Started, nil
}

func (c *Client) InterruptTurn(ctx context.Context, paneID string) (string, error) {
	raw, err := c.terminalCall(ctx, "terminal.interrupt", paneID, map[string]any{})
	if err != nil {
		return "", err
	}
	var result struct {
		Outcome string `json:"outcome"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return "", errors.Join(herdr.ErrDispatchedUnknown, err)
	}
	switch result.Outcome {
	case "stopped", "exited", "still_working":
		return result.Outcome, nil
	default:
		return "unknown", nil
	}
}

func uppercaseKey(key string) bool {
	return len(key) == 1 && key[0] >= 'A' && key[0] <= 'Z'
}

func (c *Client) SendKeys(ctx context.Context, paneID string, keys []string) error {
	translated := make([]string, len(keys))
	for i, key := range keys {
		translated[i] = strings.ToLower(key)
		if uppercaseKey(key) {
			translated[i] = "shift+" + translated[i]
		}
		if translated[i] == "escape" {
			translated[i] = "esc"
		}
	}
	_, err := c.terminalCall(ctx, "terminal.keys", paneID, map[string]any{"keys": translated})
	return err
}

func (c *Client) SendLiteralKey(ctx context.Context, paneID, character string) error {
	if uppercaseKey(character) {
		character = "shift+" + strings.ToLower(character)
	}
	if character == " " {
		character = "space"
	}
	_, err := c.terminalCall(ctx, "terminal.keys", paneID, map[string]any{"keys": []string{character}})
	return err
}

func (c *Client) StopPane(ctx context.Context, paneID string) error {
	_, err := c.terminalCall(ctx, "terminal.kill", paneID, map[string]any{})
	return err
}

func (c *Client) IntegrationStatus(context.Context) ([]byte, error) { return []byte("{}"), nil }

func (c *Client) Close() error { return nil }

func (c *Client) CapabilityStatus() herdr.ServerStatus {
	return herdr.ServerStatus{OneStepLaunch: true, Features: map[string]herdr.FeatureEvidence{
		herdr.FeatureWorkspaceRename:     {State: herdr.FeatureSupported, Reason: "Shared layout workspace names available"},
		herdr.FeatureWorkspaceReorder:    {State: herdr.FeatureSupported, Reason: "Shared layout workspace ordering available"},
		herdr.FeatureWorkspaceMoveBlock:  {State: herdr.FeatureSupported, Reason: "Shared layout workspace block ordering available"},
		herdr.FeatureAgentLaunch:         {State: herdr.FeatureSupported, Reason: "Agent launch available"},
		herdr.FeatureTabRename:           {State: herdr.FeatureSupported, Reason: "Shared layout tab names available"},
		herdr.FeatureTabMove:             {State: herdr.FeatureSupported, Reason: "Shared layout tab ordering available"},
		herdr.FeaturePaneRead:            {State: herdr.FeatureSupported, Reason: "Screen reads available"},
		herdr.FeatureManualTerminalInput: {State: herdr.FeatureSupported, Reason: "Single-line text input available"},
		herdr.FeatureInterruptTurn:       {State: herdr.FeatureSupported, Reason: "Stop the current turn"},
		herdr.FeatureSecretInput:         {State: herdr.FeatureSupported, Reason: "Hidden prompt input available"},
	}}
}

func (c *Client) SetCapabilityChangeCallback(func(herdr.ServerStatus)) {}

func (c *Client) RunCapabilityRefresh(ctx context.Context, interval time.Duration) { <-ctx.Done() }

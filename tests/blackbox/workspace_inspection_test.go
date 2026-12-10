package blackbox

import (
	"context"
	"encoding/base64"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// A pane working in the home folder holds the relay's own device store. A
// reader that could open it would copy a controller's secret and pair as that
// controller, so readers may list workspace files but never read their contents.
func TestReadersCannotReadWorkspaceFileContents(t *testing.T) {
	home := t.TempDir()
	scenario := `{"panes":[{"pane_id":"pane-1","terminal_id":"terminal-1","agent":"claude","name":"fixture","agent_status":"working","tab_id":"tab-1","workspace_id":"ws-1","cwd":"` + home + `","foreground_cwd":"` + home + `"}],"tabs":[{"tab_id":"tab-1","workspace_id":"ws-1","label":"fixture","number":1,"cwd":"` + home + `"}]}`
	env := setupHybridEnv(t, relayOptions{scenario: scenario, env: []string{"HOME=" + home, "XDG_CONFIG_HOME=" + filepath.Join(home, ".config")}})
	waitForRegistration(t, env.relayHTTP)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()

	controller, _ := pairPhone(t, ctx, env, phoneAuth{"invitation", "bootstrap", 1, []byte(relayKey)}, "controller")
	controller.awaitMessage(ctx, "push_config")
	controller.sendMessage(ctx, map[string]any{"type": "create_device_invitation", "protocol": 3, "request_id": "invite", "role": "reader", "name": "Fixture reader"})
	result := controller.awaitMessage(ctx, "command_result")
	if result["ok"] != true {
		t.Fatalf("could not create reader invitation: %+v", result)
	}
	invitation := result["data"].(map[string]any)["invitation"].(map[string]any)
	secret, err := base64.RawURLEncoding.DecodeString(invitation["secret"].(string))
	if err != nil {
		t.Fatal(err)
	}
	reader, _ := pairPhone(t, ctx, env, phoneAuth{"invitation", invitation["invitation_id"].(string), uint64(invitation["version"].(float64)), secret}, "reader")
	reader.awaitMessage(ctx, "push_config")
	reader.sendMessage(ctx, map[string]any{"type": "refresh_agents"})
	var target map[string]any
	for target == nil {
		agents := reader.awaitMessage(ctx, "agents")["agents"].([]any)
		if len(agents) != 0 {
			agent := agents[0].(map[string]any)
			target = map[string]any{"pane_id": agent["pane_id"], "terminal_id": agent["terminal_id"], "generation": agent["generation"], "server_session_id": agent["server_session_id"]}
		}
	}

	store := filepath.Join(".config", "herdr-mobile-relay", "device-auth", "devices.json")
	if _, err := os.Stat(filepath.Join(home, store)); err != nil {
		t.Fatalf("the relay's device store is not inside the pane's working directory: %v", err)
	}
	request := func(action, path string) map[string]any {
		reader.sendMessage(ctx, map[string]any{"type": action, "request_id": action, "pane_id": "pane-1", "target": target, "path": path})
		return reader.awaitMatchingMessage(ctx, "the reply to "+action, func(message map[string]any) bool {
			return message["request_id"] == action
		})
	}
	for _, action := range []string{"workspace_file", "workspace_git_diff"} {
		reply := request(action, filepath.ToSlash(store))
		if apiErr, _ := reply["error"].(map[string]any); reply["type"] != "error" || apiErr["code"] != "reader_denied" {
			t.Fatalf("reader %s = %+v, want reader_denied", action, reply)
		}
	}
	if tree := request("workspace_tree", ""); tree["ok"] != true {
		t.Fatalf("reader could not list the workspace: %+v", tree)
	}
}

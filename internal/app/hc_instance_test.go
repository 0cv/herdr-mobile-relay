package app

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/0cv/herdr-mobile-relay/internal/agentroots"
	"github.com/0cv/herdr-mobile-relay/internal/config"
	"github.com/0cv/herdr-mobile-relay/internal/hc"
	"github.com/0cv/herdr-mobile-relay/internal/piintegration"
	"github.com/0cv/herdr-mobile-relay/internal/protocol"
	"github.com/coder/websocket"
)

func hcTestServer(t *testing.T) *Server {
	t.Helper()
	return nativeTestServer(t, "hc")
}

func nativeTestServer(t *testing.T, backend string) *Server {
	t.Helper()
	t.Setenv("HERDR_APP_DEPLOY_ORIGIN", "")
	t.Setenv("HERDR_CLOUDFLARE_PAGES_PROJECT", "")
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("PI_CODING_AGENT_DIR", "")
	t.Setenv(agentroots.PiListEnv, "")
	s := New(&config.Config{
		Backend: backend, Host: "127.0.0.1", SocketPath: filepath.Join(root, backend+".sock"),
		ConfigHome: filepath.Join(root, "config"), CacheDir: filepath.Join(root, "cache"),
		RuntimeDir: filepath.Join(root, "runtime"), ReleaseRoot: filepath.Join(root, "release"),
	}, "1.2.3", strings.Repeat("a", 40), slog.New(slog.NewTextHandler(io.Discard, nil)))
	t.Cleanup(func() {
		s.herdrC.Close()
		if s.conversationB != nil {
			s.conversationB.Close()
		}
	})
	return s
}

func TestHCInstanceDefaults(t *testing.T) {
	t.Setenv("HERDR_RELAY_INSTALLED_SERVICE", "")
	s := hcTestServer(t)
	if _, ok := s.herdrC.(*hc.Client); !ok {
		t.Fatalf("backend: %T", s.herdrC)
	}
	if !s.paneSizeM.Available() {
		t.Fatal("core must support pane size leasing")
	}
	hostname, _ := os.Hostname()
	if hostname == "" {
		hostname = "relay"
	} else if idx := strings.Index(hostname, "."); idx > 0 {
		hostname = hostname[:idx]
	}
	if s.hostname != hostname+" (core)" {
		t.Fatal(s.hostname)
	}
	for _, cap := range s.effectiveCapabilitiesFor(s.herdrC.CapabilityStatus()) {
		if slices.Contains([]string{"self_update", "app_deploy", "pi_integration"}, cap) {
			t.Fatal(cap)
		}
	}
	installPiService(t, s.home, "hc")
	t.Setenv("HERDR_RELAY_INSTALLED_SERVICE", "1")
	capabilities := s.effectiveCapabilitiesFor(s.herdrC.CapabilityStatus())
	if !slices.Contains(capabilities, "pi_integration") || !slices.Contains(capabilities, "self_update") || slices.Contains(capabilities, "app_deploy") {
		t.Fatalf("installed core capabilities: %v", capabilities)
	}
}

func TestForegroundHCStartupLeavesPiIntegrationUntouched(t *testing.T) {
	s := hcTestServer(t)
	dir := filepath.Join(s.home, ".pi", "agent")
	if state := s.piIntegration.Set(true); !state.Enabled {
		t.Fatalf("%+v", state)
	}
	path := filepath.Join(dir, "extensions", "herdr-mobile-relay-commands", "index.ts")
	if err := os.WriteFile(path, []byte("owned original"), 0600); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s.refreshPiIntegration()
	after, err := os.ReadFile(path)
	if err != nil || string(before) != string(after) {
		t.Fatalf("core changed Pi extension: %v", err)
	}
	calls := 0
	s.piIntegration = piintegration.New(nil, func() []string { calls++; return []string{dir} })
	s.refreshPiIntegration()
	if calls != 0 {
		t.Fatal("core invoked Pi refresh")
	}
}

func TestHCRefusesUnavailableUpdateCommands(t *testing.T) {
	t.Setenv("HERDR_RELAY_INSTALLED_SERVICE", "")
	s := hcTestServer(t)
	s.piIntegration = piintegration.New(nil, func() []string { panic("Pi integration invoked") })
	useProductionHandler(t, s)
	conn, client := connectedClient(t, s)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for _, action := range []string{"set_pi_integration", "check_update", "install_update", "deploy_app_update"} {
		message := map[string]any{"type": action, "request_id": action, "protocol": protocol.Version, "enabled": true, "instance": s.piIntegration.Instance()}
		if action == "set_pi_integration" {
			s.handlePiIntegration(ctx, client, inboundFromMap(t, message))
		} else {
			request, _ := json.Marshal(message)
			if err := conn.Write(ctx, websocket.MessageText, request); err != nil {
				t.Fatal(err)
			}
		}
		_, data, err := conn.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var result map[string]any
		if err := json.Unmarshal(data, &result); err != nil {
			t.Fatal(err)
		}
		reason := "TUI relay"
		if action == "set_pi_integration" {
			reason = "does not manage Pi integration"
		}
		if action == "check_update" || action == "install_update" {
			reason = "update manually with install.sh"
		} else if action == "deploy_app_update" {
			reason = s.appDeployM.State().Reason
		}
		if result["type"] != "command_result" || result["action"] != action || result["ok"] != false || result["phase"] != "failed" || !strings.Contains(result["error"].(string), reason) {
			t.Fatalf("%s: %s", action, data)
		}
	}
}

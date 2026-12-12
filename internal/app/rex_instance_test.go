package app

import (
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/0cv/herdr-mobile-relay/internal/protocol"
	"github.com/0cv/herdr-mobile-relay/internal/rex"
)

func TestRexInstanceDefaults(t *testing.T) {
	t.Setenv("HERDR_RELAY_INSTALLED_SERVICE", "")
	s := nativeTestServer(t, "rex")

	if _, ok := s.herdrC.(*rex.Client); !ok {
		t.Fatalf("backend: %T", s.herdrC)
	}
	if !s.poller.EventStatuses() {
		t.Fatal("Rex status reports must reach the phone from the event stream")
	}
	hostname, _ := os.Hostname()
	if hostname == "" {
		hostname = "relay"
	} else if idx := strings.Index(hostname, "."); idx > 0 {
		hostname = hostname[:idx]
	}
	if s.hostname != hostname+" (rex)" {
		t.Fatal(s.hostname)
	}
	unsupported := []string{
		"self_update", "app_deploy", "pi_integration", "worktree_management",
	}
	capabilities := s.effectiveCapabilitiesFor(s.herdrC.CapabilityStatus())
	if !s.herdrC.CapabilityStatus().OneStepLaunch || !slices.Contains(capabilities, "agent_launch") || !slices.Contains(capabilities, "workspace_management") {
		t.Fatalf("missing Rex launch or workspace management: %v", capabilities)
	}
	if !slices.Contains(capabilities, protocol.PaneSizeOptInCapability) {
		t.Fatal("missing Resize Session")
	}
	if !slices.Contains(capabilities, "pane_realtime_delta") || !slices.Contains(capabilities, "manual_terminal_input") {
		t.Fatal("missing manual terminal input")
	}
	for _, want := range []string{"workspace_rename", "workspace_reorder", "workspace_reorder_block", "tab_rename", "tab_reorder", "secret_input", "semantic_input"} {
		if !slices.Contains(capabilities, want) {
			t.Errorf("missing %s", want)
		}
	}
	for _, capability := range capabilities {
		if slices.Contains(unsupported, capability) {
			t.Fatalf("Rex relay advertises %s", capability)
		}
	}
	installPiService(t, s.home, "rex")
	t.Setenv("HERDR_RELAY_INSTALLED_SERVICE", "1")
	if !slices.Contains(s.effectiveCapabilitiesFor(s.herdrC.CapabilityStatus()), "pi_integration") {
		t.Fatal("installed Rex relay missing Pi integration")
	}
}

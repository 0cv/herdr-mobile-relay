package app

import (
	"bufio"
	"os"
	"os/exec"
	"testing"

	"github.com/0cv/herdr-mobile-relay/internal/config"
	"github.com/0cv/herdr-mobile-relay/internal/coordinator"
	"github.com/0cv/herdr-mobile-relay/internal/pibridge"
)

func TestRexPiSessionAndCatalog(t *testing.T) {
	bun, err := exec.LookPath("bun")
	if err != nil {
		t.Skip("Bun required for cross-runtime integration")
	}
	socket := testPiHerdrSocket(t)
	instance, err := pibridge.Instance(socket)
	if err != nil {
		t.Fatal(err)
	}
	directory := pibridge.Directory(instance)
	defer os.RemoveAll(directory)
	const pane = "block:12345678-1234-abcd-abcd-123456789abc"
	cmd := exec.CommandContext(t.Context(), bun, "../../tests/fixtures/pi-bridge-server.mjs", instance, pane, "session", directory)
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() { cmd.Process.Kill(); cmd.Wait() }()
	scan := bufio.NewScanner(out)
	if !scan.Scan() || scan.Text() != "ready" {
		t.Fatal("bridge did not start")
	}

	processes := &fixtureProcesses{pid: cmd.Process.Pid}
	s := &Server{cfg: &config.Config{Backend: "rex", SocketPath: socket}, herdrC: &discoveryBackend{fixtureProcesses: processes}}
	a := &coordinator.AgentState{PaneID: pane, TerminalID: pane, Agent: "pi", Session: "session"}
	s.enrichPiSessions(t.Context(), []*coordinator.AgentState{a})
	if processes.calls != 0 || a.Session != "session" {
		t.Fatal("ignored reported session")
	}
	a.Session = ""
	s.enrichPiSessions(t.Context(), []*coordinator.AgentState{a})
	if a.Session != "session" {
		t.Fatal("bridge session not identified")
	}
	catalog, err := runtimePiCatalog(t.Context(), s.herdrC, socket, pane, a.Session)
	if err != nil || catalog.Metadata["/orchestrate"].Kind != "extension" {
		t.Fatalf("missing runtime command: %v", err)
	}
	processes.calls = 0
	processes.replace = true
	a.Session = ""
	s.enrichPiSessions(t.Context(), []*coordinator.AgentState{a})
	if a.Session != "" {
		t.Fatal("accepted replaced process")
	}
}

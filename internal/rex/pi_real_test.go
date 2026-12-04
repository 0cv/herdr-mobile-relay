package rex

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/0cv/herdr-mobile-relay/internal/pibridge"
)

func TestRealPiBridge(t *testing.T) {
	for _, key := range []string{"HC_TERMINAL_ID", "HC_TERMINAL_SOCKET", "HERDR_PANE_ID", "HERDR_SOCKET_PATH"} {
		t.Setenv(key, "")
	}
	bun, err := exec.LookPath("bun")
	if err != nil {
		t.Skip("Bun required for cross-runtime integration")
	}
	ctx, bin, dir, addr := isolatedRex(t, false)
	module, err := filepath.Abs("../../relay/pi-command-bridge/bridge.mjs")
	if err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(dir, "pi.mjs")
	if err := os.WriteFile(script, []byte(`const { bridgeIdentity, instanceIdentity, normalizeCommands, startBridge } = await import(process.argv[2]);
const { pane, socketPath } = bridgeIdentity(process.env);
if (socketPath !== process.argv[3]) throw Error("unexpected server");
const instance = await instanceIdentity(socketPath);
await startBridge({ instance, pane, session: 'rex-session',
  directory: '/tmp/herdr-pi-' + process.getuid() + '-' + instance.slice(0,16),
  catalog: () => normalizeCommands([{ name: 'rexfixture', source: 'extension',
    sourceInfo: { path: '/fixture.ts', source: 'local', scope: 'project', origin: 'top-level' } }], new Set()) });
setInterval(() => {}, 60000);
`), 0600); err != nil {
		t.Fatal(err)
	}
	socket := strings.TrimPrefix(addr, "unix://")
	instance, err := pibridge.Instance(socket)
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(pibridge.Directory(instance))
	out, err := exec.CommandContext(ctx, bin, "--autostart=false", "-S", addr, "new", "--json", "--shell", "none", "pi", "--", "env", "REX_SERVER="+addr, bun, script, module, socket).CombinedOutput()
	if err != nil {
		t.Fatalf("new: %s: %v", out, err)
	}
	var res struct {
		Windows []struct {
			Blocks []string `json:"block_ids"`
		} `json:"initial_windows"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		t.Fatal(err)
	}
	pane := res.Windows[0].Blocks[0]
	c := New(socket)
	for {
		info, err := c.PaneProcessInfoFresh(ctx, pane)
		if err != nil {
			t.Fatal(err)
		}
		if len(info.ForegroundProcesses) == 1 {
			pid := info.ForegroundProcesses[0].PID
			session, err := pibridge.Identify(ctx, instance, pane, pid)
			if err == nil {
				if session != "rex-session" {
					t.Fatalf("unexpected session %q", session)
				}
				response, err := pibridge.Query(ctx, pibridge.Identity{Instance: instance, Pane: pane, Session: session, PID: pid})
				if err != nil || response.Status != "available" || len(response.Commands) != 1 || response.Commands[0].Command.Command != "/rexfixture" {
					t.Fatalf("catalog status %q: %v", response.Status, err)
				}
				return
			}
		}
		time.Sleep(30 * time.Millisecond)
	}
}

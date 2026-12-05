package agentsession

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestMoreAgentPayloads(t *testing.T) {
	for _, tc := range []struct{ agent, data, want string }{
		{"cursor", `{"hook_event_name":"sessionStart","session_id":"s"}`, "s"},
		{"cursor", `{"conversation_id":"c"}`, "c"},
		{"cursor", `{"hookEventName":"sessionStart","conversationId":"c"}`, "c"},
		{"cursor", `{"hook_event_name":"stop","session_id":"s"}`, ""},
		{"cursor", `{"session_id":4}`, ""},
		{"omp", `{"session_id":"/sessions/s.jsonl"}`, "/sessions/s.jsonl"},
		{"omp", `{"session_id":null}`, ""},
		{"qoder", `{"session_id":"s","hook_event_name":"SessionStart","source":"startup"}`, "s"},
		{"qoder", `{"session_id":"s","hook_event_name":"SessionStart","source":"resume"}`, "s"},
		{"qoder", `{"session_id":"s","hook_event_name":"SessionStart","agent_id":"sub"}`, ""},
		{"qoder", `{"session_id":"s","hook_event_name":"SessionStart","agent_id":null}`, ""},
		{"qoder", `{"session_id":"s","hook_event_name":"Stop"}`, ""},
		{"qoder", `{"session_id":3,"hook_event_name":"SessionStart"}`, ""},
		{"qoder", `{`, ""},
	} {
		if got := session(tc.agent, []byte(tc.data), func(string) string { return "" }); got != tc.want {
			t.Fatalf("%s: %q", tc.data, got)
		}
	}
}

func TestOmpExtensionLifecycle(t *testing.T) {
	home := t.TempDir()
	var out bytes.Buffer
	run := func(op, binary string) {
		t.Helper()
		if err := manageOmpExtension(home, binary, op, &out); err != nil {
			t.Fatal(err)
		}
	}
	run("install", "/relay")
	if _, err := os.Stat(filepath.Join(home, ".omp")); !os.IsNotExist(err) {
		t.Fatal("created absent config")
	}
	dir := filepath.Join(home, ".omp", "agent", "extensions")
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	herdr := filepath.Join(dir, "herdr-omp-agent-state.ts")
	if err := os.WriteFile(herdr, []byte("preserve"), 0600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "herdr-mobile-relay-session.ts")
	binary := "/relay's \"binary\""
	run("install", binary)
	data := fileBytes(t, path)
	for _, want := range []string{string(raw(binary)), "session_start", "session_switch", "ctx.hasUI", "process.env.OMPCODE", "process.env.HC_TERMINAL_SOCKET", "process.env.REX_BLOCK", "getSessionFile() || ctx.sessionManager.getSessionId()", "child.on(\"error\"", "child.stdin.on(\"error\"", "catch {}", "JSON.stringify({ session_id })"} {
		if !strings.Contains(string(data), want) {
			t.Fatalf("missing %s", want)
		}
	}
	run("install", binary)
	if !bytes.Equal(data, fileBytes(t, path)) {
		t.Fatal("not idempotent")
	}
	newBinary := filepath.Join(home, "new")
	if err := os.WriteFile(newBinary, nil, 0700); err != nil {
		t.Fatal(err)
	}
	run("install", newBinary)
	if bytes.Equal(data, fileBytes(t, path)) {
		t.Fatal("not updated")
	}
	out.Reset()
	run("status", newBinary)
	if out.String() != "omp: installed\n" {
		t.Fatal(out.String())
	}
	run("uninstall", "")
	run("uninstall", "")
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatal("not removed")
	}
	if string(fileBytes(t, herdr)) != "preserve" {
		t.Fatal("Herdr changed")
	}
}

func TestOmpExtensionNode(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node unavailable")
	}
	dir := t.TempDir()
	stub := filepath.Join(dir, "relay stub")
	if err := os.WriteFile(stub, []byte("#!"+node+"\nconst fs = require('node:fs'); if (process.argv.slice(2).join(' ') !== 'agent-session omp') process.exit(1); fs.appendFileSync(process.env.RECORD, fs.readFileSync(0, 'utf8') + '\\n');\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "extension.mjs"), ompExtension(stub), 0600); err != nil {
		t.Fatal(err)
	}
	script := `import test from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import extension from './extension.mjs';
const handlers = {};
extension({ on: (event, handler) => { handlers[event] = handler; } });
const ctx = { hasUI: true, sessionManager: { getSessionFile: () => '/sessions/omp.jsonl', getSessionId: () => 'id' } };
const payloads = () => { try { return readFileSync(process.env.RECORD, 'utf8').trim().split('\n').map(JSON.parse); } catch { return []; } };
const until = async count => { for (let i = 0; i < 100 && payloads().length < count; i++) await new Promise(resolve => setTimeout(resolve, 50)); return payloads(); };
test('reports the session only in a Herdr core or Rex terminal', async () => {
  delete process.env.HC_TERMINAL_SOCKET;
  delete process.env.REX_BLOCK;
  delete process.env.OMPCODE;
  handlers.session_start(undefined, ctx);
  process.env.REX_BLOCK = 'block:rex';
  handlers.session_start(undefined, ctx);
  assert.deepEqual(await until(1), [{ session_id: '/sessions/omp.jsonl' }]);
  delete process.env.REX_BLOCK;
  process.env.HC_TERMINAL_SOCKET = 'fake';
  handlers.session_switch(undefined, ctx);
  assert.equal((await until(2)).length, 2);
});
`
	testPath := filepath.Join(dir, "extension.test.mjs")
	if err := os.WriteFile(testPath, []byte(script), 0600); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(node, "--test", testPath)
	cmd.Env = append(os.Environ(), "RECORD="+filepath.Join(dir, "payloads"))
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, output)
	}
}

package agentsession

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func fixture(t *testing.T, home, agent, data string) string {
	t.Helper()
	name := "hooks.json"
	if agent == "claude" || agent == "qoder" {
		name = "settings.json"
	}
	dir := filepath.Join(home, "."+agent)
	if agent == "agy" {
		dir = filepath.Join(home, ".gemini", "config")
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, []byte(data), 0640); err != nil {
		t.Fatal(err)
	}
	return path
}

func fileBytes(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestHooksLifecycle(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, agent := range []string{"claude", "codex", "cursor", "qoder", "agy"} {
		t.Run(agent, func(t *testing.T) {
			matcher := ""
			if agent == "claude" {
				matcher = `"matcher":"^(startup|resume|clear|compact|fork)$",`
			}
			original := `{"z":1,"hooks":{"Stop":[],"SessionStart":[{` + matcher + `"hooks":[{"command":"bash '/home/test/.` + agent + `/herdr-agent-state.sh' session && echo ready > /dev/null < /dev/null","timeout":10,"type":"command"}]}]},"a":{"z":2,"a":1}}`
			if agent == "cursor" {
				original = `{"version":1,"z":1,"hooks":{"Stop":[],"sessionStart":[{"command":"herdr-agent-state.sh"}]},"a":2}`
			}
			if agent == "agy" {
				original = `{"z":{"Stop":[]},"hooks":{"enabled":false},"a":{"SessionStart":[{"command":"keep"}]}}`
			}
			path := fixture(t, home, agent, original)
			run := func(op, binary string) string {
				t.Helper()
				var out bytes.Buffer
				binary = filepath.Join(home, filepath.Base(binary))
				if err := os.WriteFile(binary, nil, 0700); err != nil {
					t.Fatal(err)
				}
				if err := manageHooks(home, binary, []string{t.TempDir()}, op, &out); err != nil {
					t.Fatal(err)
				}
				state := "installed"
				if op == "uninstall" {
					state = "not installed"
				}
				lines := 7
				if op == "install" {
					lines++
				}
				if op == "install" && strings.Contains(out.String(), "codex: installed\n") {
					lines++
					if !strings.HasSuffix(out.String(), "codex: start Codex with --no-daemon in herdr.app and Rex terminals; its Conversation appears after the first prompt\n") {
						t.Fatalf("missing Codex guidance: %q", out.String())
					}
				}
				if !strings.Contains(out.String(), agent+": "+state+"\n") || strings.Count(out.String(), "\n") != lines {
					t.Fatalf("feedback: %q", out.String())
				}
				return out.String()
			}
			run("install", "/old relay")
			first := fileBytes(t, path)
			if agent == "qoder" && bytes.Contains(first, []byte("matcher")) {
				t.Fatal("Qoder hook must not restrict session sources")
			}
			if agent != "cursor" && agent != "agy" && !bytes.Contains(first, []byte("&& echo ready > /dev/null < /dev/null")) {
				t.Fatalf("Herdr command rewritten: %s", first)
			}
			run("install", "/old relay")
			if !bytes.Equal(first, fileBytes(t, path)) {
				t.Fatal("install is not idempotent")
			}
			run("install", "/new relay's binary")
			data := fileBytes(t, path)
			if strings.Count(string(data), "agent-session "+agent) != 1 || bytes.Contains(data, []byte("/old relay")) {
				t.Fatalf("replacement: %s", data)
			}
			if !strings.Contains(run("status", "/new relay's binary"), agent+": installed\n") {
				t.Fatal("status")
			}
			info, err := os.Stat(path)
			if err != nil || info.Mode().Perm() != 0640 {
				t.Fatal("permissions changed", err)
			}
			run("uninstall", "unused")
			var expected bytes.Buffer
			if err := json.Indent(&expected, []byte(original), "", "  "); err != nil {
				t.Fatal(err)
			}
			expected.WriteByte('\n')
			if !bytes.Equal(fileBytes(t, path), expected.Bytes()) {
				t.Fatalf("original order/content not restored: %s", fileBytes(t, path))
			}
			before := fileBytes(t, path)
			run("uninstall", "unused")
			if !bytes.Equal(before, fileBytes(t, path)) {
				t.Fatal("uninstall changed unrelated content")
			}
		})
	}
}

func TestHooksInstallPreservesSymlinks(t *testing.T) {
	for _, tc := range []struct{ path, want string }{
		{".claude/settings.json", "agent-session claude"},
		{".config/opencode/cli.json", opencodePluginName},
		{".config/opencode/herdr-mobile-relay-session/tui.js", `["agent-session", "opencode"]`},
		{".omp/agent/extensions/herdr-mobile-relay-session.ts", `["agent-session", "omp"]`},
	} {
		t.Run(tc.path, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			binary := filepath.Join(home, "relay")
			if err := os.WriteFile(binary, nil, 0700); err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(home, tc.path)
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			target := filepath.Join(t.TempDir(), filepath.Base(path))
			if err := os.WriteFile(target, []byte("{}"), 0600); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(target, path); err != nil {
				t.Fatal(err)
			}
			var out bytes.Buffer
			if err := manageHooks(home, binary, nil, "install", &out); err != nil {
				t.Fatal(err)
			}
			if got, err := os.Readlink(path); err != nil || got != target {
				t.Fatalf("hook install changed symlink %s: %q, %v", path, got, err)
			}
			if data := fileBytes(t, target); !bytes.Contains(data, []byte(tc.want)) {
				t.Fatalf("no hook written to %s: %s", target, data)
			}
		})
	}
}

func TestHooksAbsentAndMalformed(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	var out bytes.Buffer
	if err := Hooks("status", &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "claude: config absent\ncodex: config absent\ncursor: config absent\nqoder: config absent\nagy: config absent\nopencode: config absent\nomp: config absent\n" {
		t.Fatal(out.String())
	}
	binary := filepath.Join(home, "relay")
	if err := os.WriteFile(binary, nil, 0700); err != nil {
		t.Fatal(err)
	}
	if err := manageHooks(home, binary, []string{t.TempDir()}, "install", &out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, ".claude")); !os.IsNotExist(err) {
		t.Fatal("created absent directory")
	}
	claude := fixture(t, home, "claude", `{"z":1}`)
	codex := fixture(t, home, "codex", `{"hooks":`)
	if err := manageHooks(home, binary, []string{t.TempDir()}, "install", &out); err == nil || !strings.Contains(err.Error(), "refusing") {
		t.Fatal(err)
	}
	if string(fileBytes(t, claude)) != `{"z":1}` || string(fileBytes(t, codex)) != `{"hooks":` {
		t.Fatal("malformed configuration caused a write")
	}
}

func TestAgyHooksConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	binary := filepath.Join(home, "relay")
	if err := os.WriteFile(binary, nil, 0700); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := manageHooks(home, binary, nil, "install", &out); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "agy: config absent\n") {
		t.Fatal(out.String())
	}
	dir := filepath.Join(home, ".gemini", "config")
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("created absent config", err)
	}
	if err := os.MkdirAll(dir, 0700); err != nil {
		t.Fatal(err)
	}
	if err := manageHooks(home, binary, nil, "install", &out); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "hooks.json")
	root, err := parseObject(fileBytes(t, path))
	want := raw(object{{"SessionStart", raw([]hookCommand{{"command", "'" + binary + "' agent-session agy", 5}})}})
	var compact bytes.Buffer
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Compact(&compact, root.get("herdr-mobile-relay")); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(compact.Bytes(), want) {
		t.Fatalf("entry: %s", compact.Bytes())
	}
	for _, malformed := range []string{"{", "null", `{"a":{},"a":{}}`} {
		if err := os.WriteFile(path, []byte(malformed), 0600); err != nil {
			t.Fatal(err)
		}
		for _, op := range []string{"install", "uninstall", "status"} {
			if err := manageHooks(home, binary, nil, op, &out); err == nil {
				t.Fatalf("%s accepted %s", op, malformed)
			}
			if string(fileBytes(t, path)) != malformed {
				t.Fatal("malformed file changed")
			}
		}
	}
}

func TestHooksEmptyAndShared(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	for _, original := range []string{`{}`, `{"hooks":{"Stop":[]}}`, `{"hooks":{},"a":1}`, `{"hooks":{"SessionStart":[]}}`, `{"hooks":{"SessionStart":null}}`} {
		installed, _, err := editHooks([]byte(original), hookAgentNamed("codex"), "/relay", true)
		if err != nil {
			t.Fatal(err)
		}
		removed, paths, err := editHooks(installed, hookAgentNamed("codex"), "", false)
		if err != nil || len(paths) != 1 || paths[0] != "/relay" {
			t.Fatal(paths, err)
		}
		if bytes.Contains(removed, []byte("SessionStart")) {
			t.Fatal(string(removed))
		}
	}
	original := `{"hooks":{"SessionStart":[{"matcher":"x","hooks":[{"type":"command","command":"'/old' agent-session codex"},{"type":"command","command":"echo keep"}]}]}}`
	removed, paths, err := editHooks([]byte(original), hookAgentNamed("codex"), "", false)
	if err != nil || len(paths) != 1 || paths[0] != "/old" || !bytes.Contains(removed, []byte("echo keep")) || !bytes.Contains(removed, []byte(`"matcher": "x"`)) {
		t.Fatalf("%s %v", removed, err)
	}
	for _, bad := range []string{`null`, `{} {}`, `{"hooks":null}`, `{"hooks":{"SessionStart":{}}}`, `{"a":1,"a":2}`} {
		if _, _, err := editHooks([]byte(bad), hookAgentNamed("codex"), "/relay", true); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
}

func TestHooksTemporaryBinary(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	root := t.TempDir()
	temp := filepath.Join(root, "tmp")
	if err := os.Mkdir(temp, 0700); err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(temp, "relay")
	if err := os.WriteFile(binary, nil, 0700); err != nil {
		t.Fatal(err)
	}
	binaryLink := filepath.Join(root, "relay-link")
	tempLink := filepath.Join(root, "tmp-link")
	for link, target := range map[string]string{binaryLink: binary, tempLink: temp} {
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
	}
	claude := fixture(t, home, "claude", `{}`)
	codex := fixture(t, home, "codex", `{}`)
	for _, executable := range []string{binary, binaryLink} {
		for _, dir := range []string{temp, tempLink} {
			var out bytes.Buffer
			err := manageHooks(home, executable, []string{dir}, "install", &out)
			if err == nil || !strings.Contains(err.Error(), "is a temporary go run build; run install from an installed or built herdr-mobile-relay binary") {
				t.Fatalf("unexpected error: %v", err)
			}
			if out.Len() != 0 || string(fileBytes(t, claude)) != `{}` || string(fileBytes(t, codex)) != `{}` {
				t.Fatal("temporary binary caused a write")
			}
			for _, operation := range []string{"status", "uninstall"} {
				if err := manageHooks(home, executable, []string{dir}, operation, &out); err != nil {
					t.Fatal(err)
				}
			}
		}
	}
	outside := temp + "-relay"
	if err := os.WriteFile(outside, nil, 0700); err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err := manageHooks(home, outside, []string{tempLink}, "install", &out); err != nil {
		t.Fatalf("binary outside temporary directory rejected: %v", err)
	}
}

func TestHooksBuildCacheBinary(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	root := t.TempDir()
	cache := filepath.Join(root, "go-build")
	binary := filepath.Join(cache, "a0", "hash-d", "herdr-mobile-relay")
	if err := os.MkdirAll(filepath.Dir(binary), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binary, nil, 0700); err != nil {
		t.Fatal(err)
	}
	claude := fixture(t, home, "claude", "{}")
	codex := fixture(t, home, "codex", "{}")
	var out bytes.Buffer
	err := manageHooks(home, binary, []string{filepath.Join(root, "missing"), t.TempDir(), cache}, "install", &out)
	if err == nil || !strings.Contains(err.Error(), "is a temporary go run build; run install from an installed or built herdr-mobile-relay binary") {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Len() != 0 || string(fileBytes(t, claude)) != "{}" || string(fileBytes(t, codex)) != "{}" {
		t.Fatal("build-cache binary caused a write")
	}
}

func TestHooksStatusNotInstalled(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	fixture(t, home, "claude", `{}`)
	fixture(t, home, "codex", `{}`)
	var out bytes.Buffer
	if err := Hooks("status", &out); err != nil {
		t.Fatal(err)
	}
	if out.String() != "claude: not installed\ncodex: not installed\ncursor: config absent\nqoder: config absent\nagy: config absent\nopencode: config absent\nomp: config absent\n" {
		t.Fatal(out.String())
	}
}

func TestHooksStatusBinary(t *testing.T) {
	for _, agent := range []struct{ name, dir, file string }{
		{"claude", ".claude", "settings.json"},
		{"codex", ".codex", "hooks.json"},
		{"cursor", ".cursor", "hooks.json"},
		{"qoder", ".qoder", "settings.json"},
		{"agy", ".gemini/config", "hooks.json"},
		{"opencode", ".config/opencode", "herdr-mobile-relay-session/tui.js"},
		{"omp", ".omp/agent", "extensions/herdr-mobile-relay-session.ts"},
	} {
		t.Run(agent.name, func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			dir := filepath.Join(home, agent.dir)
			if err := os.MkdirAll(dir, 0700); err != nil {
				t.Fatal(err)
			}
			release := filepath.Join(home, "releases", "test")
			if err := os.MkdirAll(release, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(release, filepath.Join(home, "current")); err != nil {
				t.Fatal(err)
			}
			current := filepath.Join(home, "current", `relay's "binary"`)
			old := filepath.Join(home, `old's "relay", build`)
			hint := "; run " + quoteHookBinary(current) + " agent-hooks install"
			for _, tc := range []struct{ name, path, remove, want string }{
				{"current", current, "", "installed"},
				{"different", old, "", "installed, but calls a different build: " + old + hint},
				{"missing", old, old, "installed, but calls " + old + ", which no longer exists" + hint},
				{"dangling current", current, release, "installed, but calls " + current + ", which no longer exists; reinstall or update the relay release first"},
			} {
				t.Run(tc.name, func(t *testing.T) {
					if err := os.WriteFile(tc.path, nil, 0700); err != nil {
						t.Fatal(err)
					}
					var out bytes.Buffer
					if err := manageHooks(home, tc.path, nil, "install", &out); err != nil {
						t.Fatal(err)
					}
					if tc.remove != "" {
						if err := os.RemoveAll(tc.remove); err != nil {
							t.Fatal(err)
						}
					}
					path := filepath.Join(dir, agent.file)
					before := fileBytes(t, path)
					out.Reset()
					if err := manageHooks(home, current, nil, "status", &out); err != nil {
						t.Fatal(err)
					}
					if !strings.Contains(out.String(), agent.name+": "+tc.want+"\n") {
						t.Fatalf("want %q in status:\n%s", tc.want, &out)
					}
					if !bytes.Equal(fileBytes(t, path), before) {
						t.Fatal("status changed hook")
					}
				})
			}
		})
	}
}

func TestScriptHooksReportRexSession(t *testing.T) {
	node, err := exec.LookPath("node")
	if err != nil {
		t.Skip("node unavailable")
	}
	for _, tc := range []struct {
		agent    string
		template func(string) []byte
		invoke   string
	}{
		{"opencode", opencodePlugin, `hook.setup({
			ui: {router: {current: () => ({type: 'session', sessionID: 'test'})}},
			data: {session: {get: () => ({})}}
		})?.();`},
		{"omp", ompExtension, `hook({on(event, handler) {
			if (event === 'session_start') handler({}, {
				hasUI: true, sessionManager: {getSessionFile: () => 'test'}
			});
		}});`},
	} {
		t.Run(tc.agent, func(t *testing.T) {
			home := t.TempDir()
			stub := filepath.Join(home, "relay")
			if err := os.WriteFile(stub, []byte(`#!/bin/sh
{ printf '%s\n' "$*"; /bin/cat; } > "$RECORD"
`), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(home, "hook.mjs"), tc.template(stub), 0600); err != nil {
				t.Fatal(err)
			}
			record := filepath.Join(home, "report")
			cmd := exec.CommandContext(t.Context(), node, "--input-type=module", "-e", "import hook from './hook.mjs';\n"+tc.invoke)
			cmd.Dir = home
			cmd.Env = []string{"HOME=" + home, "RECORD=" + record, "REX_BLOCK=block:11111111-2222-4333-8444-555555555555"}
			if output, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("%v\n%s", err, output)
			}
			want := "agent-session " + tc.agent + "\n" + `{"session_id":"test"}`
			if got := string(fileBytes(t, record)); got != want {
				t.Fatalf("report = %q, want %q", got, want)
			}
		})
	}
}

func hookAgentNamed(name string) hookAgent {
	for _, agent := range hookAgents {
		if agent.name == name {
			return agent
		}
	}
	panic("unknown hook agent " + name)
}

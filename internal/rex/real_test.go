package rex

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/0cv/herdr-mobile-relay/internal/question"
)

func isolatedRex(t *testing.T, restore bool) (context.Context, string, string, string) {
	t.Helper()
	if testing.Short() {
		t.Skip("isolated Rex integration")
	}
	bin := os.Getenv("REX_BIN")
	if bin == "" {
		bin = "/Applications/Rex.app/Contents/Helpers/Rex Server.rex/Contents/MacOS/rex"
		if _, err := os.Stat(bin); os.IsNotExist(err) {
			var e error
			bin, e = exec.LookPath("rex")
			if e != nil {
				t.Skip("Rex not installed")
			}
		}
	}
	dir, err := os.MkdirTemp("/tmp", "rexdev-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	t.Setenv("HOME", dir)
	config := filepath.Join(dir, "init.lua")
	if err := os.WriteFile(config, nil, 0600); err != nil {
		t.Fatal(err)
	}
	socket := filepath.Join(dir, "s.sock")
	addr := "unix://" + socket
	ctx, cancel := context.WithTimeout(t.Context(), 30*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, bin, "server", "run", "--listen", addr, "--state-dir", filepath.Join(dir, "state"), "--restore="+strconv.FormatBool(restore), "--config", config)
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cmd.Process.Signal(os.Interrupt); cmd.Wait() })
	for {
		if _, err := os.Stat(socket); err == nil {
			break
		}
		if ctx.Err() != nil {
			t.Fatal(ctx.Err())
		}
		time.Sleep(10 * time.Millisecond)
	}
	return ctx, bin, dir, addr
}

func TestRealClaudeGaps(t *testing.T) {
	for _, tc := range []struct {
		name string
		kind question.AttentionKind
	}{
		{"claude-plan-multi-question", question.AttentionQuestion},
		{"claude-single-approval", question.AttentionApproval},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx, bin, dir, addr := isolatedRex(t, false)
			fixture, err := os.ReadFile(filepath.Join("../question/testdata/attention", tc.name+".ansi"))
			if err != nil {
				t.Fatal(err)
			}
			want, ok := question.ClassifyLive(string(fixture), "claude")
			if !ok || want.Kind != tc.kind {
				t.Fatalf("fixture classification: %+v", want)
			}
			interaction := question.Parse(string(fixture), "claude")
			gaps := regexp.MustCompile(" +").ReplaceAllStringFunc(string(fixture), func(s string) string {
				return "\x1b[" + strconv.Itoa(len(s)) + "C"
			})
			path := filepath.Join(dir, "dialog")
			if err := os.WriteFile(path, []byte(gaps), 0600); err != nil {
				t.Fatal(err)
			}
			out, err := exec.CommandContext(ctx, bin, "--autostart=false", "-S", addr, "new", "--json", "--shell", "none", "dialog", "--", "sh", "-c", `read -r line; cat "$1"; exec cat >/dev/null`, "sh", path).CombinedOutput()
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
			c := New(strings.TrimPrefix(addr, "unix://"))
			m := NewPaneSizer(c)
			defer m.Shutdown(ctx)
			if _, _, err := m.Acquire(ctx, "phone", pane, 180, 50); err != nil {
				t.Fatal(err)
			}
			if err := c.SendKeys(ctx, pane, []string{"Enter"}); err != nil {
				t.Fatal(err)
			}
			for _, visible := range []bool{false, true} {
				read := c.ReadPane
				if visible {
					read = c.ReadPaneVisible
				}
				for {
					screen, err := read(ctx, pane, 80, "ansi")
					if err != nil {
						t.Fatal(err)
					}
					if bytes.Contains(screen.Content, []byte("cancel")) || bytes.Contains(screen.Content, []byte("amend")) {
						got, ok := question.ClassifyLive(string(screen.Content), "claude")
						if cursorForward.Match(screen.Content) || !ok || !reflect.DeepEqual(got, want) || !reflect.DeepEqual(question.Parse(string(screen.Content), "claude"), interaction) {
							t.Fatalf("visible=%t: got %+v, want %+v\n%s", visible, got, want, screen.Content)
						}
						break
					}
					time.Sleep(10 * time.Millisecond)
				}
			}
		})
	}
}

func TestRealScreenAndInput(t *testing.T) {
	ctx, bin, dir, addr := isolatedRex(t, false)
	socket := strings.TrimPrefix(addr, "unix://")
	fixture, err := filepath.Abs("../question/testdata/attention/codex-single-question.ansi")
	if err != nil {
		t.Fatal(err)
	}
	want := []byte("\x1b[200~text\x1b[201~+\r\x1b\t\x7f\x1b[A\x1b[B\x1b[D\x1b[C\x1b[5~\x1b[6~\x1b[H\x1b[F\x03\x1b[ZA1\x1b[200~one\ntwo\x1b[201~\r")
	capture := filepath.Join(dir, "bytes")
	out, err := exec.CommandContext(ctx, bin, "--autostart=false", "-S", addr, "new", "--json", "--shell", "none", "screen", "--", "sh", "-c", `cat "$1"; stty raw -echo; printf '\033[?2004h'; dd bs=1 count="$3" of="$2" 2>/dev/null; printf '\033[2J\033[HSCREEN'; exec cat >/dev/null`, "sh", fixture, capture, strconv.Itoa(len(want))).CombinedOutput()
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
		if _, err := os.Stat(capture); err == nil {
			break
		}
		if ctx.Err() != nil {
			t.Fatal(ctx.Err())
		}
		time.Sleep(10 * time.Millisecond)
	}
	screen, err := c.ReadPane(ctx, pane, 300, "ansi")
	if err != nil || question.Parse(string(screen.Content), "codex") == nil {
		t.Fatalf("dialog not recognized: %s, %v", screen.Content, err)
	}
	if err := c.SendText(ctx, pane, "text"); err != nil {
		t.Fatal(err)
	}
	if err := c.SendLiteralKey(ctx, pane, "+"); err != nil {
		t.Fatal(err)
	}
	keys := []string{"Enter", "Escape", "Tab", "Backspace", "Up", "Down", "Left", "Right", "PageUp", "PageDown", "Home", "End", "ctrl+c", "shift+tab", "A", "1"}
	if err := c.SendKeys(ctx, pane, keys); err != nil {
		t.Fatal(err)
	}
	if err := c.Prompt(ctx, pane, "one\ntwo"); err != nil {
		t.Fatal(err)
	}
	for {
		got, err := os.ReadFile(capture)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Equal(got, want) {
			visible, err := c.ProbePaneVisible(ctx, pane, 100, "text")
			if err != nil {
				t.Fatal(err)
			}
			if strings.TrimSpace(string(visible)) == "SCREEN" {
				return
			}
			if strings.Contains(string(visible), "SCREEN") {
				t.Fatalf("history leaked into cleared screen: %q", visible)
			}
		}
		if len(got) >= len(want) && !bytes.Equal(got, want) || ctx.Err() != nil {
			t.Fatalf("input = %q, want %q", got, want)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

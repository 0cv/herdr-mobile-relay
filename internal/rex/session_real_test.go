package rex

import (
	"crypto/sha256"
	"encoding/base64"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestResumeReporter(t *testing.T) {
	if filepath.Base(os.Args[0]) != "claude" {
		t.Skip("terminal subprocess")
	}
	args := []string{"claude", "--resume", "resume-fixture"}
	for i, a := range args {
		args[i] = base64.StdEncoding.EncodeToString([]byte(a))
	}
	body := fmt.Sprintf("pid=%d:time=%d:argv=%s", os.Getpid(), time.Now().Unix(), strings.Join(args, ","))
	fmt.Printf("\033]7577;%s:mac=%x\033\\", body, sha256.Sum256([]byte(body+":"+os.Getenv("OSC7577_TOKEN"))))
	dir := filepath.Dir(os.Args[0])
	for {
		if _, err := os.Stat(filepath.Join(dir, "report-now")); err == nil {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestConversationHook$")
	cmd.Env = append(os.Environ(), "HOME="+dir, "HC_TERMINAL_ID=", "CURSOR_VERSION=", "REX_SERVER=unix://"+filepath.Join(dir, "s.sock"))
	cmd.Stdin = strings.NewReader(`{"session_id":"hook-fixture","hook_event_name":"SessionStart"}`)
	if err := cmd.Run(); err != nil {
		t.Fatal(err)
	}
	time.Sleep(time.Minute)
}

func TestRealConversation(t *testing.T) {
	// Rex only gives terminals an OSC 7577 token when saving sessions is enabled.
	ctx, bin, dir, addr := isolatedRex(t, true)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	program := filepath.Join(dir, "claude")
	if err := os.Link(exe, program); err != nil {
		t.Fatal(err)
	}
	out, err := exec.CommandContext(ctx, bin, "--autostart=false", "-S", addr, "new", "--json", "--shell", "none", "conversation", "--", program, "-test.run=^TestResumeReporter$").CombinedOutput()
	if err != nil {
		t.Fatalf("new: %s: %v", out, err)
	}
	c := New(strings.TrimPrefix(addr, "unix://"))
	for _, want := range []string{"resume-fixture", "hook-fixture"} {
		for {
			panes, err := c.PaneList(ctx)
			if err != nil {
				t.Fatalf("waiting for %s: %v", want, err)
			}
			if len(panes) == 1 && panes[0].Session.Value == want {
				t.Logf("pane session: %s", want)
				break
			}
			time.Sleep(30 * time.Millisecond)
		}
		if want == "resume-fixture" {
			if err := os.WriteFile(filepath.Join(dir, "report-now"), nil, 0600); err != nil {
				t.Fatal(err)
			}
		}
	}
}

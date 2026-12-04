package rex

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type realLayoutSession struct {
	ID      string `json:"session_id"`
	Windows []struct {
		ID     string   `json:"window_id"`
		Blocks []string `json:"block_ids"`
	} `json:"initial_windows"`
}

func newLayoutSession(t *testing.T, ctx context.Context, bin, addr, label string, cmd ...string) realLayoutSession {
	t.Helper()
	args := []string{"--autostart=false", "-S", addr, "new", "--json", "--shell", "none", label, "--"}
	out, err := exec.CommandContext(ctx, bin, append(args, cmd...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("new: %s: %v", out, err)
	}
	var s realLayoutSession
	if err := json.Unmarshal(out, &s); err != nil || s.ID == "" || len(s.Windows) != 1 {
		t.Fatalf("new response: %s: %v", out, err)
	}
	return s
}

func TestRealLayout(t *testing.T) {
	ctx, bin, _, addr := isolatedRex(t, false)
	a := newLayoutSession(t, ctx, bin, addr, "first", "cat")
	b := newLayoutSession(t, ctx, bin, addr, "second", "cat")
	c := New(strings.TrimPrefix(addr, "unix://"))
	conn, _, _, err := c.connect(ctx, "session")
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	var window struct {
		ID string `json:"window_id"`
	}
	_, err = conn.Call(ctx, "session.new_window", map[string]any{"session_id": a.ID, "layout": map[string]any{"block": map[string]any{"flavor": TerminalCreator + ".shell"}}}, &window)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.WorkspaceRename(ctx, a.ID, "backend"); err != nil {
		t.Fatal(err)
	}
	if err := c.TabRename(ctx, window.ID, "reviewer"); err != nil {
		t.Fatal(err)
	}
	if err := c.TabMove(ctx, window.ID, 0); err != nil {
		t.Fatal(err)
	}
	if err := c.WorkspaceMove(ctx, b.ID, 0); err != nil {
		t.Fatal(err)
	}
	spaces, err := c.WorkspaceList(ctx)
	if err != nil || len(spaces) != 2 || spaces[0].ID != b.ID || spaces[1].Label != "backend" {
		t.Fatalf("spaces: %v %v", spaces, err)
	}
	tabs, err := c.TabList(ctx)
	if err != nil || len(tabs) != 3 || tabs[1].ID != window.ID || tabs[1].Label != "reviewer" {
		t.Fatalf("tabs: %v %v", tabs, err)
	}
}

func TestRealSecret(t *testing.T) {
	ctx, bin, dir, addr := isolatedRex(t, false)
	ready := filepath.Join(dir, "ready")
	result := filepath.Join(dir, "result")
	s := newLayoutSession(t, ctx, bin, addr, "hidden", "sh", "-c", `stty -echo && touch "$1" && read -r s && printf 'got:%s' "$s" > "$2"; exec cat`, "sh", ready, result)
	for {
		if _, err := os.Stat(ready); err == nil {
			break
		}
		if ctx.Err() != nil {
			t.Fatal(ctx.Err())
		}
		time.Sleep(10 * time.Millisecond)
	}
	if err := New(strings.TrimPrefix(addr, "unix://")).SendSecret(ctx, s.Windows[0].Blocks[0], "private text"); err != nil {
		t.Fatal(err)
	}
	for {
		if data, _ := os.ReadFile(result); string(data) == "got:private text" {
			break
		}
		if ctx.Err() != nil {
			t.Fatal(ctx.Err())
		}
		time.Sleep(10 * time.Millisecond)
	}
}

package rex

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRealResizeSession(t *testing.T) {
	ctx, bin, dir, addr := isolatedRex(t, false)
	socket := strings.TrimPrefix(addr, "unix://")
	log := filepath.Join(dir, "sizes")
	out, err := exec.CommandContext(ctx, bin, "--autostart=false", "-S", addr, "new", "--json", "--shell", "none", "resize", "--", "sh", "-c", `trap 'stty size >> "$1"' WINCH; echo ready >> "$1"; while :; do sleep 0.05; done`, "sh", log).CombinedOutput()
	if err != nil {
		t.Fatalf("new: %s: %v", out, err)
	}
	var res struct {
		Session string `json:"session_id"`
		Windows []struct {
			Blocks []string `json:"block_ids"`
		} `json:"initial_windows"`
	}
	if err := json.Unmarshal(out, &res); err != nil {
		t.Fatal(err)
	}
	id := res.Windows[0].Blocks[0]
	desktop := terminal{dial(t, socket), res.Session, id}
	call := func(method string, p any) {
		t.Helper()
		if _, err := desktop.conn.Call(ctx, method, p, nil); err != nil {
			t.Fatal(err)
		}
	}
	call("session.attach", map[string]string{"session_id": res.Session})
	call("session.own_block", map[string]any{"session_id": res.Session, "block_ids": []string{id}, "mode": "take"})
	wait := func(line string) {
		t.Helper()
		for {
			b, _ := os.ReadFile(log)
			if strings.HasSuffix(string(b), line+"\n") {
				return
			}
			if ctx.Err() != nil {
				t.Fatalf("waiting for %s: %q", line, b)
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	wait("ready")
	if err := desktop.call(ctx, "resize", map[string]int{"columns": 101, "rows": 37}, nil); err != nil {
		t.Fatal(err)
	}
	check := func(cols, rows int) {
		t.Helper()
		wait(fmt.Sprintf("%d %d", rows, cols))
		var size struct{ Columns, Rows int }
		if err := desktop.call(ctx, "size", nil, &size); err != nil || size.Columns != cols || size.Rows != rows {
			t.Fatalf("size: %+v, %v", size, err)
		}
	}
	check(101, 37)
	m := NewPaneSizer(New(socket))
	defer m.Shutdown(ctx)
	if _, _, err := m.Acquire(ctx, "phone", id, 60, 20); err != nil {
		t.Fatal(err)
	}
	check(60, 20)
	if err := m.Release(ctx, "phone", id, true); err != nil {
		t.Fatal(err)
	}
	check(101, 37)
}

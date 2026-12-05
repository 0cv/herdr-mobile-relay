package rex

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRealResizeSession(t *testing.T) {
	ctx, bin, dir, addr := isolatedRex(t, false)
	socket := strings.TrimPrefix(addr, "unix://")
	log := filepath.Join(dir, "sizes")
	res := newLayoutSession(t, ctx, bin, addr, "resize", "sh", "-c", `trap 'stty size >> "$1"' WINCH; echo ready >> "$1"; while :; do sleep 0.05; done`, "sh", log)
	id := res.Windows[0].Blocks[0]
	desktop := terminal{dial(t, socket), res.ID, id}
	call := func(method string, p any) {
		t.Helper()
		if _, err := desktop.conn.Call(ctx, method, p, nil); err != nil {
			t.Fatal(err)
		}
	}
	call("session.attach", map[string]string{"session_id": res.ID})
	call("session.own_block", map[string]any{"session_id": res.ID, "block_ids": []string{id}, "mode": "take"})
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

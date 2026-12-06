package rex

import (
	"strings"
	"testing"
)

func TestRealLaunchAndWorkspace(t *testing.T) {
	ctx, _, dir, addr := isolatedRex(t, false)
	c := New(strings.TrimPrefix(addr, "unix://"))
	argv := []string{"/bin/sh", "-c", `printf '\033]7501;state=idle:app=claude-code\033\\'; exec sleep 60`}
	p, ready, err := c.LaunchTerminal(ctx, argv, dir, "report", "", "", true)
	if err != nil || !ready {
		t.Fatalf("idle launch: %+v ready=%t err=%v", p, ready, err)
	}
	split, _, err := c.LaunchTerminal(ctx, argv, dir, "replacement", p.WorkspaceID, p.TabID, false)
	if err != nil || split.TabID != p.TabID || split.ID == p.ID {
		t.Fatalf("split: %+v %v", split, err)
	}
	if err := c.StopPane(ctx, p.ID); err != nil {
		t.Fatal(err)
	}
	r, err := c.WorkspaceCreate(ctx, dir, "scratch")
	if err != nil {
		t.Fatal(err)
	}
	tab, err := c.TabCreate(ctx, r.WorkspaceID, dir, "another")
	if err != nil || tab.TabID == r.TabID {
		t.Fatalf("tab: %+v %v", tab, err)
	}
	if err := c.WorkspaceClose(ctx, r.WorkspaceID, false); err != nil {
		t.Fatal(err)
	}
}

package rex

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWorkingReporter(t *testing.T) {
	if filepath.Base(os.Args[0]) != "omp" {
		t.Skip("terminal subprocess")
	}
	input := bufio.NewScanner(os.Stdin)
	for _, mark := range []string{"7501;state=working:app=omp", "133;A", "7501;state=done:app=omp"} {
		fmt.Printf("\033]%s\033\\", mark)
		input.Scan()
	}
}

func TestRealWorkingPromptMark(t *testing.T) {
	ctx, bin, dir, addr := isolatedRex(t, false)
	program := filepath.Join(dir, "omp")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Link(exe, program); err != nil {
		t.Fatal(err)
	}
	out, err := exec.CommandContext(ctx, bin, "--autostart=false", "-S", addr, "new", "--json", "--shell", "none", "omp", "--", program, "-test.run=^TestWorkingReporter$").CombinedOutput()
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
	id := res.Windows[0].Blocks[0]
	c := New(strings.TrimPrefix(addr, "unix://"))
	term, err := c.openTerminal(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	defer term.conn.Close()
	for i, want := range []string{"working", "working", "done"} {
		if i > 0 {
			if err := c.SendKeys(ctx, id, []string{"Enter"}); err != nil {
				t.Fatal(err)
			}
		}
		for {
			var raw struct{ Records []StatusRecord }
			if err := term.call(ctx, "program_status", nil, &raw); err != nil {
				t.Fatal(err)
			}
			if i == 1 && len(raw.Records) != 0 {
				time.Sleep(10 * time.Millisecond)
				continue
			}
			p, err := c.PaneGet(ctx, id)
			if err != nil {
				t.Fatal(err)
			}
			if p.Status == want {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
}

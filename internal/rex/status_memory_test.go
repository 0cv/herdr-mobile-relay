package rex

import "testing"

func TestWorkingMemory(t *testing.T) {
	c := New("")
	pid := 123
	pane := func(state string) string {
		f := &Process{PID: pid, Name: "omp"}
		var records []StatusRecord
		if state != "" {
			records = []StatusRecord{{State: state}}
		}
		p := terminalPane("s", block{BlockID: "b"}, f, records)
		c.rememberWorking(&p, f, records)
		return p.Status
	}
	check := func(state, want string) {
		t.Helper()
		if got := pane(state); got != want {
			t.Fatalf("record %q: got %q, want %q", state, got, want)
		}
	}
	for _, state := range []string{"idle", "done", "blocked"} {
		check("working", "working")
		check("", "working")
		check(state, state)
		check("", "unknown")
	}
	check("working", "working")
	pid++
	check("", "unknown")
	pid--
	check("", "unknown")
	check("working", "working")
	c.pruneWorking(nil)
	check("", "unknown")
}

func TestHermesPaths(t *testing.T) {
	for _, f := range []Process{{Path: "/Users/x/.hermes/tools/bin/python3.14"}, {InvokedPath: "/Users/x/.hermes/tools/bin/python3"}} {
		if k, s := AgentKind(&f, nil); k != "hermes" || s != "path" {
			t.Fatalf("%+v: %s %s", f, k, s)
		}
		if k, _ := AgentKind(&f, []StatusRecord{{App: "omp"}}); k != "omp" {
			t.Fatal(k)
		}
	}
	if k, _ := AgentKind(&Process{Path: "/usr/bin/my-hermes"}, nil); k != "" {
		t.Fatal(k)
	}
}

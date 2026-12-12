package hc

import "testing"

func TestSessionLabels(t *testing.T) {
	pid := 42
	for _, tt := range []struct {
		name, session, pid string
		foreground         *foreground
		want               string
	}{
		{"match", "abc", "42", &foreground{PID: 42}, "abc"},
		{"mismatch", "abc", "43", &foreground{PID: 42}, ""},
		{"missing pid", "abc", "", &foreground{PID: 42}, ""},
		{"missing session", "", "42", &foreground{PID: 42}, ""},
		{"no foreground", "abc", "42", nil, ""},
		{"zero", "abc", "0", &foreground{}, ""},
		{"invalid pid", "abc", "bad", &foreground{PID: 42}, ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			p := New("").pane(terminal{
				Address: "t1", PID: &pid, Foreground: tt.foreground,
				Reported: true, Status: &terminalStatus{App: "Claude Code"},
				Labels: map[string]string{sessionLabelPrefix + "claude": tt.session, sessionPIDLabelPrefix + "claude": tt.pid},
			})
			if p.Session.Value != tt.want || p.Session.Kind != "" {
				t.Fatalf("%+v", p)
			}
		})
	}
}

func TestSessionLabelsByAgent(t *testing.T) {
	pid := 42
	term := terminal{
		Address: "t1", PID: &pid, Foreground: &foreground{PID: 42, Name: "codex"},
		Labels: map[string]string{
			sessionLabelPrefix + "claude": "first", sessionPIDLabelPrefix + "claude": "42",
			sessionLabelPrefix + "codex": "second", sessionPIDLabelPrefix + "codex": "42",
		},
	}
	c := New("")
	if got := c.pane(term).Session.Value; got != "second" {
		t.Fatalf("foreground Codex session = %q", got)
	}
	term.Reported = true
	for app, want := range map[string]string{"Claude Code": "first", "Codex CLI": "second", "Cursor": "", "pi-coding-agent": "", "Hermes": ""} {
		term.Status = &terminalStatus{App: app}
		if got := c.pane(term).Session.Value; got != want {
			t.Errorf("%s session = %q, want %q", app, got, want)
		}
	}
}

package rex

import "testing"

func TestAgentKind(t *testing.T) {
	tests := []struct {
		name       string
		foreground *Process
		records    []StatusRecord
		kind       string
	}{
		{"Claude names its process after its version", &Process{Name: "2.1.332", Argv0: "claude"}, nil, "claude"},
		{"Pi runs under node", &Process{Name: "node", Argv0: "pi"}, nil, "pi"},
		{"a script path", &Process{Name: "node", Argv0: "node", Script: "/opt/bin/opencode"}, nil, "opencode"},
		{"only a status report", &Process{Name: "zsh", Argv0: "-zsh"}, []StatusRecord{{State: "working", App: "claude-code"}}, "claude"},
		{"a shell", &Process{Name: "zsh", Argv0: "-zsh"}, []StatusRecord{{State: "done", App: "cargo"}}, ""},
		{"no foreground", nil, nil, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if kind := AgentKind(tt.foreground, tt.records); kind != tt.kind {
				t.Fatalf("AgentKind = %q; want %q", kind, tt.kind)
			}
		})
	}
}

func TestStatus(t *testing.T) {
	tests := []struct {
		name    string
		records []StatusRecord
		want    string
		raw     string
	}{
		{"a blocked child wins", []StatusRecord{{State: "working"}, {ID: "tool", State: "blocked"}}, "blocked", "blocked"},
		{"error reads as done", []StatusRecord{{State: "error"}}, "done", "error"},
		{"an unknown state reads as idle", []StatusRecord{{State: "thinking"}}, "idle", "thinking"},
		{"the record without an id decides", []StatusRecord{{State: "working"}, {ID: "build", State: "done"}}, "working", "working"},
		{"no records", nil, "unknown", ""},
		{"only child records", []StatusRecord{{ID: "build", State: "working"}}, "unknown", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, record := Status(tt.records)
			if got != tt.want || record.State != tt.raw {
				t.Fatalf("Status = %q, %+v; want %q with raw state %q", got, record, tt.want, tt.raw)
			}
		})
	}
}

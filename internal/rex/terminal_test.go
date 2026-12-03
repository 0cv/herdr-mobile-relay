package rex

import "testing"

func TestAgentKind(t *testing.T) {
	tests := []struct {
		name       string
		foreground *Process
		records    []StatusRecord
		kind       string
		source     string
	}{
		{"Claude names its process after its version", &Process{Name: "2.1.332", Argv0: "claude"}, nil, "claude", "argv0"},
		{"Pi runs under node", &Process{Name: "node", Argv0: "pi"}, nil, "pi", "argv0"},
		{"a script path", &Process{Name: "node", Argv0: "node", Script: "/opt/bin/opencode"}, nil, "opencode", "script"},
		{"only a status report", &Process{Name: "zsh", Argv0: "-zsh"}, []StatusRecord{{State: "working", App: "claude-code"}}, "claude", "status"},
		{"a shell", &Process{Name: "zsh", Argv0: "-zsh"}, []StatusRecord{{State: "done", App: "cargo"}}, "", ""},
		{"no foreground", nil, nil, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			kind, source := AgentKind(tt.foreground, tt.records)
			if kind != tt.kind || source != tt.source {
				t.Fatalf("AgentKind = %q, %q; want %q, %q", kind, source, tt.kind, tt.source)
			}
		})
	}
}

func TestStatus(t *testing.T) {
	tests := []struct {
		name    string
		records []StatusRecord
		want    string
		kind    string
	}{
		{"a blocked child wins", []StatusRecord{{State: "working"}, {ID: "tool", State: "blocked", Kind: "permission"}}, "blocked", "permission"},
		{"error reads as done", []StatusRecord{{State: "error"}}, "done", ""},
		{"an unknown state reads as idle", []StatusRecord{{State: "thinking"}}, "idle", ""},
		{"the record without an id decides", []StatusRecord{{State: "working"}, {ID: "build", State: "done"}}, "working", ""},
		{"no records", nil, "unknown", ""},
		{"only child records", []StatusRecord{{ID: "build", State: "working"}}, "unknown", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, record := Status(tt.records)
			if got != tt.want || record.Kind != tt.kind {
				t.Fatalf("Status = %q, %+v; want %q with kind %q", got, record, tt.want, tt.kind)
			}
		})
	}
}

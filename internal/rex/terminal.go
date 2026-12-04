package rex

import (
	"path/filepath"
	"strings"
	"time"

	"github.com/0cv/herdr-mobile-relay/internal/agentkind"
)

const TerminalCreator = "com.superlogical.terminal"

type Process struct {
	Path        string `json:"path"`
	InvokedPath string `json:"invoked_path"`
	PID         int    `json:"pid"`
	Name        string `json:"name"`
	Argv0       string `json:"argv0"`
	Script      string `json:"script"`
	Cwd         string `json:"cwd"`
}

type StatusRecord struct {
	ID        string    `json:"id"`
	State     string    `json:"state"`
	Kind      string    `json:"kind"`
	App       string    `json:"app"`
	Msg       string    `json:"msg"`
	UpdatedAt time.Time `json:"updated_at"`
}

// AgentKind returns the agent running in a terminal and what identified it,
// or empty strings when no known agent runs there.
func AgentKind(foreground *Process, records []StatusRecord) (kind, source string) {
	if foreground != nil {
		candidates := []struct{ source, name string }{
			{"process", foreground.Name},
			{"argv0", filepath.Base(foreground.Argv0)},
			{"script", filepath.Base(foreground.Script)},
		}
		for _, c := range candidates {
			if kind := agentkind.Of(c.name); kind != "" {
				return kind, c.source
			}
		}
	}
	for _, r := range records {
		if kind := agentkind.Of(r.App); kind != "" {
			return kind, "status"
		}
	}
	if foreground != nil {
		for _, path := range []string{foreground.Path, foreground.InvokedPath} {
			if strings.Contains("/"+path, "/.hermes/") {
				return "hermes", "path"
			}
		}
	}
	return "", ""
}

// Status folds a terminal's status records into the relay's status: a blocked
// record anywhere wins, then the record without an id. The record it used is
// returned for its kind and message.
func Status(records []StatusRecord) (string, StatusRecord) {
	for _, r := range records {
		if r.State == "blocked" {
			return "blocked", r
		}
	}
	for _, r := range records {
		if r.ID != "" {
			continue
		}
		switch r.State {
		case "error":
			return "done", r
		case "working", "done", "idle":
			return r.State, r
		}
		return "idle", r
	}
	return "unknown", StatusRecord{}
}

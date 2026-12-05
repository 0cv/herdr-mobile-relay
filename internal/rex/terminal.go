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
	App       string    `json:"app"`
	UpdatedAt time.Time `json:"updated_at"`
}

// AgentKind returns the known agent running in a terminal, if any.
func AgentKind(foreground *Process, records []StatusRecord) string {
	if foreground != nil {
		for _, name := range []string{foreground.Name, filepath.Base(foreground.Argv0), filepath.Base(foreground.Script)} {
			if kind := agentkind.Of(name); kind != "" {
				return kind
			}
		}
	}
	for _, r := range records {
		if kind := agentkind.Of(r.App); kind != "" {
			return kind
		}
	}
	if foreground != nil {
		for _, path := range []string{foreground.Path, foreground.InvokedPath} {
			if strings.Contains("/"+path, "/.hermes/") {
				return "hermes"
			}
		}
	}
	return ""
}

// Status folds a terminal's status records into the relay's status: a blocked
// record anywhere wins, then the record without an id.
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

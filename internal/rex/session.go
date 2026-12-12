package rex

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/0cv/herdr-mobile-relay/internal/agentkind"
	"github.com/0cv/herdr-mobile-relay/internal/atomicfile"
)

var blockIDPattern = regexp.MustCompile(`^block:[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

func ValidBlockID(id string) bool { return blockIDPattern.MatchString(id) }

func sessionDirectory() string {
	home := os.Getenv("HOME")
	if !filepath.IsAbs(home) {
		return ""
	}
	return filepath.Join(home, ".local/state/herdr-mobile-relay/rex-sessions")
}

func recordPath(block, agent string) string {
	kind := agentkind.SessionHook(agent)
	dir := sessionDirectory()
	if kind == "" || dir == "" || !ValidBlockID(block) {
		return ""
	}
	return filepath.Join(dir, strings.TrimPrefix(block, "block:")+"."+kind+".json")
}

type hookRecord struct {
	Session string `json:"session"`
	PID     int    `json:"pid"`
}

func WriteSessionRecord(block, agent, session string, pid int) error {
	path := recordPath(block, agent)
	if path == "" {
		return errors.New("invalid Rex session record path")
	}
	_, err := atomicfile.WriteJSON(path, hookRecord{session, pid}, 0600)
	return err
}

func hookSession(block, agent string, pid int) string {
	path := recordPath(block, agent)
	if path == "" {
		return ""
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var r hookRecord
	if json.Unmarshal(data, &r) != nil || r.PID != pid {
		return ""
	}
	return r.Session
}

func cleanSessionRecords(live map[string]bool) {
	dir := sessionDirectory()
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	cutoff := time.Now().Add(-time.Hour)
	for _, e := range entries {
		stem, ok := strings.CutSuffix(e.Name(), ".json")
		uuid, agent, _ := strings.Cut(stem, ".")
		id := "block:" + uuid
		if !ok || agent == "" || agentkind.SessionHook(agent) != agent || !ValidBlockID(id) || live[id] || !e.Type().IsRegular() {
			continue
		}
		info, err := e.Info()
		if err == nil && !info.ModTime().After(cutoff) {
			_ = os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

type resumeRecord struct {
	Chosen  bool
	Owner   struct{ PID int }
	Command []string
}

func resumeSession(agent string, pid int, records []resumeRecord) string {
	flag := "--resume"
	if agent == "pi" {
		flag = "--session"
	}
	for _, r := range records {
		if !r.Chosen || r.Owner.PID != pid || len(r.Command) < 2 || filepath.Base(r.Command[0]) != agent {
			continue
		}
		var value string
		for i := 1; i < len(r.Command); i++ {
			arg := r.Command[i]
			if arg == "--" {
				break
			}
			v, ok := strings.CutPrefix(arg, flag+"=")
			if arg == flag {
				i++
				if i >= len(r.Command) || strings.HasPrefix(r.Command[i], "-") {
					return ""
				}
				v, ok = r.Command[i], true
			}
			if ok {
				if value != "" || v == "" {
					return ""
				}
				value = v
			}
		}
		return value
	}
	return ""
}

package rex

import (
	"os"
	"testing"
	"time"
)

const sessionBlock = "block:00000000-0000-0000-0000-000000000001"

func TestConversationEvidence(t *testing.T) {
	f, path := newFakeRex(t)
	apiSession(f)
	b := f.blocks["block:1"]
	delete(f.blocks, "block:1")
	f.blocks[sessionBlock] = b
	c := New(path)
	for _, tt := range []struct {
		name, agent string
		args        []string
		chosen      bool
		owner, hook int
		want        string
	}{
		{"claude", "claude", []string{"--resume", "id"}, true, 10, 0, "id"},
		{"claude equals", "claude", []string{"--resume=id"}, true, 10, 0, "id"},
		{"pi", "pi", []string{"--session", "/a b"}, true, 10, 0, "/a b"},
		{"pi equals", "pi", []string{"--session=/a b"}, true, 10, 0, "/a b"},
		{"pi bridge fallback", "pi", nil, false, 0, 0, ""},
		{"after end of options", "claude", []string{"--", "--resume=id"}, true, 10, 0, ""},
		{"conflicting flags", "claude", []string{"--resume=id", "--resume=other"}, true, 10, 0, ""},
		{"not chosen", "claude", []string{"--resume=id"}, false, 10, 0, ""},
		{"hook preferred", "claude", []string{"--resume=id"}, true, 10, 10, "hook"},
		{"stale hook", "claude", []string{"--resume=id"}, true, 10, 11, "id"},
		{"both stale", "claude", []string{"--resume=id"}, true, 11, 11, ""},
		{"codex hook", "codex", nil, false, 0, 10, "hook"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			f.update(func() {
				b.foreground = &Process{PID: 10, Name: tt.agent, Argv0: tt.agent}
				b.records = nil
				r := resumeRecord{Chosen: tt.chosen, Command: append([]string{tt.agent}, tt.args...)}
				r.Owner.PID = tt.owner
				b.resume = []resumeRecord{r}
			})
			if tt.hook != 0 {
				if err := WriteSessionRecord(sessionBlock, tt.agent, "hook", tt.hook); err != nil {
					t.Fatal(err)
				}
			}
			if err := WriteSessionRecord(sessionBlock, "cursor", "other", 10); err != nil {
				t.Fatal(err)
			}
			p, err := c.PaneGet(testContext(t), sessionBlock)
			if err != nil || p.Session.Value != tt.want {
				t.Fatalf("session = %q, %v; want %q", p.Session.Value, err, tt.want)
			}
		})
	}
}

func TestConversationCleanup(t *testing.T) {
	f, path := newFakeRex(t)
	apiSession(f)
	old := time.Now().Add(-2 * time.Hour)
	for _, tt := range []struct {
		suffix    string
		old, live bool
	}{{"1", true, true}, {"2", false, false}, {"3", true, false}} {
		id := sessionBlock[:len(sessionBlock)-1] + tt.suffix
		if err := WriteSessionRecord(id, "codex", "id", 10); err != nil {
			t.Fatal(err)
		}
		if tt.old {
			if err := os.Chtimes(recordPath(id, "codex"), old, old); err != nil {
				t.Fatal(err)
			}
		}
		if tt.live {
			f.blocks[id] = f.blocks["block:4"]
		}
	}
	if _, err := New(path).PaneList(testContext(t)); err != nil {
		t.Fatal(err)
	}
	for _, suffix := range []string{"1", "2", "3"} {
		_, err := os.Stat(recordPath(sessionBlock[:len(sessionBlock)-1]+suffix, "codex"))
		if suffix == "3" && !os.IsNotExist(err) || suffix != "3" && err != nil {
			t.Fatalf("record %s: %v", suffix, err)
		}
	}
}

func TestResumeChangedRefreshesSession(t *testing.T) {
	f, path := newFakeRex(t)
	apiSession(f)
	ctx := testContext(t)
	_, stream, err := New(path).Events(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Close()
	f.update(func() {
		r := resumeRecord{Chosen: true, Command: []string{"claude", "--resume=new"}}
		r.Owner.PID = 10
		f.blocks["block:1"].resume = []resumeRecord{r}
	})
	f.emit("session:1", "block_event", map[string]any{"block_id": "block:1", "name": "program_resume_changed"})
	snap, err := stream.Next(ctx)
	if err != nil || snap.Panes[0].Session.Value != "new" {
		t.Fatalf("updated snapshot: %+v, %v", snap, err)
	}
}

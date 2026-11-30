package conversation

import (
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const openCodeV2PartSchema = openCodeV2Schema + `;
CREATE TABLE session_part(message_id TEXT NOT NULL,session_id TEXT NOT NULL,ordinal INTEGER NOT NULL,type TEXT NOT NULL,call_id TEXT,time_created INTEGER NOT NULL,time_updated INTEGER NOT NULL,data TEXT NOT NULL,PRIMARY KEY(message_id,ordinal));
CREATE INDEX session_part_session_message_idx ON session_part(session_id,message_id,ordinal);`

func openCodeV2Part(message, session string, ordinal int, kind, data string) string {
	return "INSERT INTO session_part(message_id,session_id,ordinal,type,time_created,time_updated,data) VALUES('" +
		message + "','" + session + "'," + strconv.Itoa(ordinal) + ",'" + kind + "',1,1,'" +
		strings.ReplaceAll(data, "'", "''") + "');"
}

func TestOpenCodeV2ReadsTurnBodiesFromSessionPart(t *testing.T) {
	root := t.TempDir()
	sql := openCodeV2PartSchema + `INSERT INTO session_v2(id,directory,title,agent,time_updated) VALUES('ses_parts','/work','Parts','build',9);` +
		openCodeV2Message("u1", "ses_parts", "user", 1, 1, `{"time":{"created":1},"text":"how did it end","files":[],"agents":[]}`) +
		openCodeV2Message("a1", "ses_parts", "assistant", 2, 2, `{"time":{"created":2},"agent":"build","content":[],"finish":"stop"}`) +
		openCodeV2Part("a1", "ses_parts", 0, "reasoning", `{"type":"reasoning","text":"private thoughts"}`) +
		openCodeV2Part("a1", "ses_parts", 1, "text", `{"type":"text","text":"first"}`) +
		openCodeV2Part("a1", "ses_parts", 2, "tool", `{"type":"tool","id":"call_1","name":"one","state":{"status":"completed","input":{"command":"ls"},"content":[{"type":"text","text":"ok"}]}}`) +
		openCodeV2Part("a1", "ses_parts", 3, "tool", `{"type":"tool","id":"call_2","name":"two","state":{"status":"completed"}}`) +
		openCodeV2Part("a1", "ses_parts", 4, "text", `{"type":"text","text":"second"}`) +
		openCodeV2Message("u2", "ses_parts", "user", 3, 3, `{}`) +
		openCodeV2Part("u2", "ses_parts", 0, "text", `{"type":"text","text":"part prompt"}`) +
		openCodeV2Message("u3", "ses_parts", "user", 4, 4, `{"text":"prompt in both places"}`) +
		openCodeV2Part("u3", "ses_parts", 0, "text", `{"type":"text","text":"prompt in both places"}`) +
		openCodeV2Message("a2", "ses_parts", "assistant", 5, 5, `{"content":[{"type":"text","text":"inline answer"}]}`)
	createOpenCodeFixture(t, filepath.Join(root, "opencode.db"), sql)
	reader := openCodeFixtureReader(t, root)

	page, err := reader.ReadLatest("opencode", ProjectContext{}, "ses_parts", defaultPageSize)
	if err != nil {
		t.Fatalf("ReadLatest: %v", err)
	}
	want := []struct{ role, text string }{
		{"user", "how did it end"},
		{"assistant", "first\nsecond"},
		{"user", "part prompt"},
		{"user", "prompt in both places"},
		{"assistant", "inline answer"},
	}
	if len(page) != len(want) {
		t.Fatalf("entries = %d, want %d: %#v", len(page), len(want), page)
	}
	for i, turn := range want {
		if page[i].Role != turn.role || page[i].Text != turn.text {
			t.Errorf("turn %d = (%s, %q), want (%s, %q)", i, page[i].Role, page[i].Text, turn.role, turn.text)
		}
	}
	answer := page[1]
	if strings.Contains(answer.Text, "private") {
		t.Errorf("reasoning leaked into the answer: %q", answer.Text)
	}
	if len(answer.Tools) != 2 || answer.Tools[0].Name != "one" || answer.Tools[1].Name != "two" {
		t.Errorf("tools = %#v, want one then two", answer.Tools)
	}
}

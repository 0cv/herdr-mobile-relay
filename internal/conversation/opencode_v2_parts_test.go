package conversation

import (
	"path/filepath"
	"strings"
	"testing"
)

// openCodeV2PartSchema is the store OpenCode writes once a session has been
// through the part table: the message row carries metadata only, and every
// text, reasoning and tool block is a row of its own in session_part.
const openCodeV2PartSchema = openCodeV2Schema + `;
CREATE TABLE session_part(message_id TEXT NOT NULL,session_id TEXT NOT NULL,ordinal INTEGER NOT NULL,type TEXT NOT NULL,call_id TEXT,time_created INTEGER NOT NULL,time_updated INTEGER NOT NULL,data TEXT NOT NULL,PRIMARY KEY(message_id,ordinal));
CREATE INDEX session_part_session_message_idx ON session_part(session_id,message_id,ordinal);`

func openCodeV2Part(message, session string, ordinal int, kind, data string) string {
	return "INSERT INTO session_part(message_id,session_id,ordinal,type,time_created,time_updated,data) VALUES('" +
		message + "','" + session + "'," + intString(ordinal) + ",'" + kind + "',1,1,'" +
		strings.ReplaceAll(data, "'", "''") + "');"
}

func intString(n int) string {
	if n == 0 {
		return "0"
	}
	var digits []byte
	for n > 0 {
		digits = append([]byte{byte('0' + n%10)}, digits...)
		n /= 10
	}
	return string(digits)
}

// TestOpenCodeV2ReadsTurnBodiesFromSessionPart is the reported bug: a finished
// answer exists in the store but never reaches the phone.
//
// OpenCode 2.x keeps the message row's own content array empty and writes each
// block to session_part. A reader that only looks at the message row reports
// those turns as empty and the history drops them, so a session the person
// finished reading on the computer shows a fraction of its answers on the
// phone.
func TestOpenCodeV2ReadsTurnBodiesFromSessionPart(t *testing.T) {
	root := t.TempDir()
	sql := openCodeV2PartSchema + `INSERT INTO session_v2(id,directory,title,agent,time_updated) VALUES('ses_parts','/work','Parts','build',9);` +
		openCodeV2Message("u1", "ses_parts", "user", 1, 1, `{"time":{"created":1},"text":"how did it end","files":[],"agents":[]}`) +
		// The message row holds metadata only; its content array is empty.
		openCodeV2Message("a1", "ses_parts", "assistant", 2, 2, `{"time":{"created":2},"agent":"build","content":[],"finish":"stop"}`) +
		openCodeV2Part("a1", "ses_parts", 0, "reasoning", `{"type":"reasoning","text":"private thoughts"}`) +
		openCodeV2Part("a1", "ses_parts", 1, "text", `{"type":"text","text":"the finished answer"}`) +
		openCodeV2Part("a1", "ses_parts", 2, "tool", `{"type":"tool","id":"call_1","name":"shell","state":{"status":"completed","input":{"command":"ls"},"content":[{"type":"text","text":"ok"}]}}`)
	createOpenCodeFixture(t, filepath.Join(root, "opencode.db"), sql)
	reader := openCodeFixtureReader(t, root)

	page, err := reader.ReadLatest("opencode", ProjectContext{}, "ses_parts", defaultPageSize)
	if err != nil {
		t.Fatalf("ReadLatest: %v", err)
	}
	if len(page) != 2 {
		t.Fatalf("entries = %d, want the prompt and its answer: %#v", len(page), page)
	}
	answer := page[1]
	if answer.Role != "assistant" || answer.Text != "the finished answer" {
		t.Fatalf("answer = %#v, want the text stored in session_part", answer)
	}
	if strings.Contains(answer.Text, "private") {
		t.Errorf("reasoning leaked into the answer: %q", answer.Text)
	}
	if len(answer.Tools) != 1 || answer.Tools[0].Name != "shell" {
		t.Errorf("tools = %#v, want the tool part", answer.Tools)
	}
}

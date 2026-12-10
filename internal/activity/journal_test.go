package activity

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestMilliTimestampRequiresMilliseconds(t *testing.T) {
	var stamp MilliTimestamp
	if err := json.Unmarshal([]byte("1700000000123"), &stamp); err != nil || stamp != 1700000000123 {
		t.Fatalf("timestamp = %d, error = %v", stamp, err)
	}
	encoded, err := json.Marshal(stamp)
	if err != nil || string(encoded) != "1700000000123" {
		t.Fatalf("encoded timestamp = %s, error = %v", encoded, err)
	}
	if err := json.Unmarshal([]byte(`"2023-11-14T22:13:20Z"`), &stamp); err == nil {
		t.Fatal("string timestamp was accepted")
	}
}

func TestAppendAndRecent(t *testing.T) {
	dir := t.TempDir()
	j, err := OpenJournal(dir)
	if err != nil {
		t.Fatal(err)
	}

	e1 := NewEntry("prompt", "sent", "test prompt", "p1", "claude", "proj", "r1")
	e2 := NewEntry("approval", "approved", "approved action", "p1", "claude", "proj", "r2")

	if err := j.Append(e1); err != nil {
		t.Fatal(err)
	}
	if err := j.Append(e2); err != nil {
		t.Fatal(err)
	}

	recent := j.Recent(10)
	if len(recent) != 2 {
		t.Fatalf("recent len = %d, want 2", len(recent))
	}
	if recent[0].Summary != "test prompt" {
		t.Errorf("first entry summary = %q", recent[0].Summary)
	}
	if recent[1].Summary != "approved action" {
		t.Errorf("second entry summary = %q", recent[1].Summary)
	}
}

func TestPersistenceAcrossRestart(t *testing.T) {
	dir := t.TempDir()

	j1, err := OpenJournal(dir)
	if err != nil {
		t.Fatal(err)
	}
	j1.Append(NewEntry("prompt", "sent", "persisted", "p1", "claude", "", ""))

	// Reopen
	j2, err := OpenJournal(dir)
	if err != nil {
		t.Fatal(err)
	}
	recent := j2.Recent(10)
	if len(recent) != 1 {
		t.Fatalf("after reopen, len = %d, want 1", len(recent))
	}
	if recent[0].Summary != "persisted" {
		t.Errorf("summary = %q, want persisted", recent[0].Summary)
	}
}

func TestJournalFileHoldsNoAgentText(t *testing.T) {
	dir := t.TempDir()
	j, err := OpenJournal(dir)
	if err != nil {
		t.Fatal(err)
	}
	question := NewEntry("question", "attention", "Deploy the PRIVATE_QUESTION fix?", "p1", "pi", "proj", "")
	question.StoredSummary = "Agent needs an answer"
	question.Extract = "PRIVATE_PROMPT"
	stale := NewEntry("working", "working", "pi started working", "p1", "pi", "proj", "")
	reply := NewEntry("finished", "completed", "pi completed", "p1", "pi", "proj", "")
	reply.Extract = "PRIVATE_REPLY"
	for _, entry := range []Entry{question, stale, reply} {
		if err := j.Append(entry); err != nil {
			t.Fatal(err)
		}
	}

	recent := j.Recent(10)
	if recent[0].Summary != question.Summary || recent[0].Extract != "PRIVATE_PROMPT" || recent[2].Extract != "PRIVATE_REPLY" {
		t.Fatalf("in-memory entries lost their text: %+v", recent)
	}
	assertNoPrivateText := func() {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(dir, "activity.jsonl"))
		if err != nil {
			t.Fatal(err)
		}
		if strings.Contains(string(data), "PRIVATE_") {
			t.Fatalf("journal file holds agent text: %s", data)
		}
	}
	assertNoPrivateText()
	if err := j.Discard(stale.ID); err != nil {
		t.Fatal(err)
	}
	assertNoPrivateText()

	reopened, err := OpenJournal(dir)
	if err != nil {
		t.Fatal(err)
	}
	recent = reopened.Recent(10)
	if len(recent) != 2 || recent[0].Summary != "Agent needs an answer" || recent[0].Extract != "" ||
		recent[1].Summary != "pi completed" || recent[1].Extract != "" {
		t.Fatalf("reopened entries = %+v, want labels without text", recent)
	}
}

func TestOpenRemovesTextFromJournalFile(t *testing.T) {
	dir := t.TempDir()
	entry := NewEntry("finished", "completed", "pi completed", "p1", "pi", "proj", "")
	entry.Extract = "PRIVATE_REPLY"
	line, err := encodeEntry(entry)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "activity.jsonl")
	if err := os.WriteFile(path, line, 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := OpenJournal(dir); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), "PRIVATE_REPLY") || !strings.Contains(string(data), entry.ID) {
		t.Fatalf("journal file = %s, want the entry without its text", data)
	}
}

func TestClear(t *testing.T) {
	dir := t.TempDir()
	j, err := OpenJournal(dir)
	if err != nil {
		t.Fatal(err)
	}

	j.Append(NewEntry("prompt", "sent", "to clear", "p1", "", "", ""))
	if err := j.Clear(); err != nil {
		t.Fatal(err)
	}

	if len(j.Recent(10)) != 0 {
		t.Error("expected empty journal after clear")
	}

	// Verify persisted
	j2, _ := OpenJournal(dir)
	if len(j2.Recent(10)) != 0 {
		t.Error("expected empty journal after reopen")
	}
}

func TestMaxItemsEnforced(t *testing.T) {
	dir := t.TempDir()
	j, err := OpenJournal(dir)
	if err != nil {
		t.Fatal(err)
	}

	for i := 0; i < 600; i++ {
		j.Append(NewEntry("test", "ok", "entry", "p1", "", "", ""))
	}

	if len(j.Recent(0)) != maxItems {
		t.Errorf("entries = %d, want %d", len(j.Recent(0)), maxItems)
	}
}

func TestExtractTruncation(t *testing.T) {
	dir := t.TempDir()
	j, err := OpenJournal(dir)
	if err != nil {
		t.Fatal(err)
	}

	longExtract := make([]byte, maxExtractChars+1000)
	for i := range longExtract {
		longExtract[i] = 'x'
	}

	e := NewEntry("blocked", "blocked", "test", "p1", "", "", "")
	e.Extract = string(longExtract)
	j.Append(e)

	recent := j.Recent(1)
	if len(recent[0].Extract) != maxExtractChars {
		t.Errorf("extract len = %d, want %d", len(recent[0].Extract), maxExtractChars)
	}
}

func TestAppendEnforcesSerializedByteLimit(t *testing.T) {
	dir := t.TempDir()
	j, err := OpenJournal(dir)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 40; i++ {
		entry := NewEntry("test", "ok", "large", "p1", "", "", "")
		entry.Extract = strings.Repeat(string(rune('a'+i%26)), 100_000)
		if err := j.Append(entry); err != nil {
			t.Fatal(err)
		}
	}
	info, err := os.Stat(filepath.Join(dir, "activity.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Size() > maxBytes {
		t.Fatalf("journal size = %d, want <= %d", info.Size(), maxBytes)
	}
	reopened, err := OpenJournal(dir)
	if err != nil {
		t.Fatal(err)
	}
	if got := len(reopened.Recent(maxItems)); got == 0 || got >= 40 {
		t.Fatalf("retained entries = %d, want a nonempty byte-bounded suffix", got)
	}
}

func TestJournalFileCreated(t *testing.T) {
	dir := t.TempDir()
	j, _ := OpenJournal(dir)
	j.Append(NewEntry("test", "ok", "file check", "", "", "", ""))

	path := filepath.Join(dir, "activity.jsonl")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("journal file not created: %v", err)
	}
}

func TestDiscardPersistsAcrossRestart(t *testing.T) {
	dir := t.TempDir()
	journal, err := OpenJournal(dir)
	if err != nil {
		t.Fatal(err)
	}
	discarded := NewEntry("blocked", "attention", "stale", "p1", "", "", "")
	retained := NewEntry("finished", "completed", "current", "p1", "", "", "")
	if err := journal.Append(discarded); err != nil {
		t.Fatal(err)
	}
	if err := journal.Append(retained); err != nil {
		t.Fatal(err)
	}
	if err := journal.Discard(discarded.ID); err != nil {
		t.Fatal(err)
	}
	recent := journal.Recent(10)
	if len(recent) != 1 || recent[0].ID != retained.ID {
		t.Fatalf("recent = %+v, want only retained entry", recent)
	}
	reopened, err := OpenJournal(dir)
	if err != nil {
		t.Fatal(err)
	}
	if recent := reopened.Recent(10); len(recent) != 1 || recent[0].ID != retained.ID {
		t.Fatalf("reopened recent = %+v, want only retained entry", recent)
	}
}

func TestCorruptJournalSkipsBadLines(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(
		filepath.Join(dir, "activity.jsonl"),
		[]byte("{not-json}\n"),
		0o600,
	); err != nil {
		t.Fatal(err)
	}
	j, err := OpenJournal(dir)
	if err != nil {
		t.Fatalf("OpenJournal error = %v, want nil (corrupt lines are skipped)", err)
	}
	if entries := j.Recent(10); len(entries) != 0 {
		t.Fatalf("expected 0 entries after skipping corrupt line, got %d", len(entries))
	}
}

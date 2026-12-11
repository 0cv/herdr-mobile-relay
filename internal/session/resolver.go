package session

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/0cv/herdr-mobile-relay/internal/agentkind"
	"github.com/0cv/herdr-mobile-relay/internal/conversation"
)

const cacheTTL = 60 * time.Second

type cacheEntry struct {
	name     string
	location conversation.Location
	expires  time.Time
}

type Resolver struct {
	mu         sync.Mutex
	cache      map[string]cacheEntry
	titleScans map[string]*titleScan
	home       string
	reader     *conversation.Reader
}

// NewResolverWithReader shares transcript-location decisions with conversation
// history consumers.
func NewResolverWithReader(home string, reader *conversation.Reader) *Resolver {
	if reader == nil {
		reader = conversation.NewReader(home)
	}
	return &Resolver{cache: make(map[string]cacheEntry), home: home, reader: reader}
}

func (r *Resolver) SessionName(agent, cwd, sessionID string) string {
	return r.SessionNameWithProject(agent, conversation.ProjectContext{CWD: cwd}, sessionID)
}

// SessionNameWithProject resolves a title through the same directory-aware
// location as conversation history. The normalized project context is part of
// the title cache identity, so a foreground-only change cannot reuse a title
// from another project copy.
func (r *Resolver) SessionNameWithProject(agent string, project conversation.ProjectContext, sessionID string) string {
	project = conversation.NormalizeProjectContext(agent, project)
	sessionID = strings.TrimSpace(sessionID)
	if sessionID == "" {
		return ""
	}
	agentLower := strings.ToLower(strings.TrimSpace(agent))
	key := sessionCacheKey(agentLower, project, sessionID)
	location := r.reader.LocateWithProject(agent, project, sessionID)
	if location.Path == "" {
		return ""
	}
	now := time.Now()
	r.mu.Lock()
	if entry, ok := r.cache[key]; ok && entry.location == location && now.Before(entry.expires) {
		r.mu.Unlock()
		return entry.name
	}
	r.mu.Unlock()

	var name string
	switch agentkind.Of(agent) {
	case agentkind.OMP:
		name = extractOMPSessionTitle(location.Path)
	case agentkind.Pi:
		name = extractPiSessionTitle(location.Path)
	case agentkind.Hermes, agentkind.Kimi, agentkind.Grok:
		name = location.Title
	case agentkind.Qoder, agentkind.Claude:
		name = r.extractTitle(location.Path)
	case agentkind.Codex:
		name = codexIndexThreadName(filepath.Join(filepath.Dir(location.Root), "session_index.jsonl"), sessionID)
	}

	r.mu.Lock()
	r.cache[key] = cacheEntry{name: name, location: location, expires: now.Add(cacheTTL)}
	r.mu.Unlock()
	return name
}

func sessionCacheKey(agent string, project conversation.ProjectContext, sessionID string) string {
	return agent + "|" + project.CWD + "|" + project.ForegroundCWD + "|" + sessionID
}

func extractOMPSessionTitle(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()

	var sessionTitle string
	var headerTitle string
	hasHeaderTitle := false
	var latestTitle string
	hasTitleEvent := false
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 256*1024), 1024*1024)
	for scanner.Scan() {
		var record struct {
			Type  string `json:"type"`
			Title string `json:"title"`
		}
		if json.Unmarshal(scanner.Bytes(), &record) != nil {
			continue
		}
		switch record.Type {
		case "title":
			if !hasHeaderTitle {
				hasHeaderTitle = true
				headerTitle = strings.TrimSpace(record.Title)
			}
		case "session":
			sessionTitle = strings.TrimSpace(record.Title)
		case "title_change":
			hasTitleEvent = true
			latestTitle = strings.TrimSpace(record.Title)
		}
	}
	if hasHeaderTitle {
		return headerTitle
	}
	if hasTitleEvent {
		return latestTitle
	}
	return sessionTitle
}

func extractPiSessionTitle(path string) string {
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()

	var name string
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 256*1024), 1024*1024)
	for scanner.Scan() {
		var record struct {
			Type string `json:"type"`
			Name string `json:"name"`
		}
		if json.Unmarshal(scanner.Bytes(), &record) != nil {
			continue
		}
		if record.Type == "session_info" {
			name = strings.TrimSpace(record.Name)
		}
	}
	return name
}

func codexIndexThreadName(indexFile, sessionID string) string {
	f, err := os.Open(indexFile)
	if err != nil {
		return ""
	}
	defer f.Close()

	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		var record struct {
			ID         string `json:"id"`
			ThreadName string `json:"thread_name"`
		}
		if json.Unmarshal(scanner.Bytes(), &record) == nil && record.ID == sessionID {
			return record.ThreadName
		}
	}
	return ""
}

var titleFields = []string{"customTitle", "aiTitle", "title", "summary", "text", "name", "value"}

// titleRanks orders the title record types. The title is the latest title of
// the highest rank.
var titleRanks = map[string]int{"summary": 1, "ai-title": 2, "custom-title": 3}

// titleLineTokens select the lines that are decoded. A title record contains a
// quoted title type, or a \u escape that can spell one.
var titleLineTokens = [][]byte{[]byte(`"custom-title"`), []byte(`"ai-title"`), []byte(`"summary"`), []byte(`\u`)}

const (
	maxTitleLineBytes = 1024 * 1024
	titleFingerprint  = 4096
	// When the state of a new transcript is added, the states that no refresh
	// used for titleScanIdle are dropped.
	titleScanIdle = 10 * cacheTTL
)

// titleScan remembers how far a transcript was read and the title found so
// far, so a refresh starts at the offset where the previous one stopped.
type titleScan struct {
	used time.Time // guarded by Resolver.mu

	mu       sync.Mutex
	info     os.FileInfo
	offset   int64
	skipping bool // the offset is inside a line longer than maxTitleLineBytes
	head     []byte
	tail     []byte
	name     string
	rank     int
}

func (r *Resolver) extractTitle(path string) string {
	now := time.Now()
	r.mu.Lock()
	if r.titleScans == nil {
		r.titleScans = make(map[string]*titleScan)
	}
	scan := r.titleScans[path]
	if scan == nil {
		for scanPath, idle := range r.titleScans {
			if now.Sub(idle.used) > titleScanIdle {
				delete(r.titleScans, scanPath)
			}
		}
		scan = &titleScan{}
		r.titleScans[path] = scan
	}
	scan.used = now
	r.mu.Unlock()
	return scan.title(path)
}

func (s *titleScan) title(path string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	f, err := os.Open(path)
	if err != nil {
		s.reset(nil)
		return ""
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		s.reset(nil)
		return ""
	}
	if !s.continues(f, info) {
		s.reset(info)
	}
	s.info = info
	if info.Size() <= s.offset {
		return s.name
	}
	// A final line without its newline counts for this refresh only: the rest
	// of the line can still change or invalidate it.
	pendingName, pendingRank := s.readFrom(f)
	if pendingRank > 0 && pendingRank >= s.rank {
		return pendingName
	}
	return s.name
}

func (s *titleScan) reset(info os.FileInfo) {
	s.info = info
	s.offset = 0
	s.skipping = false
	s.head = nil
	s.tail = nil
	s.name = ""
	s.rank = 0
}

// continues reports whether the scan can resume at its offset: the file is
// unchanged or grown, and the bytes at the start and just before the offset
// are unchanged.
func (s *titleScan) continues(f *os.File, info os.FileInfo) bool {
	return s.unchangedOrGrown(info) && sameBytesAt(f, 0, s.head) && sameBytesAt(f, s.offset-int64(len(s.tail)), s.tail)
}

// unchangedOrGrown compares info with the file of the last refresh by the
// rules of sourceStamp.compare in internal/conversation: the same file, not
// smaller, and at the same size the same modification time and change token.
func (s *titleScan) unchangedOrGrown(info os.FileInfo) bool {
	switch {
	case s.info == nil || !os.SameFile(s.info, info):
		return false
	case info.Size() < s.info.Size() || info.Size() < s.offset:
		return false
	case info.Size() > s.info.Size():
		return true
	}
	return info.ModTime().Equal(s.info.ModTime()) && conversation.FileChangeToken(info) == conversation.FileChangeToken(s.info)
}

func sameBytesAt(f *os.File, offset int64, want []byte) bool {
	if len(want) == 0 {
		return true
	}
	got := make([]byte, len(want))
	n, err := f.ReadAt(got, offset)
	return n == len(want) && (err == nil || errors.Is(err, io.EOF)) && bytes.Equal(got, want)
}

// readFrom reads the lines after the offset and advances the offset past each
// line that ends in a newline. It returns the title of a final line without
// its newline, which the next refresh reads again. A line longer than
// maxTitleLineBytes is skipped; while it is still being written, the offset
// moves past the part already read.
func (s *titleScan) readFrom(f *os.File) (string, int) {
	if _, err := f.Seek(s.offset, io.SeekStart); err != nil {
		return "", 0
	}
	defer s.remember(f)
	reader := bufio.NewReaderSize(f, 256*1024)
	var line []byte
	var lineBytes int64
	for {
		chunk, err := reader.ReadSlice('\n')
		lineBytes += int64(len(chunk))
		skip := s.skipping || lineBytes > maxTitleLineBytes
		if !skip {
			line = append(line, chunk...)
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if err != nil {
			// A final line of maxTitleLineBytes is too long once its newline arrives.
			if !skip && lineBytes < maxTitleLineBytes {
				return titleOf(line)
			}
			s.offset += lineBytes
			s.skipping = true
			return "", 0
		}
		if !skip {
			s.record(line)
		}
		s.offset += lineBytes
		s.skipping = false
		line = line[:0]
		lineBytes = 0
	}
}

func (s *titleScan) record(line []byte) {
	if name, rank := titleOf(line); rank > 0 && rank >= s.rank {
		s.name, s.rank = name, rank
	}
}

// titleOf returns the title of a title record and the rank of its type, or a
// zero rank for any other line.
func titleOf(line []byte) (string, int) {
	if !slices.ContainsFunc(titleLineTokens, func(token []byte) bool { return bytes.Contains(line, token) }) {
		return "", 0
	}
	var record map[string]any
	if json.Unmarshal(line, &record) != nil {
		return "", 0
	}
	recordType, _ := record["type"].(string)
	rank := titleRanks[recordType]
	if rank == 0 {
		return "", 0
	}
	for _, field := range titleFields {
		if value, ok := record[field].(string); ok && strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value), rank
		}
	}
	return "", 0
}

// remember keeps up to titleFingerprint bytes from the start of the file and
// from just before the offset, and the file information after the read. When
// a sample read comes back short or fails, or the file changed during the
// scan other than by growing, the next refresh starts from the beginning.
func (s *titleScan) remember(f *os.File) {
	length := min(s.offset, titleFingerprint)
	s.head = readBytesAt(f, 0, length)
	s.tail = readBytesAt(f, s.offset-length, length)
	info, err := f.Stat()
	if err != nil || int64(len(s.head)) < length || int64(len(s.tail)) < length || !s.unchangedOrGrown(info) {
		s.info = nil
		return
	}
	s.info = info
}

func readBytesAt(f *os.File, offset, length int64) []byte {
	if length <= 0 {
		return nil
	}
	data := make([]byte, length)
	n, err := f.ReadAt(data, offset)
	if err != nil && !errors.Is(err, io.EOF) {
		return nil
	}
	return data[:n]
}

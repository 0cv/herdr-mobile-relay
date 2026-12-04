// Command rex-probe lists the terminals of a Rex server with the agent and
// status the relay would see, then prints changes as Rex reports them. It only
// reads: it never types, resizes or opens anything.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"text/tabwriter"
	"time"

	"github.com/0cv/herdr-mobile-relay/internal/rex"
)

func main() {
	socket := flag.String("socket", "", "Rex server socket (default: $REX_SERVER, then the account's server)")
	once := flag.Bool("once", false, "list terminals and exit without following changes")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx, os.Stdout, *socket, *once); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, "rex-probe:", err)
		os.Exit(1)
	}
}

type terminal struct {
	sessionID, windowID, blockID string
	foreground                   *rex.Process
	records                      map[string]rex.StatusRecord
}

func (t *terminal) sortedRecords() []rex.StatusRecord {
	records := make([]rex.StatusRecord, 0, len(t.records))
	for _, r := range t.records {
		records = append(records, r)
	}
	sort.Slice(records, func(i, j int) bool { return records[i].ID < records[j].ID })
	return records
}

func (t *terminal) program() string {
	if t.foreground == nil {
		return "-"
	}
	if t.foreground.Argv0 != "" {
		return strings.TrimPrefix(filepath.Base(t.foreground.Argv0), "-")
	}
	return t.foreground.Name
}

type view struct{ agent, source, status, detail string }

func (t *terminal) view() view {
	records := t.sortedRecords()
	kind, source := rex.AgentKind(t.foreground, records)
	status, record := rex.Status(records)
	detail := record.Msg
	if record.Kind != "" {
		detail = strings.TrimSpace(record.Kind + ": " + detail)
	}
	if kind == "" {
		kind, source = "-", "-"
	}
	return view{agent: kind, source: source, status: status, detail: detail}
}

type probe struct {
	conn      *rex.Conn
	out       io.Writer
	sessions  map[string]string
	windows   map[string]string
	terminals map[string]*terminal
}

func run(ctx context.Context, out io.Writer, socket string, once bool) error {
	if socket == "" {
		var err error
		if socket, err = rex.Socket(); err != nil {
			return err
		}
	}
	dialCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
	conn, err := rex.Dial(dialCtx, socket, "rex-probe", "0")
	cancel()
	if err != nil {
		return fmt.Errorf("connecting to Rex at %s: %w", socket, err)
	}
	defer conn.Close()

	p := &probe{conn: conn, out: out, sessions: map[string]string{}, windows: map[string]string{}, terminals: map[string]*terminal{}}
	var attached struct {
		Sessions []sessionInfo `json:"sessions"`
	}
	seq, err := conn.Call(ctx, "session.attach_all", map[string]string{"event_scope": "all"}, &attached)
	if err != nil {
		return err
	}
	for _, s := range attached.Sessions {
		p.sessions[s.SessionID] = s.Label
		if err := p.loadSession(ctx, s.SessionID); err != nil {
			return err
		}
	}
	p.printTable()
	if once {
		return nil
	}
	fmt.Fprintln(out, "\nFollowing changes. Press Ctrl-C to stop.")
	for {
		e, err := conn.NextEvent(ctx)
		if err != nil {
			return err
		}
		if e.Seq <= seq {
			continue
		}
		if err := p.apply(ctx, e); err != nil {
			p.logf(nil, "error: %v", err)
		}
	}
}

type sessionInfo struct {
	SessionID string `json:"session_id"`
	Label     string `json:"label"`
}

func (p *probe) loadWindows(ctx context.Context, sessionID string) error {
	var v struct {
		Windows []struct {
			WindowID string `json:"window_id"`
			Label    string `json:"label"`
		} `json:"windows"`
	}
	if _, err := p.conn.Call(ctx, "session.view", map[string]string{"session_id": sessionID}, &v); err != nil {
		return err
	}
	for _, w := range v.Windows {
		p.windows[w.WindowID] = w.Label
	}
	return nil
}

// loadSession reads the session's windows and every terminal not yet known.
func (p *probe) loadSession(ctx context.Context, sessionID string) error {
	if err := p.loadWindows(ctx, sessionID); err != nil {
		return err
	}
	var blocks struct {
		Blocks []struct {
			BlockID     string `json:"block_id"`
			CreatorName string `json:"creator_name"`
			WindowID    string `json:"window_id"`
		} `json:"blocks"`
	}
	if _, err := p.conn.Call(ctx, "session.list_blocks", map[string]string{"session_id": sessionID}, &blocks); err != nil {
		return err
	}
	for _, b := range blocks.Blocks {
		if b.CreatorName != rex.TerminalCreator || p.terminals[b.BlockID] != nil {
			continue
		}
		t := &terminal{sessionID: sessionID, windowID: b.WindowID, blockID: b.BlockID, records: map[string]rex.StatusRecord{}}
		var process struct {
			Foreground *rex.Process `json:"foreground"`
		}
		if err := p.conn.CallBlock(ctx, sessionID, b.BlockID, rex.TerminalCreator+".process", nil, &process); err != nil {
			return err
		}
		t.foreground = process.Foreground
		var status struct {
			Records []rex.StatusRecord `json:"records"`
		}
		if err := p.conn.CallBlock(ctx, sessionID, b.BlockID, rex.TerminalCreator+".program_status", nil, &status); err != nil {
			return err
		}
		for _, r := range status.Records {
			t.records[r.ID] = r
		}
		p.terminals[b.BlockID] = t
	}
	return nil
}

func shortID(id string) string {
	if len(id) < 6 {
		return id
	}
	return id[len(id)-6:]
}

func (p *probe) where(t *terminal) string {
	return p.sessions[t.sessionID] + "/" + p.windows[t.windowID]
}

func (p *probe) printTable() {
	terminals := make([]*terminal, 0, len(p.terminals))
	for _, t := range p.terminals {
		terminals = append(terminals, t)
	}
	sort.Slice(terminals, func(i, j int) bool {
		return p.where(terminals[i])+terminals[i].blockID < p.where(terminals[j])+terminals[j].blockID
	})
	w := tabwriter.NewWriter(p.out, 0, 0, 2, ' ', 0)
	fmt.Fprintln(w, "SESSION/WINDOW\tBLOCK\tPROGRAM\tAGENT\tVIA\tSTATUS\tDETAIL\tREPORTED\tCWD")
	for _, t := range terminals {
		v := t.view()
		reported, cwd := "-", "-"
		if _, r := rex.Status(t.sortedRecords()); !r.UpdatedAt.IsZero() {
			reported = time.Since(r.UpdatedAt).Round(time.Second).String() + " ago"
		}
		if t.foreground != nil && t.foreground.Cwd != "" {
			cwd = t.foreground.Cwd
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\t%s\n",
			p.where(t), shortID(t.blockID), t.program(), v.agent, v.source, v.status, orDash(v.detail), reported, cwd)
	}
	w.Flush()
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}

func (p *probe) logf(t *terminal, format string, args ...any) {
	prefix := time.Now().Format("15:04:05.000")
	if t != nil {
		prefix += "  " + p.where(t) + "  " + shortID(t.blockID) + "  " + t.view().agent
	}
	fmt.Fprintf(p.out, prefix+"  "+format+"\n", args...)
}

func (p *probe) apply(ctx context.Context, e rex.Event) error {
	switch e.Type {
	case "session_created":
		var created struct {
			Session sessionInfo `json:"session"`
		}
		if err := json.Unmarshal(e.Payload, &created); err != nil {
			return err
		}
		p.sessions[created.Session.SessionID] = created.Session.Label
		p.logf(nil, "session %q created", created.Session.Label)
		return p.loadSession(ctx, created.Session.SessionID)
	case "session_destroyed":
		var destroyed struct {
			SessionID string `json:"session_id"`
		}
		if err := json.Unmarshal(e.Payload, &destroyed); err != nil {
			return err
		}
		p.logf(nil, "session %q destroyed", p.sessions[destroyed.SessionID])
		for id, t := range p.terminals {
			if t.sessionID == destroyed.SessionID {
				delete(p.terminals, id)
			}
		}
		return nil
	case "session_event":
		var se struct {
			SessionID string `json:"session_id"`
			Event     struct {
				Type    string          `json:"type"`
				Payload json.RawMessage `json:"payload"`
			} `json:"event"`
		}
		if err := json.Unmarshal(e.Payload, &se); err != nil {
			return err
		}
		return p.applySessionEvent(ctx, se.SessionID, se.Event.Type, se.Event.Payload)
	}
	return nil
}

func (p *probe) applySessionEvent(ctx context.Context, sessionID, typ string, payload json.RawMessage) error {
	switch typ {
	case "session_label_changed":
		var changed struct {
			Label string `json:"label"`
		}
		if err := json.Unmarshal(payload, &changed); err != nil {
			return err
		}
		p.sessions[sessionID] = changed.Label
	case "window_created", "window_label_changed":
		return p.loadWindows(ctx, sessionID)
	case "block_created":
		return p.loadSession(ctx, sessionID)
	case "block_closed":
		var closed struct {
			BlockID string `json:"block_id"`
		}
		if err := json.Unmarshal(payload, &closed); err != nil {
			return err
		}
		if t := p.terminals[closed.BlockID]; t != nil {
			p.logf(t, "terminal closed")
			delete(p.terminals, closed.BlockID)
		}
	case "block_event":
		var be struct {
			BlockID string          `json:"block_id"`
			Name    string          `json:"name"`
			Payload json.RawMessage `json:"payload"`
		}
		if err := json.Unmarshal(payload, &be); err != nil {
			return err
		}
		if p.terminals[be.BlockID] == nil {
			if err := p.loadSession(ctx, sessionID); err != nil {
				return err
			}
		}
		if t := p.terminals[be.BlockID]; t != nil {
			return p.applyTerminalEvent(t, be.Name, be.Payload)
		}
	}
	return nil
}

func (p *probe) applyTerminalEvent(t *terminal, name string, payload json.RawMessage) error {
	before, program := t.view(), t.program()
	switch name {
	case "program_status_changed":
		var changed struct {
			ID     string           `json:"id"`
			Record rex.StatusRecord `json:"record"`
		}
		if err := json.Unmarshal(payload, &changed); err != nil {
			return err
		}
		t.records[changed.ID] = changed.Record
		r := changed.Record
		p.logf(t, "report id=%q state=%s kind=%s app=%s msg=%q  delay %s",
			r.ID, r.State, orDash(r.Kind), orDash(r.App), r.Msg, time.Since(r.UpdatedAt).Round(time.Millisecond))
	case "program_status_removed":
		var removed struct {
			IDs    []string `json:"ids"`
			Reason string   `json:"reason"`
		}
		if err := json.Unmarshal(payload, &removed); err != nil {
			return err
		}
		for _, id := range removed.IDs {
			delete(t.records, id)
		}
		p.logf(t, "records %q removed (%s)", removed.IDs, removed.Reason)
	case "process_changed":
		var changed struct {
			Foreground *rex.Process `json:"foreground"`
		}
		if err := json.Unmarshal(payload, &changed); err != nil {
			return err
		}
		t.foreground = changed.Foreground
		if now := t.program(); now != program {
			p.logf(t, "program %s -> %s", program, now)
		}
	default:
		return nil
	}
	after := t.view()
	if after.agent != before.agent {
		p.logf(t, "agent %s -> %s (via %s)", before.agent, after.agent, after.source)
	}
	if after.status != before.status || after.detail != before.detail {
		p.logf(t, "status %s -> %s %s", before.status, after.status, after.detail)
	}
	return nil
}

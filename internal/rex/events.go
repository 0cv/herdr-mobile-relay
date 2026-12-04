package rex

import (
	"context"
	"encoding/json"

	"github.com/0cv/herdr-mobile-relay/internal/herdr"
)

type topologyStream struct {
	client *Client
	conn   *Conn
	seq    int64
}

// Events reads the full topology, then returns it again after each change
// that can affect it.
func (c *Client) Events(ctx context.Context) (herdr.TopologySnapshot, herdr.TopologyStream, error) {
	readCtx, cancel := withDefaultTimeout(ctx)
	defer cancel()
	conn, sessions, seq, err := c.connect(readCtx, "all")
	if err != nil {
		return herdr.TopologySnapshot{}, nil, err
	}
	t, err := c.readTopology(readCtx, conn, sessions)
	if err != nil {
		conn.Close()
		return herdr.TopologySnapshot{}, nil, err
	}
	return t.snapshot(), &topologyStream{client: c, conn: conn, seq: seq}, nil
}

func (s *topologyStream) Next(ctx context.Context) (herdr.TopologySnapshot, error) {
	for {
		e, err := s.conn.NextEvent(ctx)
		if err != nil {
			return herdr.TopologySnapshot{}, err
		}
		if e.Seq <= s.seq || !changesTopology(e) {
			continue
		}
		// The read below already includes everything queued so far.
		s.conn.dropQueuedEvents()
		readCtx, cancel := withDefaultTimeout(ctx)
		var sessions struct {
			Sessions []sessionInfo `json:"sessions"`
		}
		if _, err := s.conn.Call(readCtx, "session.list", nil, &sessions); err != nil {
			cancel()
			return herdr.TopologySnapshot{}, err
		}
		t, err := s.client.readTopology(readCtx, s.conn, sessions.Sessions)
		cancel()
		if err != nil {
			return herdr.TopologySnapshot{}, err
		}
		return t.snapshot(), nil
	}
}

func (s *topologyStream) Close() error {
	return s.conn.Close()
}

var terminalEvents = map[string]bool{
	"program_status_changed": true,
	"program_resume_changed": true,
	"program_status_removed": true,
	"process_changed":        true,
}

// changesTopology reports whether an event can change sessions, windows,
// terminals, foreground programs or status reports. An event it can't read
// counts as a change.
func changesTopology(e Event) bool {
	switch e.Type {
	case "session_created", "session_destroyed", "session_moved", "event_dropped":
		return true
	case "session_event":
	default:
		return false
	}
	var se struct {
		Event struct {
			Type    string          `json:"type"`
			Payload json.RawMessage `json:"payload"`
		} `json:"event"`
	}
	if json.Unmarshal(e.Payload, &se) != nil {
		return true
	}
	switch se.Event.Type {
	case "session_view_changed", "session_label_changed", "block_created", "block_closed":
		return true
	case "block_event":
		var be struct {
			Name string `json:"name"`
		}
		return json.Unmarshal(se.Event.Payload, &be) != nil || terminalEvents[be.Name]
	}
	return false
}

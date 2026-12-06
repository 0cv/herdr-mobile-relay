package rex

import (
	"context"
	"encoding/json"
	"sync"
	"time"

	"github.com/0cv/herdr-mobile-relay/internal/herdr"
	"github.com/0cv/herdr-mobile-relay/internal/panesize"
)

type sizedPane struct {
	terminal
	leases                      panesize.Leases
	baselineRows, columns, rows int
	resizedAt                   time.Time
}

type PaneSizer struct {
	mu     sync.Mutex
	client *Client
	panes  map[string]*sizedPane
	gone   map[string]bool
	closed bool
	now    func() time.Time
}

func NewPaneSizer(client *Client) *PaneSizer {
	return &PaneSizer{client: client, panes: make(map[string]*sizedPane), gone: make(map[string]bool), now: time.Now}
}

func (m *PaneSizer) Available() bool { return m != nil && m.client != nil }

func (m *PaneSizer) Leased(paneID, terminalID string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.panes[paneID]
	return !m.closed && s != nil && terminalID != "" && s.pane == terminalID &&
		s.leases.HeldAt(m.now())
}

func (m *PaneSizer) drop(id string, gone bool) {
	if s := m.panes[id]; s != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		if !gone {
			_, _ = s.conn.Call(ctx, "session.disown_block", map[string]any{"session_id": s.session, "block_ids": []string{id}}, nil)
		}
		cancel()
		s.conn.Close()
		delete(m.panes, id)
	}
	if gone {
		m.gone[id] = true
	}
}

func (m *PaneSizer) watch(s *sizedPane) {
	for {
		e, err := s.conn.NextEvent(context.Background())
		if err != nil || e.Type == "event_dropped" {
			break
		}
		if e.Type != "session_event" {
			continue
		}
		var se struct {
			Event struct {
				Type    string
				Payload struct {
					BlockID string `json:"block_id"`
				}
			}
		}
		if json.Unmarshal(e.Payload, &se) == nil && se.Event.Type == "block_closed" && se.Event.Payload.BlockID == s.pane {
			break
		}
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.panes[s.pane] == s {
		m.drop(s.pane, true)
	}
}

func (m *PaneSizer) reconcile(ctx context.Context, id string, s *sizedPane, newLease bool) error {
	cols, rows := s.leases.TargetAt(m.now(), s.baselineRows)
	if cols == 0 {
		m.drop(id, false)
		return nil
	}
	if !newLease && cols == s.columns && rows == s.rows {
		return nil
	}
	// A desktop takeover stands until a new lease or a different target needs the block.
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	_, err := s.conn.Call(ctx, "session.own_block", map[string]any{"mode": "take", "session_id": s.session, "block_ids": []string{id}}, nil)
	if err == nil {
		err = s.call(ctx, "resize", map[string]int{"columns": cols, "rows": rows}, nil)
	}
	if err != nil {
		m.drop(id, true)
		return panesize.ErrTerminalGone
	}
	if cols != s.columns || rows != s.rows {
		s.resizedAt = m.now()
	}
	s.columns, s.rows = cols, rows
	return nil
}

func (m *PaneSizer) Acquire(ctx context.Context, clientID, paneID string, columns, rows int) (int, int, error) {
	if !m.Available() {
		return 0, 0, panesize.ErrUnavailable
	}
	if err := panesize.ValidateLease(clientID, paneID, columns, rows); err != nil {
		return 0, 0, err
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return 0, 0, panesize.ErrClosed
	}
	if ctx.Err() != nil {
		return 0, 0, panesize.ErrLeaseOwnerGone
	}
	if m.gone[paneID] {
		delete(m.gone, paneID)
		return 0, 0, panesize.ErrTerminalGone
	}
	opCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	s := m.panes[paneID]
	newPane := s == nil
	if newPane {
		t, err := m.client.openTerminal(opCtx, paneID)
		if err != nil {
			return 0, 0, err
		}
		_, err = t.conn.Call(opCtx, "session.attach", map[string]string{"session_id": t.session}, nil)
		var size struct{ Columns, Rows int }
		if err == nil {
			err = t.call(opCtx, "size", nil, &size)
		}
		if err != nil || size.Rows <= 0 || size.Rows > 65535 {
			t.conn.Close()
			if err != nil {
				return 0, 0, err
			}
			return 0, 0, panesize.ErrSizeUnavailable
		}
		s = &sizedPane{terminal: t, baselineRows: size.Rows, columns: size.Columns, rows: size.Rows, leases: make(panesize.Leases)}
	}
	if err := herdr.CheckDispatch(opCtx); err != nil {
		if newPane {
			s.conn.Close()
		}
		return 0, 0, err
	}
	if newPane {
		m.panes[paneID] = s
		go m.watch(s)
	}
	now := m.now()
	prev := s.leases[clientID]
	s.leases[clientID] = panesize.Lease{Columns: columns, Rows: rows, ExpiresAt: m.now().Add(panesize.LeaseTTL)}
	cols, height := s.leases.TargetAt(m.now(), s.baselineRows)
	if err := m.reconcile(opCtx, paneID, s, !prev.ExpiresAt.After(now)); err != nil {
		delete(m.gone, paneID)
		return 0, 0, err
	}
	if ctx.Err() != nil {
		delete(s.leases, clientID)
		_ = m.reconcile(context.Background(), paneID, s, false)
		return 0, 0, panesize.ErrLeaseOwnerGone
	}
	return cols, height, nil
}

func (m *PaneSizer) Release(ctx context.Context, clientID, paneID string, immediate bool) error {
	if clientID == "" || paneID == "" {
		return panesize.ErrInvalidLease
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.gone[paneID] {
		delete(m.gone, paneID)
		return panesize.ErrTerminalGone
	}
	s := m.panes[paneID]
	if s == nil {
		return nil
	}
	if err := herdr.CheckDispatch(ctx); err != nil {
		return err
	}
	s.leases.Release(clientID, immediate, m.now())
	return m.reconcile(ctx, paneID, s, false)
}

func (m *PaneSizer) ReleaseClient(ctx context.Context, clientID string) error {
	if clientID == "" {
		return panesize.ErrInvalidLease
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, s := range m.panes {
		if _, ok := s.leases[clientID]; !ok {
			continue
		}
		delete(s.leases, clientID)
		_ = m.reconcile(ctx, id, s, false)
	}
	return nil
}

func (m *PaneSizer) sweep(ctx context.Context) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, s := range m.panes {
		s.leases.RemoveExpired(m.now())
		_ = m.reconcile(ctx, id, s, false)
	}
}

func (m *PaneSizer) Run(ctx context.Context) {
	tick := time.NewTicker(time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
			m.sweep(ctx)
		}
	}
}

func (m *PaneSizer) Shutdown(context.Context) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.closed = true
	for id := range m.panes {
		m.drop(id, false)
	}
	return nil
}

func (m *PaneSizer) ReadGeometry(clientID, paneID string) (int, int, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.panes[paneID]
	if m.closed || s == nil {
		return 0, 0, false
	}
	if _, ok := s.leases.ActiveAt(m.now())[clientID]; !ok {
		return 0, 0, false
	}
	cols, rows := s.leases.TargetAt(m.now(), s.baselineRows)
	return cols, rows, true
}

func (m *PaneSizer) ResizedWithin(paneID string, window time.Duration) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	s := m.panes[paneID]
	return !m.closed && s != nil && !s.resizedAt.IsZero() && m.now().Sub(s.resizedAt) < window
}

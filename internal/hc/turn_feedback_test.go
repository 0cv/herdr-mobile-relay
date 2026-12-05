package hc_test

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net"
	"reflect"
	"sync/atomic"
	"testing"
	"time"

	"github.com/0cv/herdr-mobile-relay/internal/coordinator"
	"github.com/0cv/herdr-mobile-relay/internal/hc"
	"github.com/0cv/herdr-mobile-relay/internal/herdr"
	"github.com/0cv/herdr-mobile-relay/internal/protocol"
)

func TestTurnFeedbackCommandResults(t *testing.T) {
	for _, tc := range []struct {
		name, action, method string
		reply, want          string
		refuse               string
	}{
		{"stopped", "interrupt_turn", "terminal.interrupt", `{"outcome":"stopped","key":"esc"}`, `{"outcome":"stopped"}`, ""},
		{"exited", "interrupt_turn", "terminal.interrupt", `{"outcome":"exited"}`, `{"outcome":"exited"}`, ""},
		{"still working", "interrupt_turn", "terminal.interrupt", `{"outcome":"still_working"}`, `{"outcome":"still_working"}`, ""},
		{"unknown", "interrupt_turn", "terminal.interrupt", `{"outcome":"unknown"}`, `{"outcome":"unknown"}`, ""},
		{"missing outcome", "interrupt_turn", "terminal.interrupt", `{}`, `{"outcome":"unknown"}`, ""},
		{"permission lost", "interrupt_turn", "terminal.interrupt", "", "", "permission"},
		{"target replaced", "interrupt_turn", "terminal.interrupt", "", "", "target"},
		{"already idle", "interrupt_turn", "terminal.interrupt", "", "", "idle"},
		{"started", "submit_prompt", "terminal.send", `{"turn":7,"started":true}`, `{"started":true}`, ""},
		{"did not start", "submit_prompt", "terminal.send", `{"turn":7,"started":false}`, `{"started":false}`, ""},
		{"could not tell", "submit_prompt", "terminal.send", `{"turn":7,"started":null}`, `null`, ""},
		{"missing started", "submit_prompt", "terminal.send", `{"turn":7}`, `null`, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			state := coordinator.NewState(slog.Default())
			dispatcher := make(chan *coordinator.Dispatcher, 1)
			var writes atomic.Int32
			client := hc.New(hc.FakeCore(t, 1, func(conn net.Conn, req hc.FakeRequest) {
				switch req.Method {
				case "doc.get":
					hc.Reply(conn, req.ID, "result", json.RawMessage(`{"value":{}}`))
					return
				case "terminal.list":
					terminal := map[string]any{
						"address": "t7", "pid": 77, "state": "live", "reported": true,
						"status": map[string]string{"state": "working", "app": "codex"},
					}
					if tc.action == "submit_prompt" {
						terminal["turn"] = 7
					}
					hc.Reply(conn, req.ID, "result", map[string]any{"terminals": []any{terminal}})
					return
				}
				writes.Add(1)
				params := map[string]any{"terminal": "t7"}
				if tc.action == "submit_prompt" {
					params["force"], params["text"] = true, "hello"
				}
				if req.Method != tc.method || !reflect.DeepEqual(req.Params, params) {
					t.Errorf("unexpected RPC: %+v", req)
				}
				if tc.name == "exited" {
					state.CommitInventory(nil, state.RevisionCounter())
					(<-dispatcher).PruneSlots(nil)
				}
				hc.Reply(conn, req.ID, "result", json.RawMessage(tc.reply))
			}))
			pollCtx, stopPoll := context.WithTimeout(t.Context(), 5*time.Second)
			defer stopPoll()
			poller := coordinator.NewPoller(client, state, time.Hour, slog.Default())
			poller.SetOnInventoryChange(func() error { stopPoll(); return nil })
			poller.Run(pollCtx)
			initial, ok := state.Agent("t7")
			if !ok {
				t.Fatal("working terminal missing from inventory")
			}
			commit := func(terminal, status string) {
				state.CommitInventory([]*coordinator.AgentState{{PaneID: "t7", TerminalID: terminal, Agent: "codex", Status: status}}, state.RevisionCounter())
			}
			d := coordinator.NewDispatcher(client, state, nil, slog.Default())
			t.Cleanup(func() { _ = d.Close(context.Background()) })
			d.PruneSlots(map[string]bool{"t7": true})
			dispatcher <- d
			ctx := herdr.WithDispatchCheck(t.Context(), func() error {
				switch tc.refuse {
				case "permission":
					return errors.New("device is no longer authorized")
				case "target":
					commit("replacement", "working")
				case "idle":
					commit(initial.TerminalID, "idle")
				}
				return nil
			})
			result := d.Handle(ctx, protocol.Inbound{Type: tc.action, RequestID: "test", PaneID: "t7", Text: "hello"})
			if tc.refuse != "" {
				if result.OK || writes.Load() != 0 || tc.refuse != "target" && result.Phase != "not_started" {
					t.Fatalf("result = %+v, writes = %d", result, writes.Load())
				}
				return
			}
			data, err := json.Marshal(coordinator.CommandResultMessage(result)["data"])
			if err != nil || !result.OK || string(data) != tc.want || writes.Load() != 1 {
				t.Fatalf("result = %+v, data = %s, writes = %d, error = %v", result, data, writes.Load(), err)
			}
		})
	}
}

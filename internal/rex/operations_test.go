package rex

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/0cv/herdr-mobile-relay/internal/herdr"
)

func TestScreenSources(t *testing.T) {
	for _, tt := range []struct {
		name, format, wantFormat, want string
		unwrap, visible                bool
	}{
		{"unwrapped", "ansi", "vt", "last", true, false},
		{"recent", "other", "text", "last", false, false},
		{"visible", "ansi", "vt", "second\nlast", false, true},
		{"probe", "text", "text", "second\nlast", false, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			f, path := newFakeRex(t)
			data := strings.Repeat("old\n", 100000) + "\r\n" + strings.Repeat("x", 9000) + "second\r\nlast"
			want := tt.want
			if tt.visible {
				want = strings.Repeat("x", 9000) + want
			}
			var offsets []int
			f.update(func() {
				apiSession(f)
				f.operation = func(method string, p map[string]any) (any, string) {
					args := p["args"].(map[string]any)
					switch method {
					case TerminalCreator + ".size":
						return map[string]int{"rows": 2}, ""
					case TerminalCreator + ".format":
						if (args["format"] != tt.wantFormat && !(tt.name == "probe" && args["format"] == "vt")) || args["unwrap"] != tt.unwrap || args["max_bytes"].(float64) <= 0 {
							t.Errorf("format args: %v", args)
						}
						return map[string]any{"content": "old", "total": len(data), "id": 7}, ""
					case TerminalCreator + ".blob_read":
						off := int(args["offset"].(float64))
						offsets = append(offsets, off)
						if off < len(data)-32768 || args["id"] != float64(7) {
							t.Errorf("unexpected blob read %v", args)
						}
						end := min(len(data), off+2048)
						return map[string]any{"data": data[off:end], "eof": end == len(data)}, ""
					}
					return nil, "bad_request"
				}
			})
			c := New(path)
			ctx := testContext(t)
			var r herdr.PaneRead
			var err error
			switch tt.name {
			case "unwrapped":
				r, err = c.ReadPane(ctx, "block:1", 1, tt.format)
			case "recent":
				r, err = c.ReadPaneRecent(ctx, "block:1", 1, tt.format)
			case "visible":
				r, err = c.ReadPaneVisible(ctx, "block:1", 5, tt.format)
			case "probe":
				r.Content, err = c.ProbePaneVisible(ctx, "block:1", 5, tt.format)
			}
			if err != nil || string(r.Content) != want || r.Truncated == tt.visible {
				t.Fatalf("read: %q truncated=%v err=%v", r.Content, r.Truncated, err)
			}
			f.update(func() {
				if len(offsets) < 2 {
					t.Errorf("blob reads: %v", offsets)
				}
			})
		})
	}
}

func TestInputOperationsStayTogether(t *testing.T) {
	f, path := newFakeRex(t)
	var events []string
	f.update(func() {
		apiSession(f)
		f.operation = func(method string, p map[string]any) (any, string) {
			if method != "block.event" {
				return nil, "bad_request"
			}
			event := p["event"].(map[string]any)
			payload := event["payload"].(map[string]any)
			value, _ := payload["text"].(string)
			if event["type"] == "key" {
				value = payload["key"].(string)
			}
			events = append(events, p["block_id"].(string)+":"+value)
			return struct{}{}, ""
		}
	})
	c := New(path)
	ctx := testContext(t)
	ready, release := make(chan struct{}), make(chan struct{})
	checks := 0
	guard := herdr.WithDispatchCheck(ctx, func() error {
		checks++
		if checks > 1 {
			return nil
		}
		close(ready)
		select {
		case <-release:
			return nil
		case <-ctx.Done():
			return ctx.Err()
		}
	})
	first, second := make(chan error, 1), make(chan error, 1)
	go func() { first <- c.Prompt(guard, "block:1", "one\ntwo") }()
	select {
	case <-ready:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	go func() { second <- c.SendInput(ctx, "block:1", herdr.PaneInput{Text: "later", Keys: []string{"Tab"}}) }()
	if err := c.SendText(ctx, "block:2", "other"); err != nil {
		t.Fatal(err)
	}
	close(release)
	for _, result := range []chan error{first, second} {
		if err := <-result; err != nil {
			t.Fatal(err)
		}
	}
	f.update(func() {
		want := []string{"block:2:other", "block:1:one\ntwo", "block:1:enter", "block:1:later", "block:1:tab"}
		if !reflect.DeepEqual(events, want) {
			t.Errorf("events = %q", events)
		}
		events = nil
	})
	t.Run("authorization lost after paste", func(t *testing.T) {
		revoked := errors.New("revoked")
		guard := herdr.WithDispatchCheck(ctx, func() error {
			var err error
			f.update(func() {
				if len(events) > 0 {
					err = revoked
				}
			})
			return err
		})
		if err := c.Prompt(guard, "block:1", "draft"); !errors.Is(err, herdr.ErrPartiallyApplied) || !errors.Is(err, revoked) {
			t.Errorf("error = %v, want partial application and revoked", err)
		}
		f.update(func() {
			if want := []string{"block:1:draft"}; !reflect.DeepEqual(events, want) {
				t.Errorf("events = %q, want %q", events, want)
			}
		})
	})
}

func TestInputFailuresSayWhetherAnythingWasTyped(t *testing.T) {
	f, path := newFakeRex(t)
	f.update(func() {
		apiSession(f)
		f.operation = func(method string, p map[string]any) (any, string) {
			if p["event"].(map[string]any)["type"] == "key" {
				return nil, "internal"
			}
			return struct{}{}, ""
		}
	})
	c := New(path)
	ctx := testContext(t)

	err := c.Prompt(ctx, "block:9", "hello")
	if !errors.Is(err, herdr.ErrNotStarted) || errors.Is(err, herdr.ErrDispatchedUnknown) {
		t.Fatalf("prompt to a missing terminal = %v, want not started", err)
	}
	err = c.SendKeys(ctx, "block:1", []string{"Enter"})
	if !errors.Is(err, herdr.ErrDispatchedUnknown) || errors.Is(err, herdr.ErrPartiallyApplied) {
		t.Fatalf("failed first key = %v, want dispatched unknown", err)
	}
	err = c.Prompt(ctx, "block:1", "hello")
	if !errors.Is(err, herdr.ErrPartiallyApplied) {
		t.Fatalf("Enter failing after the paste = %v, want partially applied", err)
	}
}

func TestKeyEncoding(t *testing.T) {
	for _, tt := range []struct {
		name, key, mods string
		code            rune
	}{{"Escape", "escape", "", 0}, {"Enter", "enter", "", 0}, {"Tab", "tab", "", 0}, {"Backspace", "backspace", "", 0}, {"Up", "arrow_up", "", 0}, {"Down", "arrow_down", "", 0}, {"Right", "arrow_right", "", 0}, {"Left", "arrow_left", "", 0}, {"PageUp", "page_up", "", 0}, {"PageDown", "page_down", "", 0}, {"Ctrl+Alt+Shift+Home", "home", "shift+ctrl+alt", 0}, {"End", "end", "", 0}, {"Ctrl+C", "key_c", "ctrl", 'c'}, {"shift+Tab", "tab", "shift", 0}, {"F24", "f24", "", 0}} {
		k, err := encodeKey(tt.name)
		if err != nil || k.Action != "press" || k.Key != tt.key || k.Mods != tt.mods || k.Code != tt.code {
			t.Errorf("%s: %+v, %v", tt.name, k, err)
		}
	}
}

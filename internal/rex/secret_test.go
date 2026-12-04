package rex

import (
	"errors"
	"testing"

	"github.com/0cv/herdr-mobile-relay/internal/herdr"
)

func TestSecretRequiresExplicitNoEcho(t *testing.T) {
	for _, tc := range []struct {
		name                  string
		mode                  any
		modeError, writeError string
		writes                int
	}{
		{"off", map[string]bool{"echo": false}, "", "", 1}, {"on", map[string]bool{"echo": true}, "", "", 0}, {"missing", struct{}{}, "", "", 0}, {"null", map[string]any{"echo": nil}, "", "", 0}, {"error", nil, "not_found", "", 0}, {"write failed", map[string]bool{"echo": false}, "", "not_found", 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, path := newFakeRex(t)
			writes := 0
			f.update(func() {
				apiSession(f)
				f.operation = func(method string, p map[string]any) (any, string) {
					switch method {
					case TerminalCreator + ".input_mode":
						return tc.mode, tc.modeError
					case TerminalCreator + ".write":
						writes++
						if p["args"].(map[string]any)["data"] != "private\r" {
							t.Error("incorrect write")
						}
						return struct{}{}, tc.writeError
					}
					t.Errorf("unexpected %s", method)
					return nil, "bad_request"
				}
			})
			err := New(path).SendSecret(t.Context(), "block:1", "private")
			f.update(func() {
				if writes != tc.writes {
					t.Errorf("writes=%d", writes)
				}
			})
			switch {
			case tc.writes == 0:
				if !errors.Is(err, herdr.ErrNotStarted) || !herdr.IsRefused(err) {
					t.Fatal(err)
				}
			case tc.writeError != "":
				if !errors.Is(err, herdr.ErrDispatchedUnknown) {
					t.Fatal(err)
				}
			default:
				if err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

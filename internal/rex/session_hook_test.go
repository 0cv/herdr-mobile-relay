package rex_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/0cv/herdr-mobile-relay/internal/agentsession"
)

func TestConversationHook(t *testing.T) {
	if filepath.Base(os.Args[0]) != "claude" {
		t.Skip("terminal subprocess")
	}
	agentsession.Run("claude", os.Stdin)
}

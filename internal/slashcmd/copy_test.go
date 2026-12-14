package slashcmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCopyProfileForVerifiedAgents(t *testing.T) {
	for _, agent := range []string{
		"hermes", "hermes-agent", "claude", "claude-code", "codex", "kimi", "omp", "pi", "pi-coding-agent", "qoder", "qodercli",
	} {
		profile, ok := CopyProfileFor("", agent)
		if !ok || profile.Confirmation == nil || profile.Composer == nil {
			t.Fatalf("CopyProfileFor(%q) = %+v, %v; want a complete profile", agent, profile, ok)
		}
	}
}

func TestCopyProfileConfirmationCounts(t *testing.T) {
	profile, ok := CopyProfileFor("claude", "")
	if !ok {
		t.Fatal("missing Claude copy profile")
	}
	chars, lines, matched := profile.ConfirmationCounts("⎿ Copied to clipboard (44 characters, 1 lines)")
	if !matched || chars != 44 || lines != 1 {
		t.Fatalf("ConfirmationCounts() = (%d, %d, %v), want (44, 1, true)", chars, lines, matched)
	}
	if _, _, matched := profile.ConfirmationCounts("Copied to clipboard (not counted)"); matched {
		t.Fatal("ConfirmationCounts() accepted an uncounted confirmation")
	}

	kimi, ok := CopyProfileFor("kimi", "")
	if !ok {
		t.Fatal("missing Kimi copy profile")
	}
	chars, lines, matched = kimi.ConfirmationCounts("Copied to clipboard (28 characters).")
	if !matched || chars != 28 || lines != -1 {
		t.Fatalf("Kimi ConfirmationCounts() = (%d, %d, %v), want (28, -1, true)", chars, lines, matched)
	}

	hermes, ok := CopyProfileFor("hermes", "")
	if !ok {
		t.Fatal("missing Hermes copy profile")
	}
	chars, lines, matched = hermes.ConfirmationCounts("  Copied assistant response #2 to clipboard")
	if !matched || chars != -1 || lines != -1 {
		t.Fatalf("Hermes ConfirmationCounts() = (%d, %d, %v), want (-1, -1, true)", chars, lines, matched)
	}

	codex, ok := CopyProfileFor("codex", "")
	if !ok {
		t.Fatal("missing Codex copy profile")
	}
	chars, lines, matched = codex.ConfirmationCounts("• Copied last message to clipboard")
	if !matched || chars != -1 || lines != -1 {
		t.Fatalf("Codex ConfirmationCounts() = (%d, %d, %v), want (-1, -1, true)", chars, lines, matched)
	}
}

func TestCopyProfilesMatchRecordedConfirmations(t *testing.T) {
	tests := []struct {
		name      string
		agent     string
		wantChars int
		wantLines int
		wantMenu  bool
	}{
		{name: "claude-direct-real.ansi", agent: "claude", wantChars: 2333, wantLines: 13},
		{name: "codex-0.177-confirmation.ansi", agent: "codex", wantChars: 40, wantLines: -1},
		{name: "codex-direct-real.ansi", agent: "codex", wantChars: -1, wantLines: -1},
		{name: "omp-direct-real.ansi", agent: "omp", wantChars: -1, wantLines: -1},
		{name: "omp-confirmation-0.20.ansi", agent: "omp", wantChars: -1, wantLines: -1},
		{name: "pi-direct-real.ansi", agent: "pi", wantChars: -1, wantLines: -1},
		{name: "qoder-direct-real.ansi", agent: "qoder", wantChars: 801, wantLines: 9},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			content, err := os.ReadFile(filepath.Join("..", "copyresponse", "testdata", test.name))
			if err != nil {
				t.Fatal(err)
			}
			profile, ok := CopyProfileFor(test.agent, "")
			if !ok {
				t.Fatalf("missing %s profile", test.agent)
			}
			if got := profile.MenuOpen(string(content)); got != test.wantMenu {
				t.Fatalf("MenuOpen() = %v, want %v", got, test.wantMenu)
			}
			chars, lines, matched := profile.ConfirmationCounts(string(content))
			if !matched || chars != test.wantChars || lines != test.wantLines {
				t.Fatalf("ConfirmationCounts() = (%d, %d, %v), want (%d, %d, true)", chars, lines, matched, test.wantChars, test.wantLines)
			}
		})
	}
}

func TestCopyProfilesMatchRecordedMenusAndPickers(t *testing.T) {
	tests := []struct {
		name   string
		agent  string
		menu   bool
		picker bool
	}{
		{name: "codex-0.177-idle.ansi", agent: "codex"},
		{name: "codex-0.177-copy-typed.ansi", agent: "codex"},
		{name: "codex-0.177-picker.ansi", agent: "codex", picker: true},
		{name: "codex-0.177-confirmation.ansi", agent: "codex"},
		{name: "kimi-copy-menu-real.ansi", agent: "kimi", menu: false},
		{name: "omp-copy-menu-real.ansi", agent: "omp", menu: true},
		{name: "omp-picker-real.ansi", agent: "omp", picker: true},
		{name: "omp-picker-0.20.ansi", agent: "omp", picker: true},
		{name: "omp-idle-0.20.ansi", agent: "omp"},
		{name: "omp-confirmation-0.20.ansi", agent: "omp"},
		{name: "pi-direct-real.ansi", agent: "pi"},
		{name: "qoder-copy-menu-real.ansi", agent: "qoder", menu: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			content, err := os.ReadFile(filepath.Join("..", "copyresponse", "testdata", test.name))
			if err != nil {
				t.Fatal(err)
			}
			profile, ok := CopyProfileFor(test.agent, "")
			if !ok {
				t.Fatalf("missing %s profile", test.agent)
			}
			if got := profile.MenuOpen(string(content)); got != test.menu {
				t.Fatalf("MenuOpen() = %v, want %v", got, test.menu)
			}
			if got := profile.PickerOpen(string(content)); got != test.picker {
				t.Fatalf("PickerOpen() = %v, want %v", got, test.picker)
			}
		})
	}
}

func TestCopyProfileComposerRecognizesIdlePlaceholders(t *testing.T) {
	tests := []struct {
		name  string
		agent string
		want  string
		found bool
	}{
		{name: "codex-0.177-idle.ansi", agent: "codex", want: "", found: true},
		{name: "codex-0.177-copy-typed.ansi", agent: "codex", want: "/copy", found: true},
		{name: "codex-direct-real.ansi", agent: "codex", want: "", found: true},
		{name: "omp-direct-real.ansi", agent: "omp", want: "", found: true},
		{name: "omp-idle-0.20.ansi", agent: "omp", want: "", found: true},
		{name: "omp-confirmation-0.20.ansi", agent: "omp", want: "", found: true},
		{name: "pi-direct-real.ansi", agent: "pi", want: "", found: true},
		{name: "pi-powerline-idle.ansi", agent: "pi", want: "", found: true},
		{name: "pi-default-copy-typed.ansi", agent: "pi", want: "/copy", found: true},
		{name: "pi-powerline-copy-typed.ansi", agent: "pi", want: "/copy", found: true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			content, err := os.ReadFile(filepath.Join("..", "copyresponse", "testdata", test.name))
			if err != nil {
				t.Fatal(err)
			}
			profile, ok := CopyProfileFor(test.agent, "")
			if !ok {
				t.Fatalf("missing %s profile", test.agent)
			}
			got, found := profile.ComposerText(string(content))
			if got != test.want || found != test.found {
				t.Fatalf("ComposerText() = (%q, %v), want (%q, %v)", got, found, test.want, test.found)
			}
		})
	}

	kimi, ok := CopyProfileFor("kimi", "")
	if !ok {
		t.Fatal("missing Kimi copy profile")
	}
	content, err := os.ReadFile(filepath.Join("..", "copyresponse", "testdata", "kimi-copy-menu-real.ansi"))
	if err != nil {
		t.Fatal(err)
	}
	if got, found := kimi.ComposerText(string(content)); got != "/copy" || !found {
		t.Fatalf("Kimi ComposerText() = (%q, %v), want (/copy, true)", got, found)
	}
}

func TestHermesCopyProfileRecognizesAllIdlePlaceholders(t *testing.T) {
	profile, ok := CopyProfileFor("hermes", "")
	if !ok {
		t.Fatal("missing Hermes copy profile")
	}
	placeholders := []string{
		"Ask anything, or type / for commands…",
		"Summarize what's in this folder",
		"Draft a reply to the last email in my inbox",
		"Plan a feature, then build it step by step",
		"Find and fix a failing test",
		"Research this topic and write me a brief",
		"What changed in this repo recently?",
		"Turn these notes into a to-do list",
		"Explain this error and how to fix it",
		"Set a reminder or schedule a recurring task",
		"Type / to browse commands, or Ctrl+P for the palette",
	}
	for _, placeholder := range placeholders {
		t.Run(placeholder, func(t *testing.T) {
			got, found := profile.ComposerText("❯ " + placeholder + "\n")
			if got != "" || !found {
				t.Fatalf("ComposerText() = (%q, %v), want an empty draft for %q", got, found, placeholder)
			}
		})
	}
}

func TestOMPCopyProfileRecognizesLegacyRoundedComposer(t *testing.T) {
	profile, ok := CopyProfileFor("omp", "")
	if !ok {
		t.Fatal("missing OMP copy profile")
	}
	for _, test := range []struct {
		snapshot string
		want     string
	}{
		{snapshot: "completed output\n╰─                              ─╯\n", want: ""},
		{snapshot: "completed output\n╰─ /copy                        ─╯\n", want: "/copy"},
	} {
		if got, found := profile.ComposerText(test.snapshot); !found || got != test.want {
			t.Fatalf("ComposerText() = (%q, %v), want (%q, true)", got, found, test.want)
		}
	}
	menu := "╰─ /copy ─╯\ncopy  Pick text or code\n"
	if !profile.MenuOpen(menu) {
		t.Fatal("MenuOpen() rejected the legacy rounded composer palette")
	}
	recorded, err := os.ReadFile(filepath.Join("..", "copyresponse", "testdata", "omp-direct-v0.19.1.ansi"))
	if err != nil {
		t.Fatal(err)
	}
	if got, found := profile.ComposerText(string(recorded)); !found || got != "" {
		t.Fatalf("recorded v0.19.1 ComposerText() = (%q, %v), want empty composer", got, found)
	}
}

func TestQoderMenuOpenRequiresCurrentComposer(t *testing.T) {
	profile, ok := CopyProfileFor("qoder", "")

	if !ok {
		t.Fatal("missing Qoder copy profile")
	}
	active, err := os.ReadFile(filepath.Join("..", "copyresponse", "testdata", "qoder-copy-menu-real.ansi"))
	if err != nil {
		t.Fatal(err)
	}
	if !profile.MenuOpen(string(active)) {
		t.Fatal("MenuOpen() = false for active Qoder slash menu")
	}
	completed := string(active) + "\n > /copy\n ● Copied to clipboard (801 characters, 9 lines)\n >   Type your message or @path/to/file\n"
	if profile.MenuOpen(completed) {
		t.Fatal("MenuOpen() = true after Qoder returned to a blank composer")
	}
}
func TestPiCopyProfileRequiresVerifiedIdleLayout(t *testing.T) {
	profile, ok := CopyProfileFor("pi", "")
	if !ok {
		t.Fatal("missing Pi copy profile")
	}
	for _, name := range []string{"pi-direct-real.ansi", "pi-default-confirmation.ansi", "pi-powerline-idle.ansi"} {
		content, err := os.ReadFile(filepath.Join("..", "copyresponse", "testdata", name))
		if err != nil {
			t.Fatal(err)
		}
		if !profile.ComposerReady(string(content)) {
			t.Fatalf("ComposerReady() rejected the recorded idle Pi layout %s", name)
		}
	}
	content, err := os.ReadFile(filepath.Join("..", "copyresponse", "testdata", "pi-direct-real.ansi"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(profile.CleanSnapshot(string(content)), "\n")
	typed := false
	for index := len(lines) - 1; index >= 2; index-- {
		if !strings.Contains(lines[index], "──") || strings.TrimSpace(lines[index-1]) != "" ||
			!strings.Contains(lines[index-2], "──") {
			continue
		}
		lines[index-1] = "typed prompt"
		typed = true
		break
	}
	if !typed {
		t.Fatal("recorded Pi fixture has no empty input region")
	}
	if profile.ComposerReady(strings.Join(lines, "\n")) {
		t.Fatal("ComposerReady() accepted Pi text typed in the input region")
	}
	if profile.ComposerReady("❯ \nCopied last agent message to clipboard\n") {
		t.Fatal("ComposerReady() accepted Pi output without its idle layout")
	}
	rule := strings.Repeat("─", 40)
	noticeAbovePrompt := strings.Join([]string{rule, "", rule, "typed prompt", rule, "~/demo-project"}, "\n")
	if profile.ComposerReady(noticeAbovePrompt) {
		t.Fatal("ComposerReady() accepted a notice border above a typed Pi prompt")
	}
}

func TestCopyProfileConfirmationCountsUsesLatestMatch(t *testing.T) {
	profile, ok := CopyProfileFor("claude", "")
	if !ok {
		t.Fatal("missing Claude copy profile")
	}
	chars, lines, matched := profile.ConfirmationCounts(
		"Copied to clipboard (5 characters, 1 line)\nCopied to clipboard (17 characters, 2 lines)",
	)
	if !matched || chars != 17 || lines != 2 {
		t.Fatalf("ConfirmationCounts() = (%d, %d, %v), want (17, 2, true)", chars, lines, matched)
	}
}

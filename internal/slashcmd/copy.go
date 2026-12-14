package slashcmd

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/0cv/herdr-mobile-relay/internal/agentkind"
	"github.com/0cv/herdr-mobile-relay/internal/textutil"
)

type CopyProfile struct {
	PreSubmission       *regexp.Regexp
	PostSubmission      *regexp.Regexp
	Confirmation        *regexp.Regexp
	Composer            *regexp.Regexp
	ComposerPlaceholder *regexp.Regexp
	ComposerClearKeys   []string
	IdleLayout          *regexp.Regexp
	SecondaryPath       string
}

const HermesPlaceholderPattern = `^\s*(?:(?:\[[a-z0-9_-]+\]|[a-z0-9_-]+)\s+)?[❯›>]\s*(?:` +
	`ask anything, or type / for commands(?:…|\.\.\.)|` +
	`summarize what's in this folder|` +
	`draft a reply to the last email in my inbox|` +
	`plan a feature, then build it step by step|` +
	`find and fix a failing test|` +
	`research this topic and write me a brief|` +
	`what changed in this repo recently\?|` +
	`turn these notes into a to-do list|` +
	`explain this error and how to fix it|` +
	`set a reminder or schedule a recurring task|` +
	`type / to browse commands, or ctrl\+p for the palette` +
	`)\s*$`

// Pi draws its editor between two full-width rules with only footer lines below.
// Extensions such as pi-powerline-footer prefix it with "> " and change the footer.
const piEditorPattern = `(?m)^[ \t]*─{20,}[ \t]*\n[ \t]*(?:>[ \t]+)?%s[ \t]*\n[ \t]*─{20,}[ \t]*(?:\n[ \t]*(?:[^─\s][^\n]*)?)*\z`

var copyProfiles = map[string]CopyProfile{
	"hermes": {
		Confirmation:        regexp.MustCompile(`(?im)copied\s+assistant\s+response\s+#(?P<index>[0-9]+)\s+to\s+clipboard`),
		Composer:            regexp.MustCompile(`(?m)^\s*(?:(?:\[[a-z0-9_-]+\]|[a-z0-9_-]+)\s+)?[❯›>]\s*(?P<text>.*?)\s*$`),
		ComposerClearKeys:   []string{"Escape", "Escape"},
		ComposerPlaceholder: regexp.MustCompile(`(?im)` + HermesPlaceholderPattern),
	},
	"claude": {
		Confirmation: regexp.MustCompile(`(?im)copied\s+to\s+clipboard\s*\((?P<chars>[0-9]+)\s+characters?,\s*(?P<lines>[0-9]+)\s+lines?\)`),
		Composer:     regexp.MustCompile(`(?m)^\s*❯\s*(?P<text>.*?)\s*$`),
	},
	"codex": {
		PostSubmission:      regexp.MustCompile(`(?m)^[ \t]*Copy whole response[ \t]*\r?\n[^\r\n]*enter copy · esc close[ \t]*\r?$`),
		Confirmation:        regexp.MustCompile(`(?im)copied\s+(?:last\s+message\s+to|(?P<chars>[0-9]+)\s+chars\s+to\s+host)\s+clipboard`),
		Composer:            regexp.MustCompile(`(?m)^\s*›\s*(?P<text>.*?)\s*$`),
		ComposerPlaceholder: regexp.MustCompile(`(?m)^\s*›\s*(?:Use\s+/skills\b.*|Ask Codex to do anything|Ask a follow-up question)\s*$`),
	},
	"kimi": {
		Confirmation: regexp.MustCompile(`(?im)copied\s+(?:to\s+clipboard\s*\(|via\s+terminal\s+escape\s+sequence\s+\(unverified,\s*)(?P<chars>[0-9]+)\s+characters?\)?\.?`),
		Composer:     regexp.MustCompile(`(?m)^\s*│\s*>\s*(?P<text>.*?)\s*│\s*$`),
	},
	// OMP 0.20 draws its composer as a bare line between two full-width rules,
	// opens /copy as a "Copy · pick what to put on the clipboard" panel, and
	// confirms with "Copied assistant message to clipboard". Keep the rounded
	// 0.19 composer, its "╭─ Copy to clipboard" picker, and its "last message"
	// wording in the same matchers so upgraded relays can still copy from agent
	// versions that have not adopted the redesign.
	"omp": {
		PreSubmission: regexp.MustCompile(
			`(?ims)(?:^[ \t]*/copy[ \t]*\r?\n[ \t]*─{20,}[ \t]*\r?\n(?:.*\r?\n){0,2}[^\r\n]*\bcopy\s+Pick\s+text\s+or\s+code\b|^\s*╰─\s*/copy\b[^\r\n╯]*─╯\s*\r?\n(?:.*\r?\n){0,2}\s*[^\r\n]*\bcopy\s+Pick\s+text\s+or\s+code\b)`,
		),
		PostSubmission: regexp.MustCompile(
			`(?m)^(?:\s*╭─\s+Copy to clipboard\b.*|[ \t]*\S*[ \t]*Copy\s+·\s+pick\s+what\s+to\s+put\s+on\s+the\s+clipboard\b.*)$`,
		),
		Confirmation: regexp.MustCompile(`(?im)copied\s+(?:last|assistant)\s+message\s+to\s+clipboard`),
		Composer: regexp.MustCompile(
			`(?m)^(?:[ \t]*─{20,}[ \t]*\r?\n[ \t]*|[ \t]*╰─[ \t]*)(?P<text>(?:/[^\r\n╯]*?)?)[ \t]*(?:\r?\n[ \t]*─{20,}[ \t]*|─╯[ \t]*)$`,
		),
	},
	"pi": {
		Confirmation: regexp.MustCompile(`(?im)copied\s+last\s+agent\s+message\s+to\s+clipboard`),
		Composer:     regexp.MustCompile(fmt.Sprintf(piEditorPattern, `(?P<text>(?:/[^\n]*?)?)`)),
		IdleLayout:   regexp.MustCompile(fmt.Sprintf(piEditorPattern, "")),
	},
	"qoder": {
		PreSubmission:       regexp.MustCompile(`(?ims)^\s*[❯›>]\s*/copy\b[^\r\n]*\r?\n(?:.*\r?\n){0,2}\s*(?:[|│❯›>→]\s*)*copy\b[^\r\n]*(?:clipboard|last\s+assistant)`),
		Confirmation:        regexp.MustCompile(`(?im)copied\s+to\s+clipboard\s*\((?P<chars>[0-9]+)\s+characters?,\s*(?P<lines>[0-9]+)\s+lines?\)`),
		Composer:            regexp.MustCompile(`(?m)^\s*>\s*(?P<text>.*?)\s*$`),
		ComposerPlaceholder: regexp.MustCompile(`(?m)^\s*>\s*Type your message or @path/to/file\s*$`),
		SecondaryPath:       "/tmp/qoder-copy/response.md",
	},
}

func CopyProfileFor(profileID, agent string) (CopyProfile, bool) {
	for _, value := range []string{profileID, agent} {
		if profile, ok := copyProfiles[agentkind.Of(value)]; ok {
			return profile, true
		}
	}
	return CopyProfile{}, false
}

func (p CopyProfile) CleanSnapshot(content string) string {
	return textutil.StripANSI(strings.ReplaceAll(content, "\r\n", "\n"))
}

func (p CopyProfile) MenuOpen(content string) bool {
	return p.overlayOpen(p.PreSubmission, content)
}

func (p CopyProfile) PickerOpen(content string) bool {
	return p.overlayOpen(p.PostSubmission, content)
}

func (p CopyProfile) overlayOpen(pattern *regexp.Regexp, content string) bool {
	if pattern == nil {
		return false
	}
	clean := p.CleanSnapshot(content)
	matches := pattern.FindAllStringIndex(clean, -1)
	if len(matches) == 0 {
		return false
	}
	if p.Composer == nil {
		return true
	}
	composers := p.Composer.FindAllStringIndex(clean, -1)
	if len(composers) == 0 {
		return true
	}
	return matches[len(matches)-1][1] > composers[len(composers)-1][1]
}

func (p CopyProfile) ConfirmationCounts(content string) (chars, lines int, ok bool) {
	if p.Confirmation == nil {
		return 0, 0, false
	}
	matches := p.Confirmation.FindAllStringSubmatch(p.CleanSnapshot(content), -1)
	if len(matches) == 0 {
		return 0, 0, false
	}
	match := matches[len(matches)-1]
	chars, lines = -1, -1
	if index := p.Confirmation.SubexpIndex("chars"); index >= 0 && index < len(match) && match[index] != "" {
		parsed, err := strconv.Atoi(match[index])
		if err != nil || parsed < 0 {
			return 0, 0, false
		}
		chars = parsed
	}
	if index := p.Confirmation.SubexpIndex("lines"); index >= 0 && index < len(match) {
		parsed, err := strconv.Atoi(match[index])
		if err != nil || parsed < 0 {
			return 0, 0, false
		}
		lines = parsed
	}
	return chars, lines, true
}

func (p CopyProfile) ComposerText(content string) (string, bool) {
	if p.Composer == nil {
		return "", false
	}
	matches := p.Composer.FindAllStringSubmatch(p.CleanSnapshot(content), -1)
	if len(matches) == 0 {
		return "", false
	}
	match := matches[len(matches)-1]
	if p.ComposerPlaceholder != nil && p.ComposerPlaceholder.MatchString(match[0]) {
		return "", true
	}
	index := p.Composer.SubexpIndex("text")
	if index < 0 || index >= len(match) {
		return strings.TrimSpace(match[0]), true
	}
	return strings.TrimSpace(match[index]), true
}

func (p CopyProfile) ComposerReady(content string) bool {
	clean := p.CleanSnapshot(content)
	if p.IdleLayout != nil && !p.IdleLayout.MatchString(clean) {
		return false
	}
	composer, found := p.ComposerText(clean)
	return found && composer == ""
}

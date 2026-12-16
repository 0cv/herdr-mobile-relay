package question

import (
	"regexp"
	"slices"
	"strings"

	"github.com/0cv/herdr-mobile-relay/internal/agentkind"
	"github.com/0cv/herdr-mobile-relay/internal/textutil"
)

const VisibleRows = 80

const claudeApprovalHint = "Esc to cancel · Tab to amend"

var claudeQuestionHints = []string{
	"Enter to select · ↑/↓ to navigate · Esc to cancel",
	"Enter to select · Tab/Arrow keys to navigate · Esc to cancel",
	"Enter to select · ↑/↓ to navigate · ctrl+g to edit in VS Code · Esc to cancel",
}

var (
	pureRule            = regexp.MustCompile(`^[─━═]{3,}$`)
	claudeTab           = regexp.MustCompile(`^(?:←\s+)?[☐☒☑]\s+\S.*$`)
	ompAskTitle         = regexp.MustCompile(`^╭─+ Ask ─+╮$`)
	ompToolTitle        = regexp.MustCompile(`^╭─+ Allow tool: [\w.-]+ ─+╮$`)
	ompClose            = regexp.MustCompile(`^╰─+╯$`)
	ompDivider          = regexp.MustCompile(`^├[─┴]+┤$`)
	ompAskHint          = regexp.MustCompile(`^(?:Enter|⏎|\x{F0311}) (?:select|submit|next) · n note · ↑/↓ move · (?:Tab/←/→ · )?(?:⎋ cancel|Esc cancel)(?: · Alt\+H hide)?$`)
	ompUsage            = regexp.MustCompile(`^[A-Z] \d+%·\w+ \d+%·\w+ · [A-Z] \d+%·\w+ · drain [A-Z]→[A-Z]$`)
	ompModel            = regexp.MustCompile(`^[⠁-⣿] \d+[hms] · ⬢ [^·]+ · ◒ \w+ · 📁 [^·]+ · ⑂ [^·]+ · ◫ \d+(?:\.\d+)?%/\d+[KkMm](?: ⟲)? · \$\d+\.\d+(?:\s+📱 RELAY: .+)?$`)
	ompQuota            = regexp.MustCompile(`^[A-Z] \d+h \d+% w \d+%(?:→\w+)? f \d+%(?:→\w+)?(?: · [A-Z] \d+h \d+% w \d+%(?:→\w+)? f \d+%(?:→\w+)?)*\s+│ codexP \d+h \d+% w \d+% · codexS \d+h \d+% w \d+%\s+│\s+cache till \d+:\d\d(?:am|pm)$`)
	codexLiveHeader     = regexp.MustCompile(`(?i)^question \d+/\d+ \(\d+ unanswered\)$`)
	codexLiveHint       = regexp.MustCompile(`^(?:tab to (?:add|edit) notes \| )?enter to submit answer \| (?:←/→ to navigate questions \| )?esc to interrupt$`)
	qoderLiveHeader     = regexp.MustCompile(`^Asking User(?: ·\s+\S.* >\s+Submit)?$`)
	qoderLiveHint       = regexp.MustCompile(`^(?:Tab/←→ switch · |↑↓ navigate · )?Enter (?:toggle|select|submit) · Esc (?:back|cancel)$`)
	openCodeLiveHint    = regexp.MustCompile(`^┃  (?:(?:⇆ tab  )?↑↓ select  enter (?:submit|confirm|toggle)|⇆ tab  enter submit)  esc dismiss$`)
	openCodeLiveVersion = regexp.MustCompile(`^┃\s{20,}• OpenCode \d+\.\d+\.\d+$`)
	openCodeLiveDir     = regexp.MustCompile(`^┃\s{20,}(?:~/|/)\S+$`)
	liveBoxTop          = regexp.MustCompile(`^╭─+╮$`)
	liveApprovalRule    = regexp.MustCompile(`^[─╌]{3,}$`)
	agyLiveQuota        = regexp.MustCompile(`^Context \[[░▒▓█]+\] [\d.]+[kM]/[\d.]+[kM] \(\d+%\) │ 5h \[[░▒▓█]+\] \d+% \(\w+\) │ Weekly \[[░▒▓█]+\] \d+% \(\w+\)$`)
)

// ClassifyLive requires a complete control on the visible screen. The bool
// distinguishes a reliable screen (including a miss) from an unusable read.
func ClassifyLive(text, agent string) (Classification, bool) {
	p := newPane(text)
	if len(p.raw) > VisibleRows {
		p = newPane(strings.Join(p.raw[len(p.raw)-VisibleRows:], "\n"))
	}
	for _, r := range strings.Join(mapLines(p.raw, textutil.StripANSI), "\n") {
		if r < ' ' && r != '\r' && r != '\t' && r != '\n' {
			return Classification{}, false
		}
	}
	if text == "" {
		return Classification{}, false
	}
	var result Classification
	switch agentkind.Of(agent) {
	case agentkind.Claude:
		result = liveClaude(p, agent)
	case agentkind.OMP, agentkind.Pi:
		result = liveOMP(p, agent)
	case agentkind.Codex, agentkind.Qoder:
		result = liveNumbered(p, agent)
	case agentkind.OpenCode:
		result = liveOpenCode(p, agent)
	case agentkind.Hermes:
		result = liveHermes(p, agent)
	case agentkind.Agy:
		result = liveAgy(p, agent)
	}
	switch result.Kind {
	case AttentionQuestion:
		if result.Interaction != nil && result.Interaction.ID != "" && result.Prompt != "" {
			return result, true
		}
	case AttentionApproval:
		if result.Prompt != "" && result.Command != "" && ApprovalFingerprint(result) != "" {
			return result, true
		}
	}
	return Classification{}, true
}

func beforeBlanks(lines []string, end int) int {
	for end > 0 && lines[end-1] == "" {
		end--
	}
	return end
}

func beforeRules(lines []string, end int) int {
	end = beforeBlanks(lines, end)
	for end > 0 && pureRule.MatchString(lines[end-1]) {
		end = beforeBlanks(lines, end-1)
	}
	return end
}

// claudeLiveEnd returns where the content of lines ends: above trailing blank
// lines and rules, a named session's input rule, and the task panel.
func claudeLiveEnd(lines []string) int {
	end := beforeRules(lines, len(lines))
	i := end
	if i > 0 && claudeTaskSummary.MatchString(lines[i-1]) {
		i--
	}
	itemsEnd := i
	for i > 0 && claudeTaskItem.MatchString(lines[i-1]) {
		i--
	}
	if i < itemsEnd && i > 0 && claudeTaskCount.MatchString(lines[i-1]) {
		i = beforeRules(lines, i-1)
		if i > 0 && claudeSessionRulePattern.MatchString(lines[i-1]) {
			return beforeBlanks(lines, i-1)
		}
		return i
	}
	if end > 0 && claudeSessionRulePattern.MatchString(lines[end-1]) {
		return beforeBlanks(lines, end-1)
	}
	return end
}

func knownFooter(lines []string, hints []string) (int, string) {
	return footerMatching(lines, func(candidate string) bool { return slices.Contains(hints, candidate) })
}

// footerMatching finds a key hint row at the end of lines, wrapped onto at most three lines.
func footerMatching(lines []string, match func(string) bool) (int, string) {
	for n := 1; n <= 3 && n <= len(lines); n++ {
		i := len(lines) - n
		if lines[i] == "" {
			break
		}
		if candidate := strings.Join(lines[i:], " "); match(candidate) {
			return i, candidate
		}
	}
	return -1, ""
}

// claudeApprovalFooter matches the older approval key hints and the lowercase
// row of Claude Code 2.1.346, which starts with "tab to amend".
func claudeApprovalFooter(candidate string) bool {
	return candidate == claudeApprovalHint || claudeHintRow(candidate, "tab to amend")
}

func liveClaude(p *pane, agent string) Classification {
	lines := p.trimmed()
	end := claudeLiveEnd(lines)
	if end == 0 {
		return Classification{}
	}
	// The probe also needs the rule above the Ask header on the screen.
	if header, footer, hint := claudeAskForm(lines[:end]); header > 0 {
		return liveSpan(p, header, footer, hint, agent, AttentionQuestion)
	}
	if footer, hint := knownFooter(lines[:end], claudeQuestionHints); footer > 0 {
		chat := beforeBlanks(lines, footer) - 1
		if chat <= 0 || !chatPattern.MatchString(lines[chat]) || !pureRule.MatchString(lines[chat-1]) {
			return Classification{}
		}
		start := lastLineMatching(lines[:chat], claudeTab)
		if start > 0 && pureRule.MatchString(lines[start-1]) {
			return liveSpan(p, start, footer, hint, agent, AttentionQuestion)
		}
	}
	if footer, hint := footerMatching(lines[:end], claudeApprovalFooter); footer > 0 {
		menu := latestApprovalMenu(p.indented()[:footer])
		if len(menu) >= 2 && menu[len(menu)-1].line == beforeBlanks(lines, footer)-1 {
			first := menu[0].line
			header := beforeBlanks(lines, first) - 1
			if header >= 0 && approvalHeader(agentkind.Claude, lines[header]) {
				start := lastLineMatching(lines[:header], pureRule)
				if start >= 0 {
					// Classify finds "Bash command" below the dialog's opening rule.
					return liveSpan(p, start, footer, hint, agent, AttentionApproval)
				}
			}
		}
	}
	if !claudeReviewPattern.MatchString(lines[end-1]) {
		return Classification{}
	}
	i := beforeBlanks(lines, end-1) - 1
	if i < 0 || !claudeReviewPattern.MatchString(lines[i]) {
		return Classification{}
	}
	ready := beforeBlanks(lines, i) - 1
	if ready < 0 || lines[ready] != "Ready to submit your answers?" {
		return Classification{}
	}
	for i := ready - 1; i > 0; i-- {
		if lines[i] == "Review your answers" {
			start := beforeBlanks(lines, i) - 1
			if start > 0 && claudeTab.MatchString(lines[start]) && pureRule.MatchString(lines[start-1]) {
				result := liveSpan(p, start, end, "", agent, AttentionQuestion)
				if result.Interaction != nil && len(result.Interaction.Options) == 2 && len(result.Interaction.Options[0].Summary) > 0 {
					return result
				}
			}
			break
		}
	}
	return Classification{}
}

func liveSpan(p *pane, start, end int, hint, agent string, kind AttentionKind) Classification {
	span := strings.Join(p.raw[start:end], "\n")
	if hint != "" {
		span += "\n" + hint
	}
	result := Classify(span, agent)
	if result.Kind != kind {
		return Classification{}
	}
	if kind == AttentionApproval {
		rows := mapLines(newPane(span).trimmed(), canonicalApprovalRow)
		result.Prompt = textutil.Compact(paneSummary(newPane(stableApprovalSource(strings.Join(rows, "\n")))), 500)
		result.approvalSource = strings.Join(mapLines(strings.Split(result.approvalSource, "\n"), canonicalApprovalRow), "\n")
		result.ApprovalIdentity = ApprovalFingerprint(result)
	}
	return result
}

func canonicalApprovalRow(row string) string {
	switch trimmed := strings.TrimSpace(row); {
	case liveApprovalRule.MatchString(trimmed), liveBoxTop.MatchString(trimmed), ompClose.MatchString(trimmed), ompDivider.MatchString(trimmed):
		return "───"
	case ompToolTitle.MatchString(trimmed):
		return strings.Trim(trimmed, "╭─ ╮")
	default:
		return row
	}
}

func liveOMP(p *pane, agent string) Classification {
	lines := ompCleanLines(p)
	end := beforeBlanks(lines, len(lines))
	if end == 0 {
		return Classification{}
	}
	switch {
	case ompQuota.MatchString(lines[end-1]):
		end--
	case end >= 5 && lines[end-1] == "⟲ history" && lines[end-2] == "cache ✓" && lines[end-3] == "omp-cache-keepalive: armed" && ompModel.MatchString(lines[end-4]) && ompUsage.MatchString(lines[end-5]):
		end -= 5
	}
	end = beforeBlanks(lines, end)
	if end == 0 || !ompClose.MatchString(lines[end-1]) {
		return Classification{}
	}
	for start := end - 2; start >= 0; start-- {
		line := lines[start]
		if strings.HasPrefix(line, "╰") {
			break
		}
		if !strings.HasPrefix(line, "╭") {
			continue
		}
		if !strings.HasSuffix(line, "╮") || len([]rune(line)) != len([]rune(lines[end-1])) {
			break
		}
		for _, raw := range p.raw[start+1 : end-1] {
			row := strings.TrimSpace(textutil.StripANSI(raw))
			if !(strings.HasPrefix(row, "│") && strings.HasSuffix(row, "│") || ompDivider.MatchString(row)) {
				return Classification{}
			}
		}
		footer := beforeBlanks(lines, end-1) - 1
		if footer <= start {
			break
		}
		switch {
		case ompAskTitle.MatchString(line) && ompAskHint.MatchString(lines[footer]) && ompDivider.MatchString(lines[footer-1]):
			return liveSpan(p, start, end, "", agent, AttentionQuestion)
		case ompToolTitle.MatchString(line) && lines[footer] == "up/down navigate  enter select  esc cancel":
			result := liveSpan(p, start, end, "", agent, AttentionApproval)
			if last := beforeBlanks(lines, footer) - 1; last > start && len(result.Options) >= 2 && strings.TrimSpace(ompPlanFocusPattern.ReplaceAllString(lines[last], "")) == result.Options[len(result.Options)-1] {
				return result
			}
		}
		break
	}
	return Classification{}
}

func liveNumbered(p *pane, agent string) Classification {
	lines := p.trimmed()
	end := beforeRules(lines, len(lines))
	if end == 0 {
		return Classification{}
	}
	hint := lines[end-1]
	header := codexLiveHeader
	if agentkind.Of(agent) == agentkind.Qoder {
		if !qoderLiveHint.MatchString(hint) {
			return Classification{}
		}
		header = qoderLiveHeader
	} else if !codexLiveHint.MatchString(hint) {
		if hint == "Press enter to confirm or esc to go back" {
			rows := latestApprovalMenu(p.indented()[:end-1])
			if len(rows) >= 2 && rows[len(rows)-1].line == beforeBlanks(lines, end-1)-1 {
				start := beforeBlanks(lines, rows[0].line) - 1
				if start >= 0 && lines[start] == "Implement this plan?" {
					return liveSpan(p, start, end, "", agent, AttentionApproval)
				}
			}
		}
		return Classification{}
	}
	if start := lastLineMatching(lines[:end-1], header); start >= 0 {
		return liveSpan(p, start, end, "", agent, AttentionQuestion)
	}
	return Classification{}
}

func liveOpenCode(p *pane, agent string) Classification {
	rows := mapLines(p.raw, func(row string) string { return strings.TrimSpace(textutil.StripANSI(row)) })
	end := beforeBlanks(rows, len(rows))
	if end < 4 || !openCodeLiveVersion.MatchString(rows[end-1]) || !openCodeLiveHint.MatchString(rows[end-2]) || !openCodeLiveDir.MatchString(rows[end-3]) {
		return Classification{}
	}
	start := end - 3
	for start > 0 && strings.HasPrefix(rows[start-1], "┃") {
		start--
	}
	return liveSpan(p, start, end, "", agent, AttentionQuestion)
}

func liveHermes(p *pane, agent string) Classification {
	rows := p.trimmed()
	end := beforeBlanks(rows, len(rows))
	if end == 0 || !ompClose.MatchString(rows[end-1]) {
		return Classification{}
	}
	start := lastLineMatching(rows[:end-1], liveBoxTop)
	if start < 0 || len([]rune(rows[start])) != len([]rune(rows[end-1])) {
		return Classification{}
	}
	for _, raw := range p.raw[start+1 : end-1] {
		row := strings.TrimSpace(textutil.StripANSI(raw))
		if !strings.HasPrefix(row, "│") || !strings.HasSuffix(row, "│") {
			return Classification{}
		}
	}
	header := start + 1
	if rows[header] != "⚠️  Dangerous Command" {
		return Classification{}
	}
	menu := latestApprovalMenu(p.indented()[header : end-1])
	if len(menu) < 2 || header+menu[len(menu)-1].line != beforeBlanks(rows, end-1)-1 {
		return Classification{}
	}
	return liveSpan(p, start, end, "", agent, AttentionApproval)
}

func liveAgy(p *pane, agent string) Classification {
	rows := p.trimmed()
	end := beforeBlanks(rows, len(rows))
	if end < 6 || !agyLiveQuota.MatchString(rows[end-1]) || rows[end-2] != "esc to cancel" || rows[end-3] != "↑/↓ Navigate · tab Amend · ctrl+g edit/expand command" {
		return Classification{}
	}
	controlEnd := beforeBlanks(rows, end-3)
	menu := latestApprovalMenu(strings.Split(normalizeAgyMenuFocus(strings.Join(rows[:controlEnd], "\n")), "\n"))
	if len(menu) < 2 || menu[len(menu)-1].line != controlEnd-1 || menu[0].line < 3 || rows[menu[0].line-1] != "Run this command?" {
		return Classification{}
	}
	for start := menu[0].line - 3; start >= 0 && rows[start] != ""; start-- {
		if rows[start] == "Requesting permission for:" {
			return liveSpan(p, start, end-1, "", agent, AttentionApproval)
		}
	}
	return Classification{}
}

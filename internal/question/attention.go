package question

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"regexp"
	"strconv"
	"strings"

	"github.com/0cv/herdr-mobile-relay/internal/agentkind"
	"github.com/0cv/herdr-mobile-relay/internal/slashcmd"
	"github.com/0cv/herdr-mobile-relay/internal/textutil"
)

type AttentionKind string

const (
	AttentionApproval AttentionKind = "approval"
	AttentionQuestion AttentionKind = "question"
	AttentionChat     AttentionKind = "chat"
	AttentionUnknown  AttentionKind = "unknown"
)

type Classification struct {
	Kind             AttentionKind
	Prompt           string
	Command          string
	Options          []string
	ApprovalFocus    int
	Interaction      *Interaction
	ApprovalIdentity string
	approvalSource   string
}

func ApprovalFingerprint(classification Classification) string {
	if classification.Kind != AttentionApproval || len(classification.Options) < 2 {
		return ""
	}
	if classification.ApprovalIdentity != "" {
		return classification.ApprovalIdentity
	}
	encoded, err := json.Marshal(struct {
		Source  string   `json:"source,omitempty"`
		Prompt  string   `json:"prompt"`
		Command string   `json:"command"`
		Options []string `json:"options"`
	}{
		Source: stableApprovalSource(classification.approvalSource),
		Prompt: classification.Prompt, Command: classification.Command, Options: classification.Options,
	})
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:])
}

// A focus marker, the indentation that shifts with it, and trailing padding are
// presentation: the same dialog with the cursor on another row is the same
// approval and must hash to the same fingerprint. The marker class matches the
// OMP focus markers and Claude's blinking tool dot, and requires a
// trailing space so quoted content like ">text" is left intact.
var approvalFocusSourcePattern = regexp.MustCompile(`(?m)^[ \t]*(?:[❯›>⏺\x{f054}][ \t]+)?|[ \t]+$`)

func stableApprovalSource(source string) string {
	return approvalFocusSourcePattern.ReplaceAllString(source, "")
}

type approvalMenuRow struct {
	line  int
	focus bool
	label string
}

var (
	positiveApprovalPattern = regexp.MustCompile(`\b(?:yes|allow|approve|proceed|trust)\b`)
	negativeApprovalPattern = regexp.MustCompile(`\b(?:no|deny|reject|cancel|exit)\b`)
	approvalFooterPattern   = regexp.MustCompile(
		`(?i)(?:enter\s+(?:to\s+)?(?:select|confirm)|` +
			`(?:esc|escape)\s+(?:to\s+)?(?:cancel|reject|deny|exit)|` +
			`(?:↑/↓|up/down).*(?:navigate|select)|tab\s+to\s+(?:edit|amend))`,
	)
	normalPromptPattern         = regexp.MustCompile(`(?i)^\s*(?:(?:\[[a-z0-9_-]+\]|[a-z0-9_-]+)\s+)?[❯›>]\s*(?:$|(?:ask|describe|type|send|use)\b.*)$`)
	hermesPlaceholderPattern    = regexp.MustCompile(`(?i)` + slashcmd.HermesPlaceholderPattern)
	hermesApprovalPromptPattern = regexp.MustCompile(`(?i)^\s*⚠\x{fe0f}?(?:\s+[❯›>])?\s*$`)
	hermesSpinnerLinePattern    = regexp.MustCompile(
		`^\s*💻\s+.+\(\s*(?:\d+(?:\.\d+)?s|\d+m\d+s)(?:\s*·\s*[↓↑]\s+\S+\s+tok)?\)\s*$`,
	)
	hermesStatusLinePattern = regexp.MustCompile(`^\s*⚕\s+\S+(?:\s+(?:│|·)\s*.*)?\s*$`)
	statusFooterPattern     = regexp.MustCompile(
		`(?i)(?:\bcontext\s+\d+%\s+used\b|\bctx\s*:?\s*(?:\d+%|-+)|` +
			`\?\s+for\s+shortcuts|\b(?:manual|plan)\s+mode\b|` +
			`\b(?:shift\+tab|ctrl\+|cmd\+)|\b\d+\s+agents?\b)`,
	)
	ompPlanMenuPattern         = regexp.MustCompile(`(?i)^plan mode\s*[-–—]\s*next step$`)
	ompToolApprovalPattern     = regexp.MustCompile(`(?i)^╭[─━═\s]*allow tool:\s*\S`)
	ompPlanFocusPattern        = regexp.MustCompile(`^[❯›>\x{f054}]\s+`)
	ompInputHeaderPattern      = regexp.MustCompile(`^╭[─━═]{2}.*╮$`)
	ompInputFooterPattern      = regexp.MustCompile(`^╰[─━═].*[─━═]╯$`)
	openCodeInputPromptPattern = regexp.MustCompile(`(?i)\bask anything\.\.\.`)
	contextUsageStatusPattern  = regexp.MustCompile(`(?i)\d+(?:\.\d+)?%/\d+[km]\b`)
	terminalRulePattern        = regexp.MustCompile(`^[─━═_—]{8,}$`)
)

// Classify determines what, if anything, the live control region is asking
// the user to do. A blocked agent status is deliberately not an input.
func Classify(text, agent string) Classification {
	kind := agentkind.Of(agent)
	if kind == agentkind.Agy {
		// ANSI styling can precede or split the focus marker and menu number.
		// Normalize only after removing it, before any dialog parser runs.
		text = textutil.StripANSI(text)
		text = normalizeAgyMenuFocus(text)
	}
	p := newPane(text)
	structuredControls := supportsKind(kind)
	inputReady := normalInputPrompt(p, kind)
	if !structuredControls && !inputReady {
		return Classification{
			Kind:   AttentionUnknown,
			Prompt: textutil.Compact(paneSummary(p), 500),
		}
	}
	if structuredControls {
		if interaction := parse(p, agent); interaction != nil {
			return Classification{
				Kind:        AttentionQuestion,
				Prompt:      interaction.Question,
				Command:     interaction.Question,
				Interaction: interaction,
			}
		}
		if dialog, ok := detectApproval(p, kind); ok {
			command := dialog.command
			summaryLines := approvalSummaryLines(p, kind)
			if command == "" {
				commandLines := summaryLines
				if kind == agentkind.Claude {
					if bash := claudeBashCommand(p.trimmed()); bash != nil {
						commandLines = bash
					}
				}
				command = approvalCommand(commandLines)
			}
			return Classification{
				Kind:           AttentionApproval,
				Prompt:         textutil.Compact(strings.Join(summaryLines, "\n"), 500),
				Command:        textutil.Compact(command, 240),
				Options:        dialog.options,
				ApprovalFocus:  dialog.focus,
				approvalSource: dialog.source,
			}
		}
	}
	if inputReady {
		response := LatestCompletedResponse(text)
		if response == "" {
			response = paneSummary(p)
		}
		return Classification{
			Kind:   AttentionChat,
			Prompt: response,
		}
	}
	return Classification{
		Kind:   AttentionUnknown,
		Prompt: textutil.Compact(paneSummary(p), 500),
	}
}

// claudeBashCommand returns the lines of the latest "Bash command" dialog up to
// its question, or nil when there is none or it is from an earlier turn.
func claudeBashCommand(lines []string) []string {
	for i := len(lines) - 1; i > 0; i-- {
		if lines[i] != "Bash command" || !pureRule.MatchString(lines[i-1]) {
			continue
		}
		// Wrapped menu rows and a named session's rule follow the question.
		command, after := lines[i+1:], i+1
		for end, line := range command {
			if strings.EqualFold(line, "Do you want to proceed?") {
				command, after = command[:end], i+1+end
				break
			}
		}
		// The description above the question can look like a turn-duration line.
		if latestCompletedTurnLine(lines[after:]) >= 0 {
			return nil
		}
		return command
	}
	return nil
}

func approvalSummaryLines(p *pane, kind string) []string {
	isHermes := kind == agentkind.Hermes
	isAgy := kind == agentkind.Agy
	if !isHermes && !isAgy {
		lines := paneSummaryLines(p)
		if kind == agentkind.Claude {
			for i, line := range lines {
				lines[i] = strings.TrimSpace(strings.TrimPrefix(line, "⏺ "))
			}
		}
		return lines
	}
	// Remove volatile chrome before applying the summary tail limit. A repaint
	// must not evict stable dialog content from the fingerprint inputs.
	filtered := make([]string, 0)
	for _, line := range p.trimmed() {
		if line == "" || chromePattern.MatchString(line) ||
			promptSkipPattern.MatchString(line) ||
			isHermes && hermesApprovalChromeLine(line) ||
			isAgy && agyStatusLinePattern.MatchString(line) {
			continue
		}
		if match := menuPattern.FindStringSubmatch(line); match != nil {
			label := textutil.Compact(match[3], 500)
			if isHermes && hermesApprovalAuxiliaryOption(label) {
				continue
			}
			// Menu focus and the native number-column padding are presentation.
			line = strings.TrimSpace(match[2] + ". " + label)
		}
		filtered = append(filtered, line)
	}
	if len(filtered) > 12 {
		filtered = filtered[len(filtered)-12:]
	}
	return filtered
}

func hermesApprovalChromeLine(line string) bool {
	return hermesApprovalPromptPattern.MatchString(line) ||
		hermesSpinnerLinePattern.MatchString(line) ||
		hermesStatusLinePattern.MatchString(line) ||
		approvalFooterPattern.MatchString(line)
}

func hermesApprovalAuxiliaryOption(label string) bool {
	switch strings.ToLower(strings.TrimSpace(label)) {
	case "show full command", "view full command":
		return true
	default:
		return false
	}
}

func hermesApprovalRows(rows []approvalMenuRow) ([]approvalMenuRow, int, bool) {
	focus := 0
	for index, row := range rows {
		if row.focus {
			// Keep the native row index even when a trailing auxiliary action
			// is omitted from the consent choices. The dispatcher must still
			// navigate away from that action before pressing Enter.
			focus = index
			break
		}
	}
	for len(rows) > 0 && hermesApprovalAuxiliaryOption(rows[len(rows)-1].label) {
		rows = rows[:len(rows)-1]
	}
	if len(rows) < 2 || !approvalLabels(rows) {
		return nil, 0, false
	}
	return rows, focus, true
}

type approvalDialog struct {
	options []string
	focus   int
	command string
	source  string
}

func detectApproval(p *pane, kind string) (approvalDialog, bool) {
	if kind == agentkind.OpenCode {
		return approvalDialog{}, false
	}
	lines := p.trimmed()
	if kind == agentkind.OMP || kind == agentkind.Pi {
		options, focus, command := ompToolApprovalDetails(lines)
		if len(options) == 0 {
			options, focus = ompPlanApprovalDetails(lines)
			command = ""
		}
		if len(options) == 0 {
			return approvalDialog{}, false
		}
		return approvalDialog{
			options: options,
			focus:   focus,
			command: command,
			source:  ompApprovalSource(lines),
		}, true
	}
	menuLines := p.indented()
	rows := latestApprovalMenu(menuLines)
	if len(rows) < 2 {
		return approvalDialog{}, false
	}
	menuEnd := rows[len(rows)-1].line
	isHermes := kind == agentkind.Hermes
	focus := 0
	if isHermes {
		var ok bool
		rows, focus, ok = hermesApprovalRows(rows)
		if !ok {
			return approvalDialog{}, false
		}
	} else if !approvalLabels(rows) {
		return approvalDialog{}, false
	}

	latestCompleted := latestCompletedTurnLine(lines)
	if rows[0].line <= latestCompleted {
		return approvalDialog{}, false
	}

	headerStart := latestCompleted + 1
	if candidate := rows[0].line - 16; candidate > headerStart {
		headerStart = candidate
	}
	header := strings.Join(lines[headerStart:rows[0].line], "\n")
	if !approvalHeader(kind, header) {
		return approvalDialog{}, false
	}
	tail := menuLines
	if kind == agentkind.Claude {
		// A named session's input rule and task panel can end the screen below the dialog.
		tail = menuLines[:claudeLiveEnd(lines)]
	}
	if newerOutputAfterMenu(tail, menuEnd, kind) {
		return approvalDialog{}, false
	}

	options := make([]string, 0, len(rows))
	for _, row := range rows {
		options = append(options, row.label)
		if !isHermes && row.focus {
			focus = len(options) - 1
		}
	}
	return approvalDialog{
		options: options,
		focus:   focus,
		source:  strings.Join(menuLines[headerStart:rows[len(rows)-1].line+1], "\n"),
	}, true
}

func ompApprovalSource(lines []string) string {
	if header := lastLineMatching(lines, ompToolApprovalPattern); header >= 0 {
		for end := header + 1; end < len(lines); end++ {
			if strings.HasPrefix(lines[end], "╰") {
				return strings.Join(lines[header:end+1], "\n")
			}
		}
	}
	header := lastLineMatching(lines, ompPlanMenuPattern)
	if header < 0 {
		return ""
	}
	for end := header + 1; end < len(lines); end++ {
		if lines[end] == "" || ompBorderLine(lines[end]) {
			return strings.Join(lines[header:end], "\n")
		}
	}
	return ""
}

// The status block under a live dialog is at most this many non-empty lines.
const maxTrailingStatusLines = 6

func ompDialogContentRow(row string) bool {
	return row != "" && !ompBorderLine(row) && !approvalFooterPattern.MatchString(row)
}

func lastLineMatching(lines []string, pattern *regexp.Regexp) int {
	for index := len(lines) - 1; index >= 0; index-- {
		if pattern.MatchString(lines[index]) {
			return index
		}
	}
	return -1
}

// ompToolApprovalDetails detects the OMP tool-approval dialog ("Allow tool: bash"), which
// uses a titled border box with unnumbered focus-marker rows. It also returns the
// dialog's own "Command: ..." value so approvalCommand's prompt-glyph scan is not needed.
func ompToolApprovalDetails(lines []string) ([]string, int, string) {
	header := lastLineMatching(lines, ompToolApprovalPattern)
	if header < 0 {
		return nil, 0, ""
	}
	end := -1
	for index := header + 1; index < len(lines); index++ {
		if strings.HasPrefix(lines[index], "╰") {
			end = index
			break
		}
	}
	if end < 0 {
		return nil, 0, ""
	}
	// A live dialog sits directly above the status line; a completed-turn
	// line or more trailing content means the box already scrolled into
	// history and must not re-approve.
	if latestCompletedTurnLine(lines) > end {
		return nil, 0, ""
	}
	trailing := 0
	for _, line := range lines[end+1:] {
		if line != "" {
			trailing++
		}
	}
	if trailing > maxTrailingStatusLines {
		return nil, 0, ""
	}
	rows := lines[header+1 : end]
	command := ""
	commandEnd := -1
	for index, row := range rows {
		if strings.HasPrefix(strings.ToLower(row), "command:") {
			command = strings.TrimSpace(row[len("command:"):])
			for commandEnd = index; commandEnd+1 < len(rows); commandEnd++ {
				next := rows[commandEnd+1]
				if !ompDialogContentRow(next) || ompPlanFocusPattern.MatchString(next) {
					break
				}
				// continuation row of a command wider than the dialog box
				command += " " + next
			}
			break
		}
	}
	marker := lastLineMatching(rows, ompPlanFocusPattern)
	if marker < 0 {
		return nil, 0, ""
	}
	// Options are the contiguous run of rows around the focus marker; detail
	// rows (Command:, Path:, wrapped values) sit in their own blank-delimited
	// blocks above it.
	start, stop := marker, marker
	for start-1 > commandEnd && ompDialogContentRow(rows[start-1]) {
		start--
	}
	for stop+1 < len(rows) && ompDialogContentRow(rows[stop+1]) {
		stop++
	}
	// A run not blank- or border-delimited above means detail rows rendered
	// flush against the controls; refuse rather than emit a mis-indexed menu.
	if start > 0 && rows[start-1] != "" && !ompBorderLine(rows[start-1]) {
		return nil, 0, ""
	}
	options := make([]string, 0, stop-start+1)
	focus := 0
	for index := start; index <= stop; index++ {
		row := rows[index]
		if m := ompPlanFocusPattern.FindString(row); m != "" {
			focus = len(options)
			row = strings.TrimSpace(strings.TrimPrefix(row, m))
		}
		options = append(options, textutil.Compact(row, 500))
	}
	if len(options) < 2 || !approvalLabels([]approvalMenuRow{
		{label: options[0]}, {label: options[len(options)-1]},
	}) {
		return nil, 0, ""
	}
	if command == "" {
		// No Command: row (write/edit dialogs): the detail rows above the
		// options describe the action better than any pane-wide fallback.
		details := make([]string, 0, start)
		for _, row := range rows[:start] {
			if ompDialogContentRow(row) {
				details = append(details, row)
			}
		}
		command = strings.Join(details, " ")
	}
	return options, focus, command
}

// ompPlanApprovalDetails detects the OMP plan-review action menu, which uses
// unnumbered focus-marker rows instead of the shared numbered approval menus.
func ompPlanApprovalDetails(lines []string) ([]string, int) {
	header := lastLineMatching(lines, ompPlanMenuPattern)
	if header < 0 {
		return nil, 0
	}
	options := make([]string, 0, 4)
	focus := 0
	end := -1
	for index := header + 1; index < len(lines); index++ {
		line := lines[index]
		if line == "" || ompBorderLine(line) {
			end = index
			break
		}
		lower := strings.ToLower(line)
		if strings.HasPrefix(lower, "continue with") || strings.HasPrefix(line, "↳") {
			continue
		}
		if marker := ompPlanFocusPattern.FindString(line); marker != "" {
			focus = len(options)
			line = strings.TrimSpace(strings.TrimPrefix(line, marker))
		}
		options = append(options, textutil.Compact(line, 500))
	}
	if end < 0 || len(options) < 2 {
		return nil, 0
	}
	for _, line := range lines[end:] {
		if line == "" || ompBorderLine(line) ||
			strings.ContainsRune(line, '·') ||
			strings.Contains(strings.ToLower(line), "scroll") {
			continue
		}
		return nil, 0
	}
	return options, focus
}

func latestApprovalMenu(lines []string) []approvalMenuRow {
	var runs [][]approvalMenuRow
	var current []approvalMenuRow
	expected := 1
	flush := func() {
		if len(current) > 0 {
			runs = append(runs, current)
		}
		current = nil
		expected = 1
	}
	for index, line := range lines {
		match := menuPattern.FindStringSubmatch(line)
		if match == nil {
			if len(current) > 0 && line != "" && !approvalContinuation(line) {
				flush()
			}
			continue
		}
		number, _ := strconv.Atoi(match[2])
		label := textutil.Compact(match[3], 500)
		switch {
		case number == 1:
			flush()
			current = []approvalMenuRow{{line: index, focus: match[1] != "", label: label}}
			expected = 2
		case len(current) > 0 && number == expected:
			current = append(current, approvalMenuRow{line: index, focus: match[1] != "", label: label})
			expected++
		default:
			flush()
		}
	}
	flush()
	for index := len(runs) - 1; index >= 0; index-- {
		if len(runs[index]) < 2 {
			continue
		}
		focused := false
		for _, row := range runs[index] {
			focused = focused || row.focus
		}
		if focused {
			return runs[index]
		}
	}
	return nil
}

func approvalContinuation(line string) bool {
	lower := strings.ToLower(line)
	return strings.HasPrefix(line, " ") ||
		approvalFooterPattern.MatchString(line) ||
		strings.Contains(lower, "esc to cancel")
}

func approvalHeader(kind, header string) bool {
	lower := strings.ToLower(header)
	switch kind {
	case agentkind.Hermes:
		return strings.Contains(lower, "dangerous command") ||
			strings.Contains(lower, "permission required") ||
			strings.Contains(lower, "allow once") ||
			strings.Contains(lower, "allow for this session")
	case agentkind.Codex:
		return (strings.Contains(lower, "would you like to") ||
			strings.Contains(lower, "do you want to") ||
			strings.Contains(lower, "implement this plan") ||
			strings.Contains(lower, "approve all pending") ||
			strings.Contains(lower, "requested permission") ||
			strings.Contains(lower, "approve") &&
				(strings.Contains(lower, "subagent") ||
					strings.Contains(lower, "pending") ||
					strings.Contains(lower, "permission"))) &&
			(strings.Contains(lower, "run") ||
				strings.Contains(lower, "proceed") ||
				strings.Contains(lower, "permission") ||
				strings.Contains(lower, "subagent") ||
				strings.Contains(lower, "agent") ||
				strings.Contains(lower, "plan") ||
				strings.Contains(lower, "command") ||
				strings.Contains(lower, "tool"))
	case agentkind.Claude:
		return strings.Contains(lower, "do you want to proceed") ||
			strings.Contains(lower, "would you like to proceed") ||
			strings.Contains(lower, "do you want to") &&
				(strings.Contains(lower, "create") ||
					strings.Contains(lower, "edit") ||
					strings.Contains(lower, "delete") ||
					strings.Contains(lower, "run")) ||
			strings.Contains(lower, "allow") &&
				(strings.Contains(lower, "permission") ||
					strings.Contains(lower, "tool") ||
					strings.Contains(lower, "command") ||
					strings.Contains(lower, "action")) ||
			(strings.Contains(lower, "needs your permission") ||
				strings.Contains(lower, "requested permission")) &&
				(strings.Contains(lower, "tool") ||
					strings.Contains(lower, "bash") ||
					strings.Contains(lower, "command") ||
					strings.Contains(lower, "action"))
	case agentkind.Agy:
		return strings.Contains(lower, "requesting permission for") ||
			strings.Contains(lower, "run this command?") ||
			strings.Contains(lower, "do you want to proceed")
	case agentkind.Qoder:
		return strings.Contains(lower, "permission required") &&
			(strings.Contains(lower, "apply this change") ||
				strings.Contains(lower, "tool:") ||
				strings.Contains(lower, "file:")) ||
			strings.Contains(lower, "would you like to proceed") &&
				(strings.Contains(lower, "ready to execute") ||
					strings.Contains(lower, "plan approval")) ||
			strings.Contains(lower, "allow") &&
				(strings.Contains(lower, "action") ||
					strings.Contains(lower, "command") ||
					strings.Contains(lower, "tool"))
	default:
		return false
	}
}

func approvalLabels(rows []approvalMenuRow) bool {
	first := strings.ToLower(rows[0].label)
	last := strings.ToLower(rows[len(rows)-1].label)
	positive := positiveApprovalPattern.MatchString(first)
	negative := negativeApprovalPattern.MatchString(last)
	return positive && negative
}

// Hermes keeps the guard explanation below the numbered choices inside the
// same bordered panel. Treat that bounded tail as dialog content, not newer
// output; anything after its closing border still has to be recognized as
// stable spinner/status chrome.
func hermesApprovalTailEnd(lines []string, lastMenuLine int) int {
	const maxTailLines = 8
	limit := lastMenuLine + 1 + maxTailLines
	if limit > len(lines) {
		limit = len(lines)
	}
	for index := lastMenuLine + 1; index < limit; index++ {
		if strings.HasPrefix(strings.TrimSpace(lines[index]), "╰") &&
			chromePattern.MatchString(lines[index]) {
			return index
		}
	}
	return lastMenuLine
}

func newerOutputAfterMenu(lines []string, lastMenuLine int, kind string) bool {
	hermesTailEnd := lastMenuLine
	if kind == agentkind.Hermes {
		hermesTailEnd = hermesApprovalTailEnd(lines, lastMenuLine)
	}
	for index := lastMenuLine + 1; index < len(lines); index++ {
		line := lines[index]
		if index <= hermesTailEnd ||
			line == "" || chromePattern.MatchString(line) || approvalFooterPattern.MatchString(line) {
			continue
		}
		if kind == agentkind.Hermes && hermesApprovalChromeLine(line) {
			continue
		}
		if kind == agentkind.Agy && agyStatusLinePattern.MatchString(line) {
			continue
		}
		if kind == agentkind.Qoder && qoderApprovalTailLine(line) {
			continue
		}
		return true
	}
	return false
}

func qoderApprovalTailLine(line string) bool {
	trimmed := strings.TrimSpace(line)
	if strings.EqualFold(trimmed, "Ctrl+X to edit plan") {
		return true
	}
	if !strings.HasPrefix(line, " ") || trimmed == "" {
		return false
	}
	lower := strings.ToLower(trimmed)
	return strings.HasPrefix(lower, "reject this plan") &&
		strings.Contains(lower, "without providing feedback")
}

func normalInputPrompt(p *pane, kind string) bool {
	if !supportsKind(kind) && kind != agentkind.Kimi {
		return false
	}
	lines := p.trimmed()
	if ompInputFramePrompt(lines, kind) ||
		openCodeInputPrompt(lines, kind) ||
		kimiInputFramePrompt(lines, kind) {
		return true
	}
	for index := len(lines) - 1; index >= 0 && index >= len(lines)-10; index-- {
		if !normalPromptPattern.MatchString(lines[index]) &&
			(kind != agentkind.Hermes || !hermesPlaceholderPattern.MatchString(lines[index])) {
			continue
		}
		validTail := true
		for _, line := range lines[index+1:] {
			if line == "" || chromePattern.MatchString(line) || statusFooterPattern.MatchString(line) {
				continue
			}
			validTail = false
			break
		}
		if validTail {
			return true
		}
	}
	return false
}

// ompInputFramePrompt detects omp's idle composer: a bare input line between
// two full-width rules, with the context-usage status line at the bottom.
func ompInputFramePrompt(lines []string, kind string) bool {
	if kind != agentkind.OMP && kind != agentkind.Pi {
		return false
	}
	return ruleFramedStatusPrompt(lines)
}

func ruleFramedStatusPrompt(lines []string) bool {
	last := len(lines) - 1
	for last >= 0 && lines[last] == "" {
		last--
	}
	if last < 1 || !contextUsageStatusPattern.MatchString(lines[last]) {
		return false
	}
	rules := 0
	for index := last - 1; index >= 0 && index >= last-6; index-- {
		if !terminalRulePattern.MatchString(lines[index]) {
			continue
		}
		rules++
		if rules == 2 {
			return true
		}
	}
	return false
}

func openCodeInputPrompt(lines []string, kind string) bool {
	if kind != agentkind.OpenCode {
		return false
	}
	for index := len(lines) - 1; index >= 0 && index >= len(lines)-12; index-- {
		if openCodeInputPromptPattern.MatchString(lines[index]) {
			return true
		}
	}
	return false
}

func kimiInputFramePrompt(lines []string, kind string) bool {
	if kind != agentkind.Kimi {
		return false
	}
	for footer := len(lines) - 1; footer >= 2 && footer >= len(lines)-12; footer-- {
		if !ompInputFooterPattern.MatchString(lines[footer]) {
			continue
		}
		prompt := footer - 1
		for prompt >= 0 && lines[prompt] == "" {
			prompt--
		}
		if prompt < 1 || !normalPromptPattern.MatchString(lines[prompt]) {
			continue
		}
		header := prompt - 1
		for header >= 0 && lines[header] == "" {
			header--
		}
		if header >= 0 && ompInputHeaderPattern.MatchString(lines[header]) {
			return true
		}
	}
	return false
}

// agyMenuFocusPattern matches Antigravity's focused menu row ("> 1. Yes"). It
// marks focus with a plain ">" where every other agent uses "❯" or "›".
var agyMenuFocusPattern = regexp.MustCompile(`(?m)^(\s*)> (\d+\.\s)`)

func normalizeAgyMenuFocus(text string) string {
	return agyMenuFocusPattern.ReplaceAllString(text, "${1}❯ ${2}")
}

// agyStatusLinePattern matches the "Context [...]" usage bar Antigravity keeps
// under its dialogs; it is chrome, not output newer than the menu.
var agyStatusLinePattern = regexp.MustCompile(`^\s*Context \[`)

var commandPattern = regexp.MustCompile(`^\s*[$>❯›]\s+(.+?)\s*$`)

func approvalCommand(lines []string) string {
	command, fallback := "", ""
	for _, line := range lines {
		if line == "" || menuPattern.MatchString(line) || chromePattern.MatchString(line) ||
			promptSkipPattern.MatchString(line) {
			continue
		}
		if match := commandPattern.FindStringSubmatch(line); match != nil {
			command = strings.TrimSpace(match[1])
			continue
		}
		fallback = line
	}
	if command != "" {
		return command
	}
	return fallback
}

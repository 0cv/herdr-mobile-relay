package question

import (
	"regexp"
	"slices"
	"strings"

	"github.com/0cv/herdr-mobile-relay/internal/textutil"
)

var (
	claudeReviewPattern      = regexp.MustCompile(`(?i)^\s*([❯›]?)\s*(\d+)\.\s*(submit answers|cancel)\s*$`)
	claudeActiveTabPattern   = regexp.MustCompile(`\x1b\[[^m]*48[^m]*m`)
	claudeSessionRulePattern = regexp.MustCompile(`^─{3,} \S.* ─$`)
	claudeTaskCount          = regexp.MustCompile(`^\d+ tasks? \(\d+ done, (?:\d+ in progress, )?\d+ open\)$`)
	claudeTaskItem           = regexp.MustCompile(`^[◻◼✔] \S.*$`)
	claudeTaskSummary        = regexp.MustCompile(`^… \+\d+ (?:in progress|pending|completed)(?:, \d+ (?:pending|completed))*$`)
	claudeAskHeaderPattern   = regexp.MustCompile(`^Ask(?:\s+·\s+\S.*|\s{2,}\S.*)$`)
	claudeAskSummaryPattern  = regexp.MustCompile(`^(\S[^:]*):\s+(\S.*)$`)
	claudeAskCheckbox        = regexp.MustCompile(`^\s*([❯›]?)\s*(\d+)\.\s*\[([ ✔✓×xX])\]\s*(.*?)\s*$`)
	claudeAskPlaceholder     = regexp.MustCompile(`(?i)^type something(?: else)?\.?$`)
	sgrPattern               = regexp.MustCompile(`\x1b\[([0-9;]*)m`)
)

const claudeQuestionFallback = "Claude Code needs an answer"

// claudeHintRow matches a key hint row from its first hint to "esc to cancel".
// The hints between change with the focus; 2.1.339 capitalizes Enter and Esc.
func claudeHintRow(hint, first string) bool {
	parts := strings.Split(strings.ToLower(hint), " · ")
	return len(parts) >= 2 && parts[0] == first && parts[len(parts)-1] == "esc to cancel"
}

// claudeAskFooter matches the hint row of the question form of Claude Code 2.1.339.
func claudeAskFooter(hint string) bool {
	return claudeHintRow(hint, "↑/↓ to navigate")
}

// claudeSessionTail matches what a named Claude session shows below a form:
// the input rule ending in the session name, and the task panel.
func claudeSessionTail(line string) bool {
	return claudeSessionRulePattern.MatchString(line) || claudeTaskCount.MatchString(line) ||
		claudeTaskItem.MatchString(line) || claudeTaskSummary.MatchString(line)
}

// claudeTrailingChrome matches a line that may follow the controls at the end
// of the screen: a blank line, a rule or a named session's tail.
func claudeTrailingChrome(line string) bool {
	return strings.Trim(line, "─━═_—│| ") == "" || claudeSessionTail(line)
}

// claudeAskControls returns the header and key hint lines of a question form
// that ends the screen, and the hint row, or -1 for both lines.
func claudeAskControls(lines []string) (int, int, string) {
	end := len(lines)
	for end > 0 && claudeTrailingChrome(lines[end-1]) {
		end--
	}
	return claudeAskForm(lines[:end])
}

// claudeAskForm is claudeAskControls for lines whose trailing chrome is already cut.
func claudeAskForm(lines []string) (int, int, string) {
	footer, hint := footerMatching(lines, claudeAskFooter)
	if footer < 0 {
		return -1, -1, ""
	}
	header := lastLineMatching(lines[:footer], claudeAskHeaderPattern)
	// Captured forms have a rule above the header and none below it. The older
	// form has one above its chat row, and its wrapped hint row ends like this one.
	if header < 0 || header > 0 && !pureRule.MatchString(lines[header-1]) ||
		slices.ContainsFunc(lines[header+1:footer], pureRule.MatchString) {
		return -1, -1, ""
	}
	return header, footer, hint
}

func parseClaudeAsk(p *pane, lines []string, header, footer int) *Interaction {
	current, total := claudeAskPosition(p.raw[header])
	if options, focus, first := claudeReviewOptions(lines, header+1, footer); options != nil {
		// A review page whose summary does not parse is still no choice.
		return parseClaudeAskReview(lines[header+1:first], options, focus, current, total)
	}
	if current > 1 && current == total+1 {
		// In the captures, the Submit tab holds the review page and no choice.
		return nil
	}
	rows := lastRun(scanRows(lines, header+1, footer, rowScan{checkbox: claudeAskCheckbox, restartAtOne: true}))
	if len(rows) < 2 {
		return nil
	}
	multi := rows[0].checkbox
	if slices.ContainsFunc(rows, func(row optionRow) bool { return row.checkbox != multi }) {
		return nil
	}
	submit, submitFocus, submitLabel := -1, false, ""
	for index := rows[len(rows)-1].line + 1; index < footer; index++ {
		if match := submitPattern.FindStringSubmatch(lines[index]); match != nil {
			submit, submitFocus, submitLabel = index, match[1] != "", title(match[2])
		}
	}
	if multi != (submit >= 0) {
		return nil
	}
	// The form marks its focused row; a plain numbered list has no marker.
	if !submitFocus && !slices.ContainsFunc(rows, func(row optionRow) bool { return row.focus }) {
		return nil
	}
	end := footer
	if multi {
		end = submit
	}
	compactClaudeRows(rows)
	all, focus := optionsFromRows(lines, rows, end)
	if submitFocus {
		focus = Focus{Kind: "submit"}
	}
	options, otherItem := splitOther(all)
	interaction := &Interaction{
		Kind:           "single_select",
		Question:       claudeAskQuestion(lines[header+1 : rows[0].line]),
		Options:        options,
		Other:          claudeOther(otherItem, claudeAskPlaceholder),
		SubmitLabel:    nextOrSubmit(current, total),
		CanGoBack:      current > 1,
		QuestionIndex:  current,
		QuestionTotal:  total,
		Focus:          focus,
		AllOptionCount: len(all),
		Agent:          "claude",
	}
	if multi {
		interaction.Kind = "multi_select"
		interaction.SubmitLabel = submitLabel
	} else {
		selectTypedOther(interaction)
	}
	return finishInteraction(interaction)
}

func claudeAskQuestion(lines []string) string {
	if question := textutil.Compact(strings.Join(lines, " "), 1000); question != "" {
		return question
	}
	return claudeQuestionFallback
}

// claudeReviewOptions reads a review page's last numbered rows, Submit answers
// and Cancel. It returns nil options for other rows, and a nil focus without a marker.
func claudeReviewOptions(lines []string, from, to int) ([]Option, *Focus, int) {
	rows := lastRun(scanRows(lines, from, to, rowScan{restartAtOne: true}))
	if len(rows) != 2 || !strings.EqualFold(rows[0].text, "Submit answers") || !strings.EqualFold(rows[1].text, "Cancel") {
		return nil, nil, -1
	}
	options := make([]Option, len(rows))
	var focus *Focus
	for index, row := range rows {
		options[index] = Option{Index: index, Label: textutil.Compact(row.text, 500)}
		if row.focus {
			focus = &Focus{Kind: "option", Index: index}
		}
	}
	return options, focus, rows[0].line
}

// parseClaudeAskReview reads the summary above the review rows of a form with
// several questions: one "header: answer" line per question.
func parseClaudeAskReview(lines []string, options []Option, focus *Focus, current, total int) *Interaction {
	if focus == nil {
		return nil
	}
	// The review is the Submit tab, after one tab per question.
	questions := 0
	if current > 1 && current == total+1 {
		questions = total
	}
	var summary []SummaryEntry
	for _, line := range lines {
		if line == "" {
			continue
		}
		match := claudeAskSummaryPattern.FindStringSubmatch(line)
		switch {
		case match != nil && (questions == 0 || len(summary) < questions):
			summary = append(summary, SummaryEntry{Question: match[1], Answer: match[2]})
		case len(summary) > 0:
			// A long answer wraps onto continuation lines.
			summary[len(summary)-1].Answer += " " + line
		default:
			return nil
		}
	}
	options[0].Description = summaryLines(summary, 1000)
	options[0].Summary = summary
	if questions == 0 {
		current = len(summary) + 1
	}
	return reviewInteraction("claude", options, *focus, current > 1, current, current)
}

// claudeAskPosition reads the tab row ("Ask  Name ✔   Extras   Submit"), where the
// active tab is in reverse video: the active tab's number and the question count.
func claudeAskPosition(raw string) (int, int) {
	active := reverseVideoStart(raw)
	if active < 0 {
		return 0, 0
	}
	tabs := claudeAskTabs(cleanLine(raw))
	if len(tabs) < 2 || !strings.EqualFold(tabs[len(tabs)-1], "Submit") {
		return 0, 0
	}
	return len(claudeAskTabs(cleanLine(raw[:active]))) + 1, len(tabs) - 1
}

func claudeAskTabs(header string) []string {
	fields := columnGapPattern.Split(strings.TrimSpace(header), -1)
	if len(fields) == 0 || fields[0] != "Ask" {
		return nil
	}
	return fields[1:]
}

// reverseVideoStart returns the offset of the first SGR sequence that turns on
// reverse video (7), skipping extended color arguments such as the 7 in 38;5;7.
func reverseVideoStart(raw string) int {
	for _, match := range sgrPattern.FindAllStringSubmatchIndex(raw, -1) {
		params := strings.Split(raw[match[2]:match[3]], ";")
		for index := 0; index < len(params); index++ {
			switch params[index] {
			case "38", "48", "58":
				if index+1 < len(params) && params[index+1] == "5" {
					index += 2
				} else if index+1 < len(params) && params[index+1] == "2" {
					index += 4
				}
			case "7":
				return match[0]
			}
		}
	}
	return -1
}

func parseClaude(p *pane) *Interaction {
	lines := p.trimmed()
	if header, footer, _ := claudeAskControls(lines); header >= 0 {
		// A form the Ask parser rejects is no older form either.
		return parseClaudeAsk(p, lines, header, footer)
	}
	var checkboxRows []optionRow
	for index, line := range lines {
		match := checkboxPattern.FindStringSubmatch(line)
		if match == nil {
			continue
		}
		checkboxRows = append(checkboxRows, optionRow{
			line:    index,
			focus:   match[1] != "",
			checked: strings.TrimSpace(match[3]) != "",
			text:    match[4],
		})
	}
	compactClaudeRows(checkboxRows)
	submitIndex, submitFocus, submitLabel := -1, false, ""
	chatIndex, chatFocus := -1, false
	for index, line := range lines {
		if match := submitPattern.FindStringSubmatch(line); match != nil {
			submitIndex, submitFocus, submitLabel = index, match[1] != "", title(match[2])
		}
		if match := chatPattern.FindStringSubmatch(line); match != nil {
			chatIndex, chatFocus = index, match[1] != ""
		}
	}
	// Submit and Chat rows follow the checkboxes; an option named "Next" above them is no Submit row.
	if len(checkboxRows) >= 2 && submitIndex > checkboxRows[len(checkboxRows)-1].line &&
		(chatIndex < 0 || chatIndex > checkboxRows[len(checkboxRows)-1].line) {
		end := submitIndex
		if chatIndex >= 0 && chatIndex < end {
			end = chatIndex
		}
		all, focus := optionsFromRows(lines, checkboxRows, end)
		if submitFocus {
			focus = Focus{Kind: "submit"}
		}
		if chatFocus {
			focus = Focus{Kind: "chat"}
		}
		options, otherItem := splitOther(all)
		question := prompt(lines, checkboxRows[0].line)
		current, total := claudePosition(p)
		if submitLabel == "Submit" && current > 0 && current < total {
			submitLabel = "Next"
		}
		interaction := &Interaction{
			Kind:           "multi_select",
			Question:       question,
			Options:        options,
			Other:          claudeOther(otherItem, otherPattern),
			SubmitLabel:    submitLabel,
			CanChat:        chatIndex >= 0,
			CanGoBack:      current > 1,
			QuestionIndex:  current,
			QuestionTotal:  total,
			Focus:          focus,
			AllOptionCount: len(all),
			Agent:          "claude",
		}
		return finishInteraction(interaction)
	}

	if chatIndex < 0 {
		return parseClaudeReview(p, lines)
	}
	rows := lastRun(scanRows(lines, 0, chatIndex, rowScan{restartAtOne: true}))
	if len(rows) < 3 {
		return nil
	}
	compactClaudeRows(rows)
	all, focus := optionsFromRows(lines, rows, chatIndex)
	if chatFocus {
		focus = Focus{Kind: "chat"}
	}
	options, otherItem := splitOther(all)
	current, total := claudePosition(p)
	interaction := &Interaction{
		Kind:           "single_select",
		Question:       prompt(lines, rows[0].line),
		Options:        options,
		Other:          claudeOther(otherItem, otherPattern),
		SubmitLabel:    nextOrSubmit(current, total),
		CanChat:        true,
		CanGoBack:      current > 1,
		QuestionIndex:  current,
		QuestionTotal:  total,
		Focus:          focus,
		AllOptionCount: len(all),
		Agent:          "claude",
	}
	selectTypedOther(interaction)
	return finishInteraction(interaction)
}

// claudeOther reads the last row: a placeholder, or the text the user typed.
func claudeOther(item Option, placeholder *regexp.Regexp) Other {
	if placeholder.MatchString(item.Label) {
		return Other{Selected: item.Selected}
	}
	return Other{Selected: item.Selected, Text: item.Label}
}

// selectTypedOther marks leftover typed text as the answer only while no option
// carries the selection, so a stale note from an earlier visit does not win.
func selectTypedOther(interaction *Interaction) {
	if interaction.Other.Text != "" && !slices.ContainsFunc(interaction.Options, func(option Option) bool { return option.Selected }) {
		interaction.Other.Selected = true
	}
}

func parseClaudeReview(p *pane, lines []string) *Interaction {
	reviewIndex := -1
	for index := len(lines) - 1; index >= 0; index-- {
		if strings.EqualFold(strings.TrimSpace(lines[index]), "Review your answers") {
			reviewIndex = index
			break
		}
	}
	if reviewIndex < 0 {
		return nil
	}

	options, marked, first := claudeReviewOptions(lines, reviewIndex+1, len(lines))
	if options == nil {
		return nil
	}
	focus := Focus{Kind: "option"}
	if marked != nil {
		focus = *marked
	}

	var summary []SummaryEntry
	prompt := ""
	answerOpen := false
	for _, line := range lines[reviewIndex+1 : first] {
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "●"):
			prompt = strings.TrimSpace(strings.TrimPrefix(trimmed, "●"))
			answerOpen = false
		case strings.HasPrefix(trimmed, "→") && prompt != "":
			answer := strings.TrimSpace(strings.TrimPrefix(trimmed, "→"))
			if answer == "__other__" {
				answer = CustomAnswerPlaceholder
			}
			summary = append(summary, SummaryEntry{Question: strings.TrimSuffix(prompt, "?"), Answer: answer})
			prompt = ""
			answerOpen = true
		case trimmed == "":
			prompt = ""
			answerOpen = false
		case prompt != "":
			// Long prompts wrap onto continuation lines in the terminal.
			prompt += " " + trimmed
		case answerOpen && len(summary) > 0:
			summary[len(summary)-1].Answer += " " + trimmed
		}
	}
	options[0].Description = summaryLines(summary, 1000)
	options[0].Summary = summary

	current, total := claudePosition(p)
	if current < 1 || total < current {
		current = len(summary) + 1
		total = current
	}
	return reviewInteraction("claude", options, focus, strings.Contains(p.text, "←"), current, total)
}

func prompt(lines []string, firstOption int) string {
	start, end := -1, -1
	for index := firstOption - 1; index >= 0; index-- {
		line := lines[index]
		lower := strings.ToLower(line)
		boundary := line == "" || submitPattern.MatchString(line) || chatPattern.MatchString(line) ||
			strings.Contains(lower, "enter to select") ||
			(strings.Contains(line, "Submit") && strings.Contains(line, "→"))
		if boundary {
			if end >= 0 {
				break
			}
			continue
		}
		if end < 0 {
			end = index
		}
		start = index
	}
	if end < 0 {
		return claudeQuestionFallback
	}
	return textutil.Compact(strings.Join(lines[start:end+1], " "), 1000)
}

func claudePosition(p *pane) (int, int) {
	trimmed := p.trimmed()
	for index, raw := range p.raw {
		clean := trimmed[index]
		if !strings.Contains(clean, "→") || !strings.Contains(strings.ToLower(clean), "submit") {
			continue
		}
		active := claudeActiveTabPattern.FindStringIndex(raw)
		if active == nil {
			return 0, 0
		}
		prefix := cleanLine(raw[:active[0]])
		current := countMarks(prefix) + 1
		beforeSubmit := clean
		if index := strings.Index(strings.ToLower(beforeSubmit), "submit"); index >= 0 {
			beforeSubmit = beforeSubmit[:index]
		}
		total := countMarks(beforeSubmit)
		activeText := cleanLine(raw[active[1]:])
		if !strings.ContainsAny(activeText, "☐☒☑✓✔") || total < current {
			total++
		}
		if current >= 1 && total >= current {
			return current, total
		}
	}
	return 0, 0
}

func countMarks(value string) int {
	count := 0
	for _, char := range value {
		if strings.ContainsRune("☐☒☑✓✔", char) {
			count++
		}
	}
	return count
}

func compactClaudeRows(rows []optionRow) {
	compactRows(rows, true)
	for index := range rows {
		rows[index].text = strings.TrimSpace(rows[index].text)
	}
}

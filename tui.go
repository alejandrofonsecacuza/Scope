package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
	"time"
	"unicode"
	"unicode/utf8"

	"golang.org/x/term"
)

// ---------- keyboard input ----------

type key struct {
	name string // "rune" for printable input, otherwise a named key
	r    rune
}

var csiKeys = map[string]string{
	"A": "up", "B": "down", "C": "right", "D": "left",
	"H": "home", "F": "end", "1~": "home", "7~": "home", "4~": "end", "8~": "end",
	"3~": "delete", "5~": "pgup", "6~": "pgdn", "Z": "backtab",
}

// parseKeys decodes a chunk of raw terminal input into key events.
func parseKeys(b []byte) []key {
	var out []key
	for len(b) > 0 {
		c := b[0]
		switch {
		case c == 0x1b:
			if len(b) >= 3 && (b[1] == '[' || b[1] == 'O') {
				j := 2
				for j < len(b) && (b[j] < 0x40 || b[j] > 0x7e) {
					j++
				}
				if j >= len(b) { // incomplete sequence: drop it
					return out
				}
				if name, ok := csiKeys[string(b[2:j+1])]; ok {
					out = append(out, key{name: name})
				}
				b = b[j+1:]
				continue
			}
			out = append(out, key{name: "esc"})
			b = b[1:]
		case c == '\r' || c == '\n':
			out = append(out, key{name: "enter"})
			b = b[1:]
		case c == '\t':
			out = append(out, key{name: "tab"})
			b = b[1:]
		case c == 127 || c == 8:
			out = append(out, key{name: "backspace"})
			b = b[1:]
		case c < 0x20:
			names := map[byte]string{1: "home", 3: "ctrl-c", 5: "end", 21: "ctrl-u", 23: "ctrl-w"}
			if n, ok := names[c]; ok {
				out = append(out, key{name: n})
			}
			b = b[1:]
		default:
			r, size := utf8.DecodeRune(b)
			if r != utf8.RuneError || size > 1 {
				out = append(out, key{name: "rune", r: r})
			}
			b = b[size:]
		}
	}
	return out
}

// lineEditor is a single-line text field with a cursor.
type lineEditor struct {
	buf []rune
	cur int
}

func (e *lineEditor) set(s string)   { e.buf = []rune(s); e.cur = len(e.buf) }
func (e *lineEditor) String() string { return string(e.buf) }

func (e *lineEditor) handle(k key) {
	switch k.name {
	case "rune":
		e.buf = append(e.buf[:e.cur], append([]rune{k.r}, e.buf[e.cur:]...)...)
		e.cur++
	case "backspace":
		if e.cur > 0 {
			e.buf = append(e.buf[:e.cur-1], e.buf[e.cur:]...)
			e.cur--
		}
	case "delete":
		if e.cur < len(e.buf) {
			e.buf = append(e.buf[:e.cur], e.buf[e.cur+1:]...)
		}
	case "left":
		if e.cur > 0 {
			e.cur--
		}
	case "right":
		if e.cur < len(e.buf) {
			e.cur++
		}
	case "home":
		e.cur = 0
	case "end":
		e.cur = len(e.buf)
	case "ctrl-u":
		e.buf, e.cur = e.buf[e.cur:], 0
	case "ctrl-w":
		i := e.cur
		for i > 0 && unicode.IsSpace(e.buf[i-1]) {
			i--
		}
		for i > 0 && !unicode.IsSpace(e.buf[i-1]) {
			i--
		}
		e.buf, e.cur = append(e.buf[:i], e.buf[e.cur:]...), i
	}
}

// render returns the visible text (at most width runes) and the cursor
// column within it, scrolling horizontally to keep the cursor in view.
func (e *lineEditor) render(width int) (string, int) {
	if width < 2 {
		width = 2
	}
	start := 0
	if e.cur >= width {
		start = e.cur - width + 1
	}
	end := start + width
	if end > len(e.buf) {
		end = len(e.buf)
	}
	return string(e.buf[start:end]), e.cur - start
}

// parseQuick turns "Fix login +auth @backend !high" into an AddSpec, the
// same syntax as the web board's quick add.
func parseQuick(text string) AddSpec {
	var spec AddSpec
	var words []string
	for _, w := range strings.Fields(text) {
		switch lw := strings.ToLower(w); {
		case isTagArg(w) && len(w) > 1:
			spec.Tags = append(spec.Tags, w)
		case lw == "!h" || lw == "!high":
			spec.Priority = "high"
		case lw == "!m" || lw == "!med" || lw == "!medium":
			spec.Priority = "medium"
		case lw == "!l" || lw == "!low":
			spec.Priority = "low"
		default:
			words = append(words, w)
		}
	}
	spec.Description = strings.Join(words, " ")
	return spec
}

// tagsFromInput splits a tags field; bare words become +tags.
func tagsFromInput(s string) []string {
	tags := []string{}
	for _, f := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || unicode.IsSpace(r) }) {
		if !isTagArg(f) {
			f = "+" + f
		}
		tags = append(tags, f)
	}
	return tags
}

// ---------- model ----------

type tuiRow struct {
	header string // non-empty for section headers
	task   Task
	depth  int
}

type tuiModel struct {
	data     dashData
	rows     []tuiRow
	sel      string // selected task ID
	offset   int    // first visible body row
	view     string // "tasks" | "activity" | "help"
	showDone bool
	filter   string
	detail   bool // narrow terminals: detail replaces the list
	actOff   int

	mode       string // "normal" | "input" | "confirm"
	prompt     string
	editor     lineEditor
	onSubmit   func(string) error
	liveFilter bool
	confirm    string
	onConfirm  func() error

	chained     bool               // a submit opened a follow-up prompt
	editDetails func(t Task) error // opens $EDITOR; nil when unsupported

	status    string
	statusErr bool
	statusAt  time.Time
	w, h      int
	quit      bool
}

func newTUI(w, h int) *tuiModel {
	m := &tuiModel{view: "tasks", mode: "normal", w: w, h: h}
	m.reload()
	return m
}

func (m *tuiModel) reload() {
	d, err := loadDashData(500)
	if err != nil {
		m.flash(err.Error(), true)
		return
	}
	m.data = d
	m.buildRows()
}

func (m *tuiModel) flash(msg string, isErr bool) {
	m.status, m.statusErr, m.statusAt = msg, isErr, time.Now()
}

func (m *tuiModel) buildRows() {
	q := strings.ToLower(m.filter)
	by := map[string][]Task{}
	for _, t := range m.data.Tasks {
		if q != "" && !taskMatches(t, q) && !strings.HasPrefix(t.ID, q) {
			continue
		}
		by[t.State()] = append(by[t.State()], t)
	}
	var rows []tuiRow
	section := func(title string, tasks []Task, always bool) {
		if len(tasks) == 0 && !always {
			return
		}
		rows = append(rows, tuiRow{header: fmt.Sprintf("%s · %d", title, len(tasks))})
		for _, t := range tasks {
			rows = append(rows, tuiRow{task: t})
		}
	}
	section("IN PROGRESS", sortTasks(by[StatusInProgress]), true)
	section("REVIEW", sortTasks(by[StatusReview]), false)
	section("BLOCKED", sortTasks(by[StatusBlocked]), false)
	rows = append(rows, tuiRow{header: fmt.Sprintf("TO DO · %d", len(by[StatusPending]))})
	for _, r := range orderedTree(by[StatusPending]) {
		rows = append(rows, tuiRow{task: r.Task, depth: r.Depth})
	}
	done, cancelled := by[StatusDone], by[StatusCancelled]
	sortByCompletion(done)
	sortByCompletion(cancelled)
	if m.showDone {
		section("DONE", done, true)
		section("CANCELLED", cancelled, false)
	} else if n := len(done) + len(cancelled); n > 0 {
		rows = append(rows, tuiRow{header: fmt.Sprintf("DONE · %d  (c to show)", n)})
	}
	prevIdx := max(m.indexOf(m.sel), 0)
	m.rows = rows

	// Keep the selection on the same task. If it left the list (done and
	// collapsed, filtered out, deleted) select the task now at its old
	// position, so the cursor stays where the user was working.
	if m.indexOf(m.sel) < 0 {
		m.sel = ""
		for d := 0; d < len(rows); d++ {
			for _, j := range []int{prevIdx + d, prevIdx - d} {
				if j >= 0 && j < len(rows) && rows[j].header == "" {
					m.sel = rows[j].task.ID
					return
				}
			}
		}
	}
}

func (m *tuiModel) indexOf(id string) int {
	if id == "" {
		return -1
	}
	for i, r := range m.rows {
		if r.header == "" && r.task.ID == id {
			return i
		}
	}
	return -1
}

func (m *tuiModel) selected() *Task {
	if i := m.indexOf(m.sel); i >= 0 {
		t := m.rows[i].task
		return &t
	}
	return nil
}

// move shifts the selection by delta rows, skipping section headers. It
// lands on the nearest task row in the direction of travel, or stays put.
func (m *tuiModel) move(delta int) {
	i := m.indexOf(m.sel)
	if i < 0 || len(m.rows) == 0 {
		return
	}
	target := min(max(i+delta, 0), len(m.rows)-1)
	for j := target; j >= 0 && j < len(m.rows); j += sign(delta) {
		if m.rows[j].header == "" {
			m.sel = m.rows[j].task.ID
			return
		}
	}
	for j := target; j >= 0 && j < len(m.rows); j -= sign(delta) { // overshot the last task row
		if m.rows[j].header == "" {
			m.sel = m.rows[j].task.ID
			return
		}
	}
}

func sign(n int) int {
	if n < 0 {
		return -1
	}
	return 1
}

func (m *tuiModel) bodyHeight() int { return max(m.h, 10) - 5 }

// ---------- actions ----------

func (m *tuiModel) ask(prompt, initial string, submit func(string) error) {
	m.mode, m.prompt, m.onSubmit, m.liveFilter = "input", prompt, submit, false
	m.editor.set(initial)
}

func (m *tuiModel) patchSel(p TaskPatch, okMsg string) {
	t := m.selected()
	if t == nil {
		return
	}
	p.Reopen = true
	if _, err := opPatch(t.ID, p); err != nil {
		m.flash(err.Error(), true)
	} else {
		m.flash(okMsg, false)
	}
	m.reload()
}

func (m *tuiModel) handleKey(k key) {
	switch m.mode {
	case "input":
		m.handleInput(k)
		return
	case "confirm":
		m.mode = "normal"
		if k.name == "rune" && (k.r == 'y' || k.r == 'Y') {
			if err := m.onConfirm(); err != nil {
				m.flash(err.Error(), true)
			}
			m.reload()
		} else {
			m.flash("Cancelled", false)
		}
		return
	}

	if k.name == "ctrl-c" || (k.name == "rune" && k.r == 'q') {
		m.quit = true
		return
	}
	if m.view == "help" {
		m.view = "tasks"
		return
	}
	if m.view == "activity" {
		switch {
		case k.name == "tab" || k.name == "backtab" || k.name == "esc":
			m.view = "tasks"
		case k.name == "down" || (k.name == "rune" && k.r == 'j'):
			m.actOff++
		case k.name == "up" || (k.name == "rune" && k.r == 'k'):
			m.actOff = max(m.actOff-1, 0)
		case k.name == "pgdn":
			m.actOff += m.bodyHeight()
		case k.name == "pgup":
			m.actOff = max(m.actOff-m.bodyHeight(), 0)
		case k.name == "rune" && k.r == '?':
			m.view = "help"
		}
		return
	}

	t := m.selected()
	switch k.name {
	case "down":
		m.move(1)
	case "up":
		m.move(-1)
	case "pgdn":
		m.move(m.bodyHeight())
	case "pgup":
		m.move(-m.bodyHeight())
	case "home":
		m.sel = ""
		m.buildRows()
	case "end":
		for i := len(m.rows) - 1; i >= 0; i-- {
			if m.rows[i].header == "" {
				m.sel = m.rows[i].task.ID
				break
			}
		}
	case "enter":
		m.detail = !m.detail
	case "esc":
		if m.detail {
			m.detail = false
		} else if m.filter != "" {
			m.filter = ""
			m.buildRows()
			m.flash("Filter cleared", false)
		}
	case "tab", "backtab":
		m.view, m.actOff = "activity", 0
	case "delete":
		m.askDelete(t)
	case "rune":
		m.handleRune(k.r, t)
	}
}

func (m *tuiModel) handleRune(r rune, t *Task) {
	switch r {
	case 'j':
		m.move(1)
	case 'k':
		m.move(-1)
	case 'g':
		m.handleKey(key{name: "home"})
	case 'G':
		m.handleKey(key{name: "end"})
	case '?':
		m.view = "help"
	case 'c':
		m.showDone = !m.showDone
		m.buildRows()
	case 'r':
		m.reload()
		m.flash("Reloaded", false)
	case '/':
		m.ask("Filter", m.filter, func(string) error { return nil })
		m.liveFilter = true
	case 'a':
		m.ask("New task (+tag @ctx !high)", "", func(s string) error {
			spec := parseQuick(s)
			nt, err := opAdd(spec)
			if err == nil {
				m.sel = nt.ID
				m.flash("Added "+nt.ID, false)
			}
			return err
		})
	}
	if t == nil {
		return
	}
	switch r {
	case 'A':
		parent := t.ID
		m.ask("New subtask of "+parent, "", func(s string) error {
			spec := parseQuick(s)
			spec.Parent = parent
			nt, err := opAdd(spec)
			if err == nil {
				m.sel = nt.ID
				m.flash("Added subtask "+nt.ID, false)
			}
			return err
		})
	case ' ', 's':
		target, msg := StatusInProgress, "Started"
		if t.State() == StatusInProgress {
			target, msg = StatusPending, "Paused"
		}
		m.patchSel(TaskPatch{State: strPtr(target), Reopen: true}, msg)
	case 'x', 'd':
		target, msg := StatusDone, "Done"
		if t.State() == StatusDone {
			target, msg = StatusPending, "Reopened"
		}
		m.patchSel(TaskPatch{State: strPtr(target)}, msg)
	case 'R':
		target, msg := StatusReview, "Sent to review"
		if t.State() == StatusReview {
			target, msg = StatusInProgress, "Back to in progress"
		}
		m.patchSel(TaskPatch{State: strPtr(target)}, msg)
	case 'X':
		id := t.ID
		m.ask("Cancel — reason (optional)", "", func(s string) error {
			_, err := opPatch(id, TaskPatch{State: strPtr(StatusCancelled), Note: s, Reopen: true})
			m.flash("Cancelled", false)
			return err
		})
	case 'b':
		if t.State() == StatusBlocked {
			m.patchSel(TaskPatch{State: strPtr(StatusPending)}, "Unblocked")
			return
		}
		id := t.ID
		m.ask("Blocked by — task IDs (optional, space-separated)", "", func(ids string) error {
			blockers := splitIDs(ids)
			m.ask("Blocked — reason (optional)", "", func(reason string) error {
				if len(blockers) == 0 && strings.TrimSpace(reason) == "" {
					return fmt.Errorf("%s", LangMap["ErrBlockNeedsWhy"])
				}
				patch := TaskPatch{State: strPtr(StatusBlocked), BlockedBy: &blockers, BlockedReason: strPtr(reason), Reopen: true}
				_, err := opPatch(id, patch)
				m.flash("Blocked", false)
				return err
			})
			m.chained = true
			return nil
		})
	case 'o':
		id := t.ID
		m.ask("Assignee (claude, human, a name; empty = anyone)", t.Assignee, func(s string) error {
			_, err := opPatch(id, TaskPatch{Assignee: strPtr(strings.TrimSpace(s))})
			m.flash("Assignee updated", false)
			return err
		})
	case 'y':
		m.flash("Copied "+t.ID+" via "+copyToClipboard(t.ID), false)
	case 'E':
		if m.editDetails == nil {
			m.flash("Editing details from the TUI is not supported here; use the web board or scope edit --details", true)
			return
		}
		if err := m.editDetails(*t); err != nil {
			m.flash(err.Error(), true)
		}
		m.reload()
	case 'e':
		id := t.ID
		m.ask("Title", t.Description, func(s string) error {
			_, err := opPatch(id, TaskPatch{Description: strPtr(s)})
			m.flash("Title updated", false)
			return err
		})
	case 'n':
		id := t.ID
		m.ask("Note", "", func(s string) error {
			if strings.TrimSpace(s) == "" {
				return nil
			}
			_, err := opPatch(id, TaskPatch{Note: s})
			m.flash("Note added", false)
			return err
		})
	case 'p':
		next := map[string]string{"high": "medium", "medium": "low", "low": "", "": "high"}[t.Priority]
		m.patchSel(TaskPatch{Priority: strPtr(next)}, "Priority: "+orNone(next))
	case '1', '2', '3', '0':
		pr := map[rune]string{'1': "high", '2': "medium", '3': "low", '0': ""}[r]
		m.patchSel(TaskPatch{Priority: strPtr(pr)}, "Priority: "+orNone(pr))
	case 'u':
		id, cur := t.ID, ""
		if t.DueDate != nil {
			cur = t.DueDate.Format("2006-01-02")
		}
		m.ask("Due (YYYY-MM-DD, today, tomorrow; empty clears)", cur, func(s string) error {
			_, err := opPatch(id, TaskPatch{Due: strPtr(strings.TrimSpace(s))})
			m.flash("Due date updated", false)
			return err
		})
	case 't':
		id := t.ID
		m.ask("Tags (+tag @ctx; empty clears)", strings.Join(t.Tags, " "), func(s string) error {
			tags := tagsFromInput(s)
			_, err := opPatch(id, TaskPatch{Tags: &tags})
			m.flash("Tags updated", false)
			return err
		})
	case 'm':
		id := t.ID
		m.ask("Parent ID (empty = top level)", t.ParentID, func(s string) error {
			_, err := opPatch(id, TaskPatch{Parent: strPtr(strings.TrimSpace(s))})
			m.flash("Parent updated", false)
			return err
		})
	case 'D':
		m.askDelete(t)
	}
}

func orNone(p string) string {
	if p == "" {
		return "none"
	}
	return p
}

func (m *tuiModel) askDelete(t *Task) {
	if t == nil {
		return
	}
	id := t.ID
	m.mode = "confirm"
	m.confirm = fmt.Sprintf("Delete [%s] %s?  y / n", id, trunc(t.Description, 60))
	m.onConfirm = func() error {
		_, err := opRemove(id)
		if err == nil {
			m.flash("Deleted "+id, false)
		}
		return err
	}
}

func (m *tuiModel) handleInput(k key) {
	switch k.name {
	case "esc":
		m.mode = "normal"
		if m.liveFilter {
			m.filter = ""
			m.buildRows()
		}
		return
	case "enter":
		m.mode = "normal"
		if m.liveFilter {
			return
		}
		m.chained = false
		if err := m.onSubmit(m.editor.String()); err != nil {
			m.flash(err.Error(), true)
			m.mode = "normal"
		}
		if !m.chained {
			m.reload()
		}
		return
	case "ctrl-c":
		m.mode = "normal"
		return
	}
	m.editor.handle(k)
	if m.liveFilter {
		m.filter = strings.TrimSpace(m.editor.String())
		m.buildRows()
	}
}

// ---------- view ----------

// fitCell truncates/pads plain text to exactly width columns, then styles it.
func fitCell(s string, width int, style func(string) string) string {
	s = trunc(s, width)
	return style(s + strings.Repeat(" ", max(width-runeLen(s), 0)))
}

func reverse(s string) string { return p.String(s).Reverse().String() }

// wrapText word-wraps s to width columns.
func wrapText(s string, width int) []string {
	if width < 4 {
		width = 4
	}
	var lines []string
	for _, para := range strings.Split(s, "\n") {
		line := ""
		for _, w := range strings.Fields(para) {
			for runeLen(w) > width { // hard-break very long words
				if line != "" {
					lines, line = append(lines, line), ""
				}
				r := []rune(w)
				lines, w = append(lines, string(r[:width])), string(r[width:])
			}
			switch {
			case line == "":
				line = w
			case runeLen(line)+1+runeLen(w) <= width:
				line += " " + w
			default:
				lines, line = append(lines, line), w
			}
		}
		lines = append(lines, line)
	}
	return lines
}

func (m *tuiModel) view_() []string {
	w := max(m.w, 40)
	s := computeStats(m.data.Tasks, time.Now())
	var out []string

	// Header.
	tabs := "Tasks · Activity"
	switch m.view {
	case "activity":
		tabs = "Tasks · [Activity]"
	case "tasks":
		tabs = "[Tasks] · Activity"
	}
	out = append(out, " "+row(w-2, "SCOPE  "+m.data.Project, tabs,
		func(x string) string { return bold(fg(hexID)(x)) }, faint))
	summary := fmt.Sprintf("%3.0f%%  %d/%d done · %d in progress", s.ProgressPct, s.Done, s.Total-s.Cancelled, s.InProgress)
	if s.Review > 0 {
		summary += fmt.Sprintf(" · %d to review", s.Review)
	}
	if s.Blocked > 0 {
		summary += fmt.Sprintf(" · %d blocked", s.Blocked)
	}
	summary += fmt.Sprintf(" · %d to do", s.Todo)
	if s.Overdue > 0 {
		summary += fmt.Sprintf(" · %d overdue", s.Overdue)
	}
	if m.filter != "" {
		summary += "   filter: " + m.filter
	}
	barW := min(30, max(w-runeLen(summary)-6, 0))
	line := " "
	if barW >= 8 {
		filled := int(s.ProgressPct / 100 * float64(barW))
		line += fg(hexDone)(strings.Repeat("█", filled)) + faint(strings.Repeat("░", barW-filled)) + "  "
	}
	out = append(out, line+trunc(summary, w-barW-4))
	out = append(out, faint(strings.Repeat("─", w)))

	body := m.bodyHeight()
	var lines []string
	switch {
	case m.view == "help":
		lines = helpLines(w)
	case m.view == "activity":
		lines = m.activityLines(w, body)
	case w < 100 && m.detail:
		lines = m.detailLines(w - 2)
		for i := range lines {
			lines[i] = " " + lines[i]
		}
	case w < 100:
		lines = m.listLines(w, body)
	default:
		leftW := w * 58 / 100
		rightW := w - leftW - 3
		left := m.listLines(leftW, body)
		right := m.detailLines(rightW)
		for i := 0; i < body; i++ {
			l, r := strings.Repeat(" ", leftW), ""
			if i < len(left) {
				l = left[i]
			}
			if i < len(right) {
				r = right[i]
			}
			lines = append(lines, l+faint(" │ ")+r)
		}
	}
	for len(lines) < body {
		lines = append(lines, "")
	}
	out = append(out, lines[:body]...)
	out = append(out, faint(strings.Repeat("─", w)))
	out = append(out, m.footer(w))
	return out
}

func (m *tuiModel) footer(w int) string {
	switch m.mode {
	case "input":
		label := " " + m.prompt + ": "
		text, cur := m.editor.render(max(w-runeLen(label)-1, 4))
		r := []rune(text)
		under := " "
		if cur < len(r) {
			under = string(r[cur])
		}
		before, after := string(r[:min(cur, len(r))]), ""
		if cur < len(r) {
			after = string(r[cur+1:])
		}
		return bold(label) + before + reverse(under) + after
	case "confirm":
		return " " + fg(hexHigh)(trunc(m.confirm, w-2))
	}
	if m.status != "" && time.Since(m.statusAt) < 4*time.Second {
		style := fg(hexDone)
		if m.statusErr {
			style = fg(hexHigh)
		}
		return " " + style(trunc(m.status, w-2))
	}
	hints := "↑↓ move  space start/pause  R review  b block  x done  a add  e edit  n note  p prio  y copy ID  / filter  ? all keys  q quit"
	if m.view != "tasks" {
		hints = "↑↓ scroll  tab tasks  ? help  q quit"
	}
	return " " + faint(trunc(hints, w-2))
}

func (m *tuiModel) listLines(w, body int) []string {
	// Scroll so the selection stays visible.
	idx := max(m.indexOf(m.sel), 0)
	if idx < m.offset {
		m.offset = idx
	}
	if idx >= m.offset+body {
		m.offset = idx - body + 1
	}
	if m.offset > max(len(m.rows)-body, 0) {
		m.offset = max(len(m.rows)-body, 0)
	}
	now := time.Now()
	var lines []string
	for i := m.offset; i < len(m.rows) && len(lines) < body; i++ {
		r := m.rows[i]
		if r.header != "" {
			lines = append(lines, fitCell(" "+r.header, w, func(x string) string { return bold(faint(x)) }))
			continue
		}
		t := r.task
		st := t.State()
		marker := statusGlyph(st) + " "
		indent := ""
		if r.depth > 0 {
			indent = strings.Repeat("  ", r.depth-1) + "└ "
		}
		desc := t.Description
		if dn, n := subtaskProgress(m.data.Tasks, t.ID); n > 0 {
			desc += fmt.Sprintf(" (%d/%d)", dn, n)
		}
		if t.Assignee != "" {
			desc += " → " + t.Assignee
		}
		meta := ""
		overdue := false
		switch {
		case t.Closed() && t.CompletedAt != nil:
			meta = relTime(*t.CompletedAt, now)
		case st == StatusBlocked:
			meta = "blocked"
			if len(t.BlockedBy) > 0 {
				meta = fmt.Sprintf("waits on %d", len(t.BlockedBy))
			}
		case st == StatusInProgress && t.StartedAt != nil:
			meta = relTime(*t.StartedAt, now)
		case t.DueDate != nil:
			meta = t.DueDate.Format("Jan 02")
			if t.DueDate.Before(now) {
				meta, overdue = "overdue "+meta, true
			}
		}
		left := " " + marker + t.ID + " " + priorityLabel(t.Priority) + "  " + indent + desc
		if t.ID == m.sel {
			l := row(w, left, meta+" ", plain, plain)
			lines = append(lines, reverse(l+strings.Repeat(" ", max(w-runeLen(l), 0))))
			continue
		}
		style := statusStyle(st)
		metaStyle := faint
		if overdue || st == StatusBlocked {
			metaStyle = fg(hexHigh)
		}
		l := row(w, left, meta+" ", style, metaStyle)
		if pr := priorityLabel(t.Priority); pr != " " && !t.Closed() {
			needle := t.ID + " " + pr + "  "
			l = strings.Replace(l, needle, t.ID+" "+fg(priorityHex(t.Priority))(pr)+"  ", 1)
		}
		lines = append(lines, l)
	}
	if len(m.rows) <= 3 && m.filter == "" && len(m.data.Tasks) == 0 {
		lines = append(lines, "", faint(trunc("  No tasks yet. Press a to add one.", w)))
	}
	return lines
}

func (m *tuiModel) detailLines(w int) []string {
	t := m.selected()
	if t == nil {
		return []string{faint("No task selected.")}
	}
	now := time.Now()
	var lines []string
	add := func(s ...string) { lines = append(lines, s...) }
	field := func(label, value string, style func(string) string) {
		add(faint(fmt.Sprintf("%-9s", label)) + style(trunc(value, w-9)))
	}

	for _, l := range wrapText(t.Description, w) {
		add(bold(l))
	}
	add("")
	st := t.State()
	state := statusLabels[st]
	if st == StatusInProgress && t.StartedAt != nil {
		state += " · started " + relTime(*t.StartedAt, now)
	}
	if t.Closed() && t.CompletedAt != nil {
		state += " · " + relTime(*t.CompletedAt, now)
	}
	field("Status", state, statusStyle(st))
	if st == StatusBlocked {
		if t.BlockedReason != "" {
			for i, l := range wrapText(t.BlockedReason, w-9) {
				label := "Why"
				if i > 0 {
					label = ""
				}
				field(label, l, fg(hexHigh))
			}
		}
		for i, b := range t.BlockedBy {
			label := "Waits on"
			if i > 0 {
				label = ""
			}
			field(label, m.taskLabel(b), plain)
		}
	}
	for _, x := range m.data.Tasks {
		if x.State() == StatusBlocked {
			for _, b := range x.BlockedBy {
				if b == t.ID {
					field("Blocks", m.taskLabel(x.ID), faint)
				}
			}
		}
	}
	if t.Assignee != "" {
		field("Assignee", t.Assignee, fg(actorHex(t.Assignee)))
	}
	field("Priority", orNone(t.Priority), fg(priorityHex(t.Priority)))
	due, dueStyle := "—", faint
	if t.DueDate != nil {
		due, dueStyle = t.DueDate.Format("2006-01-02"), plain
		if !t.Closed() && t.DueDate.Before(now) {
			due, dueStyle = due+" (overdue)", fg(hexHigh)
		}
	}
	field("Due", due, dueStyle)
	tags := strings.Join(t.Tags, " ")
	if tags == "" {
		tags = "—"
	}
	field("Tags", tags, faint)
	if t.ParentID != "" {
		parent := t.ParentID
		for _, x := range m.data.Tasks {
			if x.ID == t.ParentID {
				parent += " " + x.Description
			}
		}
		field("Parent", parent, plain)
	}
	field("ID", t.ID+" · created "+t.CreatedAt.Format("2006-01-02 15:04")+"  (y copies)", faint)
	if t.Details != "" {
		add("", bold("DETAILS")+faint("  (E edits)"))
		for _, l := range wrapText(t.Details, w) {
			add(l)
		}
	}

	var kids []Task
	for _, x := range m.data.Tasks {
		if x.ParentID == t.ID {
			kids = append(kids, x)
		}
	}
	if len(kids) > 0 {
		dn, n := subtaskProgress(m.data.Tasks, t.ID)
		add("", bold(fmt.Sprintf("SUBTASKS %d/%d", dn, n)))
		for _, k := range sortTasks(kids) {
			add(statusStyle(k.State())(trunc(statusGlyph(k.State())+" "+k.ID+" "+k.Description, w)))
		}
	}

	add("", bold("NOTES"))
	if len(t.Notes) == 0 {
		add(faint("No notes. Press n to add one."))
	}
	for i := len(t.Notes) - 1; i >= 0; i-- {
		n := t.Notes[i]
		who := relTime(n.CreatedAt, now)
		if n.Actor != "" {
			who = n.Actor + " · " + who
		}
		add(fg(actorHex(n.Actor))(trunc(who, w)))
		for _, l := range wrapText(n.Text, w) {
			add(l)
		}
	}

	var hist []Event
	for _, e := range m.data.Events {
		if e.TaskID == t.ID {
			hist = append(hist, e)
		}
	}
	if len(hist) > 0 {
		add("", bold("HISTORY"))
		for i := len(hist) - 1; i >= 0 && i >= len(hist)-8; i-- {
			e := hist[i]
			text := e.Time.Format("15:04") + " " + e.Actor + " " + e.Action
			if e.Detail != "" {
				text += " — " + e.Detail
			}
			add(faint(trunc(text, w)))
		}
	}
	return lines
}

func statusStyle(st string) func(string) string {
	switch st {
	case StatusInProgress:
		return fg(hexActive)
	case StatusReview:
		return fg(hexReview)
	case StatusBlocked:
		return fg(hexHigh)
	case StatusDone, StatusCancelled:
		return faint
	default:
		return plain
	}
}

// taskLabel renders "a1b2c3d4 Title (Status)" for a related task.
func (m *tuiModel) taskLabel(id string) string {
	for _, x := range m.data.Tasks {
		if x.ID == id {
			return statusGlyph(x.State()) + " " + id + " " + x.Description + " (" + statusLabels[x.State()] + ")"
		}
	}
	return id + " (deleted)"
}

func actorHex(a string) string {
	switch a {
	case "claude":
		return "#E58A5F"
	case "human":
		return hexActive
	default:
		return hexMuted
	}
}

func (m *tuiModel) activityLines(w, body int) []string {
	evs := m.data.Events
	if len(evs) == 0 {
		return []string{" " + faint("No activity yet.")}
	}
	m.actOff = min(m.actOff, max(len(evs)-body, 0))
	now := time.Now()
	var lines []string
	for i := len(evs) - 1 - m.actOff; i >= 0 && len(lines) < body; i-- {
		e := evs[i]
		ts := e.Time.Format("15:04")
		if e.Time.YearDay() != now.YearDay() || e.Time.Year() != now.Year() {
			ts = e.Time.Format("Jan 02")
		}
		text := e.Task
		if e.Detail != "" {
			text += " — " + e.Detail
		}
		tsCol := fmt.Sprintf(" %-6s ", ts)
		actorCol := fmt.Sprintf("%-8s ", trunc(e.Actor, 8))
		actionCol := fmt.Sprintf("%-7s ", e.Action)
		rest := trunc(e.TaskID+" "+text, w-runeLen(tsCol+actorCol+actionCol))
		lines = append(lines, faint(tsCol)+fg(actorHex(e.Actor))(actorCol)+fg(actionHex(e.Action))(actionCol)+rest)
	}
	return lines
}

func helpLines(w int) []string {
	keys := [][2]string{
		{"↑ ↓  j k", "move between tasks (PgUp/PgDn, g/G for top/bottom)"},
		{"Enter", "show/hide details (narrow terminals)"},
		{"space  s", "start / pause the selected task"},
		{"R", "send to review (again: back to in progress)"},
		{"b", "block (asks for blocking task IDs and/or a reason); on a blocked task: unblock"},
		{"x  d", "mark done / reopen"},
		{"X", "cancel (asks for an optional reason)"},
		{"a", "add a task   (quick syntax: +tag @ctx !high !med !low)"},
		{"A", "add a subtask under the selected task"},
		{"e", "edit title"},
		{"n", "add a note"},
		{"p  1 2 3 0", "cycle priority / set high, medium, low, none"},
		{"u", "set due date (YYYY-MM-DD, today, tomorrow; empty clears)"},
		{"t", "edit tags"},
		{"m", "move under another task (parent ID; empty = top level)"},
		{"o", "assign (claude, human, a name; empty = anyone)"},
		{"E", "edit details in $EDITOR"},
		{"y", "copy the task ID to the clipboard"},
		{"D  Delete", "delete (asks y/n)"},
		{"/", "filter by text, tag or ID (Esc clears)"},
		{"c", "show/hide done and cancelled tasks"},
		{"Tab", "switch to the activity feed"},
		{"r", "reload now (it also reloads by itself on every change)"},
		{"q  Ctrl+C", "quit"},
	}
	lines := []string{"", " " + bold("KEYBOARD"), ""}
	for _, k := range keys {
		lines = append(lines, " "+fg(hexID)(fmt.Sprintf("%-12s", k[0]))+trunc(k[1], w-14))
	}
	lines = append(lines, "", " "+faint("Changes made here are recorded as \"human\" in the activity feed. Any key closes this help."))
	return lines
}

// ---------- main loop ----------

// keyReader reads raw keyboard input on its own goroutine. When the input is
// pollable (/dev/tty on Unix) it can be paused, so a child process such as
// $EDITOR gets the keyboard to itself.
type keyReader struct {
	f        *os.File
	pausable bool
	keys     chan []byte
	pause    chan chan struct{}
	resume   chan struct{}
}

func newKeyReader() *keyReader {
	r := &keyReader{f: os.Stdin, keys: make(chan []byte, 16), pause: make(chan chan struct{}), resume: make(chan struct{})}
	if tty, err := os.OpenFile("/dev/tty", os.O_RDONLY, 0); err == nil {
		if tty.SetReadDeadline(time.Now().Add(time.Hour)) == nil {
			r.f, r.pausable = tty, true
		} else {
			tty.Close()
		}
	}
	go r.loop()
	return r
}

func (r *keyReader) loop() {
	buf := make([]byte, 4096)
	for {
		if r.pausable {
			select {
			case ack := <-r.pause:
				ack <- struct{}{}
				<-r.resume
				continue
			default:
			}
			r.f.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
		}
		n, err := r.f.Read(buf)
		if err != nil {
			if errors.Is(err, os.ErrDeadlineExceeded) {
				continue
			}
			close(r.keys)
			return
		}
		chunk := make([]byte, n)
		copy(chunk, buf[:n])
		r.keys <- chunk
	}
}

// suspend stops reading until the returned function is called.
func (r *keyReader) suspend() func() {
	ack := make(chan struct{})
	r.pause <- ack
	<-ack
	return func() { r.resume <- struct{}{} }
}

// editorCommand picks $VISUAL, $EDITOR, or the first of nano/vim/vi found.
func editorCommand() string {
	for _, e := range []string{os.Getenv("VISUAL"), os.Getenv("EDITOR")} {
		if strings.TrimSpace(e) != "" {
			return e
		}
	}
	for _, e := range []string{"nano", "vim", "vi"} {
		if _, err := exec.LookPath(e); err == nil {
			return e
		}
	}
	return "vi"
}

func runTUI() {
	outFd, inFd := int(os.Stdout.Fd()), int(os.Stdin.Fd())
	if !term.IsTerminal(inFd) {
		die(false, "scope watch needs an interactive terminal; use --once for a snapshot")
	}
	old, err := term.MakeRaw(inFd)
	if err != nil {
		die(false, err.Error())
	}
	defer term.Restore(inFd, old)
	forceHumanActor()

	const enterScreen, leaveScreen = "\x1b[?1049h\x1b[?25l", "\x1b[?25h\x1b[?1049l"
	fmt.Print(enterScreen)
	defer fmt.Print(leaveScreen)

	reader := newKeyReader()
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, syscall.SIGTERM, os.Interrupt)

	w, h, _ := term.GetSize(outFd)
	m := newTUI(w, h)
	lastDraw := ""
	draw := func() {
		frame := "\x1b[H" + strings.Join(m.view_(), "\x1b[K\r\n") + "\x1b[K\x1b[J"
		if frame != lastDraw {
			fmt.Print(frame)
			lastDraw = frame
		}
	}

	if reader.pausable {
		m.editDetails = func(t Task) error {
			resume := reader.suspend()
			defer resume()
			term.Restore(inFd, old)
			fmt.Print(leaveScreen)
			defer func() {
				term.MakeRaw(inFd)
				fmt.Print(enterScreen)
				lastDraw = ""
			}()

			f, err := os.CreateTemp("", "scope-"+t.ID+"-*.md")
			if err != nil {
				return err
			}
			defer os.Remove(f.Name())
			f.WriteString(t.Details)
			f.Close()
			cmd := exec.Command("sh", "-c", editorCommand()+` "$1"`, "scope-editor", f.Name())
			cmd.Stdin, cmd.Stdout, cmd.Stderr = reader.f, os.Stdout, os.Stderr
			if err := cmd.Run(); err != nil {
				return fmt.Errorf("editor: %w", err)
			}
			data, err := os.ReadFile(f.Name())
			if err != nil {
				return err
			}
			if text := strings.TrimRight(string(data), " \n\t"); text != t.Details {
				if _, err := opPatch(t.ID, TaskPatch{Details: &text}); err != nil {
					return err
				}
				m.flash("Details saved", false)
			} else {
				m.flash("Details unchanged", false)
			}
			return nil
		}
	}

	stamp := fileStamp()
	ticker := time.NewTicker(400 * time.Millisecond)
	defer ticker.Stop()
	draw()
	for !m.quit {
		select {
		case chunk, ok := <-reader.keys:
			if !ok {
				return
			}
			for _, k := range parseKeys(chunk) {
				m.handleKey(k)
				if m.quit {
					break
				}
			}
			stamp = fileStamp() // our own writes are already loaded
		case <-sigs:
			return
		case <-ticker.C:
			if nw, nh, err := term.GetSize(outFd); err == nil && (nw != m.w || nh != m.h) {
				m.w, m.h = nw, nh
			}
			if s := fileStamp(); s != stamp {
				stamp = s
				m.reload()
			}
		}
		draw()
	}
}

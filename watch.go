package main

import (
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"golang.org/x/term"
)

// dashData is everything the live views (watch, serve) render from.
type dashData struct {
	Project string
	Tasks   []Task
	Events  []Event
	Now     time.Time
}

func loadDashData(eventLimit int) (dashData, error) {
	tasks, err := LoadTasks()
	if err != nil {
		return dashData{}, err
	}
	events, err := LoadEvents(time.Time{}, eventLimit)
	if err != nil {
		return dashData{}, err
	}
	return dashData{Project: projectName(), Tasks: tasks, Events: events, Now: time.Now()}, nil
}

func projectName() string {
	wd, err := os.Getwd()
	if err != nil {
		return "scope"
	}
	return filepath.Base(wd)
}

// fileStamp changes whenever tasks.json or events.jsonl is rewritten.
func fileStamp() string {
	var b strings.Builder
	for _, f := range []string{DataFile, EventsFile} {
		if st, err := os.Stat(f); err == nil {
			fmt.Fprintf(&b, "%d:%d;", st.ModTime().UnixNano(), st.Size())
		}
	}
	return b.String()
}

func handleWatch(args []string) {
	once, args := extractBoolFlag(args, "--once")
	intervalStr, _ := extractFlag(args, "--interval")
	requireInit(false)

	interval := 500 * time.Millisecond
	if intervalStr != "" {
		d, err := time.ParseDuration(intervalStr)
		if err != nil || d < 50*time.Millisecond {
			die(false, fmt.Sprintf("invalid --interval '%s': use e.g. 500ms or 2s", intervalStr))
		}
		interval = d
	}

	outFd := int(os.Stdout.Fd())
	if once || !term.IsTerminal(outFd) {
		data, err := loadDashData(50)
		if err != nil {
			die(false, err.Error())
		}
		w, h := 100, 40
		if term.IsTerminal(outFd) {
			w, h, _ = term.GetSize(outFd)
		}
		// One-shot output: drop the interactive footer and blank padding.
		lines := renderDashboard(data, w, h)
		lines = lines[:len(lines)-1]
		for len(lines) > 0 && strings.TrimSpace(lines[len(lines)-1]) == "" {
			lines = lines[:len(lines)-1]
		}
		fmt.Println(strings.Join(lines, "\n"))
		return
	}

	// Interactive mode: alternate screen, hidden cursor, raw keyboard input.
	inFd := int(os.Stdin.Fd())
	quit := make(chan struct{}, 1)
	if term.IsTerminal(inFd) {
		if old, err := term.MakeRaw(inFd); err == nil {
			defer term.Restore(inFd, old)
			go func() {
				buf := make([]byte, 1)
				for {
					n, err := os.Stdin.Read(buf)
					if err != nil {
						return
					}
					if n == 1 && (buf[0] == 'q' || buf[0] == 'Q' || buf[0] == 3 || buf[0] == 27) {
						quit <- struct{}{}
						return
					}
				}
			}()
		}
	}
	sigs := make(chan os.Signal, 1)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM)

	fmt.Print("\x1b[?1049h\x1b[?25l")
	defer fmt.Print("\x1b[?25h\x1b[?1049l")

	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	lastStamp, lastW, lastH := "", 0, 0
	var lastDraw time.Time
	for {
		w, h, err := term.GetSize(outFd)
		if err != nil {
			w, h = 100, 40
		}
		stamp := fileStamp()
		if stamp != lastStamp || w != lastW || h != lastH || time.Since(lastDraw) > 15*time.Second {
			lastStamp, lastW, lastH, lastDraw = stamp, w, h, time.Now()
			var lines []string
			if data, err := loadDashData(50); err != nil {
				lines = []string{" scope watch: " + err.Error()}
			} else {
				lines = renderDashboard(data, w, h)
			}
			// Home, draw each line clearing its tail, then clear below.
			fmt.Print("\x1b[H" + strings.Join(lines, "\x1b[K\r\n") + "\x1b[K\x1b[J")
		}
		select {
		case <-quit:
			return
		case <-sigs:
			return
		case <-ticker.C:
		}
	}
}

// --- RENDERING ---

func runeLen(s string) int { return utf8.RuneCountInString(s) }

// trunc shortens s to at most n runes, ending in "…" when cut.
func trunc(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if runeLen(s) <= n {
		return s
	}
	if n == 1 {
		return "…"
	}
	r := []rune(s)
	return string(r[:n-1]) + "…"
}

// row lays out a left part and a right-aligned part within width. Both are
// plain text; style functions are applied after measuring.
func row(width int, left, right string, styleLeft, styleRight func(string) string) string {
	if right != "" && runeLen(right)+4 > width/2 {
		right = trunc(right, width/2-4)
	}
	maxLeft := width - runeLen(right) - 1
	if right == "" {
		maxLeft = width
	}
	left = trunc(left, maxLeft)
	pad := width - runeLen(left) - runeLen(right)
	if pad < 1 {
		pad = 1
	}
	if right == "" {
		return styleLeft(left)
	}
	return styleLeft(left) + strings.Repeat(" ", pad) + styleRight(right)
}

func plain(s string) string { return s }

func fg(hex string) func(string) string {
	return func(s string) string { return p.String(s).Foreground(p.Color(hex)).String() }
}

func bold(s string) string  { return p.String(s).Bold().String() }
func faint(s string) string { return p.String(s).Faint().String() }

const (
	hexActive  = "#5FAFFF"
	hexDone    = "#00D75F"
	hexPending = "#FFA500"
	hexMuted   = "#808080"
	hexHigh    = "#FF5F5F"
	hexMedium  = "#FFD700"
	hexID      = "#ADD8E6"
)

func priorityHex(pr string) string {
	switch pr {
	case "high":
		return hexHigh
	case "medium":
		return hexMedium
	default:
		return hexMuted
	}
}

// renderDashboard returns at most height lines, each at most width columns
// of visible text.
func renderDashboard(d dashData, width, height int) []string {
	if width < 30 {
		width = 30
	}
	if height < 8 {
		height = 8
	}
	w := width - 2 // one column of margin on each side
	ind := " "
	s := computeStats(d.Tasks, d.Now)

	var lines []string
	add := func(l string) { lines = append(lines, ind+l) }

	// Header.
	add(row(w, "SCOPE  "+d.Project, "updated "+d.Now.Format("15:04:05"),
		func(x string) string { return bold(fg(hexID)(x)) }, faint))
	summary := fmt.Sprintf("%3.0f%%  %d/%d done", s.ProgressPct, s.Done, s.Total)
	if s.InProgress > 0 {
		summary += fmt.Sprintf(" · %d in progress", s.InProgress)
	}
	summary += fmt.Sprintf(" · %d pending", s.Pending-s.InProgress)
	if s.Overdue > 0 {
		summary += fmt.Sprintf(" · %d overdue", s.Overdue)
	}
	barW := w - runeLen(summary) - 4
	if barW > 40 {
		barW = 40
	}
	if barW >= 10 {
		filled := int(s.ProgressPct / 100 * float64(barW))
		bar := fg(hexDone)(strings.Repeat("█", filled)) + faint(strings.Repeat("░", barW-filled))
		add(bar + "  " + summary)
	} else {
		add(trunc(summary, w))
	}

	if s.Total == 0 {
		add("")
		add(faint(trunc("No tasks yet. They will appear here as soon as they are added.", w)))
		return fitHeight(lines, height)
	}

	// Collect sections.
	var active, open, recentDone []Task
	for _, t := range d.Tasks {
		switch {
		case t.Done:
			recentDone = append(recentDone, t)
		case t.InProgress:
			active = append(active, t)
			open = append(open, t)
		default:
			open = append(open, t)
		}
	}
	sortTasks(active)
	sortByCompletion(recentDone)

	var nowLines []string
	if len(active) > 0 {
		nowLines = append(nowLines, "", bold("IN PROGRESS"))
		for i, t := range active {
			if i == 5 {
				nowLines = append(nowLines, faint(fmt.Sprintf("  … %d more", len(active)-5)))
				break
			}
			meta := ""
			if t.StartedAt != nil {
				meta = "started " + relTime(*t.StartedAt, d.Now)
			}
			nowLines = append(nowLines, row(w, "▶ "+t.ID+"  "+t.Description, meta,
				func(x string) string { return bold(fg(hexActive)(x)) }, faint))
			if n := t.LastNote(); n != nil {
				who := relTime(n.CreatedAt, d.Now)
				if n.Actor != "" {
					who = n.Actor + " · " + who
				}
				nowLines = append(nowLines, row(w, "    ↳ "+n.Text, who, plain, faint))
			}
		}
	}

	avail := height - len(lines) - len(nowLines) - 2 // footer + spacing
	actCap := clamp(avail/3, 3, 10)
	doneCap := clamp(avail/5, 0, 5)
	if len(d.Events) < actCap {
		actCap = len(d.Events)
	}
	if len(recentDone) < doneCap {
		doneCap = len(recentDone)
	}
	headers := 0
	if actCap > 0 {
		headers += 2
	}
	if doneCap > 0 {
		headers += 2
	}
	planCap := avail - actCap - doneCap - headers - 2
	if planCap < 3 {
		planCap = 3
	}

	for _, l := range nowLines {
		add(l)
	}

	if len(open) > 0 {
		add("")
		add(bold("PLAN"))
		rows := orderedTree(open)
		for i, r := range rows {
			if i == planCap && len(rows) > planCap {
				add(faint(fmt.Sprintf("  … %d more open tasks", len(rows)-planCap)))
				break
			}
			if i > planCap {
				break
			}
			t := r.Task
			marker, style := "  ", plain
			if t.InProgress {
				marker, style = "▶ ", fg(hexActive)
			}
			indent := ""
			if r.Depth > 0 {
				indent = strings.Repeat("  ", r.Depth-1) + "└ "
			}
			desc := t.Description
			if dn, n := subtaskProgress(d.Tasks, t.ID); n > 0 {
				desc += fmt.Sprintf(" (%d/%d)", dn, n)
			}
			right := ""
			if t.DueDate != nil {
				right = t.DueDate.Format("2006-01-02")
				if t.DueDate.Before(d.Now) {
					right = "overdue " + right
				}
			}
			pr := priorityLabel(t.Priority)
			left := marker + t.ID + "  " + pr + "  " + indent + desc
			rightStyle := faint
			if t.DueDate != nil && t.DueDate.Before(d.Now) {
				rightStyle = fg(hexHigh)
			}
			line := row(w, left, right, style, rightStyle)
			// Color the priority letter in place (it is plain in `left`).
			if pr != " " {
				needle := t.ID + "  " + pr + "  "
				line = strings.Replace(line, needle, t.ID+"  "+fg(priorityHex(t.Priority))(pr)+"  ", 1)
			}
			add(line)
		}
	}

	if doneCap > 0 {
		add("")
		add(bold("RECENTLY DONE"))
		for _, t := range recentDone[:doneCap] {
			when := ""
			if t.CompletedAt != nil {
				when = relTime(*t.CompletedAt, d.Now)
			}
			add(row(w, "✓ "+t.ID+"  "+t.Description, when, fg(hexDone), faint))
		}
	}

	if actCap > 0 {
		add("")
		add(bold("ACTIVITY"))
		evs := d.Events[len(d.Events)-actCap:]
		for i := len(evs) - 1; i >= 0; i-- { // newest first
			e := evs[i]
			ts := e.Time.Format("15:04")
			if e.Time.YearDay() != d.Now.YearDay() || e.Time.Year() != d.Now.Year() {
				ts = e.Time.Format("Jan 02")
			}
			text := e.Task
			if e.Detail != "" {
				text += " — " + e.Detail
			}
			tsCol := fmt.Sprintf("%-6s ", ts)
			actorCol := fmt.Sprintf("%-7s ", trunc(e.Actor, 7))
			actionCol := fmt.Sprintf("%-6s ", e.Action)
			body := trunc(text, w-runeLen(tsCol+actorCol+actionCol))
			add(faint(tsCol) + fg(hexID)(actorCol) + fg(actionHex(e.Action))(actionCol) + body)
		}
	}

	lines = fitHeight(lines, height-1)
	for len(lines) < height-1 {
		lines = append(lines, "")
	}
	lines = append(lines, ind+faint(trunc("q quit · live: updates as tasks change", w)))
	return lines
}

func actionHex(a string) string {
	switch a {
	case "done":
		return hexDone
	case "start":
		return hexActive
	case "rm":
		return hexHigh
	case "add":
		return hexPending
	default:
		return hexMuted
	}
}

// sortByCompletion orders newest completion first; tasks without
// completed_at go last.
func sortByCompletion(tasks []Task) {
	sort.SliceStable(tasks, func(i, j int) bool { return completedAfter(tasks[i], tasks[j]) })
}

func completedAfter(a, b Task) bool {
	if a.CompletedAt == nil {
		return false
	}
	if b.CompletedAt == nil {
		return true
	}
	return a.CompletedAt.After(*b.CompletedAt)
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func fitHeight(lines []string, h int) []string {
	if len(lines) > h {
		return lines[:h]
	}
	return lines
}

package main

import (
	"fmt"
	"os"
	"time"
)

// handleStatusline prints a one-line progress summary for Claude Code's
// status line. It never fails loudly: outside a scope project, or on any
// error, it prints nothing and exits 0 so the status line stays clean.
func handleStatusline(args []string) {
	noColor, _ := extractBoolFlag(args, "--no-color")
	if os.Getenv("NO_COLOR") != "" {
		noColor = true
	}

	enterProjectFromStdin()
	if !CheckInit() {
		return
	}
	tasks, err := LoadTasks()
	if err != nil {
		return
	}
	fmt.Println(statuslineText(tasks, time.Now(), !noColor))
}

func statuslineText(tasks []Task, now time.Time, color bool) string {
	paint := func(code, s string) string {
		if !color {
			return s
		}
		return "\x1b[" + code + "m" + s + "\x1b[0m"
	}
	s := computeStats(tasks, now)
	if s.Total == 0 {
		return paint("2", "scope: no tasks")
	}
	out := paint("1", "scope") + " " + fmt.Sprintf("%d/%d", s.Done, s.Total-s.Cancelled)

	var current *Task
	for i := range tasks {
		if tasks[i].State() == StatusInProgress {
			if current == nil || priorityOrder[tasks[i].Priority] < priorityOrder[current.Priority] {
				current = &tasks[i]
			}
		}
	}
	switch {
	case current != nil:
		label := trunc(current.Description, 50)
		if s.InProgress > 1 {
			label += fmt.Sprintf(" (+%d)", s.InProgress-1)
		}
		out += " " + paint("36", "▶ "+label)
	case s.Pending == 0:
		out += " " + paint("32", "✓ all done")
	default:
		if next := nextTask(tasks, "claude"); next != nil {
			out += " " + paint("2", "next: "+trunc(next.Description, 45))
		}
	}
	// What needs the human: reviews and blockers.
	if s.Review > 0 {
		out += " " + paint("35", fmt.Sprintf("· %d to review", s.Review))
	}
	if s.Blocked > 0 {
		out += " " + paint("31", fmt.Sprintf("· %d blocked", s.Blocked))
	}
	if s.Overdue > 0 {
		out += " " + paint("31", fmt.Sprintf("· %d overdue", s.Overdue))
	}
	return out
}

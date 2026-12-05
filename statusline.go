package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"time"

	"golang.org/x/term"
)

// statuslineInput is the subset of the JSON Claude Code pipes to a status
// line command on stdin.
type statuslineInput struct {
	Cwd       string `json:"cwd"`
	Workspace struct {
		CurrentDir string `json:"current_dir"`
		ProjectDir string `json:"project_dir"`
	} `json:"workspace"`
}

// handleStatusline prints a one-line progress summary for Claude Code's
// status line. It never fails loudly: outside a scope project, or on any
// error, it prints nothing and exits 0 so the status line stays clean.
func handleStatusline(args []string) {
	noColor, _ := extractBoolFlag(args, "--no-color")
	if os.Getenv("NO_COLOR") != "" {
		noColor = true
	}

	if !term.IsTerminal(int(os.Stdin.Fd())) {
		data, _ := io.ReadAll(io.LimitReader(os.Stdin, 1<<20))
		var in statuslineInput
		if json.Unmarshal(data, &in) == nil {
			for _, dir := range []string{in.Workspace.ProjectDir, in.Workspace.CurrentDir, in.Cwd} {
				if dir != "" {
					if _, err := os.Stat(dir + "/" + DataDir); err == nil {
						_ = os.Chdir(dir)
						break
					}
				}
			}
		}
	}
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
	out := paint("1", "scope") + " " + fmt.Sprintf("%d/%d", s.Done, s.Total)
	if s.Overdue > 0 {
		out += " " + paint("31", fmt.Sprintf("%d overdue", s.Overdue))
	}

	var current *Task
	for i := range tasks {
		if tasks[i].InProgress && !tasks[i].Done {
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
		if next := nextTask(tasks); next != nil {
			out += " " + paint("2", "next: "+trunc(next.Description, 45))
		}
	}
	return out
}

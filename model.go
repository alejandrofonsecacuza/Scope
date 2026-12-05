package main

import "time"

// Note is a timestamped comment attached to a task, used by agents (and
// humans) to leave a trace of decisions, progress and blockers.
type Note struct {
	Text      string    `json:"text"`
	Actor     string    `json:"actor,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

type Task struct {
	ID          string     `json:"id"`
	Description string     `json:"description"`
	Done        bool       `json:"done"`
	InProgress  bool       `json:"in_progress,omitempty"`
	Tags        []string   `json:"tags"`
	Priority    string     `json:"priority,omitempty"`
	DueDate     *time.Time `json:"due_date,omitempty"`
	ParentID    string     `json:"parent,omitempty"`
	Notes       []Note     `json:"notes,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	StartedAt   *time.Time `json:"started_at,omitempty"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
}

// State returns "done", "in_progress" or "pending".
func (t Task) State() string {
	switch {
	case t.Done:
		return "done"
	case t.InProgress:
		return "in_progress"
	default:
		return "pending"
	}
}

// LastNote returns the most recent note, or nil.
func (t Task) LastNote() *Note {
	if len(t.Notes) == 0 {
		return nil
	}
	return &t.Notes[len(t.Notes)-1]
}

// Stats is the aggregate shape returned by `scope status --json` and embedded
// in the web dashboard state.
type Stats struct {
	Total               int     `json:"total"`
	Done                int     `json:"done"`
	Pending             int     `json:"pending"`
	InProgress          int     `json:"in_progress"`
	HighPriorityPending int     `json:"high_priority_pending"`
	Overdue             int     `json:"overdue"`
	ProgressPct         float64 `json:"progress_pct"`
}

func computeStats(tasks []Task, now time.Time) Stats {
	var s Stats
	s.Total = len(tasks)
	for _, t := range tasks {
		if t.Done {
			s.Done++
			continue
		}
		if t.InProgress {
			s.InProgress++
		}
		if t.Priority == "high" {
			s.HighPriorityPending++
		}
		if t.DueDate != nil && t.DueDate.Before(now) {
			s.Overdue++
		}
	}
	s.Pending = s.Total - s.Done
	if s.Total > 0 {
		s.ProgressPct = float64(s.Done) / float64(s.Total) * 100
	}
	return s
}

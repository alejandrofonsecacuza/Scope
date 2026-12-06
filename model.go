package main

import "time"

// Note is a timestamped comment attached to a task, used by agents (and
// humans) to leave a trace of decisions, progress and blockers.
type Note struct {
	Text      string    `json:"text"`
	Actor     string    `json:"actor,omitempty"`
	CreatedAt time.Time `json:"created_at"`
}

// Task statuses. Status is the source of truth; Done and InProgress are kept
// in sync with it (see normalize) so older readers of tasks.json and agents
// that check `done` keep working.
const (
	StatusPending    = "pending" // shown as "To do"
	StatusInProgress = "in_progress"
	StatusReview     = "review" // work finished, waiting for a human to check it
	StatusBlocked    = "blocked"
	StatusDone       = "done"
	StatusCancelled  = "cancelled"
)

// Statuses lists every status in workflow order.
var Statuses = []string{StatusPending, StatusInProgress, StatusReview, StatusBlocked, StatusDone, StatusCancelled}

var statusLabels = map[string]string{
	StatusPending: "To do", StatusInProgress: "In progress", StatusReview: "Review",
	StatusBlocked: "Blocked", StatusDone: "Done", StatusCancelled: "Cancelled",
}

func validState(s string) bool {
	for _, x := range Statuses {
		if s == x {
			return true
		}
	}
	return false
}

type Task struct {
	ID            string     `json:"id"`
	Description   string     `json:"description"`
	Status        string     `json:"status"`
	Done          bool       `json:"done"`
	InProgress    bool       `json:"in_progress,omitempty"`
	Tags          []string   `json:"tags"`
	Priority      string     `json:"priority,omitempty"`
	DueDate       *time.Time `json:"due_date,omitempty"`
	ParentID      string     `json:"parent,omitempty"`
	Assignee      string     `json:"assignee,omitempty"`
	BlockedBy     []string   `json:"blocked_by,omitempty"`
	BlockedReason string     `json:"blocked_reason,omitempty"`
	Details       string     `json:"details,omitempty"`
	Notes         []Note     `json:"notes,omitempty"`
	CreatedAt     time.Time  `json:"created_at"`
	StartedAt     *time.Time `json:"started_at,omitempty"`
	CompletedAt   *time.Time `json:"completed_at,omitempty"` // when it was closed (done or cancelled)
}

// normalize fills Status for tasks written before it existed and keeps the
// legacy Done/InProgress flags consistent with it.
func (t *Task) normalize() {
	if !validState(t.Status) {
		switch {
		case t.Done:
			t.Status = StatusDone
		case t.InProgress:
			t.Status = StatusInProgress
		default:
			t.Status = StatusPending
		}
	}
	t.Done = t.Status == StatusDone
	t.InProgress = t.Status == StatusInProgress
}

// State returns the task's status.
func (t Task) State() string {
	n := t
	n.normalize()
	return n.Status
}

// Closed reports whether the task is done or cancelled.
func (t Task) Closed() bool {
	s := t.State()
	return s == StatusDone || s == StatusCancelled
}

// LastNote returns the most recent note, or nil.
func (t Task) LastNote() *Note {
	if len(t.Notes) == 0 {
		return nil
	}
	return &t.Notes[len(t.Notes)-1]
}

// Stats is the aggregate shape returned by `scope status --json` and embedded
// in the web board state. Pending counts every open task (to do, in progress,
// review, blocked). Progress excludes cancelled tasks.
type Stats struct {
	Total               int     `json:"total"`
	Done                int     `json:"done"`
	Pending             int     `json:"pending"`
	Todo                int     `json:"todo"`
	InProgress          int     `json:"in_progress"`
	Review              int     `json:"review"`
	Blocked             int     `json:"blocked"`
	Cancelled           int     `json:"cancelled"`
	HighPriorityPending int     `json:"high_priority_pending"`
	Overdue             int     `json:"overdue"`
	ProgressPct         float64 `json:"progress_pct"`
}

func computeStats(tasks []Task, now time.Time) Stats {
	var s Stats
	s.Total = len(tasks)
	for _, t := range tasks {
		switch t.State() {
		case StatusDone:
			s.Done++
			continue
		case StatusCancelled:
			s.Cancelled++
			continue
		case StatusInProgress:
			s.InProgress++
		case StatusReview:
			s.Review++
		case StatusBlocked:
			s.Blocked++
		default:
			s.Todo++
		}
		if t.Priority == "high" {
			s.HighPriorityPending++
		}
		if t.DueDate != nil && t.DueDate.Before(now) {
			s.Overdue++
		}
	}
	s.Pending = s.Total - s.Done - s.Cancelled
	if counted := s.Total - s.Cancelled; counted > 0 {
		s.ProgressPct = float64(s.Done) / float64(counted) * 100
	}
	return s
}

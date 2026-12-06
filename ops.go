package main

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
)

// This file holds every task mutation. The CLI handlers, the interactive TUI
// and the web API all call these functions, so validation, locking and the
// activity log behave identically whichever interface made the change.

const (
	maxDetails  = 20000
	maxAssignee = 40
)

// AddSpec describes a new task.
type AddSpec struct {
	Description   string   `json:"description"`
	Priority      string   `json:"priority,omitempty"`
	Due           string   `json:"due,omitempty"` // YYYY-MM-DD | today | tomorrow
	Tags          []string `json:"tags,omitempty"`
	Parent        string   `json:"parent,omitempty"` // ID or unique prefix
	State         string   `json:"state,omitempty"`  // optional initial status
	Assignee      string   `json:"assignee,omitempty"`
	Details       string   `json:"details,omitempty"`
	BlockedBy     []string `json:"blocked_by,omitempty"` // IDs or prefixes; implies status blocked
	BlockedReason string   `json:"blocked_reason,omitempty"`
}

// TaskPatch describes a change to one task. Nil fields are left untouched;
// for Priority, Due, Parent, Assignee, Details and BlockedReason an empty
// string clears the field.
type TaskPatch struct {
	Description   *string   `json:"description,omitempty"`
	Priority      *string   `json:"priority,omitempty"`
	Due           *string   `json:"due,omitempty"`
	Tags          *[]string `json:"tags,omitempty"`
	Parent        *string   `json:"parent,omitempty"`
	Assignee      *string   `json:"assignee,omitempty"`
	Details       *string   `json:"details,omitempty"`
	State         *string   `json:"state,omitempty"`
	BlockedBy     *[]string `json:"blocked_by,omitempty"`
	BlockedReason *string   `json:"blocked_reason,omitempty"`
	Note          string    `json:"note,omitempty"`

	// FromState, if set, applies the State change only when the task is
	// currently in that state (used by `scope stop`). Otherwise it is a no-op.
	FromState string `json:"-"`
	// Reopen lets a closed or blocked task move straight to in_progress
	// (boards, TUI, `edit --status`). The CLI `start` leaves it false and
	// reports an error instead, so an agent doesn't skip past a blocker.
	Reopen bool `json:"-"`
}

// normalizeTags trims tags and drops empty ones. Tags must start with + or @.
func normalizeTags(tags []string) ([]string, error) {
	var out []string
	for _, t := range tags {
		t = strings.TrimSpace(t)
		if t == "" {
			continue
		}
		if !isTagArg(t) || len(t) < 2 || strings.ContainsAny(t, " \t") {
			return nil, fmt.Errorf("invalid tag '%s': use +tag or @context", t)
		}
		out = append(out, t)
	}
	return out, nil
}

func checkAssignee(a string) error {
	if runeLen(a) > maxAssignee || strings.ContainsAny(a, "\n\t") {
		return fmt.Errorf("invalid assignee '%s': one short name, e.g. claude or human", a)
	}
	return nil
}

// resolveBlockers turns ID prefixes into full IDs and rejects self-references
// and dependency cycles (A blocked by B blocked by A).
func resolveBlockers(tasks []Task, taskID string, refs []string) ([]string, error) {
	var ids []string
	seen := map[string]bool{}
	for _, ref := range refs {
		ref = strings.TrimSpace(ref)
		if ref == "" {
			continue
		}
		idx, err := findTaskIndex(tasks, ref)
		if err != nil {
			return nil, fmt.Errorf("blocked by: %w", err)
		}
		id := tasks[idx].ID
		if id == taskID {
			return nil, fmt.Errorf("a task cannot block itself")
		}
		if tasks[idx].Closed() {
			return nil, fmt.Errorf("task [%s] is already %s, so it cannot block anything", id, tasks[idx].State())
		}
		if blocksTransitively(tasks, taskID, id) {
			return nil, fmt.Errorf(LangMap["ErrBlockCycle"], id, taskID)
		}
		if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}
	return ids, nil
}

// blocksTransitively reports whether `blocker` already waits (directly or
// through other blockers) on `task`.
func blocksTransitively(tasks []Task, task, blocker string) bool {
	byID := make(map[string]Task, len(tasks))
	for _, t := range tasks {
		byID[t.ID] = t
	}
	seen := map[string]bool{}
	var walk func(id string) bool
	walk = func(id string) bool {
		if id == task {
			return true
		}
		if seen[id] {
			return false
		}
		seen[id] = true
		for _, b := range byID[id].BlockedBy {
			if walk(b) {
				return true
			}
		}
		return false
	}
	return walk(blocker)
}

// opAdd validates spec and appends a new task.
func opAdd(spec AddSpec) (Task, error) {
	desc := strings.TrimSpace(spec.Description)
	if desc == "" {
		return Task{}, fmt.Errorf("%s", LangMap["ErrMissingDesc"])
	}
	if spec.Priority != "" && !isValidPriority(spec.Priority) {
		return Task{}, fmt.Errorf("invalid priority '%s': use high, medium, or low", spec.Priority)
	}
	if spec.State != "" && !validState(spec.State) {
		return Task{}, fmt.Errorf(LangMap["ErrBadStatus"], spec.State)
	}
	blocked := len(spec.BlockedBy) > 0 || strings.TrimSpace(spec.BlockedReason) != ""
	if blocked && spec.State != "" && spec.State != StatusBlocked {
		return Task{}, fmt.Errorf("blocked_by and blocked_reason need status blocked, not %s", spec.State)
	}
	if blocked {
		spec.State = StatusBlocked
	}
	if err := checkAssignee(spec.Assignee); err != nil {
		return Task{}, err
	}
	if runeLen(spec.Details) > maxDetails {
		return Task{}, fmt.Errorf("details too long (max %d characters)", maxDetails)
	}
	tags, err := normalizeTags(spec.Tags)
	if err != nil {
		return Task{}, err
	}
	var due *time.Time
	if spec.Due != "" {
		if due, err = parseDueDate(spec.Due); err != nil {
			return Task{}, err
		}
	}

	now := time.Now()
	task := Task{
		ID:          uuid.New().String()[:8],
		Description: desc,
		Status:      StatusPending,
		Tags:        tags,
		Priority:    spec.Priority,
		DueDate:     due,
		Assignee:    strings.TrimSpace(spec.Assignee),
		Details:     strings.TrimRight(spec.Details, " \n\t"),
		CreatedAt:   now,
	}
	err = UpdateTasks(func(tasks []Task) ([]Task, []Event, error) {
		if spec.Parent != "" {
			pidx, err := findTaskIndex(tasks, spec.Parent)
			if err != nil {
				return nil, nil, fmt.Errorf("parent: %w", err)
			}
			task.ParentID = tasks[pidx].ID
		}
		detail := ""
		if task.ParentID != "" {
			detail = "subtask of " + task.ParentID
		}
		events := []Event{newEvent("add", task, detail)}
		if spec.State != "" && spec.State != StatusPending {
			action, _ := transition(&task, spec.State, true, now)
			if spec.State == StatusBlocked {
				ids, err := resolveBlockers(tasks, task.ID, spec.BlockedBy)
				if err != nil {
					return nil, nil, err
				}
				task.BlockedBy, task.BlockedReason = ids, strings.TrimSpace(spec.BlockedReason)
			}
			events = append(events, newEvent(action, task, blockDetail(task, "")))
		}
		return append(tasks, task), events, nil
	})
	return task, err
}

// blockDetail describes why a task is blocked, for the activity log.
func blockDetail(t Task, note string) string {
	var parts []string
	if note != "" {
		parts = append(parts, note)
	}
	if t.State() == StatusBlocked {
		if t.BlockedReason != "" && t.BlockedReason != note {
			parts = append(parts, t.BlockedReason)
		}
		if len(t.BlockedBy) > 0 {
			parts = append(parts, "by "+strings.Join(t.BlockedBy, ", "))
		}
	}
	return strings.Join(parts, " · ")
}

// opPatch applies patch to the task matching ref and returns the result.
func opPatch(ref string, patch TaskPatch) (Task, error) {
	// Validate everything that does not need the task list before locking.
	if patch.Description != nil && strings.TrimSpace(*patch.Description) == "" {
		return Task{}, fmt.Errorf("description cannot be empty")
	}
	if patch.Priority != nil && *patch.Priority != "" && !isValidPriority(*patch.Priority) {
		return Task{}, fmt.Errorf("invalid priority '%s': use high, medium, or low", *patch.Priority)
	}
	if patch.State != nil && !validState(*patch.State) {
		return Task{}, fmt.Errorf(LangMap["ErrBadStatus"], *patch.State)
	}
	if patch.Assignee != nil {
		if err := checkAssignee(*patch.Assignee); err != nil {
			return Task{}, err
		}
	}
	if patch.Details != nil && runeLen(*patch.Details) > maxDetails {
		return Task{}, fmt.Errorf("details too long (max %d characters)", maxDetails)
	}
	setsBlock := (patch.BlockedBy != nil && len(*patch.BlockedBy) > 0) ||
		(patch.BlockedReason != nil && strings.TrimSpace(*patch.BlockedReason) != "")
	if setsBlock && patch.State != nil && *patch.State != StatusBlocked {
		return Task{}, fmt.Errorf("blocked_by and blocked_reason need status blocked, not %s", *patch.State)
	}
	var due *time.Time
	if patch.Due != nil && *patch.Due != "" {
		d, err := parseDueDate(*patch.Due)
		if err != nil {
			return Task{}, err
		}
		due = d
	}
	var tags []string
	if patch.Tags != nil {
		t, err := normalizeTags(*patch.Tags)
		if err != nil {
			return Task{}, err
		}
		tags = t
	}
	note := strings.TrimSpace(patch.Note)

	var result Task
	err := UpdateTasks(func(tasks []Task) ([]Task, []Event, error) {
		idx, err := findTaskIndex(tasks, ref)
		if err != nil {
			return nil, nil, err
		}
		t := &tasks[idx]
		now := time.Now()

		var changes []string
		if patch.Description != nil {
			if d := strings.TrimSpace(*patch.Description); d != t.Description {
				t.Description = d
				changes = append(changes, "description")
			}
		}
		if patch.Priority != nil && *patch.Priority != t.Priority {
			t.Priority = *patch.Priority
			changes = append(changes, labeled("priority", t.Priority))
		}
		if patch.Due != nil {
			if due == nil && t.DueDate != nil {
				t.DueDate = nil
				changes = append(changes, "due cleared")
			} else if due != nil && (t.DueDate == nil || !t.DueDate.Equal(*due)) {
				t.DueDate = due
				changes = append(changes, "due="+due.Format("2006-01-02"))
			}
		}
		if patch.Tags != nil && strings.Join(tags, " ") != strings.Join(t.Tags, " ") {
			t.Tags = tags
			changes = append(changes, labeled("tags", strings.Join(tags, " ")))
		}
		if patch.Assignee != nil {
			if a := strings.TrimSpace(*patch.Assignee); a != t.Assignee {
				t.Assignee = a
				changes = append(changes, labeled("assignee", a))
			}
		}
		if patch.Details != nil {
			if d := strings.TrimRight(*patch.Details, " \n\t"); d != t.Details {
				t.Details = d
				changes = append(changes, labeled("details", map[bool]string{true: "", false: "updated"}[d == ""]))
			}
		}
		if patch.Parent != nil {
			pid := ""
			if *patch.Parent != "" {
				pidx, err := findTaskIndex(tasks, *patch.Parent)
				if err != nil {
					return nil, nil, fmt.Errorf("parent: %w", err)
				}
				pid = tasks[pidx].ID
				if createsCycle(tasks, t.ID, pid) {
					return nil, nil, fmt.Errorf(LangMap["ErrParentCycle"], t.ID, pid)
				}
			}
			if pid != t.ParentID {
				t.ParentID = pid
				changes = append(changes, labeled("parent", pid))
			}
		}

		// Status change. Giving blockers or a reason implies "blocked".
		target := ""
		if patch.State != nil {
			target = *patch.State
		} else if setsBlock {
			target = StatusBlocked
		}
		action := ""
		if target != "" && target != t.State() && (patch.FromState == "" || patch.FromState == t.State()) {
			if action, err = transition(t, target, patch.Reopen, now); err != nil {
				return nil, nil, err
			}
		}
		if t.State() == StatusBlocked {
			if patch.BlockedBy != nil {
				ids, err := resolveBlockers(tasks, t.ID, *patch.BlockedBy)
				if err != nil {
					return nil, nil, err
				}
				if strings.Join(ids, ",") != strings.Join(t.BlockedBy, ",") {
					t.BlockedBy = ids
					if action == "" {
						changes = append(changes, labeled("blocked by", strings.Join(ids, ", ")))
					}
				}
			}
			if patch.BlockedReason != nil {
				if r := strings.TrimSpace(*patch.BlockedReason); r != t.BlockedReason {
					t.BlockedReason = r
					if action == "" {
						changes = append(changes, labeled("blocked reason", r))
					}
				}
			}
		}
		addNote(t, note, now)

		var events []Event
		if len(changes) > 0 {
			events = append(events, newEvent("edit", *t, strings.Join(changes, ", ")))
		}
		switch {
		case action == "block":
			events = append(events, newEvent(action, *t, blockDetail(*t, note)))
		case action != "":
			events = append(events, newEvent(action, *t, note))
		case note != "":
			events = append(events, newEvent("note", *t, note))
		}
		// Closing a task can release the ones waiting on it; clearing a reason
		// can release a task whose blockers were already closed.
		events = append(events, autoUnblock(tasks, now)...)
		result = tasks[idx]
		return tasks, events, nil
	})
	return result, err
}

// labeled renders "name=value", or "name cleared" for an empty value.
func labeled(name, value string) string {
	if value == "" {
		return name + " cleared"
	}
	return name + "=" + value
}

// transition moves t to state and returns the activity action name.
func transition(t *Task, state string, reopen bool, now time.Time) (string, error) {
	from := t.State()
	if from == state {
		return "", nil
	}
	closed := from == StatusDone || from == StatusCancelled
	if closed && state == StatusInProgress && !reopen {
		return "", fmt.Errorf(LangMap["ErrTaskIsDone"], t.ID, from)
	}
	if from == StatusBlocked && state == StatusInProgress && !reopen {
		why := t.BlockedReason
		if len(t.BlockedBy) > 0 {
			if why != "" {
				why += "; "
			}
			why += "waits on " + strings.Join(t.BlockedBy, ", ")
		}
		return "", fmt.Errorf(LangMap["ErrTaskIsBlocked"], t.ID, why, t.ID)
	}
	action := ""
	switch state {
	case StatusInProgress:
		action = "start"
		t.StartedAt, t.CompletedAt = &now, nil
	case StatusReview:
		action = "review"
		t.CompletedAt = nil
	case StatusBlocked:
		action = "block"
		t.CompletedAt = nil
	case StatusDone:
		action = "done"
		t.CompletedAt = &now
	case StatusCancelled:
		action = "cancel"
		t.CompletedAt = &now
	default: // pending
		switch {
		case closed:
			action = "undo"
		case from == StatusBlocked:
			action = "unblock"
		default:
			action = "stop"
		}
		t.StartedAt, t.CompletedAt = nil, nil
	}
	if state != StatusBlocked {
		t.BlockedBy, t.BlockedReason = nil, ""
	}
	t.Status = state
	t.normalize()
	return action, nil
}

// autoUnblock returns blocked tasks to "to do" once every task blocking them
// is closed (done, cancelled or deleted), unless they also carry a free-text
// reason, which only a person or agent can clear. Callers hold the lock.
func autoUnblock(tasks []Task, now time.Time) []Event {
	open := map[string]bool{}
	for _, t := range tasks {
		if !t.Closed() {
			open[t.ID] = true
		}
	}
	var events []Event
	for i := range tasks {
		t := &tasks[i]
		if t.State() != StatusBlocked || len(t.BlockedBy) == 0 || t.BlockedReason != "" {
			continue
		}
		stillBlocked := false
		for _, b := range t.BlockedBy {
			if open[b] {
				stillBlocked = true
				break
			}
		}
		if stillBlocked {
			continue
		}
		by := strings.Join(t.BlockedBy, ", ")
		transition(t, StatusPending, false, now)
		events = append(events, newEvent("unblock", *t, "blockers closed: "+by))
	}
	return events
}

// opRemove deletes a task that has no subtasks, and drops it from other
// tasks' blocked_by lists (unblocking them if nothing else blocks them).
func opRemove(ref string) (Task, error) {
	var deleted Task
	err := UpdateTasks(func(tasks []Task) ([]Task, []Event, error) {
		idx, err := findTaskIndex(tasks, ref)
		if err != nil {
			return nil, nil, err
		}
		deleted = tasks[idx]
		var kids []string
		for _, t := range tasks {
			if t.ParentID == deleted.ID {
				kids = append(kids, t.ID)
			}
		}
		if len(kids) > 0 {
			return nil, nil, fmt.Errorf(LangMap["ErrHasSubtasks"], deleted.ID, strings.Join(kids, ", "))
		}
		tasks = append(tasks[:idx], tasks[idx+1:]...)
		events := []Event{newEvent("rm", deleted, "")}
		now := time.Now()
		for i := range tasks {
			t := &tasks[i]
			for j, b := range t.BlockedBy {
				if b == deleted.ID {
					t.BlockedBy = append(t.BlockedBy[:j:j], t.BlockedBy[j+1:]...)
					if len(t.BlockedBy) == 0 && t.BlockedReason == "" && t.State() == StatusBlocked {
						transition(t, StatusPending, false, now)
						events = append(events, newEvent("unblock", *t, "blocker deleted: "+deleted.ID))
					}
					break
				}
			}
		}
		return tasks, append(events, autoUnblock(tasks, now)...), nil
	})
	return deleted, err
}

// forceHumanActor makes interactive interfaces (TUI, web board) record their
// changes as "human" even when launched from inside Claude Code, unless the
// user chose an explicit $SCOPE_ACTOR.
func forceHumanActor() {
	if strings.TrimSpace(os.Getenv("SCOPE_ACTOR")) == "" {
		os.Setenv("SCOPE_ACTOR", "human")
	}
}

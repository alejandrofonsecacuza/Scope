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

// AddSpec describes a new task.
type AddSpec struct {
	Description string   `json:"description"`
	Priority    string   `json:"priority,omitempty"`
	Due         string   `json:"due,omitempty"` // YYYY-MM-DD | today | tomorrow
	Tags        []string `json:"tags,omitempty"`
	Parent      string   `json:"parent,omitempty"` // ID or unique prefix
	State       string   `json:"state,omitempty"`  // optional initial state
}

// TaskPatch describes a change to one task. Nil fields are left untouched;
// for Priority, Due and Parent an empty string clears the field.
type TaskPatch struct {
	Description *string   `json:"description,omitempty"`
	Priority    *string   `json:"priority,omitempty"`
	Due         *string   `json:"due,omitempty"`
	Tags        *[]string `json:"tags,omitempty"`
	Parent      *string   `json:"parent,omitempty"`
	State       *string   `json:"state,omitempty"` // pending | in_progress | done
	Note        string    `json:"note,omitempty"`

	// FromState, if set, applies the State change only when the task is
	// currently in that state (used by `scope stop`). Otherwise it is a no-op.
	FromState string `json:"-"`
	// Reopen lets a done task move straight to in_progress (web board, TUI).
	// The CLI `start` leaves it false and reports an error instead.
	Reopen bool `json:"-"`
}

func validState(s string) bool {
	return s == "pending" || s == "in_progress" || s == "done"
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
		return Task{}, fmt.Errorf("invalid state '%s': use pending, in_progress or done", spec.State)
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
		Tags:        tags,
		Priority:    spec.Priority,
		DueDate:     due,
		CreatedAt:   now,
	}
	switch spec.State {
	case "in_progress":
		task.InProgress, task.StartedAt = true, &now
	case "done":
		task.Done, task.CompletedAt = true, &now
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
		switch spec.State {
		case "in_progress":
			events = append(events, newEvent("start", task, ""))
		case "done":
			events = append(events, newEvent("done", task, ""))
		}
		return append(tasks, task), events, nil
	})
	return task, err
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
		return Task{}, fmt.Errorf("invalid state '%s': use pending, in_progress or done", *patch.State)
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
			if t.Priority == "" {
				changes = append(changes, "priority cleared")
			} else {
				changes = append(changes, "priority="+t.Priority)
			}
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
			if len(tags) == 0 {
				changes = append(changes, "tags cleared")
			} else {
				changes = append(changes, "tags="+strings.Join(tags, " "))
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
				if pid == "" {
					changes = append(changes, "parent cleared")
				} else {
					changes = append(changes, "parent="+pid)
				}
			}
		}

		action := ""
		if patch.State != nil && *patch.State != t.State() &&
			(patch.FromState == "" || patch.FromState == t.State()) {
			if action, err = transition(t, *patch.State, patch.Reopen, now); err != nil {
				return nil, nil, err
			}
		}
		addNote(t, note, now)

		var events []Event
		if len(changes) > 0 {
			events = append(events, newEvent("edit", *t, strings.Join(changes, ", ")))
		}
		if action != "" {
			events = append(events, newEvent(action, *t, note))
		} else if note != "" {
			events = append(events, newEvent("note", *t, note))
		}
		result = *t
		return tasks, events, nil
	})
	return result, err
}

// transition moves t to state and returns the activity action name.
func transition(t *Task, state string, reopen bool, now time.Time) (string, error) {
	switch state {
	case "in_progress":
		if t.Done && !reopen {
			return "", fmt.Errorf(LangMap["ErrTaskIsDone"], t.ID)
		}
		t.Done, t.CompletedAt = false, nil
		t.InProgress, t.StartedAt = true, &now
		return "start", nil
	case "done":
		t.Done, t.CompletedAt = true, &now
		t.InProgress = false
		return "done", nil
	default: // pending
		action := "stop"
		if t.Done {
			action = "undo"
		}
		t.Done, t.CompletedAt = false, nil
		t.InProgress, t.StartedAt = false, nil
		return action, nil
	}
}

// opRemove deletes a task that has no subtasks.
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
		return tasks, []Event{newEvent("rm", deleted, "")}, nil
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

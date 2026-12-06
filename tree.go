package main

// treeRow is a task with its nesting depth, in display order.
type treeRow struct {
	Task  Task
	Depth int
}

// orderedTree returns tasks in display order: roots sorted by sortTasks, each
// followed by its children (recursively, also sorted). A task whose parent is
// not in the given set is treated as a root, so filtered lists still show it.
func orderedTree(tasks []Task) []treeRow {
	inSet := make(map[string]bool, len(tasks))
	for _, t := range tasks {
		inSet[t.ID] = true
	}
	children := map[string][]Task{}
	var roots []Task
	for _, t := range tasks {
		if t.ParentID != "" && t.ParentID != t.ID && inSet[t.ParentID] {
			children[t.ParentID] = append(children[t.ParentID], t)
		} else {
			roots = append(roots, t)
		}
	}

	rows := make([]treeRow, 0, len(tasks))
	visited := map[string]bool{}
	var walk func(level []Task, depth int)
	walk = func(level []Task, depth int) {
		for _, t := range sortTasks(level) {
			if visited[t.ID] {
				continue // defensive: a hand-edited cycle must not loop forever
			}
			visited[t.ID] = true
			rows = append(rows, treeRow{Task: t, Depth: depth})
			walk(children[t.ID], depth+1)
		}
	}
	walk(roots, 0)
	// Tasks only reachable through a cycle are still shown, as roots.
	for _, t := range tasks {
		if !visited[t.ID] {
			visited[t.ID] = true
			rows = append(rows, treeRow{Task: t})
		}
	}
	return rows
}

// subtaskProgress counts the direct children of id (cancelled ones excluded)
// and how many of them are done.
func subtaskProgress(all []Task, id string) (done, total int) {
	for _, t := range all {
		if t.ParentID != id || t.State() == StatusCancelled {
			continue
		}
		total++
		if t.State() == StatusDone {
			done++
		}
	}
	return done, total
}

func hasOpenChildren(all []Task, id string) bool {
	for _, t := range all {
		if t.ParentID == id && !t.Closed() {
			return true
		}
	}
	return false
}

// nextTask picks what `actor` should work on: one of its in-progress tasks
// first (to resume), else the highest-ranked task to do. It skips tasks that
// are blocked, waiting for review or closed, tasks assigned to someone else,
// and parents with open subtasks (so it always points at a concrete step).
// Returns nil if nothing is available.
func nextTask(all []Task, actor string) *Task {
	var active, pending []Task
	for _, t := range all {
		if t.Assignee != "" && t.Assignee != actor {
			continue
		}
		if hasOpenChildren(all, t.ID) {
			continue
		}
		switch t.State() {
		case StatusInProgress:
			active = append(active, t)
		case StatusPending:
			pending = append(pending, t)
		}
	}
	if len(active) > 0 {
		return &sortTasks(active)[0]
	}
	if len(pending) > 0 {
		return &sortTasks(pending)[0]
	}
	return nil
}

// createsCycle reports whether making parentID the parent of taskID would
// create a cycle (including a task being its own parent).
func createsCycle(all []Task, taskID, parentID string) bool {
	byID := make(map[string]Task, len(all))
	for _, t := range all {
		byID[t.ID] = t
	}
	seen := map[string]bool{}
	for cur := parentID; cur != ""; cur = byID[cur].ParentID {
		if cur == taskID || seen[cur] {
			return true
		}
		seen[cur] = true
	}
	return false
}

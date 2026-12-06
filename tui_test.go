package main

import (
	"strings"
	"testing"
)

func TestParseKeys(t *testing.T) {
	got := parseKeys([]byte("a\x1b[A\x1b[B\x1bOC\x1b[3~\x1b\r\t\x7fñ\x03\x1b[5~\x1b[Z"))
	want := []string{"rune:a", "up", "down", "right", "delete", "esc", "enter", "tab", "backspace", "rune:ñ", "ctrl-c", "pgup", "backtab"}
	if len(got) != len(want) {
		t.Fatalf("got %d keys %+v, want %d", len(got), got, len(want))
	}
	for i, k := range got {
		name := k.name
		if k.name == "rune" {
			name = "rune:" + string(k.r)
		}
		if name != want[i] {
			t.Errorf("key %d = %s, want %s", i, name, want[i])
		}
	}
	if ks := parseKeys([]byte("\x1b[1;5")); len(ks) != 0 {
		t.Errorf("incomplete escape sequence should be dropped, got %+v", ks)
	}
}

func TestLineEditor(t *testing.T) {
	var e lineEditor
	e.set("hello world")
	e.handle(key{name: "ctrl-w"})
	if e.String() != "hello " {
		t.Errorf("ctrl-w: %q", e.String())
	}
	e.handle(key{name: "home"})
	e.handle(key{name: "rune", r: '¡'})
	e.handle(key{name: "end"})
	e.handle(key{name: "backspace"})
	if e.String() != "¡hello" {
		t.Errorf("edit: %q", e.String())
	}
	e.handle(key{name: "left"})
	e.handle(key{name: "ctrl-u"})
	if e.String() != "o" || e.cur != 0 {
		t.Errorf("ctrl-u: %q cur=%d", e.String(), e.cur)
	}
	e.set(strings.Repeat("x", 50))
	text, cur := e.render(10)
	if runeLen(text) > 10 || cur != 9 {
		t.Errorf("render scroll: %q cur=%d", text, cur)
	}
}

func TestParseQuick(t *testing.T) {
	s := parseQuick("Fix login +auth @backend !HIGH now")
	if s.Description != "Fix login now" || s.Priority != "high" || strings.Join(s.Tags, " ") != "+auth @backend" {
		t.Errorf("got %+v", s)
	}
	if got := tagsFromInput("auth, @ctx +x"); strings.Join(got, " ") != "+auth @ctx +x" {
		t.Errorf("tagsFromInput: %v", got)
	}
}

func typeKeys(m *tuiModel, s string) {
	for _, k := range parseKeys([]byte(s)) {
		m.handleKey(k)
	}
}

func TestTUI_crudFlow(t *testing.T) {
	inTempScope(t)
	t.Setenv("SCOPE_ACTOR", "human")
	m := newTUI(120, 30)

	typeKeys(m, "aWrite docs +docs !high\r")
	tasks, _ := LoadTasks()
	if len(tasks) != 1 || tasks[0].Priority != "high" || tasks[0].Tags[0] != "+docs" || tasks[0].Description != "Write docs" {
		t.Fatalf("add: %+v", tasks)
	}
	parent := tasks[0].ID
	if m.sel != parent {
		t.Errorf("new task should be selected")
	}

	typeKeys(m, "AFirst step\r")          // subtask
	typeKeys(m, " ")                      // start the subtask (selected after add)
	typeKeys(m, "nDecided on markdown\r") // note
	typeKeys(m, "2")                      // priority medium
	typeKeys(m, "x")                      // done (it leaves the list; selection stays nearby)
	tasks, _ = LoadTasks()
	var sub Task
	for _, x := range tasks {
		if x.ParentID == parent {
			sub = x
		}
	}
	if sub.ID == "" || !sub.Done || sub.Priority != "medium" || len(sub.Notes) != 1 {
		t.Fatalf("subtask flow: %+v", sub)
	}

	// Edit the parent: title, due, tags; Esc cancels an edit.
	m.sel = parent
	typeKeys(m, "e\x15Write the docs\r")
	typeKeys(m, "utomorrow\r")
	typeKeys(m, "t\x15docs, @site\r")
	typeKeys(m, "eSHOULD NOT SAVE\x1b")
	tasks, _ = LoadTasks()
	for _, x := range tasks {
		if x.ID == parent {
			if x.Description != "Write the docs" || x.DueDate == nil || strings.Join(x.Tags, " ") != "+docs @site" {
				t.Errorf("parent edits: %+v", x)
			}
		}
	}

	// Deleting a parent with subtasks fails with a visible error; "n" cancels.
	typeKeys(m, "Dy")
	if !m.statusErr || !strings.Contains(m.status, "subtasks") {
		t.Errorf("expected subtask error, got %q", m.status)
	}
	typeKeys(m, "Dn")
	if tasks, _ = LoadTasks(); len(tasks) != 2 {
		t.Errorf("nothing should be deleted, have %d", len(tasks))
	}

	// Live filter narrows rows; Esc clears it.
	typeKeys(m, "/first")
	n := 0
	for _, r := range m.rows {
		if r.header == "" {
			n++
		}
	}
	if n != 0 { // the matching subtask is done and done tasks are collapsed
		t.Errorf("filter rows = %d", n)
	}
	typeKeys(m, "\x1b")
	if m.filter != "" {
		t.Errorf("Esc should clear the filter")
	}

	events, _ := LoadEvents(timeZero(), 0)
	for _, e := range events {
		if e.Actor != "human" {
			t.Errorf("TUI changes must be attributed to human, got %s", e.Actor)
		}
	}
}

func TestTUI_viewFitsTerminal(t *testing.T) {
	inTempScope(t)
	d := sampleDash()
	if err := SaveTasks(d.Tasks); err != nil {
		t.Fatal(err)
	}
	appendEvents(d.Events)
	for _, size := range [][2]int{{160, 45}, {120, 30}, {80, 24}, {50, 12}} {
		m := newTUI(size[0], size[1])
		m.showDone = true
		m.buildRows()
		states := []func(){
			func() {},
			func() { m.detail = true },
			func() { m.detail = false; m.view = "activity" },
			func() { m.view = "help" },
			func() { m.view = "tasks"; typeKeys(m, "a"+strings.Repeat("long input ", 30)) },
		}
		for si, apply := range states {
			apply()
			lines := m.view_()
			if len(lines) != max(size[1], 10) {
				t.Errorf("%v state %d: %d lines", size, si, len(lines))
			}
			for i, l := range lines {
				if runeLen(l) > max(size[0], 40) {
					t.Errorf("%v state %d line %d: width %d: %q", size, si, i, runeLen(l), l)
				}
			}
		}
	}
}

func TestTUI_navigationSkipsHeaders(t *testing.T) {
	inTempScope(t)
	for _, d := range []string{"one", "two"} {
		opAdd(AddSpec{Description: d})
	}
	id, _ := opAdd(AddSpec{Description: "active"})
	opPatch(id.ID, TaskPatch{State: strPtr("in_progress")})
	m := newTUI(100, 20)
	var seen []string
	for i := 0; i < 6; i++ {
		seen = append(seen, m.selected().Description)
		m.move(1)
	}
	if strings.Join(seen, ",") != "active,one,two,two,two,two" {
		t.Errorf("navigation order: %v", seen)
	}
	m.move(-100)
	if m.selected().Description != "active" {
		t.Errorf("page up should land on first task")
	}
}

func TestTUI_statusKeys(t *testing.T) {
	inTempScope(t)
	t.Setenv("SCOPE_ACTOR", "human")
	m := newTUI(120, 30)
	typeKeys(m, "aBlocker task\r")
	blocker := m.sel
	typeKeys(m, "aDependent task\r")
	dep := m.sel
	get := func(id string) Task {
		tasks, _ := LoadTasks()
		for _, x := range tasks {
			if x.ID == id {
				return x
			}
		}
		t.Fatalf("task %s not found", id)
		return Task{}
	}

	// b: chained prompts (blockers, then reason).
	typeKeys(m, "b"+blocker[:5]+"\rwaiting on API\r")
	if d := get(dep); d.State() != StatusBlocked || len(d.BlockedBy) != 1 || d.BlockedBy[0] != blocker || d.BlockedReason != "waiting on API" {
		t.Fatalf("block: %+v (status %q)", d, m.status)
	}
	// b with neither blockers nor a reason is an error.
	m.sel = blocker
	typeKeys(m, "b\r\r")
	if get(blocker).State() == StatusBlocked || !m.statusErr {
		t.Errorf("empty block should fail, status %q", m.status)
	}
	// o: assignee.
	typeKeys(m, "oclaude\r")
	if get(blocker).Assignee != "claude" {
		t.Errorf("assignee not set")
	}
	// R: review, then again back to in progress.
	typeKeys(m, "R")
	if s := get(blocker).State(); s != StatusReview {
		t.Errorf("R: %s", s)
	}
	typeKeys(m, "R")
	if s := get(blocker).State(); s != StatusInProgress {
		t.Errorf("R again: %s", s)
	}
	// E: details through the editor hook.
	m.editDetails = func(task Task) error {
		text := "## Plan\nstep one"
		_, err := opPatch(task.ID, TaskPatch{Details: &text})
		return err
	}
	typeKeys(m, "E")
	if get(blocker).Details == "" {
		t.Errorf("details not saved")
	}
	// X: cancel with a reason; the dependent stays blocked because it has a reason.
	typeKeys(m, "Xnot needed\r")
	if b := get(blocker); b.State() != StatusCancelled || len(b.Notes) == 0 {
		t.Errorf("cancel: %+v", b)
	}
	// b on a blocked task unblocks it.
	m.sel = dep
	typeKeys(m, "b")
	if d := get(dep); d.State() != StatusPending || len(d.BlockedBy) != 0 || d.BlockedReason != "" {
		t.Errorf("unblock: %+v", d)
	}
	for _, size := range [][2]int{{40, 10}, {120, 30}} {
		m.w, m.h = size[0], size[1]
		m.showDone = true
		m.reload()
		if lines := m.view_(); len(lines) != size[1] {
			t.Errorf("%v: %d lines", size, len(lines))
		}
	}
}

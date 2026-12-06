package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

// inTempScope runs the test inside a fresh, initialized scope directory.
func inTempScope(t *testing.T) {
	t.Helper()
	t.Chdir(t.TempDir())
	if err := InitScope(); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateTasks_concurrentWritersLoseNothing(t *testing.T) {
	inTempScope(t)
	const n = 40
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			err := UpdateTasks(func(tasks []Task) ([]Task, []Event, error) {
				task := Task{ID: fmt.Sprintf("%08d", i), Description: "t", CreatedAt: time.Now()}
				return append(tasks, task), []Event{newEvent("add", task, "")}, nil
			})
			if err != nil {
				t.Error(err)
			}
		}(i)
	}
	wg.Wait()
	tasks, err := LoadTasks()
	if err != nil {
		t.Fatal(err)
	}
	if len(tasks) != n {
		t.Errorf("expected %d tasks, got %d", n, len(tasks))
	}
	events, _ := LoadEvents(time.Time{}, 0)
	if len(events) != n {
		t.Errorf("expected %d events, got %d", n, len(events))
	}
	entries, _ := os.ReadDir(DataDir)
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Errorf("leftover temp file %s", e.Name())
		}
	}
}

func TestUpdateTasks_errorWritesNothing(t *testing.T) {
	inTempScope(t)
	err := UpdateTasks(func(tasks []Task) ([]Task, []Event, error) {
		return append(tasks, Task{ID: "x"}), []Event{{Action: "add"}}, fmt.Errorf("boom")
	})
	if err == nil {
		t.Fatal("expected error")
	}
	tasks, _ := LoadTasks()
	events, _ := LoadEvents(time.Time{}, 0)
	if len(tasks) != 0 || len(events) != 0 {
		t.Errorf("nothing should be written on error, got %d tasks, %d events", len(tasks), len(events))
	}
}

func TestNextTask_prefersInProgressThenLeaves(t *testing.T) {
	now := time.Now()
	parent := Task{ID: "p", Priority: "high", CreatedAt: now}
	child := Task{ID: "c", ParentID: "p", Priority: "low", CreatedAt: now}
	other := Task{ID: "o", Priority: "medium", CreatedAt: now}

	if got := nextTask([]Task{parent, child, other}, "claude"); got == nil || got.ID != "o" {
		t.Errorf("parent with open children must be skipped; want o, got %+v", got)
	}
	child.InProgress = true
	if got := nextTask([]Task{parent, child, other}, "claude"); got == nil || got.ID != "c" {
		t.Errorf("in-progress task should come first; want c, got %+v", got)
	}
	child.Done, child.InProgress = true, false
	if got := nextTask([]Task{parent, child, other}, "claude"); got == nil || got.ID != "p" {
		t.Errorf("parent becomes eligible once children are done; want p, got %+v", got)
	}
	if got := nextTask([]Task{{ID: "d", Done: true}}, "claude"); got != nil {
		t.Errorf("expected nil when all done, got %+v", got)
	}
}

func TestCreatesCycle(t *testing.T) {
	tasks := []Task{{ID: "a"}, {ID: "b", ParentID: "a"}, {ID: "c", ParentID: "b"}}
	if !createsCycle(tasks, "a", "c") {
		t.Error("a under c (its grandchild) is a cycle")
	}
	if !createsCycle(tasks, "a", "a") {
		t.Error("self-parent is a cycle")
	}
	if createsCycle(tasks, "c", "a") {
		t.Error("c under a is fine")
	}
}

func TestOrderedTree(t *testing.T) {
	now := time.Now()
	tasks := []Task{
		{ID: "child", ParentID: "root", CreatedAt: now},
		{ID: "root", Priority: "low", CreatedAt: now},
		{ID: "top", Priority: "high", CreatedAt: now},
		{ID: "orphan", ParentID: "missing", CreatedAt: now},
		{ID: "loop1", ParentID: "loop2", CreatedAt: now},
		{ID: "loop2", ParentID: "loop1", CreatedAt: now},
	}
	rows := orderedTree(tasks)
	if len(rows) != len(tasks) {
		t.Fatalf("every task must appear exactly once, got %d rows", len(rows))
	}
	pos := map[string]int{}
	for i, r := range rows {
		pos[r.Task.ID] = i
		if r.Task.ID == "child" && r.Depth != 1 {
			t.Errorf("child depth = %d, want 1", r.Depth)
		}
	}
	if pos["top"] > pos["root"] || pos["child"] != pos["root"]+1 {
		t.Errorf("unexpected order: %v", pos)
	}
}

func TestParseSince(t *testing.T) {
	now := time.Date(2026, 12, 5, 12, 0, 0, 0, time.Local)
	cases := map[string]time.Time{
		"2h":         now.Add(-2 * time.Hour),
		"30m":        now.Add(-30 * time.Minute),
		"3d":         now.AddDate(0, 0, -3),
		"2026-12-01": time.Date(2026, 12, 1, 0, 0, 0, 0, time.Local),
	}
	for in, want := range cases {
		got, err := parseSince(in, now)
		if err != nil || !got.Equal(want) {
			t.Errorf("parseSince(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	if _, err := parseSince("yesterday-ish", now); err == nil {
		t.Error("expected error for garbage input")
	}
}

func TestLoadEvents_filtersAndSkipsBadLines(t *testing.T) {
	inTempScope(t)
	base := time.Now().Add(-time.Hour)
	var evs []Event
	for i := 0; i < 5; i++ {
		evs = append(evs, Event{Time: base.Add(time.Duration(i) * 10 * time.Minute), Action: "add", TaskID: fmt.Sprint(i)})
	}
	if err := appendEvents(evs); err != nil {
		t.Fatal(err)
	}
	f, _ := os.OpenFile(EventsFile, os.O_APPEND|os.O_WRONLY, 0644)
	f.WriteString("not json\n")
	f.Close()

	all, _ := LoadEvents(time.Time{}, 0)
	if len(all) != 5 {
		t.Errorf("want 5 events, got %d", len(all))
	}
	last2, _ := LoadEvents(time.Time{}, 2)
	if len(last2) != 2 || last2[1].TaskID != "4" {
		t.Errorf("limit should keep the newest events, got %+v", last2)
	}
	recent, _ := LoadEvents(base.Add(25*time.Minute), 0)
	if len(recent) != 2 {
		t.Errorf("since filter: want 2, got %d", len(recent))
	}
}

func TestCurrentActor(t *testing.T) {
	t.Setenv("SCOPE_ACTOR", "")
	t.Setenv("CLAUDECODE", "1")
	if a := currentActor(); a != "claude" {
		t.Errorf("inside Claude Code want claude, got %s", a)
	}
	t.Setenv("CLAUDECODE", "")
	if a := currentActor(); a != "human" {
		t.Errorf("want human, got %s", a)
	}
	t.Setenv("SCOPE_ACTOR", "ci-bot")
	if a := currentActor(); a != "ci-bot" {
		t.Errorf("SCOPE_ACTOR should win, got %s", a)
	}
}

func sampleDash() dashData {
	now := time.Now()
	started := now.Add(-12 * time.Minute)
	done := now.Add(-5 * time.Minute)
	tasks := []Task{
		{ID: "aaaaaaaa", Description: strings.Repeat("very long description ", 10), Priority: "high", CreatedAt: now},
		{ID: "bbbbbbbb", Description: "Subtask in progress", ParentID: "aaaaaaaa", InProgress: true, StartedAt: &started,
			Notes: []Note{{Text: strings.Repeat("a long note ", 20), Actor: "claude", CreatedAt: now}}, CreatedAt: now},
		{ID: "cccccccc", Description: "Finished", Done: true, CompletedAt: &done, CreatedAt: now},
	}
	for i := 0; i < 30; i++ {
		tasks = append(tasks, Task{ID: fmt.Sprintf("d%07d", i), Description: "filler task", CreatedAt: now})
	}
	var events []Event
	for i := 0; i < 20; i++ {
		events = append(events, Event{Time: now, Actor: "claude", Action: "add", TaskID: "x", Task: "something", Detail: strings.Repeat("detail ", 30)})
	}
	return dashData{Project: "demo", Tasks: tasks, Events: events, Now: now}
}

func TestRenderDashboard_fitsTerminal(t *testing.T) {
	// Tests run without a TTY, so termenv emits no ANSI codes and rune counts
	// equal visible widths.
	d := sampleDash()
	for _, size := range [][2]int{{120, 40}, {80, 24}, {40, 12}, {30, 8}} {
		w, h := size[0], size[1]
		lines := renderDashboard(d, w, h)
		if len(lines) != h {
			t.Errorf("%dx%d: got %d lines, want exactly %d", w, h, len(lines), h)
		}
		for i, l := range lines {
			if runeLen(l) > w {
				t.Errorf("%dx%d: line %d is %d wide: %q", w, h, i, runeLen(l), l)
			}
		}
	}
	out := strings.Join(renderDashboard(d, 120, 40), "\n")
	for _, want := range []string{"IN PROGRESS", "Subtask in progress", "PLAN", "RECENTLY DONE", "ACTIVITY", "more open tasks"} {
		if !strings.Contains(out, want) {
			t.Errorf("dashboard missing %q", want)
		}
	}
}

func TestStatuslineText(t *testing.T) {
	now := time.Now()
	tasks := []Task{
		{ID: "a", Description: "Write the parser", InProgress: true, CreatedAt: now},
		{ID: "b", Description: "Ship", Done: true, CreatedAt: now},
	}
	got := statuslineText(tasks, now, false)
	if got != "scope 1/2 ▶ Write the parser" {
		t.Errorf("got %q", got)
	}
	tasks[0].InProgress = false
	if got := statuslineText(tasks, now, false); got != "scope 1/2 next: Write the parser" {
		t.Errorf("got %q", got)
	}
	tasks[0].Done = true
	if got := statuslineText(tasks, now, false); got != "scope 2/2 ✓ all done" {
		t.Errorf("got %q", got)
	}
}

func TestDashboardMux_rejectsForeignHost(t *testing.T) {
	inTempScope(t)
	h := dashboardMux(serverConfig{LoopbackOnly: true, Token: "t"})
	for host, want := range map[string]int{
		"127.0.0.1:7420":   http.StatusOK,
		"localhost:7420":   http.StatusOK,
		"[::1]:7420":       http.StatusOK,
		"evil.example.com": http.StatusForbidden,
	} {
		req := httptest.NewRequest("GET", "/api/state", nil)
		req.Host = host
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != want {
			t.Errorf("Host %s: got %d, want %d", host, rec.Code, want)
		}
	}
}

func apiDo(t *testing.T, h http.Handler, method, path, body string, hdr map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Host = "127.0.0.1:7420"
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	for k, v := range hdr {
		req.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestWriteAPI_guards(t *testing.T) {
	inTempScope(t)
	h := dashboardMux(serverConfig{LoopbackOnly: true, Token: "secret"})
	ok := map[string]string{"X-Scope-Token": "secret"}

	if rec := apiDo(t, h, "POST", "/api/tasks", `{"description":"x"}`, nil); rec.Code != http.StatusForbidden {
		t.Errorf("no token: got %d", rec.Code)
	}
	if rec := apiDo(t, h, "POST", "/api/tasks", `{"description":"x"}`, map[string]string{"X-Scope-Token": "nope"}); rec.Code != http.StatusForbidden {
		t.Errorf("bad token: got %d", rec.Code)
	}
	cross := map[string]string{"X-Scope-Token": "secret", "Origin": "http://evil.example.com"}
	if rec := apiDo(t, h, "POST", "/api/tasks", `{"description":"x"}`, cross); rec.Code != http.StatusForbidden {
		t.Errorf("cross origin: got %d", rec.Code)
	}
	req := httptest.NewRequest("POST", "/api/tasks", strings.NewReader(`{"description":"x"}`))
	req.Host = "127.0.0.1:7420"
	req.Header.Set("X-Scope-Token", "secret")
	req.Header.Set("Content-Type", "text/plain")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnsupportedMediaType {
		t.Errorf("text/plain body: got %d", rec.Code)
	}
	if rec := apiDo(t, h, "POST", "/api/tasks", `{"description":"x","evil":1}`, ok); rec.Code != http.StatusBadRequest {
		t.Errorf("unknown field: got %d", rec.Code)
	}
	ro := dashboardMux(serverConfig{LoopbackOnly: true, ReadOnly: true, Token: "secret"})
	if rec := apiDo(t, ro, "POST", "/api/tasks", `{"description":"x"}`, ok); rec.Code != http.StatusForbidden {
		t.Errorf("read-only: got %d", rec.Code)
	}
	if tasks, _ := LoadTasks(); len(tasks) != 0 {
		t.Errorf("refused requests must not write, found %d tasks", len(tasks))
	}
	page := apiDo(t, h, "GET", "/", "", nil).Body.String()
	if !strings.Contains(page, "secret") || strings.Contains(page, "__SCOPE_TOKEN__") {
		t.Error("page must embed the token")
	}
}

func TestWriteAPI_boardFlow(t *testing.T) {
	inTempScope(t)
	t.Setenv("SCOPE_ACTOR", "human")
	h := dashboardMux(serverConfig{LoopbackOnly: true, Token: "k"})
	ok := map[string]string{"X-Scope-Token": "k"}

	rec := apiDo(t, h, "POST", "/api/tasks", `{"description":"Card","priority":"high","tags":["+ui"]}`, ok)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: %d %s", rec.Code, rec.Body)
	}
	var created Task
	json.Unmarshal(rec.Body.Bytes(), &created)

	steps := []struct {
		body  string
		check func(Task) bool
	}{
		{`{"state":"done"}`, func(x Task) bool { return x.Done }},
		{`{"state":"in_progress"}`, func(x Task) bool { return x.InProgress && !x.Done }}, // reopen from done
		{`{"priority":"","tags":[],"due":"2026-12-24","note":"moved by hand"}`, func(x Task) bool {
			return x.Priority == "" && len(x.Tags) == 0 && x.DueDate != nil && len(x.Notes) == 1
		}},
		{`{"state":"pending"}`, func(x Task) bool { return !x.InProgress && !x.Done }},
	}
	for _, st := range steps {
		rec := apiDo(t, h, "PATCH", "/api/tasks/"+created.ID, st.body, ok)
		var got Task
		json.Unmarshal(rec.Body.Bytes(), &got)
		if rec.Code != http.StatusOK || !st.check(got) {
			t.Errorf("PATCH %s: %d %s", st.body, rec.Code, rec.Body)
		}
	}
	if rec := apiDo(t, h, "PATCH", "/api/tasks/"+created.ID, `{"priority":"urgent"}`, ok); rec.Code != http.StatusBadRequest {
		t.Errorf("bad priority: got %d", rec.Code)
	}
	if rec := apiDo(t, h, "PATCH", "/api/tasks/zzzz", `{"state":"done"}`, ok); rec.Code != http.StatusNotFound {
		t.Errorf("unknown id: got %d", rec.Code)
	}
	if rec := apiDo(t, h, "DELETE", "/api/tasks/"+created.ID, "", ok); rec.Code != http.StatusOK {
		t.Errorf("delete: %d %s", rec.Code, rec.Body)
	}
	events, _ := LoadEvents(time.Time{}, 0)
	var actions []string
	for _, e := range events {
		actions = append(actions, e.Action)
		if e.Actor != "human" {
			t.Errorf("board changes must be attributed to human, got %s", e.Actor)
		}
	}
	if got := strings.Join(actions, ","); got != "add,done,start,edit,note,stop,rm" {
		t.Errorf("activity = %s", got)
	}
}

func timeZero() time.Time { return time.Time{} }

func mustAdd(t *testing.T, spec AddSpec) Task {
	t.Helper()
	task, err := opAdd(spec)
	if err != nil {
		t.Fatalf("add %q: %v", spec.Description, err)
	}
	return task
}

func mustGet(t *testing.T, id string) Task {
	t.Helper()
	tasks, err := LoadTasks()
	if err != nil {
		t.Fatal(err)
	}
	for _, x := range tasks {
		if x.ID == id {
			return x
		}
	}
	t.Fatalf("task %s not found", id)
	return Task{}
}

func TestLoadTasks_migratesLegacyBooleans(t *testing.T) {
	inTempScope(t)
	legacy := `[{"id":"aaaaaaaa","description":"a","done":true,"tags":[],"created_at":"2025-01-01T00:00:00Z","completed_at":"0001-01-01T00:00:00Z"},
{"id":"bbbbbbbb","description":"b","done":false,"in_progress":true,"tags":[],"created_at":"2025-01-01T00:00:00Z"},
{"id":"cccccccc","description":"c","done":false,"tags":[],"created_at":"2025-01-01T00:00:00Z"}]`
	if err := os.WriteFile(DataFile, []byte(legacy), 0644); err != nil {
		t.Fatal(err)
	}
	tasks, err := LoadTasks()
	if err != nil {
		t.Fatal(err)
	}
	got := []string{tasks[0].Status, tasks[1].Status, tasks[2].Status}
	if strings.Join(got, ",") != "done,in_progress,pending" || tasks[0].CompletedAt != nil {
		t.Errorf("migration: %v completed=%v", got, tasks[0].CompletedAt)
	}
	// Saving keeps the legacy booleans in sync for older readers.
	if err := UpdateTasks(func(ts []Task) ([]Task, []Event, error) {
		ts[2].Status = StatusReview
		return ts, nil, nil
	}); err != nil {
		t.Fatal(err)
	}
	if c := mustGet(t, "cccccccc"); c.Done || c.InProgress || c.State() != StatusReview {
		t.Errorf("after save: %+v", c)
	}
}

func TestStatusTransitions(t *testing.T) {
	inTempScope(t)
	t.Setenv("SCOPE_ACTOR", "claude")
	a := mustAdd(t, AddSpec{Description: "a"})
	st := func(s string) TaskPatch { return TaskPatch{State: &s} }

	for _, step := range []struct{ to, action string }{
		{StatusInProgress, "start"}, {StatusReview, "review"}, {StatusDone, "done"},
	} {
		if _, err := opPatch(a.ID, st(step.to)); err != nil {
			t.Fatalf("%s: %v", step.to, err)
		}
		events, _ := LoadEvents(timeZero(), 0)
		if last := events[len(events)-1]; last.Action != step.action {
			t.Errorf("-> %s: action %q, want %q", step.to, last.Action, step.action)
		}
	}
	got := mustGet(t, a.ID)
	if got.CompletedAt == nil || !got.Done {
		t.Errorf("done: %+v", got)
	}
	// A closed task can't be started without reopening (CLI semantics)...
	if _, err := opPatch(a.ID, st(StatusInProgress)); err == nil || !strings.Contains(err.Error(), "undo") {
		t.Errorf("start on done task: %v", err)
	}
	// ...but boards may reopen it directly.
	p := st(StatusInProgress)
	p.Reopen = true
	if got, err := opPatch(a.ID, p); err != nil || got.CompletedAt != nil || got.State() != StatusInProgress {
		t.Errorf("reopen: %+v %v", got, err)
	}
	if _, err := opPatch(a.ID, st("archived")); err == nil {
		t.Errorf("unknown status must be rejected")
	}
	if got, _ := opPatch(a.ID, TaskPatch{State: &[]string{StatusCancelled}[0], Note: "dropped"}); got.State() != StatusCancelled || got.CompletedAt == nil || got.LastNote().Text != "dropped" {
		t.Errorf("cancel: %+v", got)
	}
	s := computeStats([]Task{mustGet(t, a.ID), {Status: StatusDone}, {Status: StatusPending}}, time.Now())
	if s.Cancelled != 1 || s.Done != 1 || s.Pending != 1 || s.ProgressPct != 50 {
		t.Errorf("stats exclude cancelled from progress: %+v", s)
	}
}

func TestBlockers(t *testing.T) {
	inTempScope(t)
	t.Setenv("SCOPE_ACTOR", "claude")
	api := mustAdd(t, AddSpec{Description: "api"})
	ui := mustAdd(t, AddSpec{Description: "ui", BlockedBy: []string{api.ID[:5]}})
	if ui.State() != StatusBlocked || len(ui.BlockedBy) != 1 || ui.BlockedBy[0] != api.ID {
		t.Fatalf("add with blocked_by: %+v", ui)
	}
	// Cycles and self-blocks are rejected.
	if _, err := opPatch(api.ID, TaskPatch{BlockedBy: &[]string{ui.ID}}); err == nil {
		t.Errorf("cycle api<->ui must be rejected")
	}
	if _, err := opPatch(api.ID, TaskPatch{BlockedBy: &[]string{api.ID}}); err == nil {
		t.Errorf("self block must be rejected")
	}
	// A reason alone blocks; closed tasks can't be blockers.
	ops := mustAdd(t, AddSpec{Description: "ops key", BlockedReason: "waiting on ops"})
	done := mustAdd(t, AddSpec{Description: "old", State: StatusDone})
	if ops.State() != StatusBlocked {
		t.Errorf("reason should block: %s", ops.State())
	}
	if _, err := opPatch(ops.ID, TaskPatch{BlockedBy: &[]string{done.ID}}); err == nil {
		t.Errorf("closed blocker must be rejected")
	}

	// Closing the blocker releases the dependent, with an unblock event.
	if _, err := opPatch(api.ID, TaskPatch{State: &[]string{StatusDone}[0]}); err != nil {
		t.Fatal(err)
	}
	if got := mustGet(t, ui.ID); got.State() != StatusPending || len(got.BlockedBy) != 0 {
		t.Errorf("auto-unblock: %+v", got)
	}
	events, _ := LoadEvents(timeZero(), 0)
	if last := events[len(events)-1]; last.Action != "unblock" || last.TaskID != ui.ID {
		t.Errorf("unblock event: %+v", last)
	}

	// With a reason it stays blocked until the reason is cleared.
	b := mustAdd(t, AddSpec{Description: "b"})
	c := mustAdd(t, AddSpec{Description: "c", BlockedBy: []string{b.ID}, BlockedReason: "also needs review"})
	opPatch(b.ID, TaskPatch{State: &[]string{StatusCancelled}[0]})
	if mustGet(t, c.ID).State() != StatusBlocked {
		t.Errorf("a task with a reason must stay blocked")
	}
	if got, _ := opPatch(c.ID, TaskPatch{BlockedReason: &[]string{""}[0]}); got.State() != StatusPending {
		t.Errorf("clearing the reason should release it: %s", got.State())
	}

	// Leaving blocked clears the blockers; blocking fields need status blocked.
	d := mustAdd(t, AddSpec{Description: "d", BlockedReason: "x"})
	if _, err := opPatch(d.ID, TaskPatch{State: &[]string{StatusInProgress}[0]}); err == nil || !strings.Contains(err.Error(), "blocked (x)") {
		t.Errorf("CLI start on a blocked task must fail with the reason: %v", err)
	}
	if got, _ := opPatch(d.ID, TaskPatch{State: &[]string{StatusInProgress}[0], Reopen: true}); got.BlockedReason != "" || got.State() != StatusInProgress {
		t.Errorf("leaving blocked: %+v", got)
	}
	if _, err := opPatch(d.ID, TaskPatch{State: &[]string{StatusDone}[0], BlockedReason: &[]string{"y"}[0]}); err == nil {
		t.Errorf("blocked_reason with status done must be rejected")
	}

	// Removing a blocker drops it from blocked_by everywhere.
	e := mustAdd(t, AddSpec{Description: "e"})
	f := mustAdd(t, AddSpec{Description: "f", BlockedBy: []string{e.ID}, BlockedReason: "keep"})
	if _, err := opRemove(e.ID); err != nil {
		t.Fatal(err)
	}
	if got := mustGet(t, f.ID); len(got.BlockedBy) != 0 || got.State() != StatusBlocked {
		t.Errorf("remove blocker: %+v", got)
	}
}

func TestNextTask_respectsStatusAndAssignee(t *testing.T) {
	now := time.Now()
	tasks := []Task{
		{ID: "blocked1", Status: StatusBlocked, Priority: "high", CreatedAt: now},
		{ID: "review01", Status: StatusReview, Priority: "high", CreatedAt: now},
		{ID: "human001", Status: StatusPending, Priority: "high", Assignee: "human", CreatedAt: now},
		{ID: "cancel01", Status: StatusCancelled, Priority: "high", CreatedAt: now},
		{ID: "mine0001", Status: StatusPending, Priority: "low", Assignee: "claude", CreatedAt: now},
		{ID: "anyone01", Status: StatusPending, Priority: "medium", CreatedAt: now},
	}
	if n := nextTask(tasks, "claude"); n == nil || n.ID != "anyone01" {
		t.Errorf("claude next = %v", n)
	}
	if n := nextTask(tasks, "human"); n == nil || n.ID != "human001" {
		t.Errorf("human next = %v", n)
	}
	tasks[4].Status = StatusInProgress
	if n := nextTask(tasks, "claude"); n == nil || n.ID != "mine0001" {
		t.Errorf("in-progress first = %v", n)
	}
}

func TestStatuslineText_needsHuman(t *testing.T) {
	now := time.Now()
	tasks := []Task{
		{ID: "a", Description: "a", Status: StatusReview, CreatedAt: now},
		{ID: "b", Description: "b", Status: StatusBlocked, CreatedAt: now},
		{ID: "c", Description: "c", Status: StatusDone, CreatedAt: now},
		{ID: "d", Description: "d", Status: StatusCancelled, CreatedAt: now},
	}
	got := statuslineText(tasks, now, false)
	for _, want := range []string{"1/3", "1 to review", "1 blocked"} {
		if !strings.Contains(got, want) {
			t.Errorf("statusline %q missing %q", got, want)
		}
	}
}

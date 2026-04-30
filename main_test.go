package main

import (
	"testing"
	"time"
)

// --- extractFlag ---

func TestExtractFlag_present(t *testing.T) {
	val, rest := extractFlag([]string{"add", "-p", "high", "+tag"}, "-p")
	if val != "high" {
		t.Fatalf("expected 'high', got %q", val)
	}
	if len(rest) != 2 || rest[0] != "add" || rest[1] != "+tag" {
		t.Fatalf("unexpected rest: %v", rest)
	}
}

func TestExtractFlag_missing(t *testing.T) {
	args := []string{"add", "description"}
	val, rest := extractFlag(args, "-p")
	if val != "" {
		t.Fatalf("expected empty, got %q", val)
	}
	if len(rest) != 2 {
		t.Fatalf("args should be unchanged, got %v", rest)
	}
}

func TestExtractFlag_atEnd_noValue(t *testing.T) {
	// -p at the end with no following value — should not extract
	args := []string{"add", "-p"}
	val, rest := extractFlag(args, "-p")
	if val != "" {
		t.Fatalf("expected empty, got %q", val)
	}
	_ = rest
}

// --- extractBoolFlag ---

func TestExtractBoolFlag_present(t *testing.T) {
	found, rest := extractBoolFlag([]string{"list", "--json", "+tag"}, "--json")
	if !found {
		t.Fatal("expected true")
	}
	if len(rest) != 2 || rest[0] != "list" || rest[1] != "+tag" {
		t.Fatalf("unexpected rest: %v", rest)
	}
}

func TestExtractBoolFlag_missing(t *testing.T) {
	found, rest := extractBoolFlag([]string{"list", "+tag"}, "--json")
	if found {
		t.Fatal("expected false")
	}
	if len(rest) != 2 {
		t.Fatalf("args should be unchanged, got %v", rest)
	}
}

func TestExtractBoolFlag_duplicate(t *testing.T) {
	found, rest := extractBoolFlag([]string{"--json", "list", "--json"}, "--json")
	if !found {
		t.Fatal("expected true")
	}
	if len(rest) != 1 || rest[0] != "list" {
		t.Fatalf("both occurrences should be removed, got %v", rest)
	}
}

// --- parseDueDate ---

func TestParseDueDate_isoFormat(t *testing.T) {
	d, err := parseDueDate("2026-05-10")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if d.Year() != 2026 || d.Month() != 5 || d.Day() != 10 {
		t.Fatalf("unexpected date: %v", d)
	}
}

func TestParseDueDate_today(t *testing.T) {
	d, err := parseDueDate("today")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	now := time.Now()
	if d.Year() != now.Year() || d.Month() != now.Month() || d.Day() != now.Day() {
		t.Fatalf("expected today, got %v", d)
	}
}

func TestParseDueDate_tomorrow(t *testing.T) {
	d, err := parseDueDate("tomorrow")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	tomorrow := time.Now().AddDate(0, 0, 1)
	if d.Day() != tomorrow.Day() {
		t.Fatalf("expected tomorrow (%d), got %d", tomorrow.Day(), d.Day())
	}
}

func TestParseDueDate_invalid(t *testing.T) {
	_, err := parseDueDate("not-a-date")
	if err == nil {
		t.Fatal("expected error for invalid date")
	}
}

// --- findTaskIndex ---

func TestFindTaskIndex_exact(t *testing.T) {
	tasks := []Task{
		{ID: "aabbccdd"},
		{ID: "11223344"},
	}
	idx, err := findTaskIndex(tasks, "aabbccdd")
	if err != nil || idx != 0 {
		t.Fatalf("expected idx=0, got idx=%d err=%v", idx, err)
	}
}

func TestFindTaskIndex_prefix(t *testing.T) {
	tasks := []Task{
		{ID: "aabbccdd"},
		{ID: "11223344"},
	}
	idx, err := findTaskIndex(tasks, "aab")
	if err != nil || idx != 0 {
		t.Fatalf("expected idx=0, got idx=%d err=%v", idx, err)
	}
}

func TestFindTaskIndex_notFound(t *testing.T) {
	tasks := []Task{{ID: "aabbccdd"}}
	_, err := findTaskIndex(tasks, "zzzz")
	if err == nil {
		t.Fatal("expected error for missing ID")
	}
}

func TestFindTaskIndex_ambiguous(t *testing.T) {
	tasks := []Task{
		{ID: "aabb1111"},
		{ID: "aabb2222"},
	}
	_, err := findTaskIndex(tasks, "aabb")
	if err == nil {
		t.Fatal("expected ambiguous error")
	}
}

// --- sortTasks ---

func TestSortTasks_priorityOrder(t *testing.T) {
	tasks := []Task{
		{ID: "1", Priority: "low"},
		{ID: "2", Priority: "high"},
		{ID: "3", Priority: "medium"},
		{ID: "4", Priority: ""},
	}
	sorted := sortTasks(tasks)
	expected := []string{"2", "3", "1", "4"}
	for i, id := range expected {
		if sorted[i].ID != id {
			t.Fatalf("position %d: expected ID %q, got %q", i, id, sorted[i].ID)
		}
	}
}

func TestSortTasks_dueDateBreaksTie(t *testing.T) {
	sooner := time.Now().Add(24 * time.Hour)
	later := time.Now().Add(72 * time.Hour)
	tasks := []Task{
		{ID: "later", Priority: "high", DueDate: &later},
		{ID: "sooner", Priority: "high", DueDate: &sooner},
	}
	sorted := sortTasks(tasks)
	if sorted[0].ID != "sooner" {
		t.Fatalf("expected sooner due date first, got %q", sorted[0].ID)
	}
}

func TestSortTasks_nilDueDateLast(t *testing.T) {
	due := time.Now().Add(48 * time.Hour)
	tasks := []Task{
		{ID: "no-due", Priority: "high"},
		{ID: "has-due", Priority: "high", DueDate: &due},
	}
	sorted := sortTasks(tasks)
	if sorted[0].ID != "has-due" {
		t.Fatalf("task with due date should come first, got %q", sorted[0].ID)
	}
}

// --- isValidPriority ---

func TestIsValidPriority(t *testing.T) {
	valid := []string{"high", "medium", "low"}
	for _, p := range valid {
		if !isValidPriority(p) {
			t.Errorf("expected %q to be valid", p)
		}
	}
	invalid := []string{"", "urgent", "HIGH", "med"}
	for _, p := range invalid {
		if isValidPriority(p) {
			t.Errorf("expected %q to be invalid", p)
		}
	}
}

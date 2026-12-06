package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSkillFileInRepoMatchesEmbedded(t *testing.T) {
	data, err := os.ReadFile(".claude/commands/scope.md")
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != agentSkill {
		t.Errorf(".claude/commands/scope.md differs from agent/skill.md; copy it over")
	}
	if !strings.Contains(agentGuide, "scope block") || !strings.Contains(agentSkill, "scope guide") {
		t.Errorf("guide/skill look incomplete")
	}
}

func TestVersionLessAndChanges(t *testing.T) {
	cases := []struct {
		a, b string
		less bool
	}{{"4.1.0", "4.2.0", true}, {"4.10.0", "4.9.1", false}, {"v4.2", "4.2.0", false}, {"dev", "4.2.0", true}}
	for _, c := range cases {
		if versionLess(c.a, c.b) != c.less {
			t.Errorf("versionLess(%s, %s) != %v", c.a, c.b, c.less)
		}
	}
	if n := agentChanges("4.1.0", "4.2.0"); len(n) == 0 {
		t.Errorf("4.1.0 -> 4.2.0 should have notes")
	}
	if n := agentChanges("4.2.0", "4.2.0"); n != nil {
		t.Errorf("same version: %v", n)
	}
	if n := agentChanges("", "4.2.0"); len(n) == 0 {
		t.Errorf("unknown previous version should show the latest notes")
	}
	if n := agentChanges("4.2.0", "4.2.1"); len(n) != 0 {
		t.Errorf("no entry for 4.2.1: %v", n)
	}
}

func TestAgentBriefing(t *testing.T) {
	now := time.Now()
	tasks := []Task{
		{ID: "aaaa0001", Description: "Doing it", Status: StatusInProgress, Assignee: "claude", Notes: []Note{{Text: "halfway"}}, CreatedAt: now},
		{ID: "aaaa0002", Description: "Check me", Status: StatusReview, CreatedAt: now},
		{ID: "aaaa0003", Description: "Stuck", Status: StatusBlocked, BlockedReason: "need key", BlockedBy: []string{"aaaa0004"}, CreatedAt: now},
		{ID: "aaaa0004", Description: "Prereq", Status: StatusPending, Priority: "high", CreatedAt: now},
		{ID: "aaaa0005", Description: "Human thing", Status: StatusPending, Assignee: "human", CreatedAt: now},
	}
	got := agentBriefing(tasks, "claude", now)
	for _, want := range []string{"1 in progress · 1 to review · 1 blocked · 2 to do", "aaaa0001 Doing it (→ claude) — last note: halfway",
		"Waiting for human review", "aaaa0003 Stuck — need key; waits on aaaa0004", "next task (`scope next`): aaaa0001", "1 for human", "scope guide"} {
		if !strings.Contains(got, want) {
			t.Errorf("briefing missing %q:\n%s", want, got)
		}
	}
	if got := agentBriefing(nil, "claude", now); !strings.Contains(got, "No tasks yet") {
		t.Errorf("empty briefing: %s", got)
	}
}

func TestHookContext_cursorsAndUpgradeNotice(t *testing.T) {
	inTempScope(t)
	old := version
	version = "4.2.0"
	defer func() { version = old }()
	now := time.Now()
	in := hookInput{SessionID: "s1"}

	t.Setenv("SCOPE_ACTOR", "claude")
	a := mustAdd(t, AddSpec{Description: "agent task"})

	// First contact: briefing and the 4.2.0 notes, but no old history.
	out := hookContext("session", in, now)
	if !strings.Contains(out, "[scope 4.2.0]") || !strings.Contains(out, "what agents should know") || strings.Contains(out, "Changes by others") {
		t.Fatalf("first session output:\n%s", out)
	}
	// Nothing new: the prompt hook stays silent (no context cost).
	if out := hookContext("prompt", in, now); out != "" {
		t.Errorf("prompt with no changes should be empty, got %q", out)
	}
	// The human changes something; the agent's own changes are not reported.
	t.Setenv("SCOPE_ACTOR", "human")
	opPatch(a.ID, TaskPatch{Note: "use the v2 endpoint"})
	t.Setenv("SCOPE_ACTOR", "claude")
	opPatch(a.ID, TaskPatch{Note: "ok"})
	out = hookContext("prompt", in, now)
	if !strings.Contains(out, "human note "+a.ID) || !strings.Contains(out, "use the v2 endpoint") || strings.Contains(out, "claude note") {
		t.Errorf("prompt output:\n%s", out)
	}
	if out := hookContext("prompt", in, now); out != "" {
		t.Errorf("already reported, got %q", out)
	}
	// A second session that never ran sees changes since the project cursor.
	t.Setenv("SCOPE_ACTOR", "human")
	if _, err := opPatch(a.ID, TaskPatch{State: &[]string{StatusCancelled}[0]}); err != nil {
		t.Fatal(err)
	}
	t.Setenv("SCOPE_ACTOR", "claude")
	out = hookContext("prompt", hookInput{SessionID: "s2"}, now)
	if !strings.Contains(out, "human cancel") {
		t.Errorf("new session should see the cancel:\n%s", out)
	}
	// Upgrade notice appears once.
	// ...and s1 still gets it on its next prompt (its own cursor is older).
	if out := hookContext("prompt", in, now); !strings.Contains(out, "human cancel") {
		t.Errorf("s1 should also see the cancel:\n%s", out)
	}
	version = "4.3.0"
	agentChangelog = append([]struct {
		Version string
		Notes   []string
	}{{"4.3.0", []string{"new thing"}}}, agentChangelog...)
	defer func() { agentChangelog = agentChangelog[1:] }()
	out = hookContext("prompt", in, now)
	if !strings.Contains(out, "upgraded (4.2.0 → 4.3.0)") || !strings.Contains(out, "new thing") || strings.Contains(out, "Statuses are now") {
		t.Errorf("upgrade notice:\n%s", out)
	}
	if out := hookContext("prompt", in, now); out != "" {
		t.Errorf("notice must show once, got %q", out)
	}
}

func TestInstallClaude(t *testing.T) {
	dir := t.TempDir()
	settings := filepath.Join(dir, "settings.json")
	orig := `{"model": "opus", "hooks": {"PreToolUse": [{"matcher": "Bash", "hooks": [{"type": "command", "command": "echo hi"}]}]}, "theme": "dark"}`
	os.WriteFile(settings, []byte(orig), 0600)

	rep, err := installClaude(dir, true, true)
	if err != nil || len(rep.Changes) != 4 {
		t.Fatalf("dry run: %+v %v", rep, err)
	}
	if data, _ := os.ReadFile(settings); string(data) != orig {
		t.Fatalf("dry run must not write")
	}
	if _, err := installClaude(dir, true, false); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(settings)
	s := string(data)
	if !(strings.Index(s, `"model"`) < strings.Index(s, `"hooks"`) && strings.Index(s, `"hooks"`) < strings.Index(s, `"theme"`)) {
		t.Errorf("top-level key order not kept:\n%s", s)
	}
	var cfg struct {
		Hooks      map[string][]map[string]any `json:"hooks"`
		StatusLine map[string]string           `json:"statusLine"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		t.Fatal(err)
	}
	if len(cfg.Hooks["PreToolUse"]) != 1 || !hasCommand(toAny(cfg.Hooks["SessionStart"]), hookSessionCmd) || !hasCommand(toAny(cfg.Hooks["UserPromptSubmit"]), hookPromptCmd) || cfg.StatusLine["command"] != "scope statusline" {
		t.Errorf("settings after install:\n%s", s)
	}
	if skill, _ := os.ReadFile(filepath.Join(dir, "commands", "scope.md")); string(skill) != agentSkill {
		t.Errorf("skill not written")
	}
	if _, err := os.Stat(settings + ".scope-backup"); err != nil {
		t.Errorf("backup missing")
	}
	// Idempotent.
	if rep, _ := installClaude(dir, true, false); len(rep.Changes) != 0 {
		t.Errorf("second run changed: %v", rep.Changes)
	}
	// Invalid settings are reported, not overwritten.
	os.WriteFile(settings, []byte("{oops"), 0600)
	if _, err := installClaude(dir, true, false); err == nil {
		t.Errorf("invalid JSON must fail")
	}
}

func toAny(groups []map[string]any) []any {
	out := make([]any, len(groups))
	for i, g := range groups {
		out[i] = g
	}
	return out
}

func TestSuggestCommand(t *testing.T) {
	for in, want := range map[string]string{"strat": "start", "reveiw": "review", "complete": "done", "blocked": "block", "xyzzy": ""} {
		if got := suggestCommand(in); got != want {
			t.Errorf("suggest(%q) = %q, want %q", in, got, want)
		}
	}
}

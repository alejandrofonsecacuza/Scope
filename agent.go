package main

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/term"
)

// The agent guide ships inside the binary so it always matches the installed
// version; agent/skill.md is the short Claude Code skill that points at it.

//go:embed agent/guide.md
var agentGuide string

//go:embed agent/skill.md
var agentSkill string

// agentChangelog lists, newest first, what an agent used to an older version
// must change in how it uses scope. It is injected into agent context once per
// project after an upgrade, so keep every line short and actionable.
var agentChangelog = []struct {
	Version string
	Notes   []string
}{
	{"4.2.0", []string{
		"Statuses are now pending, in_progress, review, blocked, done, cancelled (field `status`; the `done`/`in_progress` booleans are legacy).",
		"`scope review <ID> 'what to check'` when the human should verify before it counts as done.",
		"`scope block <ID> 'why' [--by <IDs>]` instead of `scope stop <ID> 'Blocked: ...'`, then take other work. Blocks on tasks only clear themselves when those close.",
		"`scope cancel <ID> 'why'` instead of `rm` for work that won't be done.",
		"`assignee`: don't start tasks assigned to someone else; `scope next` skips them and blocked/review tasks. Assign what needs a person to `human`.",
		"`--details` holds the spec or acceptance criteria: read it with `scope show <ID> --json`.",
		"`scope guide` prints the full reference for the installed version; `scope context` gives a briefing.",
	}},
}

// versionLess compares dotted versions numerically ("4.10.0" > "4.9.1").
// Non-numeric parts count as 0, so "dev" sorts first.
func versionLess(a, b string) bool {
	pa, pb := strings.Split(strings.TrimPrefix(a, "v"), "."), strings.Split(strings.TrimPrefix(b, "v"), ".")
	for i := 0; i < len(pa) || i < len(pb); i++ {
		var x, y int
		if i < len(pa) {
			x, _ = strconv.Atoi(pa[i])
		}
		if i < len(pb) {
			y, _ = strconv.Atoi(pb[i])
		}
		if x != y {
			return x < y
		}
	}
	return false
}

// agentChanges returns the changelog notes an agent that last saw version
// `seen` should read, for the running version `current`. With no record of a
// previous version it returns the latest entry only.
func agentChanges(seen, current string) []string {
	if seen == current || len(agentChangelog) == 0 {
		return nil
	}
	if seen == "" {
		return agentChangelog[0].Notes
	}
	var notes []string
	for _, e := range agentChangelog {
		if versionLess(seen, e.Version) && (current == "dev" || !versionLess(current, e.Version)) {
			notes = append(notes, e.Notes...)
		}
	}
	return notes
}

func handleGuide(args []string) {
	asJSON, _ := extractBoolFlag(args, "--json")
	if asJSON {
		printJSON(map[string]string{"version": version, "guide": agentGuide})
		return
	}
	fmt.Print(agentGuide)
}

// ---------- claude code hook input ----------

// hookInput is the subset of the JSON Claude Code pipes to status line and
// hook commands on stdin.
type hookInput struct {
	SessionID string `json:"session_id"`
	Cwd       string `json:"cwd"`
	Source    string `json:"source"`
	Workspace struct {
		CurrentDir string `json:"current_dir"`
		ProjectDir string `json:"project_dir"`
	} `json:"workspace"`
}

// enterProjectFromStdin reads Claude Code's JSON from stdin (when it is not a
// terminal) and changes into the first of its directories that holds a scope
// project. It returns the parsed input; errors leave the CWD untouched.
func enterProjectFromStdin() hookInput {
	var in hookInput
	if term.IsTerminal(int(os.Stdin.Fd())) {
		return in
	}
	data, _ := io.ReadAll(io.LimitReader(os.Stdin, 1<<20))
	_ = json.Unmarshal(data, &in)
	for _, dir := range []string{in.Workspace.ProjectDir, in.Workspace.CurrentDir, in.Cwd, os.Getenv("CLAUDE_PROJECT_DIR")} {
		if dir == "" {
			continue
		}
		if _, err := os.Stat(filepath.Join(dir, DataDir)); err == nil {
			_ = os.Chdir(dir)
			break
		}
	}
	return in
}

// ---------- scope context ----------

const AgentStateFile = ".scope/agent.json"

// agentState remembers, per project, how far agents have read the activity
// log and which scope version they were last told about.
type agentState struct {
	SeenVersion string                   `json:"seen_version,omitempty"`
	Offset      int64                    `json:"offset"` // bytes of events.jsonl already reported
	Sessions    map[string]sessionCursor `json:"sessions,omitempty"`
}

type sessionCursor struct {
	Offset int64     `json:"offset"`
	Seen   time.Time `json:"seen"`
}

func loadAgentState() (agentState, bool) {
	var st agentState
	data, err := os.ReadFile(AgentStateFile)
	if err != nil {
		return st, false
	}
	if json.Unmarshal(data, &st) != nil {
		return agentState{}, false
	}
	return st, true
}

func saveAgentState(st agentState) error {
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(DataDir, "agent-*.tmp")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(tmp.Name())
		return err
	}
	tmp.Close()
	if err := os.Rename(tmp.Name(), AgentStateFile); err != nil {
		os.Remove(tmp.Name())
		return err
	}
	return nil
}

// eventsFrom reads complete events written after byte offset `from` and
// returns them with the offset just past the last complete line.
func eventsFrom(from int64) ([]Event, int64) {
	f, err := os.Open(EventsFile)
	if err != nil {
		return nil, 0
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		return nil, from
	}
	if from > info.Size() { // the log was replaced; start over
		from = 0
	}
	if _, err := f.Seek(from, io.SeekStart); err != nil {
		return nil, from
	}
	data, _ := io.ReadAll(io.LimitReader(f, 8<<20))
	end := bytes.LastIndexByte(data, '\n')
	if end < 0 {
		return nil, from
	}
	var events []Event
	for _, line := range bytes.Split(data[:end], []byte{'\n'}) {
		var e Event
		if json.Unmarshal(line, &e) == nil && e.Action != "" {
			events = append(events, e)
		}
	}
	return events, from + int64(end) + 1
}

func eventsSize() int64 {
	if info, err := os.Stat(EventsFile); err == nil {
		return info.Size()
	}
	return 0
}

// hookActor is who the agent is inside a hook. Claude Code doesn't promise
// CLAUDECODE=1 to hook processes, and a hook always speaks to the agent.
func hookActor() string {
	if a := strings.TrimSpace(os.Getenv("SCOPE_ACTOR")); a != "" {
		return a
	}
	return "claude"
}

// handleContext prints a briefing for an agent. With --hook session|prompt it
// is a Claude Code hook: it reads the hook JSON on stdin, remembers per
// session what it already reported, prints nothing when there is nothing new,
// and never fails (a broken hook must not get in the way of the user).
func handleContext(args []string) {
	hook, args := extractFlag(args, "--hook")
	asJSON, _ := extractBoolFlag(args, "--json")
	if hook != "" {
		defer func() { _ = recover() }()
		in := enterProjectFromStdin()
		if !CheckInit() {
			return
		}
		if out := hookContext(hook, in, time.Now()); out != "" {
			fmt.Print(out)
		}
		return
	}

	requireInit(asJSON)
	tasks := mustLoadTasks(asJSON)
	now := time.Now()
	me := currentActor()
	recent, _ := LoadEvents(now.Add(-24*time.Hour), 0)
	text := agentBriefing(tasks, me, now) + changesText(othersEvents(recent, me), now, "Changes by others in the last 24h")
	if asJSON {
		printJSON(map[string]string{"version": version, "context": text})
		return
	}
	fmt.Print(text)
}

// hookContext builds the hook output and advances the cursors.
func hookContext(mode string, in hookInput, now time.Time) string {
	if mode != "session" && mode != "prompt" {
		return ""
	}
	unlock, err := lockScope()
	if err != nil {
		return ""
	}
	defer unlock()

	st, known := loadAgentState()
	from := eventsSize() // first contact: nothing is "new" yet
	if known {
		from = st.Offset
		if c, ok := st.Sessions[in.SessionID]; ok && mode == "prompt" {
			from = c.Offset
		}
	}
	events, end := eventsFrom(from)
	me := hookActor()

	var b strings.Builder
	if mode == "session" {
		tasks, err := LoadTasks()
		if err != nil {
			return ""
		}
		b.WriteString(agentBriefing(tasks, me, now))
	}
	b.WriteString(changesText(othersEvents(events, me), now, "Changes by others since you last looked"))
	if version != "dev" {
		if notes := agentChanges(st.SeenVersion, version); len(notes) > 0 {
			if st.SeenVersion == "" {
				fmt.Fprintf(&b, "\nscope %s, what agents should know:\n", version)
			} else {
				fmt.Fprintf(&b, "\nscope was upgraded (%s → %s). What changed for agents:\n", st.SeenVersion, version)
			}
			for _, n := range notes {
				b.WriteString("  - " + n + "\n")
			}
		}
		st.SeenVersion = version
	}

	st.Offset = end
	if in.SessionID != "" {
		if st.Sessions == nil {
			st.Sessions = map[string]sessionCursor{}
		}
		st.Sessions[in.SessionID] = sessionCursor{Offset: end, Seen: now}
		for id, c := range st.Sessions {
			if now.Sub(c.Seen) > 7*24*time.Hour {
				delete(st.Sessions, id)
			}
		}
	}
	_ = saveAgentState(st)

	out := b.String()
	if len(out) > 9000 { // Claude Code truncates injected context at 10k chars
		out = out[:9000] + "\n… (truncated; run `scope context` or `scope activity`)\n"
	}
	return out
}

func othersEvents(events []Event, me string) []Event {
	var out []Event
	for _, e := range events {
		if e.Actor != me {
			out = append(out, e)
		}
	}
	return out
}

// changesText lists events, newest last, capped to keep context small.
func changesText(events []Event, now time.Time, title string) string {
	if len(events) == 0 {
		return ""
	}
	const max = 12
	var b strings.Builder
	fmt.Fprintf(&b, "\n%s (a human's change is an instruction: re-read the task with `scope show <ID> --json` before continuing):\n", title)
	if len(events) > max {
		fmt.Fprintf(&b, "  … %d earlier (see `scope activity`)\n", len(events)-max)
		events = events[len(events)-max:]
	}
	for _, e := range events {
		when := e.Time.Local().Format("15:04")
		if now.Sub(e.Time) > 20*time.Hour {
			when = e.Time.Local().Format("Jan 02")
		}
		line := fmt.Sprintf("  %s %s %s %s %q", when, e.Actor, e.Action, e.TaskID, trunc(e.Task, 70))
		if e.Detail != "" {
			line += " — " + trunc(strings.ReplaceAll(e.Detail, "\n", " "), 160)
		}
		b.WriteString(line + "\n")
	}
	return b.String()
}

// agentBriefing summarizes the project for an agent starting or resuming work.
func agentBriefing(tasks []Task, me string, now time.Time) string {
	var b strings.Builder
	fmt.Fprintf(&b, "[scope %s] This project tracks its work with the scope CLI; a human follows it live and edits it too. Use `--json`; full reference: `scope guide`.\n", version)
	s := computeStats(tasks, now)
	if s.Total == 0 {
		b.WriteString("No tasks yet. For multi-step work, plan it as tasks first: `scope add 'goal' --json`, steps with `--parent <ID>`.\n")
		return b.String()
	}
	fmt.Fprintf(&b, "Progress: %d/%d done · %d in progress · %d to review · %d blocked · %d to do", s.Done, s.Total-s.Cancelled, s.InProgress, s.Review, s.Blocked, s.Todo)
	if s.Overdue > 0 {
		fmt.Fprintf(&b, " · %d overdue", s.Overdue)
	}
	b.WriteString("\n")

	byID := map[string]Task{}
	for _, t := range tasks {
		byID[t.ID] = t
	}
	section := func(title, status string, extra func(Task) string) {
		var list []Task
		for _, t := range tasks {
			if t.State() == status {
				list = append(list, t)
			}
		}
		if len(list) == 0 {
			return
		}
		sortTasks(list)
		b.WriteString(title + ":\n")
		for i, t := range list {
			if i == 5 {
				fmt.Fprintf(&b, "  … %d more (`scope list --status %s --json`)\n", len(list)-5, status)
				break
			}
			line := "  " + t.ID + " " + trunc(t.Description, 80)
			if t.Assignee != "" {
				line += " (→ " + t.Assignee + ")"
			}
			if x := extra(t); x != "" {
				line += " — " + x
			}
			b.WriteString(line + "\n")
		}
	}
	none := func(Task) string { return "" }
	section("In progress", StatusInProgress, func(t Task) string {
		if n := t.LastNote(); n != nil {
			return "last note: " + trunc(n.Text, 100)
		}
		return ""
	})
	section("Waiting for human review", StatusReview, none)
	section("Blocked", StatusBlocked, func(t Task) string {
		var parts []string
		if t.BlockedReason != "" {
			parts = append(parts, trunc(t.BlockedReason, 100))
		}
		var open []string
		for _, id := range t.BlockedBy {
			if bt, ok := byID[id]; ok && !bt.Closed() {
				open = append(open, id)
			}
		}
		if len(open) > 0 {
			parts = append(parts, "waits on "+strings.Join(open, ", "))
		}
		return strings.Join(parts, "; ")
	})

	if next := nextTask(tasks, me); next != nil {
		fmt.Fprintf(&b, "Your next task (`scope next`): %s %s", next.ID, trunc(next.Description, 80))
		if next.Priority != "" {
			b.WriteString(" [" + next.Priority + "]")
		}
		b.WriteString("\n")
	} else if s.Pending > 0 {
		b.WriteString("Nothing is ready for you: the rest is blocked, in review or assigned to someone else. Ask the human before taking it on.\n")
	}
	others := map[string]int{}
	for _, t := range tasks {
		if !t.Closed() && t.Assignee != "" && t.Assignee != me {
			others[t.Assignee]++
		}
	}
	if len(others) > 0 {
		names := make([]string, 0, len(others))
		for n := range others {
			names = append(names, n)
		}
		sort.Strings(names)
		parts := make([]string, len(names))
		for i, n := range names {
			parts[i] = fmt.Sprintf("%d for %s", others[n], n)
		}
		b.WriteString("Assigned to others (don't start these): " + strings.Join(parts, ", ") + "\n")
	}
	b.WriteString("Workflow: `scope start <ID>` before working · `scope note <ID> '...'` for decisions · `scope review <ID> 'what to check'` when the human should verify · `scope block <ID> 'why' [--by <IDs>]` when stuck, then take other work · `scope done <ID> 'summary'`.\n")
	return b.String()
}

// ---------- scope install-claude ----------

const (
	hookSessionCmd = "scope context --hook session"
	hookPromptCmd  = "scope context --hook prompt"
)

func claudeConfigDir() (string, error) {
	if d := os.Getenv("CLAUDE_CONFIG_DIR"); d != "" {
		return d, nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".claude"), nil
}

type installReport struct {
	Skill    string   `json:"skill"`
	Settings string   `json:"settings,omitempty"`
	Changes  []string `json:"changes"`
	DryRun   bool     `json:"dry_run,omitempty"`
}

// handleInstallClaude writes the scope skill for Claude Code and, unless
// --no-hooks, adds the context hooks (and the status line if none is set) to
// the user's Claude Code settings. It is idempotent; re-run it after
// upgrading scope.
func handleInstallClaude(args []string) {
	asJSON, args := extractBoolFlag(args, "--json")
	noHooks, args := extractBoolFlag(args, "--no-hooks")
	dryRun, _ := extractBoolFlag(args, "--dry-run")
	dir, err := claudeConfigDir()
	if err != nil {
		die(asJSON, err.Error())
	}
	rep, err := installClaude(dir, !noHooks, dryRun)
	if err != nil {
		die(asJSON, err.Error())
	}
	if asJSON {
		printJSON(rep)
		return
	}
	prefix := ""
	if dryRun {
		prefix = "(dry run) "
	}
	for _, c := range rep.Changes {
		fmt.Println(prefix + c)
	}
	if len(rep.Changes) == 0 {
		fmt.Println("Claude Code is already set up for scope " + version + ".")
	} else if !dryRun {
		fmt.Println("New Claude Code sessions will pick this up; running ones after a restart.")
	}
}

func installClaude(dir string, hooks, dryRun bool) (installReport, error) {
	rep := installReport{Skill: filepath.Join(dir, "commands", "scope.md"), DryRun: dryRun, Changes: []string{}}
	old, err := os.ReadFile(rep.Skill)
	switch {
	case err == nil && string(old) == agentSkill:
	case err == nil || errors.Is(err, os.ErrNotExist):
		verb := "Created"
		if err == nil {
			verb = "Updated"
		}
		rep.Changes = append(rep.Changes, verb+" skill "+rep.Skill)
		if !dryRun {
			if err := os.MkdirAll(filepath.Dir(rep.Skill), 0755); err != nil {
				return rep, err
			}
			if err := os.WriteFile(rep.Skill, []byte(agentSkill), 0644); err != nil {
				return rep, err
			}
		}
	default:
		return rep, err
	}
	if !hooks {
		return rep, nil
	}

	rep.Settings = filepath.Join(dir, "settings.json")
	data, err := os.ReadFile(rep.Settings)
	if errors.Is(err, os.ErrNotExist) {
		data, err = []byte("{}"), nil
	}
	if err != nil {
		return rep, err
	}
	updated, changes, err := addClaudeHooks(data)
	if err != nil {
		return rep, fmt.Errorf("%s: %w", rep.Settings, err)
	}
	if len(changes) == 0 {
		return rep, nil
	}
	for _, c := range changes {
		rep.Changes = append(rep.Changes, c+" in "+rep.Settings)
	}
	if dryRun {
		return rep, nil
	}
	if len(bytes.TrimSpace(data)) > 2 {
		backup := rep.Settings + ".scope-backup"
		if err := os.WriteFile(backup, data, 0600); err != nil {
			return rep, err
		}
		rep.Changes = append(rep.Changes, "Backed up the previous settings to "+backup)
	}
	tmp := rep.Settings + ".scope-tmp"
	if err := os.WriteFile(tmp, updated, 0600); err != nil {
		return rep, err
	}
	return rep, os.Rename(tmp, rep.Settings)
}

// addClaudeHooks adds the SessionStart / UserPromptSubmit context hooks and a
// status line (if none is configured) to a Claude Code settings document,
// keeping the order of its top-level keys. It reports what it changed.
func addClaudeHooks(data []byte) ([]byte, []string, error) {
	keys, err := decodeOrdered(data)
	if err != nil {
		return nil, nil, err
	}
	get := func(k string) (json.RawMessage, int) {
		for i, kv := range keys {
			if kv.K == k {
				return kv.V, i
			}
		}
		return nil, -1
	}
	set := func(k string, v any) error {
		raw, err := json.Marshal(v)
		if err != nil {
			return err
		}
		if _, i := get(k); i >= 0 {
			keys[i].V = raw
		} else {
			keys = append(keys, orderedKV{k, raw})
		}
		return nil
	}

	var changes []string
	hooksRaw, _ := get("hooks")
	hooks := map[string]any{}
	if len(hooksRaw) > 0 {
		if err := json.Unmarshal(hooksRaw, &hooks); err != nil {
			return nil, nil, fmt.Errorf("\"hooks\" is not an object: %w", err)
		}
	}
	for _, h := range []struct{ event, cmd string }{
		{"SessionStart", hookSessionCmd},
		{"UserPromptSubmit", hookPromptCmd},
	} {
		groups, _ := hooks[h.event].([]any)
		if hasCommand(groups, "scope context") {
			continue
		}
		groups = append(groups, map[string]any{"hooks": []any{map[string]any{"type": "command", "command": h.cmd}}})
		hooks[h.event] = groups
		changes = append(changes, "Added "+h.event+" hook `"+h.cmd+"`")
	}
	if len(changes) > 0 {
		if err := set("hooks", hooks); err != nil {
			return nil, nil, err
		}
	}
	if raw, _ := get("statusLine"); len(raw) == 0 {
		if err := set("statusLine", map[string]any{"type": "command", "command": "scope statusline"}); err != nil {
			return nil, nil, err
		}
		changes = append(changes, "Set the status line to `scope statusline`")
	}
	if len(changes) == 0 {
		return data, nil, nil
	}
	return encodeOrdered(keys), changes, nil
}

func hasCommand(groups []any, needle string) bool {
	for _, g := range groups {
		gm, _ := g.(map[string]any)
		hs, _ := gm["hooks"].([]any)
		for _, h := range hs {
			hm, _ := h.(map[string]any)
			if cmd, _ := hm["command"].(string); strings.Contains(cmd, needle) {
				return true
			}
		}
	}
	return false
}

type orderedKV struct {
	K string
	V json.RawMessage
}

// decodeOrdered splits a JSON object into its top-level members, in order.
func decodeOrdered(data []byte) ([]orderedKV, error) {
	dec := json.NewDecoder(bytes.NewReader(data))
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	if d, ok := tok.(json.Delim); !ok || d != '{' {
		return nil, errors.New("settings must be a JSON object")
	}
	var out []orderedKV
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return nil, err
		}
		var raw json.RawMessage
		if err := dec.Decode(&raw); err != nil {
			return nil, err
		}
		out = append(out, orderedKV{tok.(string), raw})
	}
	return out, nil
}

func encodeOrdered(keys []orderedKV) []byte {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, kv := range keys {
		if i > 0 {
			b.WriteByte(',')
		}
		k, _ := json.Marshal(kv.K)
		b.Write(k)
		b.WriteByte(':')
		b.Write(kv.V)
	}
	b.WriteByte('}')
	var out bytes.Buffer
	if json.Indent(&out, b.Bytes(), "", "  ") != nil {
		return b.Bytes()
	}
	out.WriteByte('\n')
	return out.Bytes()
}

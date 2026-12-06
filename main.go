package main

import (
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/muesli/termenv"
)

var p = termenv.DefaultOutput()
var colorDone = p.Color("#00FF00")
var colorPending = p.Color("#FFA500")
var colorTag = p.Color("#808080")
var colorID = p.Color("#ADD8E6")
var colorHigh = p.Color("#FF4444")
var colorMedium = p.Color("#FFD700")
var colorLow = p.Color("#888888")
var colorOverdue = p.Color("#FF0000")
var colorActive = p.Color("#5FAFFF")
var colorReview = p.Color("#AF87FF")

var priorityOrder = map[string]int{"high": 0, "medium": 1, "low": 2, "": 3}

// Injected at build time via -ldflags "-X main.version=x.y.z"
var version = "dev"

func main() {
	if len(os.Args) < 2 {
		printHelp()
		return
	}
	switch os.Args[1] {
	case "-v", "--version":
		fmt.Printf("scope v%s\n", version)
	case "-h", "--help", "help":
		printHelp()
	case "init":
		handleInit()
	case "add":
		handleAdd(os.Args[2:])
	case "list":
		handleList(os.Args[2:])
	case "start":
		handleStart(os.Args[2:])
	case "stop":
		handleStop(os.Args[2:])
	case "note":
		handleNote(os.Args[2:])
	case "done":
		handleDone(os.Args[2:])
	case "review":
		handleReview(os.Args[2:])
	case "block":
		handleBlock(os.Args[2:])
	case "unblock":
		handleUnblock(os.Args[2:])
	case "cancel":
		handleCancel(os.Args[2:])
	case "undo":
		handleUndo(os.Args[2:])
	case "rm":
		handleRemove(os.Args[2:])
	case "edit":
		handleEdit(os.Args[2:])
	case "show":
		handleShow(os.Args[2:])
	case "next":
		handleNext(os.Args[2:])
	case "search":
		handleSearch(os.Args[2:])
	case "log":
		handleLog(os.Args[2:])
	case "activity":
		handleActivity(os.Args[2:])
	case "status":
		handleStatus(os.Args[2:])
	case "watch", "tui":
		handleWatch(os.Args[2:])
	case "serve":
		handleServe(os.Args[2:])
	case "guide":
		handleGuide(os.Args[2:])
	case "context":
		handleContext(os.Args[2:])
	case "install-claude":
		handleInstallClaude(os.Args[2:])
	case "statusline":
		handleStatusline(os.Args[2:])
	default:
		msg := LangMap["ErrUnknownCmd"] + " " + os.Args[1]
		if s := suggestCommand(os.Args[1]); s != "" {
			msg += fmt.Sprintf(" (did you mean 'scope %s'?)", s)
		}
		for _, a := range os.Args[2:] {
			if a == "--json" {
				die(true, msg)
			}
		}
		fmt.Fprintln(os.Stderr, msg)
		printHelp()
		os.Exit(1)
	}
}

func printHelp() {
	fmt.Println(p.String("\n" + LangMap["HelpTitle"]).Bold().Foreground(colorID).String())
	fmt.Println(LangMap["HelpSeparator"])
	cmds := [][2]string{
		{"scope init", LangMap["HelpInit"]},
		{"scope add 'desc' [opts]", LangMap["HelpAdd"]},
		{"scope list [filters]", LangMap["HelpList"]},
		{"scope start <ID> ['note']", LangMap["HelpStart"]},
		{"scope stop <ID> ['note']", LangMap["HelpStop"]},
		{"scope note <ID> 'text'", LangMap["HelpNote"]},
		{"scope review <ID> ['summary']", LangMap["HelpReview"]},
		{"scope block <ID> ['why'] [--by ID]", LangMap["HelpBlock"]},
		{"scope unblock <ID> ['note']", LangMap["HelpUnblock"]},
		{"scope done <ID> ['note']", LangMap["HelpDone"]},
		{"scope cancel <ID> ['reason']", LangMap["HelpCancel"]},
		{"scope undo <ID> ['note']", LangMap["HelpUndo"]},
		{"scope rm <ID>", LangMap["HelpRemove"]},
		{"scope edit <ID> [opts]", LangMap["HelpEdit"]},
		{"scope show <ID>", LangMap["HelpShow"]},
		{"scope next", LangMap["HelpNext"]},
		{"scope search <query>", LangMap["HelpSearch"]},
		{"scope log", LangMap["HelpLog"]},
		{"scope activity [opts]", LangMap["HelpActivity"]},
		{"scope status", LangMap["HelpStatus"]},
		{"scope watch", LangMap["HelpWatch"]},
		{"scope serve [--port N]", LangMap["HelpServe"]},
		{"scope statusline", LangMap["HelpStatusline"]},
		{"scope guide", LangMap["HelpGuide"]},
		{"scope context", LangMap["HelpContext"]},
		{"scope install-claude", LangMap["HelpInstall"]},
	}
	for _, c := range cmds {
		fmt.Printf("  %s %s\n", p.String(fmt.Sprintf("%-35s", c[0])).Bold().String(), c[1])
	}
	fmt.Println()
	fmt.Println(p.String("Flags:").Bold().String())
	fmt.Println("  -p high|medium|low             Set or filter by priority (add, edit, list)")
	fmt.Println("  -d YYYY-MM-DD|today|tomorrow   Set due date (add, edit)")
	fmt.Println("  +tag  @context                 Tag or context marker (add, edit, list)")
	fmt.Println("  --parent <ID>                  Make it a subtask of <ID> (add, edit)")
	fmt.Println("  --assign NAME                  Assign to claude, human or anyone (add, edit)")
	fmt.Println("  --details 'text'               Longer description / acceptance criteria (add, edit)")
	fmt.Println("  --blocked-by ID[,ID]           Block on other tasks; auto-unblocks when they close (add, edit)")
	fmt.Println("  --status S                     Set status (edit) or filter, comma-separated (list)")
	fmt.Println("  --assignee NAME                Filter by assignee (list)")
	fmt.Println("  --json                         Machine-readable output (no ANSI)")
	fmt.Println("  --all                          Include completed tasks (list, log)")
	fmt.Println("  --overdue                      Show only overdue tasks (list)")
	fmt.Println("  --clear-due|-priority|-parent|-details|-assignee  Remove a field (edit)")
	fmt.Println("  -n N  --since 2h|3d|DATE       Limit the activity feed (activity)")
	fmt.Println()
	fmt.Println(p.String("Statuses:").Bold().String() + " pending (to do), in_progress, review, blocked, done, cancelled")
	fmt.Println(LangMap["HelpSeparator"])
}

// --- FLAG HELPERS ---

// extractFlag removes "-flag value" from args and returns value + remaining args.
func extractFlag(args []string, flag string) (string, []string) {
	out := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		if args[i] == flag && i+1 < len(args) {
			val := args[i+1]
			out = append(out, args[i+2:]...)
			return val, out
		}
		out = append(out, args[i])
	}
	return "", args
}

// extractBoolFlag removes "--flag" from args and returns true + remaining args.
func extractBoolFlag(args []string, flag string) (bool, []string) {
	out := make([]string, 0, len(args))
	found := false
	for _, a := range args {
		if a == flag {
			found = true
		} else {
			out = append(out, a)
		}
	}
	return found, out
}

func isTagArg(a string) bool {
	return strings.HasPrefix(a, "+") || strings.HasPrefix(a, "@")
}

func parseDueDate(s string) (*time.Time, error) {
	now := time.Now()
	var t time.Time
	switch strings.ToLower(s) {
	case "today":
		t = time.Date(now.Year(), now.Month(), now.Day(), 23, 59, 59, 0, now.Location())
	case "tomorrow":
		t = time.Date(now.Year(), now.Month(), now.Day()+1, 23, 59, 59, 0, now.Location())
	default:
		parsed, err := time.Parse("2006-01-02", s)
		if err != nil {
			return nil, fmt.Errorf("invalid date '%s': use YYYY-MM-DD, today, or tomorrow", s)
		}
		t = time.Date(parsed.Year(), parsed.Month(), parsed.Day(), 23, 59, 59, 0, now.Location())
	}
	return &t, nil
}

func isValidPriority(pr string) bool {
	return pr == "high" || pr == "medium" || pr == "low"
}

func priorityColor(pr string) termenv.Color {
	switch pr {
	case "high":
		return colorHigh
	case "medium":
		return colorMedium
	case "low":
		return colorLow
	default:
		return colorTag
	}
}

// priorityLabel returns a single uppercase letter (H/M/L) or space.
func priorityLabel(pr string) string {
	if pr == "" {
		return " "
	}
	return strings.ToUpper(pr[:1])
}

// sortTasks sorts in place and returns the slice.
func sortTasks(tasks []Task) []Task {
	sort.SliceStable(tasks, func(i, j int) bool {
		pi, pj := priorityOrder[tasks[i].Priority], priorityOrder[tasks[j].Priority]
		if pi != pj {
			return pi < pj
		}
		if tasks[i].DueDate != nil && tasks[j].DueDate != nil {
			return tasks[i].DueDate.Before(*tasks[j].DueDate)
		}
		if tasks[i].DueDate != nil {
			return true
		}
		if tasks[j].DueDate != nil {
			return false
		}
		return tasks[i].CreatedAt.Before(tasks[j].CreatedAt)
	})
	return tasks
}

// dueDateDisplay returns the due date as a colored string (10 visible chars or empty).
func dueDateDisplay(due *time.Time) string {
	if due == nil {
		return "          " // 10 spaces to keep column width
	}
	now := time.Now()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, now.Location())
	dueDay := time.Date(due.Year(), due.Month(), due.Day(), 0, 0, 0, 0, now.Location())
	diff := int(dueDay.Sub(today).Hours() / 24)
	label := due.Format("2006-01-02")
	switch {
	case diff < 0:
		return p.String(label).Foreground(colorOverdue).String()
	case diff == 0:
		return p.String(label).Foreground(colorHigh).String()
	case diff <= 3:
		return p.String(label).Foreground(colorMedium).String()
	default:
		return label
	}
}

// die prints an error (JSON or plain) and exits with code 1.
func die(asJSON bool, msg string) {
	if asJSON {
		data, _ := json.Marshal(map[string]string{"error": msg})
		fmt.Println(string(data))
	} else {
		fmt.Fprintln(os.Stderr, "Error:", msg)
	}
	os.Exit(1)
}

func requireInit(asJSON bool) {
	if !CheckInit() {
		die(asJSON, LangMap["ErrNotInit"])
	}
}

func printJSON(v interface{}) {
	data, _ := json.Marshal(v)
	fmt.Println(string(data))
}

func mustLoadTasks(asJSON bool) []Task {
	tasks, err := LoadTasks()
	if err != nil {
		die(asJSON, "loading tasks: "+err.Error())
	}
	return tasks
}

func findTaskIndex(tasks []Task, partialID string) (int, error) {
	var matches []int
	for i, t := range tasks {
		if strings.HasPrefix(t.ID, partialID) {
			matches = append(matches, i)
		}
	}
	switch len(matches) {
	case 0:
		return -1, fmt.Errorf(LangMap["ErrTaskNotFound"], partialID)
	case 1:
		return matches[0], nil
	default:
		ids := make([]string, len(matches))
		for i, m := range matches {
			ids[i] = tasks[m].ID
		}
		return -1, fmt.Errorf("ambiguous ID '%s', matches: %s", partialID, strings.Join(ids, ", "))
	}
}

// --- HANDLERS ---

func handleInit() {
	if CheckInit() {
		fmt.Println(LangMap["MsgAlreadyInit"])
		return
	}
	if err := InitScope(); err != nil {
		fmt.Fprintln(os.Stderr, "Error:", err)
		os.Exit(1)
	}
	fmt.Println(LangMap["MsgInitSuccess"])
}

func handleAdd(args []string) {
	asJSON, args := extractBoolFlag(args, "--json")
	requireInit(asJSON)
	priorityVal, args := extractFlag(args, "-p")
	dueDateStr, args := extractFlag(args, "-d")
	parentRef, args := extractFlag(args, "--parent")
	details, args := extractFlag(args, "--details")
	assignee, args := extractFlag(args, "--assign")
	blockedBy, args := extractFlag(args, "--blocked-by")
	if len(args) == 0 {
		die(asJSON, LangMap["ErrMissingDesc"])
	}
	spec := AddSpec{Description: args[0], Priority: priorityVal, Due: dueDateStr, Parent: parentRef,
		Details: details, Assignee: assignee, BlockedBy: splitIDs(blockedBy)}
	for _, arg := range args[1:] {
		if isTagArg(arg) {
			spec.Tags = append(spec.Tags, arg)
		} else {
			spec.Description += " " + arg
		}
	}
	newTask, err := opAdd(spec)
	if err != nil {
		die(asJSON, err.Error())
	}
	if asJSON {
		printJSON(newTask)
		return
	}
	tagStr := p.String(strings.Join(newTask.Tags, " ")).Foreground(colorTag).String()
	fmt.Printf(LangMap["MsgTaskAdded"]+"\n", newTask.ID, newTask.Description, tagStr)
}

// splitIDs splits "a,b c" into ["a","b","c"].
func splitIDs(s string) []string {
	return strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' })
}

// statusGlyph is the one-character status marker used by every terminal view.
func statusGlyph(status string) string {
	switch status {
	case StatusInProgress:
		return "▶"
	case StatusReview:
		return "◆"
	case StatusBlocked:
		return "■"
	case StatusDone:
		return "✓"
	case StatusCancelled:
		return "×"
	default:
		return " "
	}
}

func statusColor(status string) termenv.Color {
	switch status {
	case StatusInProgress:
		return colorActive
	case StatusReview:
		return colorReview
	case StatusBlocked:
		return colorHigh
	case StatusDone:
		return colorDone
	case StatusCancelled:
		return colorTag
	default:
		return colorPending
	}
}

func handleList(args []string) {
	asJSON, args := extractBoolFlag(args, "--json")
	requireInit(asJSON)
	showAll, args := extractBoolFlag(args, "--all")
	overdueOnly, args := extractBoolFlag(args, "--overdue")
	filterPriority, args := extractFlag(args, "-p")
	statusArg, args := extractFlag(args, "--status")
	assignee, args := extractFlag(args, "--assignee")

	wantStatus := map[string]bool{}
	for _, st := range splitIDs(statusArg) {
		if !validState(st) {
			die(asJSON, fmt.Sprintf(LangMap["ErrBadStatus"], st))
		}
		wantStatus[st] = true
	}
	var filterTags []string
	for _, a := range args {
		if isTagArg(a) {
			filterTags = append(filterTags, a)
		}
	}

	tasks := mustLoadTasks(asJSON)
	now := time.Now()

	var filtered []Task
	for _, t := range tasks {
		switch {
		case len(wantStatus) > 0 && !wantStatus[t.State()]:
			continue
		case len(wantStatus) == 0 && !showAll && t.Closed():
			continue
		case filterPriority != "" && t.Priority != filterPriority:
			continue
		case assignee != "" && t.Assignee != assignee:
			continue
		case overdueOnly && (t.DueDate == nil || !t.DueDate.Before(now)):
			continue
		case len(filterTags) > 0 && !hasAnyTag(t, filterTags):
			continue
		}
		filtered = append(filtered, t)
	}

	if asJSON {
		if filtered == nil {
			filtered = []Task{}
		}
		printJSON(sortTasks(filtered))
		return
	}

	title := LangMap["MsgListTitle"]
	switch {
	case len(wantStatus) > 0:
		title = strings.ToUpper(strings.ReplaceAll(statusArg, ",", ", ")) + " TASKS"
	case showAll:
		title = "ALL TASKS"
	}
	fmt.Println(p.String("\n" + title).Bold().String())
	fmt.Println("ID       | S | P | DUE        | TASK")
	fmt.Println("---------|---|---|------------|--------------------------------")
	if len(filtered) == 0 {
		fmt.Println(" " + LangMap["MsgNoPending"])
	}
	for _, row := range orderedTree(filtered) {
		t := row.Task
		st := t.State()
		idStr := p.String(t.ID).Foreground(colorID).Bold().String()
		sStr := p.String(statusGlyph(st)).Foreground(statusColor(st)).Bold().String()
		pStr := p.String(priorityLabel(t.Priority)).Foreground(priorityColor(t.Priority)).String()
		prefix := ""
		if row.Depth > 0 {
			prefix = strings.Repeat("  ", row.Depth-1) + "└ "
		}
		extra := ""
		if d, n := subtaskProgress(tasks, t.ID); n > 0 {
			extra += fmt.Sprintf(" (%d/%d)", d, n)
		}
		if st == StatusBlocked {
			extra += " " + blockedSummary(t)
		}
		if t.Assignee != "" {
			extra += " → " + t.Assignee
		}
		descColor := statusColor(st)
		if st == StatusPending {
			descColor = colorPending
		}
		tagStr := p.String(strings.Join(t.Tags, " ")).Foreground(colorTag).Italic().String()
		fmt.Printf("%-8s | %s | %s | %s | %s%s%s %s\n",
			idStr, sStr, pStr, dueDateDisplay(t.DueDate), prefix,
			p.String(t.Description).Foreground(descColor).String(),
			p.String(extra).Foreground(colorTag).String(), tagStr)
	}
	fmt.Println("-------------------------------------------------")
}

// blockedSummary renders "[blocked by a1b2c3d4: reason]" for terminal output.
func blockedSummary(t Task) string {
	var parts []string
	if len(t.BlockedBy) > 0 {
		parts = append(parts, "by "+strings.Join(t.BlockedBy, ", "))
	}
	if t.BlockedReason != "" {
		parts = append(parts, t.BlockedReason)
	}
	if len(parts) == 0 {
		return "[blocked]"
	}
	return "[blocked " + strings.Join(parts, ": ") + "]"
}

func hasAnyTag(t Task, tags []string) bool {
	for _, ft := range tags {
		for _, tt := range t.Tags {
			if tt == ft {
				return true
			}
		}
	}
	return false
}

// idAndNote splits "<ID> [free text...]" into the ID and the optional text.
func idAndNote(args []string) (string, string) {
	return args[0], strings.TrimSpace(strings.Join(args[1:], " "))
}

// addNote appends a note to t (no-op for empty text).
func addNote(t *Task, text string, now time.Time) {
	if text == "" {
		return
	}
	t.Notes = append(t.Notes, Note{Text: text, Actor: currentActor(), CreatedAt: now})
}

// patchFromArgs runs a state/note change for `start`, `stop`, `note`, `done`
// and `undo`, which all take "<ID> [free text note]".
func patchFromArgs(args []string, patch TaskPatch, requireNote bool) (Task, bool) {
	asJSON, args := extractBoolFlag(args, "--json")
	requireInit(asJSON)
	if len(args) == 0 {
		die(asJSON, LangMap["ErrMissingID"])
	}
	ref, note := idAndNote(args)
	if requireNote && note == "" {
		die(asJSON, LangMap["ErrMissingNote"])
	}
	patch.Note = note
	t, err := opPatch(ref, patch)
	if err != nil {
		die(asJSON, err.Error())
	}
	if asJSON {
		printJSON(t)
	}
	return t, asJSON
}

func strPtr(s string) *string { return &s }

func handleStart(args []string) {
	t, asJSON := patchFromArgs(args, TaskPatch{State: strPtr(StatusInProgress)}, false)
	if !asJSON {
		fmt.Printf(LangMap["MsgTaskStarted"]+"\n", t.ID, t.Description)
	}
	if me := currentActor(); t.Assignee != "" && t.Assignee != me {
		hint("[%s] is assigned to %s, not %s; check with them before working on it (or reassign: scope edit %s --assign %s).", t.ID, t.Assignee, me, t.ID, me)
	}
}

// blockedNote matches stop notes that really describe a blocker.
var blockedNote = regexp.MustCompile(`(?i)^\W*(blocked|blocking|waiting|wait for|needs?|bloquead|esperando)\b`)

func handleStop(args []string) {
	t, asJSON := patchFromArgs(args, TaskPatch{State: strPtr(StatusPending), FromState: StatusInProgress}, false)
	if !asJSON {
		fmt.Printf(LangMap["MsgTaskStopped"]+"\n", t.ID)
	}
	if n := t.LastNote(); n != nil && blockedNote.MatchString(n.Text) && time.Since(n.CreatedAt) < time.Minute {
		hint("if [%s] can't continue, mark it blocked so the human sees it: scope block %s 'why' [--by IDs]", t.ID, t.ID)
	}
}

// hint prints advice on stderr, so it never changes JSON on stdout.
func hint(format string, a ...any) {
	fmt.Fprintln(os.Stderr, p.String("hint: "+fmt.Sprintf(format, a...)).Faint().String())
}

var commandNames = []string{"init", "add", "list", "start", "stop", "note", "done", "review", "block", "unblock", "cancel", "undo", "rm", "edit", "show", "next", "search", "log", "activity", "status", "watch", "tui", "serve", "statusline", "guide", "context", "install-claude"}

// suggestCommand returns the known command closest to s, if it is close.
func suggestCommand(s string) string {
	aliases := map[string]string{"pause": "stop", "complete": "done", "finish": "done", "close": "done", "delete": "rm", "remove": "rm", "ls": "list", "wait": "block", "blocked": "block", "approve": "done", "help": "--help", "info": "show", "get": "show", "reopen": "undo", "resume": "start", "assign": "edit"}
	if a, ok := aliases[strings.ToLower(s)]; ok {
		return a
	}
	best, bestD := "", 3
	for _, c := range commandNames {
		if d := editDistance(strings.ToLower(s), c); d < bestD {
			best, bestD = c, d
		}
	}
	return best
}

func editDistance(a, b string) int {
	ra, rb := []rune(a), []rune(b)
	prev := make([]int, len(rb)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(ra); i++ {
		cur := make([]int, len(rb)+1)
		cur[0] = i
		for j := 1; j <= len(rb); j++ {
			cost := 1
			if ra[i-1] == rb[j-1] {
				cost = 0
			}
			cur[j] = min(prev[j]+1, cur[j-1]+1, prev[j-1]+cost)
		}
		prev = cur
	}
	return prev[len(rb)]
}

func handleNote(args []string) {
	if t, asJSON := patchFromArgs(args, TaskPatch{}, true); !asJSON {
		fmt.Printf(LangMap["MsgNoteAdded"]+"\n", t.ID)
	}
}

func handleDone(args []string) {
	if t, asJSON := patchFromArgs(args, TaskPatch{State: strPtr(StatusDone)}, false); !asJSON {
		when := time.Now()
		if t.CompletedAt != nil {
			when = *t.CompletedAt
		}
		fmt.Printf(LangMap["MsgTaskDone"]+"\n", t.ID, p.String(when.Format("02 Jan 06")).Foreground(colorDone).String())
	}
}

func handleUndo(args []string) {
	if t, asJSON := patchFromArgs(args, TaskPatch{State: strPtr(StatusPending)}, false); !asJSON {
		fmt.Printf(LangMap["MsgTaskUndo"]+"\n", t.ID)
	}
}

func handleReview(args []string) {
	if t, asJSON := patchFromArgs(args, TaskPatch{State: strPtr(StatusReview)}, false); !asJSON {
		fmt.Printf(LangMap["MsgTaskReview"]+"\n", t.ID)
	}
}

func handleCancel(args []string) {
	if t, asJSON := patchFromArgs(args, TaskPatch{State: strPtr(StatusCancelled)}, false); !asJSON {
		fmt.Printf(LangMap["MsgTaskCancelled"]+"\n", t.ID)
	}
}

func handleUnblock(args []string) {
	if t, asJSON := patchFromArgs(args, TaskPatch{State: strPtr(StatusPending), FromState: StatusBlocked}, false); !asJSON {
		fmt.Printf(LangMap["MsgTaskUnblocked"]+"\n", t.ID)
	}
}

// handleBlock: scope block <ID> [reason...] [--by ID[,ID]]. Blockers given
// with --by are added to any the task already has.
func handleBlock(args []string) {
	asJSON, args := extractBoolFlag(args, "--json")
	requireInit(asJSON)
	by, args := extractFlag(args, "--by")
	if len(args) == 0 {
		die(asJSON, LangMap["ErrMissingID"])
	}
	ref, reason := idAndNote(args)
	if by == "" && reason == "" {
		die(asJSON, LangMap["ErrBlockNeedsWhy"])
	}
	patch := TaskPatch{State: strPtr(StatusBlocked)}
	if by != "" {
		tasks := mustLoadTasks(asJSON)
		ids := splitIDs(by)
		if idx, err := findTaskIndex(tasks, ref); err == nil && tasks[idx].State() == StatusBlocked {
			ids = append(append([]string{}, tasks[idx].BlockedBy...), ids...)
		}
		patch.BlockedBy = &ids
	}
	if reason != "" {
		patch.BlockedReason = strPtr(reason)
	}
	t, err := opPatch(ref, patch)
	if err != nil {
		die(asJSON, err.Error())
	}
	if asJSON {
		printJSON(t)
		return
	}
	fmt.Printf(LangMap["MsgTaskBlocked"]+"\n", t.ID, blockedSummary(t))
}

func handleRemove(args []string) {
	asJSON, args := extractBoolFlag(args, "--json")
	requireInit(asJSON)
	if len(args) == 0 {
		die(asJSON, LangMap["ErrMissingID"])
	}
	deleted, err := opRemove(args[0])
	if err != nil {
		die(asJSON, err.Error())
	}
	if asJSON {
		printJSON(deleted)
		return
	}
	fmt.Printf(LangMap["MsgTaskRemoved"]+"\n", deleted.ID)
}

func handleEdit(args []string) {
	asJSON, args := extractBoolFlag(args, "--json")
	requireInit(asJSON)
	priorityVal, args := extractFlag(args, "-p")
	dueDateStr, args := extractFlag(args, "-d")
	parentRef, args := extractFlag(args, "--parent")
	details, args := extractFlag(args, "--details")
	assignee, args := extractFlag(args, "--assign")
	status, args := extractFlag(args, "--status")
	blockedBy, args := extractFlag(args, "--blocked-by")
	clearDue, args := extractBoolFlag(args, "--clear-due")
	clearPriority, args := extractBoolFlag(args, "--clear-priority")
	clearParent, args := extractBoolFlag(args, "--clear-parent")
	clearDetails, args := extractBoolFlag(args, "--clear-details")
	clearAssignee, args := extractBoolFlag(args, "--clear-assignee")
	if len(args) == 0 {
		die(asJSON, LangMap["ErrMissingID"])
	}

	var patch TaskPatch
	set := func(dst **string, val string, clear bool) {
		if val != "" {
			*dst = strPtr(val)
		}
		if clear {
			*dst = strPtr("")
		}
	}
	set(&patch.Priority, priorityVal, clearPriority)
	set(&patch.Due, dueDateStr, clearDue)
	set(&patch.Parent, parentRef, clearParent)
	set(&patch.Details, details, clearDetails)
	set(&patch.Assignee, assignee, clearAssignee)
	set(&patch.State, status, false)
	if blockedBy != "" {
		ids := splitIDs(blockedBy)
		patch.BlockedBy = &ids
	}
	var descParts, newTags []string
	for _, a := range args[1:] {
		if isTagArg(a) {
			newTags = append(newTags, a)
		} else {
			descParts = append(descParts, a)
		}
	}
	if len(descParts) > 0 {
		patch.Description = strPtr(strings.Join(descParts, " "))
	}
	if len(newTags) > 0 {
		patch.Tags = &newTags
	}
	patch.Reopen = true // an explicit --status is a deliberate move
	t, err := opPatch(args[0], patch)
	if err != nil {
		die(asJSON, err.Error())
	}
	if asJSON {
		printJSON(t)
		return
	}
	fmt.Printf(LangMap["MsgTaskEdited"]+"\n", t.ID)
}

func stateMarker(t Task) string {
	return "[" + statusGlyph(t.State()) + "]"
}

func handleShow(args []string) {
	asJSON, args := extractBoolFlag(args, "--json")
	requireInit(asJSON)
	if len(args) == 0 {
		die(asJSON, LangMap["ErrMissingID"])
	}
	tasks := mustLoadTasks(asJSON)
	idx, err := findTaskIndex(tasks, args[0])
	if err != nil {
		die(asJSON, err.Error())
	}
	t := tasks[idx]
	if asJSON {
		data, _ := json.MarshalIndent(t, "", "  ")
		fmt.Println(string(data))
		return
	}
	byID := map[string]Task{}
	for _, x := range tasks {
		byID[x.ID] = x
	}
	label := func(id string) string {
		if x, ok := byID[id]; ok {
			return fmt.Sprintf("%s %s %s (%s)", stateMarker(x), id, x.Description, statusLabels[x.State()])
		}
		return id + " (deleted)"
	}
	st := t.State()
	fmt.Printf("\n%s [%s] %s\n", stateMarker(t), p.String(t.ID).Foreground(colorID).Bold().String(), p.String(t.Description).Bold().String())
	fmt.Printf("  Status    : %s\n", p.String(statusLabels[st]).Foreground(statusColor(st)).String())
	if t.Priority != "" {
		fmt.Printf("  Priority  : %s\n", p.String(t.Priority).Foreground(priorityColor(t.Priority)).String())
	}
	if t.Assignee != "" {
		fmt.Printf("  Assignee  : %s\n", t.Assignee)
	}
	if t.DueDate != nil {
		fmt.Printf("  Due       : %s\n", dueDateDisplay(t.DueDate))
	}
	if len(t.Tags) > 0 {
		fmt.Printf("  Tags      : %s\n", p.String(strings.Join(t.Tags, " ")).Foreground(colorTag).String())
	}
	if t.ParentID != "" {
		fmt.Printf("  Parent    : %s\n", label(t.ParentID))
	}
	if st == StatusBlocked {
		if t.BlockedReason != "" {
			fmt.Printf("  Blocked   : %s\n", p.String(t.BlockedReason).Foreground(colorHigh).String())
		}
		for i, b := range t.BlockedBy {
			head := "  Blocked by: "
			if i > 0 {
				head = "              "
			}
			fmt.Printf("%s%s\n", head, label(b))
		}
	}
	var blocks []string
	for _, x := range tasks {
		for _, b := range x.BlockedBy {
			if b == t.ID && x.State() == StatusBlocked {
				blocks = append(blocks, x.ID)
			}
		}
	}
	for i, b := range blocks {
		head := "  Blocks    : "
		if i > 0 {
			head = "              "
		}
		fmt.Printf("%s%s\n", head, label(b))
	}
	fmt.Printf("  Created   : %s\n", t.CreatedAt.Format("2006-01-02 15:04"))
	if t.StartedAt != nil && !t.Closed() {
		fmt.Printf("  Started   : %s (%s)\n", t.StartedAt.Format("2006-01-02 15:04"), relTime(*t.StartedAt, time.Now()))
	}
	if t.Closed() && t.CompletedAt != nil {
		fmt.Printf("  Closed    : %s\n", t.CompletedAt.Format("2006-01-02 15:04"))
	}
	if t.Details != "" {
		fmt.Println("\n  Details:")
		for _, l := range strings.Split(t.Details, "\n") {
			fmt.Println("    " + l)
		}
	}
	var kids []Task
	for _, c := range tasks {
		if c.ParentID == t.ID {
			kids = append(kids, c)
		}
	}
	if len(kids) > 0 {
		d, n := subtaskProgress(tasks, t.ID)
		fmt.Printf("\n  Subtasks (%d/%d done):\n", d, n)
		for _, c := range sortTasks(kids) {
			fmt.Printf("    %s [%s] %s\n", stateMarker(c), p.String(c.ID).Foreground(colorID).String(), c.Description)
		}
	}
	if len(t.Notes) > 0 {
		fmt.Println("\n  Notes:")
		for _, n := range t.Notes {
			who := ""
			if n.Actor != "" {
				who = " " + n.Actor
			}
			fmt.Printf("    %s%s: %s\n", p.String(n.CreatedAt.Format("2006-01-02 15:04")).Foreground(colorTag).String(), p.String(who).Foreground(colorTag).String(), n.Text)
		}
	}
	fmt.Println()
}

func handleNext(args []string) {
	asJSON, _ := extractBoolFlag(args, "--json")
	requireInit(asJSON)
	tasks := mustLoadTasks(asJSON)

	me := currentActor()
	next := nextTask(tasks, me)
	if next == nil {
		if s := computeStats(tasks, time.Now()); s.Pending > 0 {
			others := 0
			for _, t := range tasks {
				if !t.Closed() && t.Assignee != "" && t.Assignee != me {
					others++
				}
			}
			hint("nothing ready for %s: %d blocked, %d waiting for review, %d assigned to others, %d in progress by others. Ask the human, or see 'scope context'.", me, s.Blocked, s.Review, others, s.InProgress)
		}
		if asJSON {
			fmt.Println("null")
		} else {
			fmt.Println(LangMap["MsgNoPending"])
		}
		return
	}
	if asJSON {
		data, _ := json.MarshalIndent(next, "", "  ")
		fmt.Println(string(data))
		return
	}
	idStr := p.String(next.ID).Foreground(colorID).Bold().String()
	tagStr := p.String(strings.Join(next.Tags, " ")).Foreground(colorTag).String()
	pStr := ""
	if next.Priority != "" {
		pStr = p.String("[" + next.Priority + "] ").Foreground(priorityColor(next.Priority)).String()
	}
	dueStr := ""
	if next.DueDate != nil {
		dueStr = " " + dueDateDisplay(next.DueDate)
	}
	label := "Next"
	if next.State() == StatusInProgress {
		label = "In progress"
	}
	fmt.Printf("\n%s: [%s] %s%s %s%s\n\n", label, idStr, pStr, p.String(next.Description).Foreground(colorPending).String(), tagStr, dueStr)
}

func handleSearch(args []string) {
	asJSON, args := extractBoolFlag(args, "--json")
	requireInit(asJSON)
	if len(args) == 0 {
		die(asJSON, "missing search query")
	}
	query := strings.ToLower(strings.Join(args, " "))
	tasks := mustLoadTasks(asJSON)

	var results []Task
	for _, t := range tasks {
		if taskMatches(t, query) {
			results = append(results, t)
		}
	}

	if asJSON {
		if results == nil {
			results = []Task{}
		}
		printJSON(results)
		return
	}
	if len(results) == 0 {
		fmt.Printf("\nNo tasks found for '%s'.\n\n", query)
		return
	}
	fmt.Printf("\n%d result(s) for '%s':\n", len(results), query)
	for _, t := range results {
		tagStr := p.String(strings.Join(t.Tags, " ")).Foreground(colorTag).String()
		fmt.Printf("  %s [%s] %s %s\n", stateMarker(t), p.String(t.ID).Foreground(colorID).Bold().String(), t.Description, tagStr)
	}
	fmt.Println()
}

// taskMatches does a case-insensitive substring match over description, tags
// and notes. query must already be lowercase.
// taskMatches does a case-insensitive substring match over description,
// details, tags, assignee, blocked reason and notes. query must be lowercase.
func taskMatches(t Task, query string) bool {
	fields := append([]string{t.Description, t.Details, t.Assignee, t.BlockedReason}, t.Tags...)
	for _, n := range t.Notes {
		fields = append(fields, n.Text)
	}
	for _, f := range fields {
		if strings.Contains(strings.ToLower(f), query) {
			return true
		}
	}
	return false
}

func handleLog(args []string) {
	asJSON, _ := extractBoolFlag(args, "--json")
	requireInit(asJSON)
	tasks := mustLoadTasks(asJSON)

	if asJSON {
		if tasks == nil {
			tasks = []Task{}
		}
		printJSON(tasks)
		return
	}

	fmt.Println(p.String("\n" + LangMap["MsgLogTitle"]).Bold().String())
	if len(tasks) == 0 {
		fmt.Println(LangMap["MsgLogNoTasks"])
		return
	}
	fmt.Println(p.String("S   | ID       | DATE        | P | TASK").Underline().String())
	for _, t := range tasks {
		displayDate := t.CreatedAt.Format("02 Jan 06")
		if t.Closed() && t.CompletedAt != nil {
			displayDate = t.CompletedAt.Format("02 Jan 06")
		}
		tagStr := p.String(strings.Join(t.Tags, " ")).Foreground(colorTag).Italic().String()
		pStr := p.String(priorityLabel(t.Priority)).Foreground(priorityColor(t.Priority)).String()
		fmt.Printf("%s | %s | %-11s | %s | %s %s\n",
			p.String(stateMarker(t)).Foreground(statusColor(t.State())).String(),
			p.String(fmt.Sprintf("%-8s", t.ID)).Bold().String(),
			displayDate,
			pStr,
			t.Description,
			tagStr)
	}
	fmt.Println("---------------------------------------------")
}

func handleActivity(args []string) {
	asJSON, args := extractBoolFlag(args, "--json")
	requireInit(asJSON)
	nStr, args := extractFlag(args, "-n")
	sinceStr, _ := extractFlag(args, "--since")

	limit := 20
	if nStr != "" {
		n, err := strconv.Atoi(nStr)
		if err != nil || n < 0 {
			die(asJSON, fmt.Sprintf("invalid -n '%s': use a non-negative number (0 = all)", nStr))
		}
		limit = n
	}
	var since time.Time
	if sinceStr != "" {
		s, err := parseSince(sinceStr, time.Now())
		if err != nil {
			die(asJSON, err.Error())
		}
		since = s
	}
	events, err := LoadEvents(since, limit)
	if err != nil {
		die(asJSON, "loading activity: "+err.Error())
	}
	if asJSON {
		printJSON(events)
		return
	}

	fmt.Println(p.String("\n" + LangMap["MsgActivityTitle"]).Bold().String())
	if len(events) == 0 {
		fmt.Println(LangMap["MsgNoActivity"])
		return
	}
	now := time.Now()
	for _, e := range events {
		fmt.Println(formatEventLine(e, now, true))
	}
	fmt.Println()
}

// formatEventLine renders one activity entry for terminal output.
func formatEventLine(e Event, now time.Time, color bool) string {
	ts := e.Time.Format("15:04")
	if e.Time.YearDay() != now.YearDay() || e.Time.Year() != now.Year() {
		ts = e.Time.Format("Jan 02 15:04")
	}
	line := fmt.Sprintf("%-12s %-8s %-7s [%s] %s", ts, e.Actor, e.Action, e.TaskID, e.Task)
	detail := ""
	if e.Detail != "" {
		detail = " — " + e.Detail
	}
	if !color {
		return line + detail
	}
	return fmt.Sprintf("%s %s %s [%s] %s%s",
		p.String(fmt.Sprintf("%-12s", ts)).Foreground(colorTag).String(),
		p.String(fmt.Sprintf("%-8s", e.Actor)).Foreground(colorID).String(),
		p.String(fmt.Sprintf("%-7s", e.Action)).Foreground(actionColor(e.Action)).String(),
		e.TaskID, e.Task,
		p.String(detail).Foreground(colorTag).String())
}

func actionColor(action string) termenv.Color {
	switch action {
	case "done":
		return colorDone
	case "start":
		return colorActive
	case "review":
		return colorReview
	case "rm", "block", "cancel":
		return colorHigh
	case "add":
		return colorPending
	default:
		return colorTag
	}
}

func handleStatus(args []string) {
	asJSON, _ := extractBoolFlag(args, "--json")
	requireInit(asJSON)
	tasks := mustLoadTasks(asJSON)
	s := computeStats(tasks, time.Now())

	if asJSON {
		printJSON(s)
		return
	}

	fmt.Println(p.String("\n--- STATUS SUMMARY ---").Bold().Foreground(colorID).String())
	if s.Total == 0 {
		fmt.Println("\n" + LangMap["StatusStartPrompt"])
		return
	}
	fmt.Printf("%-25s %d\n", LangMap["StatusTotal"], s.Total)
	fmt.Printf("%-25s %s\n", LangMap["StatusDone"], p.String(fmt.Sprintf("%d", s.Done)).Foreground(colorDone).String())
	fmt.Printf("%-25s %s\n", LangMap["StatusPending"], p.String(fmt.Sprintf("%d", s.Pending)).Foreground(colorPending).String())
	for _, c := range []struct {
		n     int
		label string
		color termenv.Color
	}{
		{s.InProgress, "In progress:", colorActive},
		{s.Review, "Waiting for review:", colorReview},
		{s.Blocked, "Blocked:", colorHigh},
		{s.Cancelled, "Cancelled:", colorTag},
	} {
		if c.n > 0 {
			fmt.Printf("%-25s %s\n", c.label, p.String(fmt.Sprintf("%d", c.n)).Foreground(c.color).String())
		}
	}
	if s.HighPriorityPending > 0 {
		fmt.Printf("%-25s %s\n", "High priority pending:", p.String(fmt.Sprintf("%d", s.HighPriorityPending)).Foreground(colorHigh).String())
	}
	if s.Overdue > 0 {
		fmt.Printf("%-25s %s\n", "Overdue:", p.String(fmt.Sprintf("%d", s.Overdue)).Foreground(colorOverdue).String())
	}
	barLen := 40
	filled := int(s.ProgressPct / 100 * float64(barLen))
	bar := p.String(strings.Repeat("█", filled)).Foreground(colorDone).String() + strings.Repeat("░", barLen-filled)
	fmt.Printf("%s %.1f%%\n[%s]\n", LangMap["StatusProgress"], s.ProgressPct, bar)
	for _, st := range []string{StatusInProgress, StatusReview, StatusBlocked} {
		for _, t := range tasks {
			if t.State() == st {
				extra := ""
				if st == StatusBlocked {
					extra = " " + blockedSummary(t)
				}
				fmt.Printf("%s [%s] %s%s\n", p.String(statusGlyph(st)).Foreground(statusColor(st)).Bold().String(), p.String(t.ID).Foreground(colorID).String(), t.Description, extra)
			}
		}
	}
	fmt.Println("--------------------------")
}

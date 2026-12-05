package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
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
	case "watch":
		handleWatch(os.Args[2:])
	case "serve":
		handleServe(os.Args[2:])
	case "statusline":
		handleStatusline(os.Args[2:])
	default:
		fmt.Fprintln(os.Stderr, LangMap["ErrUnknownCmd"], os.Args[1])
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
		{"scope done <ID> ['note']", LangMap["HelpDone"]},
		{"scope undo <ID>", LangMap["HelpUndo"]},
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
	}
	for _, c := range cmds {
		fmt.Printf("  %s %s\n", p.String(fmt.Sprintf("%-27s", c[0])).Bold().String(), c[1])
	}
	fmt.Println()
	fmt.Println(p.String("Flags:").Bold().String())
	fmt.Println("  -p high|medium|low             Set or filter by priority (add, edit, list)")
	fmt.Println("  -d YYYY-MM-DD|today|tomorrow   Set due date (add, edit)")
	fmt.Println("  +tag  @context                 Tag or context marker (add, edit, list)")
	fmt.Println("  --parent <ID>                  Make it a subtask of <ID> (add, edit)")
	fmt.Println("  --json                         Machine-readable output (no ANSI)")
	fmt.Println("  --all                          Include completed tasks (list, log)")
	fmt.Println("  --overdue                      Show only overdue tasks (list)")
	fmt.Println("  --clear-due / --clear-priority / --clear-parent   Remove a field (edit)")
	fmt.Println("  -n N  --since 2h|3d|DATE       Limit the activity feed (activity)")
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

// mutate runs fn as a locked read-modify-write (see UpdateTasks) and exits
// with an error message if it fails.
func mutate(asJSON bool, fn func(tasks []Task) ([]Task, []Event, error)) {
	if err := UpdateTasks(fn); err != nil {
		die(asJSON, err.Error())
	}
}

// --- PARTIAL ID LOOKUP ---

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

	if len(args) == 0 {
		die(asJSON, LangMap["ErrMissingDesc"])
	}
	if priorityVal != "" && !isValidPriority(priorityVal) {
		die(asJSON, fmt.Sprintf("invalid priority '%s': use high, medium, or low", priorityVal))
	}

	var dueDate *time.Time
	if dueDateStr != "" {
		d, err := parseDueDate(dueDateStr)
		if err != nil {
			die(asJSON, err.Error())
		}
		dueDate = d
	}

	description := args[0]
	var tags []string
	for _, arg := range args[1:] {
		if isTagArg(arg) {
			tags = append(tags, arg)
		} else {
			description += " " + arg
		}
	}

	newTask := Task{
		ID:          uuid.New().String()[:8],
		Description: description,
		Tags:        tags,
		Priority:    priorityVal,
		DueDate:     dueDate,
		CreatedAt:   time.Now(),
	}
	mutate(asJSON, func(tasks []Task) ([]Task, []Event, error) {
		if parentRef != "" {
			pidx, err := findTaskIndex(tasks, parentRef)
			if err != nil {
				return nil, nil, fmt.Errorf("parent: %w", err)
			}
			newTask.ParentID = tasks[pidx].ID
		}
		detail := ""
		if newTask.ParentID != "" {
			detail = "subtask of " + newTask.ParentID
		}
		return append(tasks, newTask), []Event{newEvent("add", newTask, detail)}, nil
	})

	if asJSON {
		printJSON(newTask)
		return
	}
	tagStr := p.String(strings.Join(tags, " ")).Foreground(colorTag).String()
	fmt.Printf(LangMap["MsgTaskAdded"]+"\n", newTask.ID, newTask.Description, tagStr)
}

func handleList(args []string) {
	asJSON, args := extractBoolFlag(args, "--json")
	requireInit(asJSON)
	showAll, args := extractBoolFlag(args, "--all")
	overdueOnly, args := extractBoolFlag(args, "--overdue")
	filterPriority, args := extractFlag(args, "-p")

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
		if !showAll && t.Done {
			continue
		}
		if filterPriority != "" && t.Priority != filterPriority {
			continue
		}
		if overdueOnly && (t.DueDate == nil || !t.DueDate.Before(now)) {
			continue
		}
		if len(filterTags) > 0 && !hasAnyTag(t, filterTags) {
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

	fmt.Println(p.String("\n" + LangMap["MsgListTitle"]).Bold().String())
	fmt.Println("ID       | P | DUE        | TASK")
	fmt.Println("---------|---|------------|--------------------------------")
	if len(filtered) == 0 {
		fmt.Println(" " + LangMap["MsgNoPending"])
	}
	for _, row := range orderedTree(filtered) {
		t := row.Task
		idStr := p.String(t.ID).Foreground(colorID).Bold().String()
		pStr := p.String(priorityLabel(t.Priority)).Foreground(priorityColor(t.Priority)).String()
		dueStr := dueDateDisplay(t.DueDate)

		prefix := ""
		if row.Depth > 0 {
			prefix = strings.Repeat("  ", row.Depth-1) + "└ "
		}
		marker := ""
		taskColor := colorPending
		switch t.State() {
		case "done":
			taskColor = colorDone
			marker = p.String("✓ ").Foreground(colorDone).String()
		case "in_progress":
			taskColor = colorActive
			marker = p.String("▶ ").Foreground(colorActive).Bold().String()
		}
		progress := ""
		if d, n := subtaskProgress(tasks, t.ID); n > 0 {
			progress = p.String(fmt.Sprintf(" (%d/%d)", d, n)).Foreground(colorTag).String()
		}
		tagStr := p.String(strings.Join(t.Tags, " ")).Foreground(colorTag).Italic().String()
		fmt.Printf("%-8s | %s | %s | %s%s%s%s %s\n",
			idStr, pStr, dueStr,
			prefix, marker,
			p.String(t.Description).Foreground(taskColor).String(),
			progress, tagStr)
	}
	fmt.Println("-------------------------------------------------")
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

func handleStart(args []string) {
	asJSON, args := extractBoolFlag(args, "--json")
	requireInit(asJSON)
	if len(args) == 0 {
		die(asJSON, LangMap["ErrMissingID"])
	}
	ref, note := idAndNote(args)
	var result Task
	mutate(asJSON, func(tasks []Task) ([]Task, []Event, error) {
		idx, err := findTaskIndex(tasks, ref)
		if err != nil {
			return nil, nil, err
		}
		t := &tasks[idx]
		if t.Done {
			return nil, nil, fmt.Errorf(LangMap["ErrTaskIsDone"], t.ID)
		}
		now := time.Now()
		var events []Event
		if !t.InProgress {
			t.InProgress = true
			t.StartedAt = &now
			events = append(events, newEvent("start", *t, note))
		} else if note != "" {
			events = append(events, newEvent("note", *t, note))
		}
		addNote(t, note, now)
		result = *t
		return tasks, events, nil
	})
	if asJSON {
		printJSON(result)
		return
	}
	fmt.Printf(LangMap["MsgTaskStarted"]+"\n", result.ID, result.Description)
}

func handleStop(args []string) {
	asJSON, args := extractBoolFlag(args, "--json")
	requireInit(asJSON)
	if len(args) == 0 {
		die(asJSON, LangMap["ErrMissingID"])
	}
	ref, note := idAndNote(args)
	var result Task
	mutate(asJSON, func(tasks []Task) ([]Task, []Event, error) {
		idx, err := findTaskIndex(tasks, ref)
		if err != nil {
			return nil, nil, err
		}
		t := &tasks[idx]
		now := time.Now()
		var events []Event
		if t.InProgress {
			t.InProgress = false
			t.StartedAt = nil
			events = append(events, newEvent("stop", *t, note))
		} else if note != "" {
			events = append(events, newEvent("note", *t, note))
		}
		addNote(t, note, now)
		result = *t
		return tasks, events, nil
	})
	if asJSON {
		printJSON(result)
		return
	}
	fmt.Printf(LangMap["MsgTaskStopped"]+"\n", result.ID)
}

func handleNote(args []string) {
	asJSON, args := extractBoolFlag(args, "--json")
	requireInit(asJSON)
	if len(args) == 0 {
		die(asJSON, LangMap["ErrMissingID"])
	}
	ref, note := idAndNote(args)
	if note == "" {
		die(asJSON, LangMap["ErrMissingNote"])
	}
	var result Task
	mutate(asJSON, func(tasks []Task) ([]Task, []Event, error) {
		idx, err := findTaskIndex(tasks, ref)
		if err != nil {
			return nil, nil, err
		}
		addNote(&tasks[idx], note, time.Now())
		result = tasks[idx]
		return tasks, []Event{newEvent("note", tasks[idx], note)}, nil
	})
	if asJSON {
		printJSON(result)
		return
	}
	fmt.Printf(LangMap["MsgNoteAdded"]+"\n", result.ID)
}

func handleDone(args []string) {
	asJSON, args := extractBoolFlag(args, "--json")
	requireInit(asJSON)
	if len(args) == 0 {
		die(asJSON, LangMap["ErrMissingID"])
	}
	ref, note := idAndNote(args)
	var result Task
	now := time.Now()
	mutate(asJSON, func(tasks []Task) ([]Task, []Event, error) {
		idx, err := findTaskIndex(tasks, ref)
		if err != nil {
			return nil, nil, err
		}
		t := &tasks[idx]
		var events []Event
		if !t.Done {
			t.Done = true
			t.InProgress = false
			t.CompletedAt = &now
			events = append(events, newEvent("done", *t, note))
		} else if note != "" {
			events = append(events, newEvent("note", *t, note))
		}
		addNote(t, note, now)
		result = *t
		return tasks, events, nil
	})
	if asJSON {
		printJSON(result)
		return
	}
	dateStr := p.String(now.Format("02 Jan 06")).Foreground(colorDone).String()
	fmt.Printf(LangMap["MsgTaskDone"]+"\n", result.ID, dateStr)
}

func handleUndo(args []string) {
	asJSON, args := extractBoolFlag(args, "--json")
	requireInit(asJSON)
	if len(args) == 0 {
		die(asJSON, LangMap["ErrMissingID"])
	}
	var result Task
	mutate(asJSON, func(tasks []Task) ([]Task, []Event, error) {
		idx, err := findTaskIndex(tasks, args[0])
		if err != nil {
			return nil, nil, err
		}
		t := &tasks[idx]
		var events []Event
		if t.Done || t.InProgress {
			events = append(events, newEvent("undo", *t, ""))
		}
		t.Done = false
		t.InProgress = false
		t.StartedAt = nil
		t.CompletedAt = nil
		result = *t
		return tasks, events, nil
	})
	if asJSON {
		printJSON(result)
		return
	}
	fmt.Printf(LangMap["MsgTaskUndo"]+"\n", result.ID)
}

func handleRemove(args []string) {
	asJSON, args := extractBoolFlag(args, "--json")
	requireInit(asJSON)
	if len(args) == 0 {
		die(asJSON, LangMap["ErrMissingID"])
	}
	var deleted Task
	mutate(asJSON, func(tasks []Task) ([]Task, []Event, error) {
		idx, err := findTaskIndex(tasks, args[0])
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
	clearDue, args := extractBoolFlag(args, "--clear-due")
	clearPriority, args := extractBoolFlag(args, "--clear-priority")
	clearParent, args := extractBoolFlag(args, "--clear-parent")

	if len(args) == 0 {
		die(asJSON, LangMap["ErrMissingID"])
	}
	if priorityVal != "" && !isValidPriority(priorityVal) {
		die(asJSON, fmt.Sprintf("invalid priority '%s': use high, medium, or low", priorityVal))
	}
	var dueDate *time.Time
	if dueDateStr != "" {
		d, err := parseDueDate(dueDateStr)
		if err != nil {
			die(asJSON, err.Error())
		}
		dueDate = d
	}

	partialID := args[0]
	var descParts, newTags []string
	for _, a := range args[1:] {
		if isTagArg(a) {
			newTags = append(newTags, a)
		} else {
			descParts = append(descParts, a)
		}
	}

	var result Task
	mutate(asJSON, func(tasks []Task) ([]Task, []Event, error) {
		idx, err := findTaskIndex(tasks, partialID)
		if err != nil {
			return nil, nil, err
		}
		t := &tasks[idx]
		var changes []string
		if priorityVal != "" {
			t.Priority = priorityVal
			changes = append(changes, "priority="+priorityVal)
		}
		if clearPriority {
			t.Priority = ""
			changes = append(changes, "priority cleared")
		}
		if dueDate != nil {
			t.DueDate = dueDate
			changes = append(changes, "due="+dueDate.Format("2006-01-02"))
		}
		if clearDue {
			t.DueDate = nil
			changes = append(changes, "due cleared")
		}
		if parentRef != "" {
			pidx, err := findTaskIndex(tasks, parentRef)
			if err != nil {
				return nil, nil, fmt.Errorf("parent: %w", err)
			}
			pid := tasks[pidx].ID
			if createsCycle(tasks, t.ID, pid) {
				return nil, nil, fmt.Errorf(LangMap["ErrParentCycle"], t.ID, pid)
			}
			t.ParentID = pid
			changes = append(changes, "parent="+pid)
		}
		if clearParent {
			t.ParentID = ""
			changes = append(changes, "parent cleared")
		}
		if len(descParts) > 0 {
			t.Description = strings.Join(descParts, " ")
			changes = append(changes, "description")
		}
		if len(newTags) > 0 {
			t.Tags = newTags
			changes = append(changes, "tags="+strings.Join(newTags, " "))
		}
		result = *t
		var events []Event
		if len(changes) > 0 {
			events = append(events, newEvent("edit", *t, strings.Join(changes, ", ")))
		}
		return tasks, events, nil
	})
	if asJSON {
		printJSON(result)
		return
	}
	fmt.Printf(LangMap["MsgTaskEdited"]+"\n", result.ID)
}

func stateMarker(t Task) string {
	switch t.State() {
	case "done":
		return LangMap["StatusDoneEmoji"]
	case "in_progress":
		return LangMap["StatusActiveEmoji"]
	default:
		return LangMap["StatusPendingEmoji"]
	}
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
	fmt.Printf("\n%s [%s] %s\n", stateMarker(t), p.String(t.ID).Foreground(colorID).Bold().String(), p.String(t.Description).Bold().String())
	fmt.Printf("  Status    : %s\n", strings.ReplaceAll(t.State(), "_", " "))
	if t.Priority != "" {
		fmt.Printf("  Priority  : %s\n", p.String(t.Priority).Foreground(priorityColor(t.Priority)).String())
	}
	if t.DueDate != nil {
		fmt.Printf("  Due       : %s\n", dueDateDisplay(t.DueDate))
	}
	if len(t.Tags) > 0 {
		fmt.Printf("  Tags      : %s\n", p.String(strings.Join(t.Tags, " ")).Foreground(colorTag).String())
	}
	if t.ParentID != "" {
		parent := t.ParentID
		if pidx, err := findTaskIndex(tasks, t.ParentID); err == nil {
			parent += " " + tasks[pidx].Description
		}
		fmt.Printf("  Parent    : %s\n", parent)
	}
	fmt.Printf("  Created   : %s\n", t.CreatedAt.Format("2006-01-02 15:04"))
	if t.InProgress && t.StartedAt != nil {
		fmt.Printf("  Started   : %s (%s)\n", t.StartedAt.Format("2006-01-02 15:04"), relTime(*t.StartedAt, time.Now()))
	}
	if t.Done && t.CompletedAt != nil {
		fmt.Printf("  Completed : %s\n", t.CompletedAt.Format("2006-01-02 15:04"))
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

	next := nextTask(tasks)
	if next == nil {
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
	if next.InProgress {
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
func taskMatches(t Task, query string) bool {
	if strings.Contains(strings.ToLower(t.Description), query) {
		return true
	}
	for _, tag := range t.Tags {
		if strings.Contains(strings.ToLower(tag), query) {
			return true
		}
	}
	for _, n := range t.Notes {
		if strings.Contains(strings.ToLower(n.Text), query) {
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
		statusColor := colorPending
		displayDate := t.CreatedAt.Format("02 Jan 06")
		switch t.State() {
		case "done":
			statusColor = colorDone
			if t.CompletedAt != nil {
				displayDate = t.CompletedAt.Format("02 Jan 06")
			}
		case "in_progress":
			statusColor = colorActive
		}
		tagStr := p.String(strings.Join(t.Tags, " ")).Foreground(colorTag).Italic().String()
		pStr := p.String(priorityLabel(t.Priority)).Foreground(priorityColor(t.Priority)).String()
		fmt.Printf("%s | %s | %-11s | %s | %s %s\n",
			p.String(stateMarker(t)).Foreground(statusColor).String(),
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
	line := fmt.Sprintf("%-12s %-8s %-6s [%s] %s", ts, e.Actor, e.Action, e.TaskID, e.Task)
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
		p.String(fmt.Sprintf("%-6s", e.Action)).Foreground(actionColor(e.Action)).String(),
		e.TaskID, e.Task,
		p.String(detail).Foreground(colorTag).String())
}

func actionColor(action string) termenv.Color {
	switch action {
	case "done":
		return colorDone
	case "start":
		return colorActive
	case "rm":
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
	if s.InProgress > 0 {
		fmt.Printf("%-25s %s\n", LangMap["StatusInProgress"], p.String(fmt.Sprintf("%d", s.InProgress)).Foreground(colorActive).String())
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
	for _, t := range tasks {
		if t.InProgress && !t.Done {
			fmt.Printf("%s [%s] %s\n", p.String("▶").Foreground(colorActive).Bold().String(), p.String(t.ID).Foreground(colorID).String(), t.Description)
		}
	}
	fmt.Println("--------------------------")
}

package main

import (
	"encoding/json"
	"fmt"
	"os"
	"sort"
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
	case "init":
		handleInit()
	case "add":
		handleAdd(os.Args[2:])
	case "list":
		handleList(os.Args[2:])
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
	case "status":
		handleStatus(os.Args[2:])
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
		{"scope done <ID>", LangMap["HelpDone"]},
		{"scope undo <ID>", LangMap["HelpUndo"]},
		{"scope rm <ID>", LangMap["HelpRemove"]},
		{"scope edit <ID> [opts]", LangMap["HelpEdit"]},
		{"scope show <ID>", LangMap["HelpShow"]},
		{"scope next", LangMap["HelpNext"]},
		{"scope search <query>", LangMap["HelpSearch"]},
		{"scope log", LangMap["HelpLog"]},
		{"scope status", LangMap["HelpStatus"]},
	}
	for _, c := range cmds {
		fmt.Printf("  %-28s %s\n", p.String(c[0]).Bold().String(), c[1])
	}
	fmt.Println()
	fmt.Println(p.String("Flags (available on most commands):").Bold().String())
	fmt.Println("  -p high|medium|low     Set or filter by priority")
	fmt.Println("  -d YYYY-MM-DD|today|tomorrow  Set due date")
	fmt.Println("  +tag  @context         Tag or context marker")
	fmt.Println("  --json                 Machine-readable output (no ANSI)")
	fmt.Println("  --all                  Include completed tasks (list, log)")
	fmt.Println("  --overdue              Show only overdue tasks (list)")
	fmt.Println("  --clear-due            Remove due date (edit)")
	fmt.Println("  --clear-priority       Remove priority (edit)")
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

func mustLoadTasks(asJSON bool) []Task {
	tasks, err := LoadTasks()
	if err != nil {
		die(asJSON, "loading tasks: "+err.Error())
	}
	return tasks
}

func mustSaveTasks(tasks []Task, asJSON bool) {
	if err := SaveTasks(tasks); err != nil {
		die(asJSON, "saving tasks: "+err.Error())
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
	if !CheckInit() {
		die(false, LangMap["ErrNotInit"])
	}
	asJSON, args := extractBoolFlag(args, "--json")
	priorityVal, args := extractFlag(args, "-p")
	dueDateStr, args := extractFlag(args, "-d")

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
		if strings.HasPrefix(arg, "+") || strings.HasPrefix(arg, "@") {
			tags = append(tags, arg)
		} else {
			description += " " + arg
		}
	}

	tasks := mustLoadTasks(asJSON)
	newTask := Task{
		ID:          uuid.New().String()[:8],
		Description: description,
		Tags:        tags,
		Priority:    priorityVal,
		DueDate:     dueDate,
		CreatedAt:   time.Now(),
	}
	tasks = append(tasks, newTask)
	mustSaveTasks(tasks, asJSON)

	if asJSON {
		data, _ := json.Marshal(newTask)
		fmt.Println(string(data))
		return
	}
	tagStr := p.String(strings.Join(tags, " ")).Foreground(colorTag).String()
	fmt.Printf(LangMap["MsgTaskAdded"]+"\n", newTask.ID, newTask.Description, tagStr)
}

func handleList(args []string) {
	if !CheckInit() {
		die(false, LangMap["ErrNotInit"])
	}
	asJSON, args := extractBoolFlag(args, "--json")
	showAll, args := extractBoolFlag(args, "--all")
	overdueOnly, args := extractBoolFlag(args, "--overdue")
	filterPriority, args := extractFlag(args, "-p")

	var filterTags []string
	for _, a := range args {
		if strings.HasPrefix(a, "+") || strings.HasPrefix(a, "@") {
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
		if len(filterTags) > 0 {
			matched := false
			for _, ft := range filterTags {
				for _, tt := range t.Tags {
					if tt == ft {
						matched = true
						break
					}
				}
				if matched {
					break
				}
			}
			if !matched {
				continue
			}
		}
		filtered = append(filtered, t)
	}
	filtered = sortTasks(filtered)

	if asJSON {
		if filtered == nil {
			filtered = []Task{}
		}
		data, _ := json.Marshal(filtered)
		fmt.Println(string(data))
		return
	}

	fmt.Println(p.String("\n"+LangMap["MsgListTitle"]).Bold().String())
	fmt.Println("ID       | P | DUE        | TASK")
	fmt.Println("---------|---|------------|--------------------------------")
	if len(filtered) == 0 {
		fmt.Println(" " + LangMap["MsgNoPending"])
	}
	for _, t := range filtered {
		idStr := p.String(t.ID).Foreground(colorID).Bold().String()
		pStr := p.String(priorityLabel(t.Priority)).Foreground(priorityColor(t.Priority)).String()
		dueStr := dueDateDisplay(t.DueDate)
		taskColor := colorPending
		if t.Done {
			taskColor = colorDone
		}
		tagStr := p.String(strings.Join(t.Tags, " ")).Foreground(colorTag).Italic().String()
		fmt.Printf("%-8s | %s | %s | %s %s\n",
			idStr, pStr, dueStr,
			p.String(t.Description).Foreground(taskColor).String(),
			tagStr)
	}
	fmt.Println("-------------------------------------------------")
}

func handleDone(args []string) {
	if !CheckInit() {
		die(false, LangMap["ErrNotInit"])
	}
	asJSON, args := extractBoolFlag(args, "--json")
	if len(args) == 0 {
		die(asJSON, LangMap["ErrMissingID"])
	}
	tasks := mustLoadTasks(asJSON)
	idx, err := findTaskIndex(tasks, args[0])
	if err != nil {
		die(asJSON, err.Error())
	}
	now := time.Now()
	tasks[idx].Done = true
	tasks[idx].CompletedAt = &now
	mustSaveTasks(tasks, asJSON)
	if asJSON {
		data, _ := json.Marshal(tasks[idx])
		fmt.Println(string(data))
		return
	}
	dateStr := p.String(now.Format("02 Jan 06")).Foreground(colorDone).String()
	fmt.Printf(LangMap["MsgTaskDone"]+"\n", tasks[idx].ID, dateStr)
}

func handleUndo(args []string) {
	if !CheckInit() {
		die(false, LangMap["ErrNotInit"])
	}
	asJSON, args := extractBoolFlag(args, "--json")
	if len(args) == 0 {
		die(asJSON, LangMap["ErrMissingID"])
	}
	tasks := mustLoadTasks(asJSON)
	idx, err := findTaskIndex(tasks, args[0])
	if err != nil {
		die(asJSON, err.Error())
	}
	tasks[idx].Done = false
	tasks[idx].CompletedAt = nil
	mustSaveTasks(tasks, asJSON)
	if asJSON {
		data, _ := json.Marshal(tasks[idx])
		fmt.Println(string(data))
		return
	}
	fmt.Printf(LangMap["MsgTaskUndo"]+"\n", tasks[idx].ID)
}

func handleRemove(args []string) {
	if !CheckInit() {
		die(false, LangMap["ErrNotInit"])
	}
	asJSON, args := extractBoolFlag(args, "--json")
	if len(args) == 0 {
		die(asJSON, LangMap["ErrMissingID"])
	}
	tasks := mustLoadTasks(asJSON)
	idx, err := findTaskIndex(tasks, args[0])
	if err != nil {
		die(asJSON, err.Error())
	}
	deleted := tasks[idx]
	tasks = append(tasks[:idx], tasks[idx+1:]...)
	mustSaveTasks(tasks, asJSON)
	if asJSON {
		data, _ := json.Marshal(deleted)
		fmt.Println(string(data))
		return
	}
	fmt.Printf(LangMap["MsgTaskRemoved"]+"\n", deleted.ID)
}

func handleEdit(args []string) {
	if !CheckInit() {
		die(false, LangMap["ErrNotInit"])
	}
	asJSON, args := extractBoolFlag(args, "--json")
	priorityVal, args := extractFlag(args, "-p")
	dueDateStr, args := extractFlag(args, "-d")
	clearDue, args := extractBoolFlag(args, "--clear-due")
	clearPriority, args := extractBoolFlag(args, "--clear-priority")

	if len(args) == 0 {
		die(asJSON, LangMap["ErrMissingID"])
	}
	if priorityVal != "" && !isValidPriority(priorityVal) {
		die(asJSON, fmt.Sprintf("invalid priority '%s': use high, medium, or low", priorityVal))
	}

	partialID := args[0]
	rest := args[1:]

	tasks := mustLoadTasks(asJSON)
	idx, err := findTaskIndex(tasks, partialID)
	if err != nil {
		die(asJSON, err.Error())
	}

	if priorityVal != "" {
		tasks[idx].Priority = priorityVal
	}
	if clearPriority {
		tasks[idx].Priority = ""
	}
	if dueDateStr != "" {
		d, parseErr := parseDueDate(dueDateStr)
		if parseErr != nil {
			die(asJSON, parseErr.Error())
		}
		tasks[idx].DueDate = d
	}
	if clearDue {
		tasks[idx].DueDate = nil
	}

	var descParts, newTags []string
	for _, a := range rest {
		if strings.HasPrefix(a, "+") || strings.HasPrefix(a, "@") {
			newTags = append(newTags, a)
		} else {
			descParts = append(descParts, a)
		}
	}
	if len(descParts) > 0 {
		tasks[idx].Description = strings.Join(descParts, " ")
	}
	if len(newTags) > 0 {
		tasks[idx].Tags = newTags
	}

	mustSaveTasks(tasks, asJSON)
	if asJSON {
		data, _ := json.Marshal(tasks[idx])
		fmt.Println(string(data))
		return
	}
	fmt.Printf(LangMap["MsgTaskEdited"]+"\n", tasks[idx].ID)
}

func handleShow(args []string) {
	if !CheckInit() {
		die(false, LangMap["ErrNotInit"])
	}
	asJSON, args := extractBoolFlag(args, "--json")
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
	emoji := LangMap["StatusPendingEmoji"]
	if t.Done {
		emoji = LangMap["StatusDoneEmoji"]
	}
	fmt.Printf("\n%s [%s] %s\n", emoji, p.String(t.ID).Foreground(colorID).Bold().String(), p.String(t.Description).Bold().String())
	if t.Priority != "" {
		fmt.Printf("  Priority  : %s\n", p.String(t.Priority).Foreground(priorityColor(t.Priority)).String())
	}
	if t.DueDate != nil {
		fmt.Printf("  Due       : %s\n", dueDateDisplay(t.DueDate))
	}
	if len(t.Tags) > 0 {
		fmt.Printf("  Tags      : %s\n", p.String(strings.Join(t.Tags, " ")).Foreground(colorTag).String())
	}
	fmt.Printf("  Created   : %s\n", t.CreatedAt.Format("2006-01-02 15:04"))
	if t.Done && t.CompletedAt != nil {
		fmt.Printf("  Completed : %s\n", t.CompletedAt.Format("2006-01-02 15:04"))
	}
	fmt.Println()
}

func handleNext(args []string) {
	if !CheckInit() {
		die(false, LangMap["ErrNotInit"])
	}
	asJSON, _ := extractBoolFlag(args, "--json")
	tasks := mustLoadTasks(asJSON)

	var pending []Task
	for _, t := range tasks {
		if !t.Done {
			pending = append(pending, t)
		}
	}
	if len(pending) == 0 {
		if asJSON {
			fmt.Println("null")
		} else {
			fmt.Println(LangMap["MsgNoPending"])
		}
		return
	}
	pending = sortTasks(pending)
	next := pending[0]
	if asJSON {
		data, _ := json.MarshalIndent(next, "", "  ")
		fmt.Println(string(data))
		return
	}
	idStr := p.String(next.ID).Foreground(colorID).Bold().String()
	tagStr := p.String(strings.Join(next.Tags, " ")).Foreground(colorTag).String()
	pStr := ""
	if next.Priority != "" {
		pStr = p.String("["+next.Priority+"] ").Foreground(priorityColor(next.Priority)).String()
	}
	dueStr := ""
	if next.DueDate != nil {
		dueStr = " " + dueDateDisplay(next.DueDate)
	}
	fmt.Printf("\nNext: [%s] %s%s %s%s\n\n", idStr, pStr, p.String(next.Description).Foreground(colorPending).String(), tagStr, dueStr)
}

func handleSearch(args []string) {
	if !CheckInit() {
		die(false, LangMap["ErrNotInit"])
	}
	asJSON, args := extractBoolFlag(args, "--json")
	if len(args) == 0 {
		die(asJSON, "missing search query")
	}
	query := strings.ToLower(strings.Join(args, " "))
	tasks := mustLoadTasks(asJSON)

	var results []Task
	for _, t := range tasks {
		if strings.Contains(strings.ToLower(t.Description), query) {
			results = append(results, t)
			continue
		}
		for _, tag := range t.Tags {
			if strings.Contains(strings.ToLower(tag), query) {
				results = append(results, t)
				break
			}
		}
	}

	if asJSON {
		if results == nil {
			results = []Task{}
		}
		data, _ := json.Marshal(results)
		fmt.Println(string(data))
		return
	}
	if len(results) == 0 {
		fmt.Printf("\nNo tasks found for '%s'.\n\n", query)
		return
	}
	fmt.Printf("\n%d result(s) for '%s':\n", len(results), query)
	for _, t := range results {
		emoji := LangMap["StatusPendingEmoji"]
		if t.Done {
			emoji = LangMap["StatusDoneEmoji"]
		}
		tagStr := p.String(strings.Join(t.Tags, " ")).Foreground(colorTag).String()
		fmt.Printf("  %s [%s] %s %s\n", emoji, p.String(t.ID).Foreground(colorID).Bold().String(), t.Description, tagStr)
	}
	fmt.Println()
}

func handleLog(args []string) {
	if !CheckInit() {
		die(false, LangMap["ErrNotInit"])
	}
	asJSON, _ := extractBoolFlag(args, "--json")
	tasks := mustLoadTasks(asJSON)

	if asJSON {
		if tasks == nil {
			tasks = []Task{}
		}
		data, _ := json.Marshal(tasks)
		fmt.Println(string(data))
		return
	}

	fmt.Println(p.String("\n"+LangMap["MsgLogTitle"]).Bold().String())
	if len(tasks) == 0 {
		fmt.Println(LangMap["MsgLogNoTasks"])
		return
	}
	fmt.Println(p.String("S | ID       | DATE       | P | TASK").Underline().String())
	for _, t := range tasks {
		emoji := LangMap["StatusPendingEmoji"]
		statusColor := colorPending
		displayDate := t.CreatedAt.Format("02 Jan 06")
		if t.Done {
			emoji = LangMap["StatusDoneEmoji"]
			statusColor = colorDone
			if t.CompletedAt != nil {
				displayDate = t.CompletedAt.Format("02 Jan 06")
			}
		}
		tagStr := p.String(strings.Join(t.Tags, " ")).Foreground(colorTag).Italic().String()
		pStr := p.String(priorityLabel(t.Priority)).Foreground(priorityColor(t.Priority)).String()
		fmt.Printf("%s | %-8s | %-11s | %s | %s %s\n",
			p.String(emoji).Foreground(statusColor).String(),
			p.String(t.ID).Bold().String(),
			displayDate,
			pStr,
			t.Description,
			tagStr)
	}
	fmt.Println("---------------------------------------------")
}

func handleStatus(args []string) {
	if !CheckInit() {
		die(false, LangMap["ErrNotInit"])
	}
	asJSON, _ := extractBoolFlag(args, "--json")
	tasks := mustLoadTasks(asJSON)

	doneCount, highCount, overdueCount := 0, 0, 0
	now := time.Now()
	for _, t := range tasks {
		if t.Done {
			doneCount++
		} else {
			if t.Priority == "high" {
				highCount++
			}
			if t.DueDate != nil && t.DueDate.Before(now) {
				overdueCount++
			}
		}
	}
	total := len(tasks)
	pending := total - doneCount
	var pct float64
	if total > 0 {
		pct = float64(doneCount) / float64(total) * 100
	}

	if asJSON {
		out := map[string]interface{}{
			"total":                 total,
			"done":                  doneCount,
			"pending":               pending,
			"high_priority_pending": highCount,
			"overdue":               overdueCount,
			"progress_pct":          pct,
		}
		data, _ := json.Marshal(out)
		fmt.Println(string(data))
		return
	}

	fmt.Println(p.String("\n--- STATUS SUMMARY ---").Bold().Foreground(colorID).String())
	if total == 0 {
		fmt.Println("\n" + LangMap["StatusStartPrompt"])
		return
	}
	fmt.Printf("%-25s %d\n", LangMap["StatusTotal"], total)
	fmt.Printf("%-25s %s\n", LangMap["StatusDone"], p.String(fmt.Sprintf("%d", doneCount)).Foreground(colorDone).String())
	fmt.Printf("%-25s %s\n", LangMap["StatusPending"], p.String(fmt.Sprintf("%d", pending)).Foreground(colorPending).String())
	if highCount > 0 {
		fmt.Printf("%-25s %s\n", "High priority pending:", p.String(fmt.Sprintf("%d", highCount)).Foreground(colorHigh).String())
	}
	if overdueCount > 0 {
		fmt.Printf("%-25s %s\n", "Overdue:", p.String(fmt.Sprintf("%d", overdueCount)).Foreground(colorOverdue).String())
	}
	barLen := 40
	filled := int(pct / 100 * float64(barLen))
	bar := p.String(strings.Repeat("█", filled)).Foreground(colorDone).String() + strings.Repeat("░", barLen-filled)
	fmt.Printf("%s %.1f%%\n[%s]\n", LangMap["StatusProgress"], pct, bar)
	fmt.Println("--------------------------")
}

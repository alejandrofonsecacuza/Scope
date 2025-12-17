package main

import (
	"fmt"
	"os"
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

func main() {
	if len(os.Args) < 2 {
		printHelp()
		return
	}

	command := os.Args[1]

	switch command {
	case "init":
		handleInit()
	case "add":
		handleAdd(os.Args[2:])
	case "list":
		handleList()
	case "done":
		handleDone(os.Args[2:])
	case "undo":
		handleUndo(os.Args[2:])
	case "rm":
		handleRemove(os.Args[2:])
	case "log":
		handleLog()
	case "status":
		handleStatus()
	default:
		fmt.Println(LangMap["ErrUnknownCmd"], command)
		printHelp()
	}
}

func printHelp() {
	fmt.Println(p.String("\n" + LangMap["HelpTitle"]).Bold().Foreground(colorID).String())
	fmt.Println(LangMap["HelpSeparator"])
	fmt.Printf("%-25s %s\n", p.String("scope init").Bold().String(), LangMap["HelpInit"])
	fmt.Printf("%-25s %s\n", p.String("scope add").Bold().String(), LangMap["HelpAdd"])
	fmt.Printf("%-25s %s\n", p.String("scope list").Bold().String(), LangMap["HelpList"])
	fmt.Printf("%-25s %s\n", p.String("scope done <ID>").Bold().String(), LangMap["HelpDone"])
	fmt.Printf("%-25s %s\n", p.String("scope undo <ID>").Bold().String(), LangMap["HelpUndo"])
	fmt.Printf("%-25s %s\n", p.String("scope rm <ID>").Bold().String(), LangMap["HelpRemove"])
	fmt.Printf("%-25s %s\n", p.String("scope log").Bold().String(), LangMap["HelpLog"])
	fmt.Printf("%-25s %s\n", p.String("scope status").Bold().String(), LangMap["HelpStatus"])
	fmt.Println(LangMap["HelpSeparator"])
}

// --- HELPER PARA BÚSQUEDA PARCIAL (TIPO DOCKER) ---
func findTaskIndex(tasks []Task, partialID string) (int, error) {
	var matchIndices []int
	for i, t := range tasks {
		if strings.HasPrefix(t.ID, partialID) {
			matchIndices = append(matchIndices, i)
		}
	}
	if len(matchIndices) == 0 {
		return -1, fmt.Errorf(LangMap["ErrTaskNotFound"], partialID)
	}
	if len(matchIndices) > 1 {
		var ids []string
		for _, idx := range matchIndices {
			ids = append(ids, tasks[idx].ID)
		}
		return -1, fmt.Errorf("Error: ID '%s' is ambiguous. Matches: %s", partialID, strings.Join(ids, ", "))
	}
	return matchIndices[0], nil
}

// --- HANDLERS ---

func handleInit() {
	if CheckInit() {
		fmt.Println(LangMap["MsgAlreadyInit"])
		return
	}
	if err := InitScope(); err != nil {
		fmt.Println("Error:", err)
		return
	}
	fmt.Println(LangMap["MsgInitSuccess"])
}

func handleAdd(args []string) {
	if !CheckInit() {
		fmt.Println(LangMap["ErrNotInit"])
		return
	}
	if len(args) == 0 {
		fmt.Println(LangMap["ErrMissingDesc"])
		return
	}

	description := args[0]
	var tags []string
	if len(args) > 1 {
		for _, arg := range args[1:] {
			if strings.HasPrefix(arg, "+") || strings.HasPrefix(arg, "@") {
				tags = append(tags, arg)
			} else {
				description += " " + arg
			}
		}
	}

	tasks, _ := LoadTasks()
	newID := uuid.New().String()[:8]
	newTask := Task{
		ID:          newID,
		Description: description,
		Done:        false,
		Tags:        tags,
		CreatedAt:   time.Now(),
	}
	tasks = append(tasks, newTask)
	SaveTasks(tasks)

	tagStr := p.String(strings.Join(tags, " ")).Foreground(colorTag).String()
	fmt.Printf(LangMap["MsgTaskAdded"]+"\n", newTask.ID, newTask.Description, tagStr)
}

func handleList() {
	if !CheckInit() {
		fmt.Println(LangMap["ErrNotInit"])
		return
	}
	tasks, _ := LoadTasks()
	fmt.Println(p.String("\n" + LangMap["MsgListTitle"]).Bold().String())
	fmt.Println("ID       | Task")
	fmt.Println("---------|----------------------")

	hasPending := false
	for _, t := range tasks {
		if !t.Done {
			hasPending = true
			idStr := p.String(t.ID).Foreground(colorID).Bold().String()
			tagStr := p.String(strings.Join(t.Tags, " ")).Foreground(colorTag).Italic().String()
			fmt.Printf("%-8s | %s %s\n", idStr, p.String(t.Description).Foreground(colorPending).String(), tagStr)
		}
	}
	if !hasPending {
		fmt.Println(LangMap["MsgNoPending"])
	}
	fmt.Println("-------------------------")
}

func handleDone(args []string) {
	if !CheckInit() || len(args) == 0 {
		fmt.Println(LangMap["ErrMissingID"])
		return
	}
	tasks, _ := LoadTasks()
	idx, err := findTaskIndex(tasks, args[0])
	if err != nil {
		fmt.Println(err)
		return
	}
	tasks[idx].Done = true
	tasks[idx].CompletedAt = time.Now()
	SaveTasks(tasks)
	dateStr := p.String(time.Now().Format("02 Jan 06")).Foreground(colorDone).String()
	fmt.Printf(LangMap["MsgTaskDone"]+"\n", tasks[idx].ID, dateStr)
}

func handleUndo(args []string) {
	if !CheckInit() || len(args) == 0 {
		fmt.Println(LangMap["ErrMissingID"])
		return
	}
	tasks, _ := LoadTasks()
	idx, err := findTaskIndex(tasks, args[0])
	if err != nil {
		fmt.Println(err)
		return
	}
	tasks[idx].Done = false
	tasks[idx].CompletedAt = time.Time{}
	SaveTasks(tasks)
	fmt.Printf(LangMap["MsgTaskUndo"]+"\n", tasks[idx].ID)
}

func handleRemove(args []string) {
	if !CheckInit() || len(args) == 0 {
		fmt.Println(LangMap["ErrMissingID"])
		return
	}
	tasks, _ := LoadTasks()
	idx, err := findTaskIndex(tasks, args[0])
	if err != nil {
		fmt.Println(err)
		return
	}
	deletedID := tasks[idx].ID
	tasks = append(tasks[:idx], tasks[idx+1:]...)
	SaveTasks(tasks)
	fmt.Printf(LangMap["MsgTaskRemoved"]+"\n", deletedID)
}

func handleLog() {
	if !CheckInit() {
		fmt.Println(LangMap["ErrNotInit"])
		return
	}
	tasks, _ := LoadTasks()
	fmt.Println(p.String("\n" + LangMap["MsgLogTitle"]).Bold().String())
	if len(tasks) == 0 {
		fmt.Println(LangMap["MsgLogNoTasks"])
		return
	}
	fmt.Println(p.String("S | ID       | DATE       | TASK DESCRIPTION").Underline().String())
	for _, t := range tasks {
		statusEmoji := LangMap["StatusPendingEmoji"]
		statusColor := colorPending
		displayDate := t.CreatedAt.Format("02 Jan 06")
		if t.Done {
			statusEmoji = LangMap["StatusDoneEmoji"]
			statusColor = colorDone
			displayDate = t.CompletedAt.Format("02 Jan 06")
		}
		tagStr := p.String(strings.Join(t.Tags, " ")).Foreground(colorTag).Italic().String()
		fmt.Printf("%s | %-8s | %-11s | %s %s\n",
			p.String(statusEmoji).Foreground(statusColor).String(),
			p.String(t.ID).Bold().String(),
			displayDate,
			t.Description,
			tagStr)
	}
	fmt.Println("--------------------------------")
}

func handleStatus() {
	if !CheckInit() {
		fmt.Println(LangMap["ErrNotInit"])
		return
	}
	tasks, _ := LoadTasks()
	fmt.Println(p.String("\n--- STATUS SUMMARY ---").Bold().Foreground(colorID).String())
	if len(tasks) == 0 {
		fmt.Println("\n" + LangMap["StatusStartPrompt"])
		return
	}
	doneCount := 0
	for _, t := range tasks {
		if t.Done {
			doneCount++
		}
	}
	total := len(tasks)
	pending := total - doneCount
	pct := (float64(doneCount) / float64(total)) * 100

	fmt.Printf("%-20s %d\n", LangMap["StatusTotal"], total)
	fmt.Printf("%-20s %s\n", LangMap["StatusDone"], p.String(fmt.Sprintf("%d", doneCount)).Foreground(colorDone).String())
	fmt.Printf("%-20s %s\n", LangMap["StatusPending"], p.String(fmt.Sprintf("%d", pending)).Foreground(colorPending).String())

	barLen := 40
	filled := int(pct / 100 * float64(barLen))
	bar := p.String(strings.Repeat("█", filled)).Foreground(colorDone).String() + strings.Repeat("░", barLen-filled)
	fmt.Printf("%s %.2f%% %s\n[%s]\n", LangMap["StatusProgress"], pct, LangMap["StatusBar"], bar)
	fmt.Println("--------------------------")
}
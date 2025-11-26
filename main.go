// main.go
package main

import (
    "fmt"
    "os"
    "strings"
    "time"
    
    "github.com/muesli/termenv" 
    "github.com/google/uuid" 
)

// --- VARIABLES GLOBALES DE ESTILO ---
var p = termenv.DefaultOutput()
var colorDone = p.Color("#00FF00")
var colorPending = p.Color("#FFA500")
var colorTag = p.Color("#808080")
var colorID = p.Color("#ADD8E6") 

// main function remains unchanged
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

// printHelp remains largely unchanged but ensures consistent spacing
func printHelp() {
    fmt.Println(p.String("\n" + LangMap["HelpTitle"]).Bold().Foreground(colorID).String())
    fmt.Println(LangMap["HelpSeparator"])
    // Alineación de comandos: usamos %-25s para el comando y luego el texto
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

func handleInit() {
    if CheckInit() {
        fmt.Println(LangMap["MsgAlreadyInit"])
        return
    }
    if err := InitScope(); err != nil {
        fmt.Println("Error al inicializar:", err)
        return
    }
    fmt.Println(LangMap["MsgInitSuccess"])
}

// handleAdd - Ahora genera un UUID de 8 caracteres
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
    
    // Generar un UUID único y usar los primeros 8 caracteres
	newID := uuid.New().String()[:8]

    newTask := Task{
        ID:          newID, // ID ahora es string
        Description: description,
        Done:        false,
        Tags:        tags,
        CreatedAt:   time.Now(),
    }

    tasks = append(tasks, newTask)
    SaveTasks(tasks)
    
    tagStr := strings.Join(tags, " ")
    // %s en el formato
    fmt.Printf(LangMap["MsgTaskAdded"] + "\n", newTask.ID, newTask.Description, p.String(tagStr).Foreground(colorTag).String())
}

// handleList - Usa ID string y fixed width %-8s
func handleList() {
    if !CheckInit() {
        fmt.Println(LangMap["ErrNotInit"])
        return
    }
    tasks, _ := LoadTasks()

    fmt.Println(p.String("\n" + LangMap["MsgListTitle"]).Bold().String())
    // Encabezado con ancho fijo: ID (8) | Task
    fmt.Println("ID       | Task")
    fmt.Println("---------|----------------------")
    
    hasPending := false
    for _, t := range tasks {
        if !t.Done {
            hasPending = true
            
            // Usar %-8s para la alineación
            idStr := p.String(t.ID).Foreground(colorID).Bold().String()
            tagStr := p.String(strings.Join(t.Tags, " ")).Foreground(colorTag).Italic().String()

            // %-8s asegura la alineación
            fmt.Printf("%-8s | %s %s\n", 
                        idStr, 
                        p.String(t.Description).Foreground(colorPending).String(), 
                        tagStr)
        }
    }
    
    if !hasPending {
        fmt.Println(LangMap["MsgNoPending"])
    }
    fmt.Println("-------------------------")
}

// handleDone - Usa ID string
func handleDone(args []string) {
    if !CheckInit() {
        fmt.Println(LangMap["ErrNotInit"])
        return
    }
    if len(args) == 0 {
        fmt.Println(LangMap["ErrMissingID"])
        return
    }

    taskID := args[0] // ID es ahora string

    tasks, _ := LoadTasks()
    found := false

    for i, t := range tasks {
        // Coincidencia de string
        if t.ID == taskID {
            tasks[i].Done = true
            tasks[i].CompletedAt = time.Now()
            found = true
            break
        }
    }

    if found {
        SaveTasks(tasks)
        dateStr := p.String(time.Now().Format("02 Jan 06")).Foreground(colorDone).String()
        fmt.Printf(LangMap["MsgTaskDone"] + "\n", taskID, dateStr) // %s
    } else {
        fmt.Printf(LangMap["ErrTaskNotFound"] + "\n", taskID) // %s
    }
}

// handleUndo - Usa ID string
func handleUndo(args []string) {
    if !CheckInit() {
        fmt.Println(LangMap["ErrNotInit"])
        return
    }
    if len(args) == 0 {
        fmt.Println(LangMap["ErrMissingID"])
        return
    }

    taskID := args[0] // ID es ahora string

    tasks, _ := LoadTasks()
    found := false

    for i, t := range tasks {
        if t.ID == taskID {
            tasks[i].Done = false
            tasks[i].CompletedAt = time.Time{}
            found = true
            break
        }
    }

    if found {
        SaveTasks(tasks)
        fmt.Printf(LangMap["MsgTaskUndo"] + "\n", taskID) // %s
    } else {
        fmt.Printf(LangMap["ErrTaskNotFound"] + "\n", taskID) // %s
    }
}

// handleRemove - Usa ID string
func handleRemove(args []string) {
    if !CheckInit() {
        fmt.Println(LangMap["ErrNotInit"])
        return
    }
    if len(args) == 0 {
        fmt.Println(LangMap["ErrMissingID"])
        return
    }

    taskID := args[0] // ID es ahora string

    tasks, _ := LoadTasks()
    found := false
    indexToRemove := -1

    for i, t := range tasks {
        if t.ID == taskID {
            indexToRemove = i
            found = true
            break
        }
    }

    if found {
        tasks = append(tasks[:indexToRemove], tasks[indexToRemove+1:]...)

        SaveTasks(tasks)
        fmt.Printf(LangMap["MsgTaskRemoved"] + "\n", taskID) // %s
    } else {
        fmt.Printf(LangMap["ErrTaskNotFound"] + "\n", taskID) // %s
    }
}


// handleLog - Usa Emojis, fixed width y muestra solo la fecha relevante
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

    // Encabezado de Log: S (Emoji) | ID (8) | DATE (11)
    fmt.Println(p.String("S | ID       | DATE       | TASK DESCRIPTION").Underline().String())

    for _, t := range tasks {
        statusEmoji := LangMap["StatusPendingEmoji"]
        statusColor := colorPending
        
        // Determinar qué fecha mostrar para la columna DATE
        displayDate := t.CreatedAt.Format("02 Jan 06") 

        if t.Done {
            statusEmoji = LangMap["StatusDoneEmoji"]
            statusColor = colorDone
            displayDate = t.CompletedAt.Format("02 Jan 06") 
        }
        
        tagStr := p.String(strings.Join(t.Tags, " ")).Foreground(colorTag).Italic().String()
        
        // Alineación Fija:
        // ID: %-8s
        // DATE: %-11s 
        fmt.Printf(
            "%s | %-8s | %-11s | %s %s\n",
            p.String(statusEmoji).Foreground(statusColor).String(), 
            p.String(t.ID).Bold().String(), 
            displayDate, 
            t.Description,
            tagStr,
        )
    }
    fmt.Println("--------------------------------")
}

// handleStatus - Corregido el encabezado y usa la alineación %-20s
func handleStatus() {
    if !CheckInit() {
        fmt.Println(LangMap["ErrNotInit"])
        return
    }
    tasks, _ := LoadTasks()

    totalTasks := len(tasks)
    
    // **CORRECCIÓN DEL ENCABEZADO**
    // Se añade un título claro antes de la tabla de datos.
    fmt.Println(p.String("\n--- STATUS SUMMARY ---").Bold().Foreground(colorID).String())
    
    if totalTasks == 0 {
        fmt.Println("\n" + LangMap["StatusStartPrompt"])
        return
    }

    doneCount := 0
    for _, t := range tasks {
        if t.Done {
            doneCount++
        }
    }

    pendingCount := totalTasks - doneCount
    
    completionPercentage := 0.0
    if totalTasks > 0 {
        completionPercentage = float64(doneCount) / float64(totalTasks) * 100
    }
    
    // Usamos %-20s para alinear las etiquetas (Total, Done, Pending)
    // El título de la tabla se ha movido fuera para usar un título más genérico.
    fmt.Printf("%-20s %s\n", LangMap["StatusTotal"], p.String(fmt.Sprintf("%d", totalTasks)).Bold().String())
    fmt.Printf("%-20s %s\n", LangMap["StatusDone"], p.String(fmt.Sprintf("%d", doneCount)).Foreground(colorDone).Bold().String())
    fmt.Printf("%-20s %s\n", LangMap["StatusPending"], p.String(fmt.Sprintf("%d", pendingCount)).Foreground(colorPending).Bold().String())
    
    // Barra de progreso y porcentaje
    barLength := 40
    filled := int(completionPercentage / 100 * float64(barLength))
    
    bar := p.String(strings.Repeat("█", filled)).Background(colorDone).String() + strings.Repeat("░", barLength - filled)
    
    fmt.Printf("%s %.2f%% %s\n", 
        p.String(LangMap["StatusProgress"]).Bold().String(), 
        completionPercentage,
        p.String(LangMap["StatusBar"]).String(),
    )
    fmt.Printf("[%s]\n", bar)
    fmt.Println("--------------------------")
}
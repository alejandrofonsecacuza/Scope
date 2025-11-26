// language.go
package main

// LangMap contains all text strings for the English language output.
var LangMap = map[string]string{
	// Help & UI
	"HelpTitle":       "🔭 Scope (Git-like CLI Project Manager)",
	"HelpSeparator":   "----------------------------------------------------------",
	"HelpInit":        "scope init             -> Initialize scope in this folder",
	"HelpAdd":         "scope add 'Text' +tag  -> Add a new task (accepts +tags/@context)",
	"HelpList":        "scope list             -> View pending tasks",
	"HelpDone":        "scope done <ID>        -> Mark task as done",
	"HelpUndo":        "scope undo <ID>        -> Unmark task (return to pending)",
	"HelpRemove":      "scope rm <ID>          -> Permanently remove task",
	"HelpLog":         "scope log              -> View full task history (done and pending)",
	"HelpStatus":      "scope status           -> View progress summary and statistics",

	// Errors and Messages
	"ErrUnknownCmd":   "Unknown command: ",
	"ErrNotInit":      "Scope not initialized. Run 'scope init' first.",
	"ErrMissingDesc":  "Missing task description.",
	"ErrMissingID":    "Error: Must specify the task ID.",
	"ErrIDNotNumber":  "Error: ID must be a valid task identifier.", // Mensaje genérico, ya no solo números
	"ErrTaskNotFound": "Error: Task with ID %s not found.", // %d a %s
	"MsgAlreadyInit":  "Scope is already initialized here.",
	"MsgInitSuccess":  "Scope repository initialized 🔭",
	"MsgTaskAdded":    "Task added: [%s] %s %s", // %d a %s
	"MsgTaskDone":     "✅ Task [%s] marked as done on %s.", // %d a %s
	"MsgTaskUndo":     "↩️ Task [%s] unmarked, returned to Pending.", // %d a %s
	"MsgTaskRemoved":  "🗑️ Task [%s] permanently removed. (Its ID will not be reused)", // %d a %s
	"MsgNoPending":    "No pending tasks! Scope is clean. 🎉",
	
	// Status Strings (Emojis de ancho fijo)
	"StatusPendingEmoji": "🟡",
	"StatusDoneEmoji":    "✅",
	"MsgLogCompleted": " | Completed: %s",
	
	// Status Titles
	"StatusTotal":       "Total Tasks:",
	"StatusDone":        "Done Tasks:",
	"StatusPending":     "Pending Tasks:",
	"StatusProgress":    "Progress:",
	"StatusStartPrompt": "🎯 Progress: 0 tasks recorded. Start with 'scope add'.",
	"StatusBar":         "Bar:",
}
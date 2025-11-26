// model.go
package main

import "time"

// Task defines the structure for a project task.
type Task struct {
	ID          string    `json:"id"` // ¡Cambiado a string para UUID!
	Description string    `json:"description"`
	Done        bool      `json:"done"`
	Tags        []string  `json:"tags"`
	Notes       string    `json:"notes"`
	CreatedAt   time.Time `json:"created_at"`
	CompletedAt time.Time `json:"completed_at,omitempty"`
}
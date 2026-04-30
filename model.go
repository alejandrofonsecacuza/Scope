package main

import "time"

type Task struct {
	ID          string     `json:"id"`
	Description string     `json:"description"`
	Done        bool       `json:"done"`
	Tags        []string   `json:"tags"`
	Priority    string     `json:"priority,omitempty"`
	DueDate     *time.Time `json:"due_date,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	CompletedAt *time.Time `json:"completed_at,omitempty"`
}

package main

import (
	"encoding/json"
	"os"
)

const DataDir = ".scope"
const DataFile = ".scope/tasks.json"

func CheckInit() bool {
	_, err := os.Stat(DataDir)
	return !os.IsNotExist(err)
}

func InitScope() error {
	if err := os.Mkdir(DataDir, 0755); err != nil {
		return err
	}
	return SaveTasks([]Task{})
}

func SaveTasks(tasks []Task) error {
	data, err := json.MarshalIndent(tasks, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(DataFile, data, 0644)
}

func LoadTasks() ([]Task, error) {
	data, err := os.ReadFile(DataFile)
	if err != nil {
		return nil, err
	}
	var tasks []Task
	if err = json.Unmarshal(data, &tasks); err != nil {
		return nil, err
	}
	// Normalize zero-value completed_at from older schema to nil.
	for i := range tasks {
		if tasks[i].CompletedAt != nil && tasks[i].CompletedAt.IsZero() {
			tasks[i].CompletedAt = nil
		}
	}
	return tasks, nil
}
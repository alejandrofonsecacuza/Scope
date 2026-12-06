package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
)

const DataDir = ".scope"
const DataFile = ".scope/tasks.json"
const EventsFile = ".scope/events.jsonl"
const LockFile = ".scope/lock"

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

// SaveTasks writes the task list atomically: it writes a temp file in the same
// directory and renames it over tasks.json, so concurrent readers (watch,
// serve, statusline) never observe a half-written file.
func SaveTasks(tasks []Task) error {
	for i := range tasks {
		tasks[i].normalize()
	}
	data, err := json.MarshalIndent(tasks, "", "  ")
	if err != nil {
		return err
	}
	tmp, err := os.CreateTemp(DataDir, "tasks-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	cleanup := func() { _ = os.Remove(tmpName) }
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		cleanup()
		return err
	}
	if err := tmp.Close(); err != nil {
		cleanup()
		return err
	}
	if err := os.Chmod(tmpName, 0644); err != nil {
		cleanup()
		return err
	}
	if err := os.Rename(tmpName, filepath.FromSlash(DataFile)); err != nil {
		cleanup()
		return err
	}
	return nil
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
		tasks[i].normalize() // derive status for files written before v4.2
	}
	return tasks, nil
}

// UpdateTasks runs a read-modify-write cycle under an exclusive lock on
// .scope/lock, so an agent and a human (or two agents) writing at the same
// time cannot lose each other's changes. fn returns the new task list and the
// events to append to the activity log. If fn returns an error nothing is
// written.
func UpdateTasks(fn func(tasks []Task) ([]Task, []Event, error)) error {
	unlock, err := lockScope()
	if err != nil {
		return fmt.Errorf("locking %s: %w", LockFile, err)
	}
	defer unlock()

	tasks, err := LoadTasks()
	if err != nil {
		return fmt.Errorf("loading tasks: %w", err)
	}
	tasks, events, err := fn(tasks)
	if err != nil {
		return err
	}
	if err := SaveTasks(tasks); err != nil {
		return fmt.Errorf("saving tasks: %w", err)
	}
	if err := appendEvents(events); err != nil {
		return fmt.Errorf("writing activity log: %w", err)
	}
	return nil
}

func openLockFile() (*os.File, error) {
	return os.OpenFile(LockFile, os.O_CREATE|os.O_RDWR, 0644)
}

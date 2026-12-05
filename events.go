package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Event is one line of the append-only activity log (.scope/events.jsonl).
type Event struct {
	Time   time.Time `json:"ts"`
	Actor  string    `json:"actor"`
	Action string    `json:"action"` // add, start, stop, done, undo, edit, rm, note
	TaskID string    `json:"task_id"`
	Task   string    `json:"task"` // description at the time of the event
	Detail string    `json:"detail,omitempty"`
}

// currentActor identifies who is running the command: $SCOPE_ACTOR if set,
// "claude" inside Claude Code (which exports CLAUDECODE=1), else "human".
func currentActor() string {
	if a := strings.TrimSpace(os.Getenv("SCOPE_ACTOR")); a != "" {
		return a
	}
	if os.Getenv("CLAUDECODE") == "1" {
		return "claude"
	}
	return "human"
}

func newEvent(action string, t Task, detail string) Event {
	return Event{
		Time:   time.Now(),
		Actor:  currentActor(),
		Action: action,
		TaskID: t.ID,
		Task:   t.Description,
		Detail: detail,
	}
}

// appendEvents appends events to the log. Callers hold the scope lock.
func appendEvents(events []Event) error {
	if len(events) == 0 {
		return nil
	}
	f, err := os.OpenFile(EventsFile, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0644)
	if err != nil {
		return err
	}
	defer f.Close()
	var b strings.Builder
	for _, e := range events {
		data, err := json.Marshal(e)
		if err != nil {
			return err
		}
		b.Write(data)
		b.WriteByte('\n')
	}
	_, err = f.WriteString(b.String())
	return err
}

// LoadEvents returns events at or after since (zero = no limit), oldest first,
// keeping only the last `limit` entries when limit > 0. A missing log is not
// an error, and malformed lines are skipped.
func LoadEvents(since time.Time, limit int) ([]Event, error) {
	f, err := os.Open(EventsFile)
	if os.IsNotExist(err) {
		return []Event{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()

	events := []Event{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64*1024), 4*1024*1024)
	for sc.Scan() {
		var e Event
		if json.Unmarshal(sc.Bytes(), &e) != nil {
			continue
		}
		if !since.IsZero() && e.Time.Before(since) {
			continue
		}
		events = append(events, e)
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	if limit > 0 && len(events) > limit {
		events = events[len(events)-limit:]
	}
	return events, nil
}

// parseSince accepts a Go duration ("90m", "2h"), a day count ("3d"), or a
// date (YYYY-MM-DD) and returns the absolute start time.
func parseSince(s string, now time.Time) (time.Time, error) {
	if strings.HasSuffix(s, "d") {
		if n, err := strconv.Atoi(strings.TrimSuffix(s, "d")); err == nil && n >= 0 {
			return now.AddDate(0, 0, -n), nil
		}
	}
	if d, err := time.ParseDuration(s); err == nil && d >= 0 {
		return now.Add(-d), nil
	}
	if t, err := time.ParseInLocation("2006-01-02", s, now.Location()); err == nil {
		return t, nil
	}
	return time.Time{}, fmt.Errorf("invalid --since '%s': use e.g. 30m, 2h, 3d or YYYY-MM-DD", s)
}

// relTime renders a short relative time like "just now", "5m ago", "3h ago".
func relTime(t, now time.Time) string {
	d := now.Sub(t)
	switch {
	case d < 0:
		return "just now"
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
}

# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What This Project Is

Scope is a minimal, Git-inspired CLI task manager written in Go. It stores tasks as plain JSON in a `.scope/` directory (created per-project via `scope init`), supports partial ID matching (Docker-style), priorities, due dates, tags (`+tag`, `@context`), and commands mirroring Git's UX. It is designed to be operated by AI agents via `--json` output mode.

## Build & Install

```bash
go build -ldflags "-X main.version=4.0.0" -o scope
sudo cp scope /usr/local/bin/scope
```

To release a new version, change the version string in the `-ldflags` flag. The source default (`var version = "dev"`) is only used when building without ldflags.

Run tests:

```bash
go test ./... -v
```

Tests cover flag parsing, ID lookup, date parsing, sort order, and priority validation. The live data lives in `.scope/tasks.json` and is safe to inspect or edit directly.

## Agent-Oriented Design

Every command supports `--json` for machine-readable output (no ANSI codes):
- On success: outputs the affected task(s) or stats as JSON to stdout.
- On error: outputs `{"error": "message"}` to stdout and exits with code **1**.
- Exit code 0 = success, 1 = error. Agents should check both exit code and parse stdout.

`scope next --json` returns `null` (not an error) when there are no pending tasks.

## Commands

| Command | Purpose |
|---|---|
| `scope init` | Create `.scope/` and initialize `tasks.json` |
| `scope add 'desc' [opts]` | Add task with optional metadata |
| `scope list [filters]` | List tasks, sorted by priority then due date |
| `scope done <ID-prefix>` | Mark task complete |
| `scope undo <ID-prefix>` | Revert to pending |
| `scope rm <ID-prefix>` | Permanently delete |
| `scope edit <ID-prefix> [opts]` | Update task fields in place |
| `scope show <ID-prefix>` | Full details of one task |
| `scope next` | Highest-priority pending task |
| `scope search <query>` | Full-text search (descriptions + tags) |
| `scope log` | Full history (all statuses) |
| `scope status` | Aggregate stats |

### Flags

| Flag | Commands | Effect |
|---|---|---|
| `--json` | all | Machine-readable JSON output |
| `-p high\|medium\|low` | add, edit, list | Set or filter priority |
| `-d YYYY-MM-DD\|today\|tomorrow` | add, edit | Set due date |
| `+tag @context` | add, edit, list | Tag or filter by tag |
| `--all` | list, log | Include completed tasks |
| `--overdue` | list | Only tasks past due date |
| `--clear-due` | edit | Remove due date |
| `--clear-priority` | edit | Remove priority |

### status --json shape

```json
{
  "total": 5, "done": 2, "pending": 3,
  "high_priority_pending": 1, "overdue": 0, "progress_pct": 40.0
}
```

## Architecture

Four source files with clear single responsibilities:

- **`main.go`** — All command handlers, flag parsing helpers (`extractFlag`, `extractBoolFlag`), sorting, and display logic. Each handler follows the pattern: extract `--json` first → extract other flags → validate → load tasks → mutate → save → output.
- **`model.go`** — Single `Task` struct: `ID` (8-char UUID prefix), `Description`, `Done`, `Tags []string`, `Priority` (high/medium/low/empty), `DueDate *time.Time`, `CreatedAt`, `CompletedAt *time.Time`. Both pointer fields are `omitempty` so they disappear from JSON when unset.
- **`storage.go`** — `CheckInit`, `InitScope`, `LoadTasks`, `SaveTasks`. All persistence is plain JSON at `.scope/tasks.json`. `LoadTasks` normalizes zero-value `CompletedAt` pointers from older schema versions to `nil`.
- **`language.go`** — `LangMap` holding all user-facing strings, structured for future localization.

### ID System

Task IDs are the first 8 characters of a UUID v4. `findTaskIndex` accepts any unambiguous prefix and errors on collision — same pattern as Docker container IDs.

### Sort Order

`sortTasks` orders by: priority rank (high → medium → low → unset), then soonest due date first (nil last), then `created_at` ascending.

### Dependencies

Only two direct: `github.com/google/uuid` (ID generation) and `github.com/muesli/termenv` (cross-platform terminal color). Go 1.21+ built-ins (`min`, `max`) are available.

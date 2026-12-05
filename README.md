# Scope

A minimal, Git-inspired CLI task manager built to be operated by AI agents and humans alike.

[![CI](https://github.com/alejandrofonsecacuza/scope/actions/workflows/ci.yml/badge.svg)](https://github.com/alejandrofonsecacuza/scope/actions/workflows/ci.yml)
[![Go Version](https://img.shields.io/badge/go-%3E%3D1.25-blue)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)
[![Version](https://img.shields.io/badge/version-4.1.0-brightgreen)](https://github.com/alejandrofonsecacuza/scope/releases)

---

## Why Scope

Most task managers are built for humans reading a UI. Scope is built for **both humans and AI agents** running commands.

Every command outputs clean, parseable JSON with `--json`. Errors always return `{"error": "message"}` on stdout with exit code 1. Success is exit code 0. No ANSI codes, no decorative text, no ambiguity — an agent can drive the full workflow without any screen-scraping.

```bash
# An agent checks what to do next
scope next --json
# {"id":"a3f9c12b","description":"Implement token refresh","priority":"high",...}

# Marks it done and gets the updated task back
scope done a3f --json
# {"id":"a3f9c12b","done":true,"completed_at":"2026-05-01T11:30:00-03:00",...}

# Gets a full project snapshot
scope status --json
# {"total":8,"done":3,"pending":5,"high_priority_pending":2,"overdue":1,"progress_pct":37.5}
```

---

## Features

- **Partial ID matching** — Docker-style: `scope done a3f` instead of typing the full 8-character ID.
- **Priorities** — `high`, `medium`, `low`. List auto-sorts by priority then due date.
- **Due dates** — `today`, `tomorrow`, or `YYYY-MM-DD`. Overdue tasks are highlighted in red.
- **Tags and contexts** — `+tag` and `@context`, filterable from `scope list`.
- **JSON mode** — Every command supports `--json`. No ANSI, no decoration, fully parseable.
- **In progress, notes and subtasks** — `scope start`, `scope note`, `--parent`: see what is being worked on, why, and how far along each goal is.
- **Activity feed** — every change is appended to `.scope/events.jsonl` with who made it (`claude` or `human`); read it with `scope activity`.
- **Live views for humans** — `scope watch` (terminal), `scope serve` (web page) and `scope statusline` (Claude Code status line) update the moment a task changes.
- **Safe concurrent writes** — writes are atomic and serialized with a file lock, so an agent and a human (or several agents) can work at the same time without losing changes.
- **Single binary** — No runtime dependencies. Data lives in `.scope/`.

---

## Installation

Requires **Go 1.25** or later.

```bash
git clone https://github.com/alejandrofonsecacuza/scope.git
cd scope
go build -ldflags "-X main.version=4.1.0" -o scope
sudo mv scope /usr/local/bin/scope
```

Or download a prebuilt binary from the [releases page](https://github.com/alejandrofonsecacuza/scope/releases).

Verify:

```bash
scope --version
# scope v4.1.0
```

---

## Quick start

```bash
# Initialize in your project directory
scope init

# Add tasks
scope add 'Implement OAuth flow' -p high -d 2026-05-10 +auth @backend
scope add 'Write tests' -p medium +tests
scope add 'Update docs' -p low

# See what to work on next
scope next

# Work on it, leave a note, finish with a summary (partial IDs are fine)
scope start a3f
scope note a3f 'Using PKCE, the provider requires it'
scope done a3f 'OAuth flow merged with tests'

# Project summary
scope status
```

---

## Commands

| Command | Description |
|---|---|
| `scope init` | Initialize scope in the current directory |
| `scope add 'desc' [opts]` | Add a task |
| `scope list [filters]` | List pending tasks as a tree, sorted by priority |
| `scope start <ID> ['note']` | Mark a task as in progress |
| `scope stop <ID> ['note']` | Pause an in-progress task |
| `scope note <ID> 'text'` | Attach a note to a task |
| `scope done <ID> ['note']` | Mark a task complete, optionally with a closing note |
| `scope undo <ID>` | Revert a task to pending |
| `scope rm <ID>` | Permanently delete a task |
| `scope edit <ID> [opts]` | Edit a task in place |
| `scope show <ID>` | Full details of one task |
| `scope next` | In-progress task, else highest-priority pending leaf task |
| `scope search <query>` | Full-text search across descriptions, tags and notes |
| `scope log` | All tasks, any status |
| `scope activity [-n N] [--since 2h]` | Activity feed: who did what, when |
| `scope status` | Progress summary |
| `scope watch` | Live terminal dashboard |
| `scope serve [--port 7420]` | Live web dashboard |
| `scope statusline` | One-line summary for the Claude Code status line |
| `scope --version` | Print installed version |

### Flags

| Flag | Commands | Effect |
|---|---|---|
| `--json` | all except `init`, `watch`, `serve`, `statusline` | Machine-readable JSON output |
| `-p high\|medium\|low` | `add`, `edit`, `list` | Set or filter by priority |
| `-d YYYY-MM-DD\|today\|tomorrow` | `add`, `edit` | Set due date |
| `+tag @context` | `add`, `edit`, `list` | Add or filter by tag |
| `--all` | `list`, `log` | Include completed tasks |
| `--overdue` | `list` | Only past-due tasks |
| `--parent <ID>` | `add`, `edit` | Make the task a subtask of `<ID>` |
| `--clear-due` | `edit` | Remove due date |
| `--clear-priority` | `edit` | Remove priority |
| `--clear-parent` | `edit` | Make the task top-level again |
| `-n N`, `--since 2h\|3d\|DATE` | `activity` | Limit the feed (`-n 0` = all) |
| `--port N`, `--host H` | `serve` | Listen address (default `127.0.0.1:7420`) |

---

## JSON contract

All `--json` output goes to stdout. Exit codes are the source of truth.

| Outcome | Exit code | Stdout |
|---|---|---|
| Success | 0 | Task object, array, or stats |
| Error | 1 | `{"error": "message"}` |

`scope next --json` returns `null` (not an error) when there are no pending tasks.

### Task object

```json
{
  "id": "a3f9c12b",
  "description": "Implement OAuth flow",
  "done": false,
  "in_progress": true,
  "tags": ["+auth", "@backend"],
  "priority": "high",
  "due_date": "2026-05-10T23:59:59-03:00",
  "parent": "7c01d2e4",
  "notes": [{"text": "Using PKCE", "actor": "claude", "created_at": "2026-04-30T10:40:00-03:00"}],
  "created_at": "2026-04-30T10:00:00-03:00",
  "started_at": "2026-04-30T10:05:00-03:00"
}
```

Fields `in_progress`, `priority`, `due_date`, `parent`, `notes`, `started_at` and `completed_at` are omitted from JSON when not set.

### Status object

```json
{
  "total": 8,
  "done": 3,
  "pending": 5,
  "in_progress": 1,
  "high_priority_pending": 2,
  "overdue": 1,
  "progress_pct": 37.5
}
```

---

## Following an agent's progress

When an agent drives scope, these views let you watch along without reading the transcript.

```bash
scope watch                # full-screen terminal dashboard, redraws as tasks change (q to quit)
scope watch --once         # print one frame and exit
scope serve                # web dashboard at http://127.0.0.1:7420, pushed live to the browser
scope activity --since 1h  # what happened in the last hour, and who did it
```

Both dashboards show the task in progress with its latest notes, the plan as a tree with subtask progress, recently finished work and the activity feed. `scope serve` is read-only and listens on `127.0.0.1` only by default; it has no authentication, so think twice before using `--host 0.0.0.0`.

Who made each change is recorded automatically: `claude` when the command runs inside Claude Code (which sets `CLAUDECODE=1`), `human` otherwise. Set `SCOPE_ACTOR=name` to override it, for example for a CI job or a second agent.

### Claude Code status line

`scope statusline` prints a one-line summary such as `scope 3/8 ▶ Implement refresh endpoint` and prints nothing outside a scope project. Add it to `~/.claude/settings.json`:

```json
{
  "statusLine": { "type": "command", "command": "scope statusline" }
}
```

---

## Using scope with AI agents (Claude Code)

Copy `.claude/commands/scope.md` from this repo to `~/.claude/commands/` to add `/scope` as a global custom command in Claude Code. The command teaches the agent when and how to use scope, including the full JSON contract and standard workflows.

```bash
cp .claude/commands/scope.md ~/.claude/commands/scope.md
```

Then in any Claude Code session, type `/scope` to load the instructions.

---

## Building with a specific version

The version is injected at build time — the source code has no hardcoded version string:

```bash
go build -ldflags "-X main.version=4.1.0" -o scope
```

---

## Contributing

1. Fork the repository.
2. Create a branch: `git checkout -b feat/your-feature`.
3. Commit your changes: `git commit -m 'feat: description'`.
4. Open a pull request.

## License

MIT. See [LICENSE](LICENSE) for details.

<center><img src="img/icon.png"/></center>

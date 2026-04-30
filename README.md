# Scope

A minimal, Git-inspired CLI task manager built to be operated by AI agents and humans alike.

[![CI](https://github.com/alejandrofonsecacuza/scope/actions/workflows/ci.yml/badge.svg)](https://github.com/alejandrofonsecacuza/scope/actions/workflows/ci.yml)
[![Go Version](https://img.shields.io/badge/go-%3E%3D1.21-blue)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)
[![Version](https://img.shields.io/badge/version-4.0.0-brightgreen)](https://github.com/alejandrofonsecacuza/scope/releases)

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
- **Immutable log** — `scope log` shows the full history with timestamps.
- **Single binary** — No runtime dependencies. Data lives in `.scope/tasks.json`.

---

## Installation

Requires **Go 1.21** or later.

```bash
git clone https://github.com/alejandrofonsecacuza/scope.git
cd scope
go build -ldflags "-X main.version=4.0.0" -o scope
sudo mv scope /usr/local/bin/scope
```

Or download a prebuilt binary from the [releases page](https://github.com/alejandrofonsecacuza/scope/releases).

Verify:

```bash
scope --version
# scope v4.0.0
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

# Mark done (partial ID is fine)
scope done a3f

# Project summary
scope status
```

---

## Commands

| Command | Description |
|---|---|
| `scope init` | Initialize scope in the current directory |
| `scope add 'desc' [opts]` | Add a task |
| `scope list [filters]` | List pending tasks, sorted by priority |
| `scope done <ID>` | Mark a task complete |
| `scope undo <ID>` | Revert a task to pending |
| `scope rm <ID>` | Permanently delete a task |
| `scope edit <ID> [opts]` | Edit a task in place |
| `scope show <ID>` | Full details of one task |
| `scope next` | Highest-priority pending task |
| `scope search <query>` | Full-text search across descriptions and tags |
| `scope log` | Full history (all statuses) |
| `scope status` | Progress summary |
| `scope --version` | Print installed version |

### Flags

| Flag | Commands | Effect |
|---|---|---|
| `--json` | all | Machine-readable JSON output |
| `-p high\|medium\|low` | `add`, `edit`, `list` | Set or filter by priority |
| `-d YYYY-MM-DD\|today\|tomorrow` | `add`, `edit` | Set due date |
| `+tag @context` | `add`, `edit`, `list` | Add or filter by tag |
| `--all` | `list`, `log` | Include completed tasks |
| `--overdue` | `list` | Only past-due tasks |
| `--clear-due` | `edit` | Remove due date |
| `--clear-priority` | `edit` | Remove priority |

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
  "tags": ["+auth", "@backend"],
  "priority": "high",
  "due_date": "2026-05-10T23:59:59-03:00",
  "created_at": "2026-04-30T10:00:00-03:00"
}
```

Fields `priority`, `due_date`, and `completed_at` are omitted from JSON when not set.

### Status object

```json
{
  "total": 8,
  "done": 3,
  "pending": 5,
  "high_priority_pending": 2,
  "overdue": 1,
  "progress_pct": 37.5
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

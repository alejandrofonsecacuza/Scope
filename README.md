# Scope

A minimal, Git-inspired CLI task manager built to be operated by AI agents and humans alike.

[![CI](https://github.com/alejandrofonsecacuza/scope/actions/workflows/ci.yml/badge.svg)](https://github.com/alejandrofonsecacuza/scope/actions/workflows/ci.yml)
[![Go Version](https://img.shields.io/badge/go-%3E%3D1.25-blue)](https://go.dev/)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](https://opensource.org/licenses/MIT)
[![Version](https://img.shields.io/badge/version-4.2.0-brightgreen)](https://github.com/alejandrofonsecacuza/scope/releases)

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
# {"id":"a3f9c12b","status":"done","done":true,"completed_at":"2026-05-01T11:30:00-03:00",...}

# Gets a full project snapshot
scope status --json
# {"total":8,"done":3,"pending":5,"todo":2,"in_progress":1,"review":1,"blocked":1,...,"progress_pct":37.5}
```

---

## Features

- **Partial ID matching** — Docker-style: `scope done a3f` instead of typing the full 8-character ID.
- **Priorities** — `high`, `medium`, `low`. List auto-sorts by priority then due date.
- **Due dates** — `today`, `tomorrow`, or `YYYY-MM-DD`. Overdue tasks are highlighted in red.
- **Tags and contexts** — `+tag` and `@context`, filterable from `scope list`.
- **JSON mode** — Every command supports `--json`. No ANSI, no decoration, fully parseable.
- **A full workflow** — statuses *to do*, *in progress*, *review*, *blocked* and *done*/*cancelled*. Blocked tasks say why and which tasks they wait on, and unblock themselves when those are done. Tasks can be assigned (`claude`, `human`, anyone) and carry longer details (spec, acceptance criteria).
- **Notes and subtasks** — `scope note`, `--parent`: see why decisions were made and how far along each goal is.
- **Activity feed** — every change is appended to `.scope/events.jsonl` with who made it (`claude` or `human`); read it with `scope activity`.
- **Live boards for humans** — `scope watch` (interactive terminal board) and `scope serve` (drag-and-drop kanban in the browser) update the moment a task changes, and let you edit everything; `scope statusline` puts progress, and what is waiting for you, in the Claude Code status line.
- **Safe concurrent writes** — writes are atomic and serialized with a file lock, so an agent and a human (or several agents) can work at the same time without losing changes.
- **Single binary** — No runtime dependencies. Data lives in `.scope/`.

---

## Installation

### Prebuilt binary (recommended)

Download the binary for your platform from the [latest release](https://github.com/alejandrofonsecacuza/Scope/releases/latest): `scope-linux-amd64`, `scope-linux-arm64`, `scope-darwin-amd64` (Intel Mac), `scope-darwin-arm64` (Apple Silicon) or `scope-windows-amd64.exe`. `checksums.txt` has their SHA-256 sums.

```bash
# Linux / macOS: replace linux-amd64 with your platform
curl -fL -o scope https://github.com/alejandrofonsecacuza/Scope/releases/latest/download/scope-linux-amd64
chmod +x scope
sudo mv scope /usr/local/bin/scope

# Optional: set up Claude Code (skill + context hooks), see below
scope install-claude
```

On macOS, if Gatekeeper blocks the downloaded binary: `xattr -d com.apple.quarantine /usr/local/bin/scope`.

### From source

Requires **Go 1.25** or later.

```bash
git clone https://github.com/alejandrofonsecacuza/Scope.git
cd Scope
go build -ldflags "-X main.version=4.2.0" -o scope
sudo mv scope /usr/local/bin/scope
```

Verify:

```bash
scope --version
# scope v4.2.0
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
| `scope list [filters]` | List open tasks as a tree, sorted by priority |
| `scope start <ID> ['note']` | Mark a task as in progress |
| `scope stop <ID> ['note']` | Pause an in-progress task (back to to do) |
| `scope review <ID> ['note']` | Send a task to review: done by the agent, waiting for a human check |
| `scope block <ID> ['why'] [--by IDs]` | Block a task on a reason and/or other tasks |
| `scope unblock <ID> ['note']` | Unblock a task |
| `scope note <ID> 'text'` | Attach a note to a task |
| `scope done <ID> ['note']` | Mark a task complete, optionally with a closing note |
| `scope cancel <ID> ['why']` | Close a task that won't be done |
| `scope undo <ID> ['note']` | Reopen a done or cancelled task |
| `scope rm <ID>` | Permanently delete a task |
| `scope edit <ID> [opts]` | Edit a task in place |
| `scope show <ID>` | Full details of one task |
| `scope next` | In-progress task, else the highest-priority task to do (skips blocked, review and tasks assigned to others) |
| `scope search <query>` | Full-text search across descriptions, details, tags and notes |
| `scope log` | All tasks, any status |
| `scope activity [-n N] [--since 2h]` | Activity feed: who did what, when |
| `scope status` | Progress summary |
| `scope watch` (or `scope tui`) | Interactive live board in the terminal |
| `scope serve [--port 7420]` | Live kanban board in the browser |
| `scope statusline` | One-line summary for the Claude Code status line |
| `scope install-claude` | Set up Claude Code: skill, context hooks, status line |
| `scope guide` | Full reference for AI agents, matching this version |
| `scope context` | Briefing for an agent: state, next task, recent changes by others |
| `scope --version` | Print installed version |

### Flags

| Flag | Commands | Effect |
|---|---|---|
| `--json` | all except `init`, `watch`, `serve`, `statusline` | Machine-readable JSON output |
| `--hook session\|prompt` | `context` | Run as a Claude Code hook (reads the hook JSON on stdin) |
| `--dry-run`, `--no-hooks` | `install-claude` | Preview / install the skill only |
| `-p high\|medium\|low` | `add`, `edit`, `list` | Set or filter by priority |
| `-d YYYY-MM-DD\|today\|tomorrow` | `add`, `edit` | Set due date |
| `+tag @context` | `add`, `edit`, `list` | Add or filter by tag |
| `--all` | `list`, `log` | Include closed (done and cancelled) tasks |
| `--status a,b` | `list` | Only these statuses: `pending`, `in_progress`, `review`, `blocked`, `done`, `cancelled` |
| `--assignee NAME` | `list` | Only tasks assigned to `NAME` |
| `--status S` | `edit` | Set the status directly |
| `--assign NAME` | `add`, `edit` | Assign the task (`claude`, `human`, any name) |
| `--details 'text'` | `add`, `edit` | Longer description: spec, acceptance criteria, links |
| `--blocked-by ID,ID` | `add`, `edit` | Tasks it waits on (implies blocked; `edit` replaces the list) |
| `--by ID,ID` | `block` | Add tasks it waits on |
| `--overdue` | `list` | Only past-due tasks |
| `--parent <ID>` | `add`, `edit` | Make the task a subtask of `<ID>` |
| `--clear-due` | `edit` | Remove due date |
| `--clear-priority` | `edit` | Remove priority |
| `--clear-parent` | `edit` | Make the task top-level again |
| `--clear-details`, `--clear-assignee` | `edit` | Remove details / assignee |
| `-n N`, `--since 2h\|3d\|DATE` | `activity` | Limit the feed (`-n 0` = all) |
| `--port N`, `--host H` | `serve` | Listen address (default `127.0.0.1:7420`) |
| `--read-only` | `serve` | Disable editing on the board |
| `--once` | `watch` | Print a snapshot instead of the interactive board |

---

## JSON contract

All `--json` output goes to stdout. Exit codes are the source of truth.

| Outcome | Exit code | Stdout |
|---|---|---|
| Success | 0 | Task object, array, or stats |
| Error | 1 | `{"error": "message"}` |

`scope next --json` returns `null` (not an error) when there is nothing to work on.

### Task object

```json
{
  "id": "a3f9c12b",
  "description": "Implement OAuth flow",
  "status": "blocked",
  "done": false,
  "tags": ["+auth", "@backend"],
  "priority": "high",
  "due_date": "2026-05-10T23:59:59-03:00",
  "parent": "7c01d2e4",
  "assignee": "claude",
  "blocked_by": ["5be0a1d2"],
  "blocked_reason": "Needs the staging client secret",
  "details": "Acceptance: refresh 5 min before expiry.",
  "notes": [{"text": "Using PKCE", "actor": "claude", "created_at": "2026-04-30T10:40:00-03:00"}],
  "created_at": "2026-04-30T10:00:00-03:00",
  "started_at": "2026-04-30T10:05:00-03:00"
}
```

`status` is one of `pending`, `in_progress`, `review`, `blocked`, `done`, `cancelled`; the older `done` and `in_progress` booleans are kept in sync, and files from earlier versions are migrated on load. `blocked_by` and `blocked_reason` exist only while blocked; `completed_at` is when the task was closed (done or cancelled). Optional fields are omitted when not set.

A blocked task whose blockers are all closed, and that has no `blocked_reason`, goes back to to do on its own (activity event `unblock`). A reason means a person has to clear it.

### Status object

```json
{
  "total": 8,
  "done": 3,
  "pending": 5,
  "todo": 2,
  "in_progress": 1,
  "review": 1,
  "blocked": 1,
  "cancelled": 0,
  "high_priority_pending": 2,
  "overdue": 1,
  "progress_pct": 37.5
}
```

`pending` counts every open task; `progress_pct` is done / (total − cancelled).

---

## Following an agent's progress

When an agent drives scope, these views let you follow along and step in without reading the transcript. Both update the moment anything changes, whether the change came from the agent, the CLI or the other view.

```bash
scope watch                # interactive board in the terminal (alias: scope tui)
scope serve                # kanban board in the browser at http://127.0.0.1:7420
scope watch --once         # print a one-shot snapshot and exit
scope activity --since 1h  # what happened in the last hour, and who did it
```

### Terminal: `scope watch`

Tasks grouped by status (in progress, review, blocked, to do as a subtask tree, then done and cancelled) with a detail pane for the selected task: status, why it is blocked and what it waits on, what it blocks, assignee, priority, due date, tags, parent, details, subtasks, notes and history. Everything is editable from the keyboard:

| Keys | Action |
|---|---|
| `↑` `↓` / `j` `k` | Move (`PgUp` `PgDn`, `g` `G`) |
| `space` | Start / pause |
| `x` | Mark done / reopen |
| `R` | Send to review / back to in progress |
| `b` | Block (asks for the tasks it waits on, then why) / unblock |
| `X` | Cancel (asks why) |
| `o` | Assign (`claude`, `human`, a name; empty = anyone) |
| `E` | Edit details in `$EDITOR` |
| `y` | Copy the task ID to the clipboard |
| `a` / `A` | Add a task / add a subtask under the selected one |
| `e` `n` `u` `t` `m` | Edit title, add note, due date, tags, parent |
| `p` or `1` `2` `3` `0` | Cycle priority / set high, medium, low, none |
| `D` | Delete (asks y/n) |
| `/` | Live filter by text, tag or ID |
| `c` | Show / hide done and cancelled tasks |
| `Tab` | Activity feed |
| `?` / `q` | Help / quit |

Quick add understands `+tag`, `@context` and `!high`, `!med`, `!low`: `a` then `Fix login +auth !high`.

### Browser: `scope serve`

A kanban board with **To do**, **In progress**, **Review**, **Blocked** and **Done** columns (plus **Cancelled** on demand), cards sorted by priority (closed: most recent first). Blocked cards show why and what they wait on; a task others wait on shows "blocks N".

- Drag a card to another column to change its status; dragging a closed card back reopens it. Dropping on **Blocked** opens the card so you can say why.
- Click a card to open its details: edit title, status, priority, assignee, due date, tags, parent and details; pick the tasks it waits on from a searchable list; tick off or add subtasks; add notes; see what it blocks and its history; delete it.
- Copy a task ID by clicking it on any card, with `y` on a focused card, or from the card's details (also "ID Title" for prompts, and a link that opens the card).
- Click the priority badge on a card to cycle it. Add tasks with **New task**, the **+** on a column, or `n`.
- Filter by text (`/`), priority, and tags and contexts from a searchable multi-select (`t`; match any or all). Toggle the activity feed with `a`. Cards are keyboard-operable: arrows move focus and cards, `b` blocks, `1` `2` `3` `0` set priority, `Enter` opens.

Security: the server listens on `127.0.0.1` only. Every write needs a random per-run token that is embedded in the page, so other websites you visit cannot change your tasks. `--read-only` disables editing. With `--host` set to anything beyond localhost the board is always read-only and has no authentication, so anyone who can reach the port can read your tasks.

Who made each change is recorded automatically: `claude` when the command runs inside Claude Code (which sets `CLAUDECODE=1`), `human` otherwise. Changes made in `scope watch` and `scope serve` are always recorded as `human`. Set `SCOPE_ACTOR=name` to override it, for example for a CI job or a second agent.

### Claude Code status line

`scope statusline` prints a one-line summary such as `scope 3/8 ▶ Implement refresh endpoint · 1 to review · 1 blocked` and prints nothing outside a scope project. Add it to `~/.claude/settings.json`:

```json
{
  "statusLine": { "type": "command", "command": "scope statusline" }
}
```

---

## Using scope with AI agents (Claude Code)

One command sets Claude Code up:

```bash
scope install-claude            # --dry-run to preview, --no-hooks for the skill only
```

It is idempotent; run it again after upgrading scope. It does three things:

1. **Skill** — writes `~/.claude/commands/scope.md` (also `/scope`): when to use scope and the essential workflow. Claude loads it on its own for multi-step work.
2. **Context hooks** — adds two hooks to `~/.claude/settings.json` (backing up the old file to `settings.json.scope-backup`, keeping your other settings):
   - `SessionStart` → `scope context --hook session`: at the start of every session (and after `/clear`, a resume or a compaction) the agent gets a short briefing: progress, what's in progress, waiting for review or blocked, its next task, and what others changed since an agent last looked.
   - `UserPromptSubmit` → `scope context --hook prompt`: before each of your messages, the changes others made since the agent's last turn — you moved a card, left a note, reassigned or unblocked something. It prints nothing (no context cost) when nothing changed.

   Both print nothing outside scope projects and never fail. When scope is upgraded, they also tell the agent once what changed in how to use it, so sessions that started on the old version adapt too.
3. **Status line** — sets `scope statusline` if you have no status line yet.

The full reference for agents ships inside the binary, so it always matches the installed version: `scope guide`. `scope context` prints the briefing on demand.

The CLI also coaches agents on stderr (`hint: ...`, never mixed into the JSON): starting a task assigned to someone else, pausing a task with a note that says it is blocked, `next` finding nothing ready, or a mistyped command. `scope start` refuses blocked tasks, so an agent can't skip past a blocker by accident (boards still can).

---

## Building with a specific version

The version is injected at build time — the source code has no hardcoded version string:

```bash
go build -ldflags "-X main.version=4.2.0" -o scope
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

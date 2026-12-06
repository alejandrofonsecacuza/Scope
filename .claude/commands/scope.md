---
description: Use scope to manage tasks for the current project. Trigger this skill whenever you start a complex multi-step task, need to track progress across many changes, want to resume interrupted work, or when the user mentions task management, to-do lists, project tracking, or "what's left to do". Also trigger when you are about to make several interdependent changes and want to avoid losing track.
allowed-tools: Bash(scope:*)
---

# Scope — Task Management for Agents

`scope` is a Git-inspired CLI task manager installed on this machine. It stores tasks as JSON in `.scope/tasks.json` inside the current project directory. It is designed to be operated by agents via `--json` output.

**Version:** `scope --version`

---

## When to use scope

Use scope proactively in these situations:

- You are starting a task that has **3 or more distinct steps** — decompose and add them before starting.
- The user asks "what's left?", "where were we?", or "continue where you left off" — run `scope status --json` and `scope next --json` first.
- You are about to make changes across **multiple files or systems** — track each concern as a separate task.
- The user asks you to "plan" something — add the plan as scope tasks instead of just listing it in text.
- You begin a unit of work — run `scope start <ID>` so the human watching sees what you are on.
- You make a decision, hit a blocker, or learn something the human should know — `scope note <ID> '...'`.
- You finish a unit of work — immediately mark it done (with a one-line summary) before moving to the next.

**The human follows your progress live** (`scope watch`, `scope serve`, or the Claude Code status line). Keeping `start` / `note` / `done` current is what makes that view useful — treat it as reporting, not bookkeeping.

**The human also edits tasks** from those boards (drag to another state, reprioritize, add notes or tasks). Their changes are recorded with actor `human`. When resuming, or before acting on a task you planned earlier, re-read it (`scope show <ID> --json`) and check `scope activity --since 1h --json` for human changes — a note or reprioritization from the human is an instruction.

Do **not** use scope for trivial one-shot tasks (single file edit, quick answer, single command).

---

## Setup

Before using scope in a project, check if it's already initialized:

```bash
scope status --json
# If exit code is 1 with "not initialized" error → run:
scope init
```

Always check init status at the start of a session in an unfamiliar project.

---

## JSON contract

Every command accepts `--json`. Always use it for programmatic access.

**Success:** JSON on stdout, exit code 0.  
**Error:** `{"error": "message"}` on stdout, exit code 1.

Parse stdout as JSON after confirming exit code is 0. Never parse human-mode output (it contains ANSI codes).

### Task object shape

```json
{
  "id": "a3f9c12b",
  "description": "Implement OAuth token refresh",
  "done": false,
  "in_progress": true,
  "tags": ["+auth", "@backend"],
  "priority": "high",
  "due_date": "2026-05-10T23:59:59-03:00",
  "parent": "7c01d2e4",
  "notes": [
    {"text": "Refresh handler done, writing tests", "actor": "claude", "created_at": "2026-04-30T10:40:00-03:00"}
  ],
  "created_at": "2026-04-30T10:00:00-03:00",
  "started_at": "2026-04-30T10:05:00-03:00",
  "completed_at": "2026-04-30T11:30:00-03:00"
}
```

- `priority`: `"high"` | `"medium"` | `"low"` | `""` (omitted if unset)
- `due_date`: omitted if not set
- `completed_at`: omitted if task is pending
- `in_progress` / `started_at`: present only while the task is being worked on
- `parent`: full ID of the parent task, omitted for top-level tasks
- `notes`: omitted if none; `actor` is `claude` inside Claude Code, `human` otherwise (override with `$SCOPE_ACTOR`)
- `tags`: `[]` or `null` if none

### Status object shape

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

## Command reference

### Add a task
```bash
scope add 'description' --json
scope add 'description' -p high -d 2026-05-10 +tag @context --json
```
Returns the new task object. Priority: `high` | `medium` | `low`. Date: `YYYY-MM-DD`, `today`, `tomorrow`.

### Subtasks
```bash
scope add 'Implement auth' -p high --json                 # parent
scope add 'Audit middleware' --parent <PARENT-ID> --json  # child
scope edit <ID> --parent <OTHER-ID> --json                # re-parent
scope edit <ID> --clear-parent --json                     # make top-level
```
Use a parent task per goal and subtasks per step: the human sees "Implement auth (2/5)". `rm` refuses to delete a task that still has subtasks; cycles are rejected.

### List pending tasks (sorted by priority → due date)
```bash
scope list --json
scope list -p high --json          # filter by priority
scope list +auth --json            # filter by tag
scope list --overdue --json        # only past-due tasks
scope list --all --json            # include completed tasks
```
Returns a JSON array. Empty result is `[]`, not an error.

### Get the next task to work on
```bash
scope next --json
```
Returns the task to work on, or `null` if none: an **in-progress** task first (so you resume what you started), otherwise the highest-priority pending task. Parents with open subtasks are skipped, so it always points at a concrete step.

### Start / pause work
```bash
scope start <ID-prefix> --json
scope start <ID-prefix> 'Approach: patch the middleware, not the router' --json   # with a note
scope stop <ID-prefix> 'Blocked: waiting for API credentials' --json              # pause, with reason
```
`start` sets `in_progress: true` and `started_at`. Starting a done task is an error (`undo` it first). `stop` returns it to plain pending.

### Leave a note
```bash
scope note <ID-prefix> 'Chose JWT rotation over sliding sessions: simpler revocation' --json
```
Returns the task. Notes are shown to the human in `show`, `watch`, `serve` and the activity feed — use them for decisions, blockers and findings, not for every tiny step.

### Mark a task complete
```bash
scope done <ID-prefix> --json
scope done <ID-prefix> 'Added refresh endpoint + 6 tests' --json   # with a closing summary (recommended)
```
Returns the updated task with `completed_at` set and `in_progress` cleared. The ID prefix can be as short as needed to be unambiguous (e.g., `a3f` for `a3f9c12b`).

### Edit a task
```bash
scope edit <ID-prefix> 'new description' -p medium -d tomorrow --json
scope edit <ID-prefix> --clear-due --clear-priority --json
scope edit <ID-prefix> +newtag --json   # replaces all tags
```
Returns the updated task.

### Show one task in full
```bash
scope show <ID-prefix> --json
```
Returns the task with pretty-printed JSON. Useful to verify a task before acting on it.

### Search
```bash
scope search 'oauth' --json
```
Searches descriptions, tags and notes. Returns array of matching tasks (pending and done).

### Remove a task permanently
```bash
scope rm <ID-prefix> --json
```
Returns the deleted task. Irreversible.

### Undo completion
```bash
scope undo <ID-prefix> --json
```
Returns the task with `done: false` and `completed_at` removed.

### Full history
```bash
scope log --json
```
Returns all tasks regardless of status.

### Activity feed
```bash
scope activity --json               # last 20 events
scope activity --since 2h --json    # also: 30m, 3d, YYYY-MM-DD
scope activity -n 0 --json          # everything
```
Returns `[{"ts","actor","action","task_id","task","detail"}]`, oldest first. Actions: `add`, `start`, `stop`, `note`, `done`, `undo`, `edit`, `rm`. Useful when resuming: "what happened since I last looked?".

### Project summary
```bash
scope status --json
```
Returns aggregate counts. Check `overdue` and `high_priority_pending` to surface urgency.

---

## Standard agent workflow

### Starting a complex task

```bash
# 1. Ensure scope is ready
scope status --json

# 2. Decompose the work — one parent for the goal, one subtask per logical unit
scope add 'Token refresh for auth' -p high +auth --json          # -> id P
scope add 'Audit existing auth middleware' --parent P --json
scope add 'Design new token refresh flow' --parent P --json
scope add 'Implement refresh endpoint' --parent P --json
scope add 'Update integration tests' --parent P +tests --json

# 3. Get the first task and mark it started
scope next --json
scope start <ID> --json
```

### During work

```bash
# Before starting each unit:
scope next --json                          # confirms what to work on next
scope start <ID> --json                    # the human now sees it as "in progress"

# When something worth knowing happens:
scope note <ID> 'Found a race in token cache; fixing it here' --json

# After completing each unit:
scope done <ID> 'One-line summary of what changed' --json   # immediately, before the next
```

### Resuming interrupted work

```bash
scope status --json        # understand overall state
scope activity --since 1d --json   # what happened recently, and who did it
scope next --json          # returns the in-progress task if one was interrupted
scope list --json          # see all pending tasks if context is needed
```

### When something changes mid-task

```bash
# Reprioritize:
scope edit <ID> -p high --json

# Split a task (remove old, add new granular ones):
scope rm <ID> --json
scope add 'Part A of former task' -p high --json
scope add 'Part B of former task' -p medium --json

# Block on external dependency — pause with a reason:
scope stop <ID> 'Waiting for API credentials from team' --json
```

---

## ID handling

IDs are 8-char UUID prefixes (e.g., `a3f9c12b`). Pass any unambiguous prefix:

```bash
scope done a3f --json     # works if only one task starts with 'a3f'
scope done a3f9c12b --json  # always unambiguous
```

If ambiguous, the error lists the matching IDs so you can be more specific.

---

## Tag conventions (suggested)

| Tag | Meaning |
|---|---|
| `+feat` `+fix` `+refactor` | Work type |
| `+tests` `+docs` | Supporting work |
| `@backend` `@frontend` `@infra` | Domain |
| `@blocked` | Waiting on something external |

Tags are free-form — establish conventions per project and be consistent.

---

## Error handling

Always check exit code before parsing output:

```bash
result=$(scope done abc123 --json)
code=$?
if [ $code -ne 0 ]; then
  # $result contains {"error": "..."} — surface the message to the user
  echo "scope error: $result"
fi
```

Common errors:
- `"not initialized"` → run `scope init`
- `"not found"` → wrong ID prefix, verify with `scope list --json`
- `"ambiguous ID"` → use more characters of the ID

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
- You finish a unit of work — immediately mark it done before moving to the next.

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
  "tags": ["+auth", "@backend"],
  "priority": "high",
  "due_date": "2026-05-10T23:59:59-03:00",
  "created_at": "2026-04-30T10:00:00-03:00",
  "completed_at": "2026-04-30T11:30:00-03:00"
}
```

- `priority`: `"high"` | `"medium"` | `"low"` | `""` (omitted if unset)
- `due_date`: omitted if not set
- `completed_at`: omitted if task is pending
- `tags`: `[]` or `null` if none

### Status object shape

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

## Command reference

### Add a task
```bash
scope add 'description' --json
scope add 'description' -p high -d 2026-05-10 +tag @context --json
```
Returns the new task object. Priority: `high` | `medium` | `low`. Date: `YYYY-MM-DD`, `today`, `tomorrow`.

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
Returns the single highest-priority pending task, or `null` if none. Use this at the start of each work unit to decide what to do next.

### Mark a task complete
```bash
scope done <ID-prefix> --json
```
Returns the updated task with `completed_at` set. The ID prefix can be as short as needed to be unambiguous (e.g., `a3f` for `a3f9c12b`).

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
Searches descriptions and tags. Returns array of matching tasks (pending and done).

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

# 2. Decompose the work — add one task per logical unit
scope add 'Audit existing auth middleware' -p high +auth --json
scope add 'Design new token refresh flow' -p high +auth --json
scope add 'Implement refresh endpoint' -p high +auth --json
scope add 'Update integration tests' -p medium +tests --json
scope add 'Update documentation' -p low --json

# 3. Get the first task
scope next --json
```

### During work

```bash
# Before starting each unit:
scope next --json          # confirms what to work on next

# After completing each unit:
scope done <ID> --json     # mark it immediately, before starting the next
```

### Resuming interrupted work

```bash
scope status --json        # understand overall state
scope next --json          # get the highest-priority remaining task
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

# Block on external dependency — add a note:
scope edit <ID> 'Waiting for API credentials from team' --json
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

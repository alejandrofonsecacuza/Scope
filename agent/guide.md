# Scope — Task Management for Agents

`scope` is a Git-inspired CLI task manager installed on this machine. It stores tasks as JSON in `.scope/tasks.json` inside the current project directory. It is designed to be operated by agents via `--json` output, while a human follows along live and steps in.

This reference matches the installed binary: `scope guide` prints it, `scope --version` gives the version.

---

## When to use scope

Use scope proactively in these situations:

- You are starting a task that has **3 or more distinct steps** — decompose and add them before starting.
- The user asks "what's left?", "where were we?", or "continue where you left off" — run `scope status --json` and `scope next --json` first.
- You are about to make changes across **multiple files or systems** — track each concern as a separate task.
- The user asks you to "plan" something — add the plan as scope tasks instead of just listing it in text.
- You begin a unit of work — run `scope start <ID>` so the human watching sees what you are on.
- You make a decision or learn something the human should know — `scope note <ID> '...'`.
- You can't continue without something — `scope block <ID> 'why' [--by <IDs>]`, then move to other work.
- You finish something the human should check — `scope review <ID> 'what to look at'`.
- You finish a unit of work — immediately mark it done (with a one-line summary) before moving to the next.

**The human follows your progress live** (`scope watch`, `scope serve`, or the Claude Code status line). Keeping `start` / `note` / `review` / `block` / `done` current is what makes that view useful — treat it as reporting, not bookkeeping.

**The human also edits tasks** from those boards (drag to another status, reprioritize, assign, unblock, add notes or tasks). Their changes are recorded with actor `human`. When resuming, or before acting on a task you planned earlier, re-read it (`scope show <ID> --json`) and check `scope activity --since 1h --json` for human changes — a note, a reprioritization, a task sent back from review or a cancellation from the human is an instruction.

Do **not** use scope for trivial one-shot tasks (single file edit, quick answer, single command).

---

## Staying in sync with the human

- `scope context` prints a briefing: progress, what is in progress, waiting for review or blocked, your next task, and recent changes made by others. Run it when you start or resume work.
- If scope's Claude Code hooks are installed (`scope install-claude`), you get that briefing automatically at session start, and before each user message you are shown the changes others made since your last turn ("changes by others since you last looked"). Treat them as instructions: re-read the affected task with `scope show <ID> --json` before continuing.
- When scope is upgraded, the hooks also tell you once what changed for agents. `scope guide` always describes the installed version.
- scope may print `hint: ...` lines on stderr. They never change the JSON on stdout; read them, they flag likely mistakes.

---

## Statuses

| status | meaning | who moves it there |
|---|---|---|
| `pending` | to do | `add`, `stop`, `unblock`, `undo` |
| `in_progress` | being worked on now | `start` |
| `review` | done by you, waiting for the human to verify | `review` |
| `blocked` | can't continue: waits on other tasks (`blocked_by`) and/or a reason (`blocked_reason`) | `block` |
| `done` | finished | `done` |
| `cancelled` | won't be done (kept for the record, excluded from progress) | `cancel` |

- `done` and `cancelled` are **closed**. `undo` reopens either one.
- When every task in `blocked_by` is closed and there is no `blocked_reason`, the task **unblocks itself** (back to `pending`, event `unblock`). A reason means "a person must clear this": it stays blocked until someone runs `unblock` or clears the reason.
- `next` never returns blocked, review or closed tasks, nor tasks assigned to someone else.

### Assignee

`assignee` says who should do a task: `claude`, `human`, or any name. Empty means anyone. **Respect it**: don't start tasks assigned to someone else; `next` already skips them. Assign tasks that need a person (credentials, product decisions, manual QA) to `human`, so they show up for them.

---

## Setup

Before using scope in a project, check if it's already initialized:

```bash
scope status --json
# If exit code is 1 with "not initialized" error → run:
scope init
```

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
  "status": "blocked",
  "done": false,
  "tags": ["+auth", "@backend"],
  "priority": "high",
  "due_date": "2026-05-10T23:59:59-03:00",
  "parent": "7c01d2e4",
  "assignee": "claude",
  "blocked_by": ["5be0a1d2"],
  "blocked_reason": "Needs the staging client secret",
  "details": "Acceptance: refresh 5 min before expiry; tests for clock skew.",
  "notes": [
    {"text": "Refresh handler done, writing tests", "actor": "claude", "created_at": "2026-04-30T10:40:00-03:00"}
  ],
  "created_at": "2026-04-30T10:00:00-03:00",
  "started_at": "2026-04-30T10:05:00-03:00"
}
```

- `status` is the source of truth. `done` / `in_progress` are kept in sync for older readers.
- `priority`: `"high"` | `"medium"` | `"low"`; omitted if unset.
- `completed_at`: when it was closed (done or cancelled); omitted while open.
- `started_at`: when work first started.
- `parent`: full ID of the parent task.
- `blocked_by` / `blocked_reason`: only while blocked.
- `details`: longer description (spec, acceptance criteria, links); omitted if empty.
- `notes`: `actor` is `claude` inside Claude Code, `human` otherwise (override with `$SCOPE_ACTOR`).
- `tags`: `[]` or `null` if none.

### Status object shape

```json
{
  "total": 12, "done": 4, "pending": 7,
  "todo": 3, "in_progress": 1, "review": 1, "blocked": 2, "cancelled": 1,
  "high_priority_pending": 2, "overdue": 1, "progress_pct": 36.4
}
```

`pending` counts every open task (todo + in_progress + review + blocked). `progress_pct` is done / (total − cancelled).

---

## Command reference

### Add a task
```bash
scope add 'description' --json
scope add 'description' -p high -d 2026-05-10 +tag @context --json
scope add 'description' --details 'acceptance criteria…' --assign human --json
scope add 'description' --blocked-by <ID>[,<ID>] --json      # starts blocked
```
Priority: `high` | `medium` | `low`. Date: `YYYY-MM-DD`, `today`, `tomorrow`.

### Subtasks
```bash
scope add 'Implement auth' -p high --json                 # parent
scope add 'Audit middleware' --parent <PARENT-ID> --json  # child
scope edit <ID> --parent <OTHER-ID> --json                # re-parent
scope edit <ID> --clear-parent --json                     # make top-level
```
Use a parent task per goal and subtasks per step: the human sees "Implement auth (2/5)". `rm` refuses to delete a task that still has subtasks; cycles are rejected.

### List tasks (sorted by priority → due date)
```bash
scope list --json                        # open tasks (everything not done/cancelled)
scope list --status review,blocked --json
scope list --assignee human --json
scope list -p high --json                # by priority
scope list +auth --json                  # by tag
scope list --overdue --json
scope list --all --json                  # include closed tasks
```
Empty result is `[]`, not an error.

### Get the next task to work on
```bash
scope next --json
```
Returns your in-progress task first (to resume), otherwise the highest-priority `pending` task, or `null`. Skips blocked/review/closed tasks, tasks assigned to someone else, and parents with open subtasks.

### Start / pause work
```bash
scope start <ID> --json
scope start <ID> 'Approach: patch the middleware, not the router' --json   # with a note
scope stop <ID> 'Pausing to fix the build first' --json                     # back to pending
```
Starting a closed task is an error (`undo` it first).

### Send to review
```bash
scope review <ID> 'Check the new retry settings in config.yaml' --json
```
Use when the human should verify before it counts as done (UI changes, migrations, anything risky or subjective). The note says what to look at. The human moves it to done, or back to in progress with a note.

### Block / unblock
```bash
scope block <ID> 'Needs production API key from ops' --json   # waits on a person/external thing
scope block <ID> --by <ID>[,<ID>] --json                       # waits on other tasks
scope block <ID> 'Waiting for schema decision' --by <ID> --json
scope unblock <ID> 'Key received' --json
```
`block` needs a reason or `--by`; `--by` adds to existing blockers. Cycles and closed blockers are rejected. Blocking on tasks only is self-healing: it unblocks when they close. **After blocking, move on** to the next task — don't wait.

### Cancel
```bash
scope cancel <ID> 'Superseded by the queue-based approach' --json
```
For work that won't be done. Prefer it over `rm` so the decision stays visible. `undo` reopens.

### Leave a note
```bash
scope note <ID> 'Chose JWT rotation over sliding sessions: simpler revocation' --json
```
Notes are shown to the human in `show`, `watch`, `serve` and the activity feed — use them for decisions and findings, not for every tiny step.

### Mark a task complete
```bash
scope done <ID> 'Added refresh endpoint + 6 tests' --json   # a closing summary is recommended
```

### Edit a task
```bash
scope edit <ID> 'new description' -p medium -d tomorrow --json
scope edit <ID> --details 'spec…' --assign claude --json
scope edit <ID> --status review --json
scope edit <ID> --blocked-by <ID>,<ID> --json             # replaces blockers (implies blocked)
scope edit <ID> --clear-due --clear-priority --clear-details --clear-assignee --json
scope edit <ID> +newtag --json                            # replaces all tags
```

### Show one task in full
```bash
scope show <ID> --json
```

### Search
```bash
scope search 'oauth' --json
```
Searches descriptions, details, tags, notes, assignee and block reasons, open and closed.

### Remove a task permanently
```bash
scope rm <ID> --json
```
Irreversible; also drops it from other tasks' `blocked_by`. Prefer `cancel`.

### Undo
```bash
scope undo <ID> --json     # reopens a done or cancelled task
```

### Full history / activity
```bash
scope log --json                    # all tasks
scope activity --json               # last 20 events
scope activity --since 2h --json    # also: 30m, 3d, YYYY-MM-DD
scope activity -n 0 --json          # everything
```
Events: `[{"ts","actor","action","task_id","task","detail"}]`, oldest first. Actions: `add`, `start`, `stop`, `review`, `block`, `unblock`, `note`, `done`, `cancel`, `undo`, `edit`, `rm`.

### Project summary
```bash
scope status --json
```
Check `review` and `blocked` (things waiting on the human), `overdue` and `high_priority_pending`.

---

## Standard agent workflow

### Starting a complex task

```bash
scope status --json
scope add 'Token refresh for auth' -p high +auth --details 'Goal and acceptance criteria' --json   # -> P
scope add 'Audit existing auth middleware' --parent P --json                                      # -> A
scope add 'Implement refresh endpoint' --parent P --blocked-by A --json
scope add 'Get staging client secret' --parent P --assign human --json
scope next --json
scope start <ID> --json
```

### During work

```bash
scope next --json
scope start <ID> --json
scope note <ID> 'Found a race in token cache; fixing it here' --json
scope done <ID> 'One-line summary' --json            # or: scope review <ID> 'what to check'
scope block <ID> 'why' --json                         # stuck? say so, then take the next task
```

### Resuming interrupted work

```bash
scope status --json
scope activity --since 1d --json      # what happened, and who did it (look for actor "human")
scope list --status review,blocked --json
scope next --json
```

A task that came back from `review` to `in_progress` or `pending` with a human note means changes were requested: read the note first.

---

## ID handling

IDs are 8-char UUID prefixes (e.g., `a3f9c12b`). Pass any unambiguous prefix (`scope done a3f`). If ambiguous, the error lists the matching IDs. The human can copy IDs from the board (click the ID, or `y`) and the TUI (`y`) to reference tasks in prompts.

---

## Tag conventions (suggested)

| Tag | Meaning |
|---|---|
| `+feat` `+fix` `+refactor` | Work type |
| `+tests` `+docs` | Supporting work |
| `@backend` `@frontend` `@infra` | Domain |

Use the `blocked` status instead of a `@blocked` tag. Tags are free-form — establish conventions per project and be consistent.

---

## Error handling

```bash
result=$(scope done abc123 --json)
if [ $? -ne 0 ]; then echo "scope error: $result"; fi
```

Common errors:
- `"not initialized"` → run `scope init`
- `"not found"` → wrong ID prefix, verify with `scope list --json`
- `"ambiguous ID"` → use more characters of the ID
- `"... is done; run 'scope undo' first"` → the task is closed
- `"... is blocked ..."` → `scope start` refuses blocked tasks; unblock it only if the blocker is really gone, otherwise take another task (`scope next`)

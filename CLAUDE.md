# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## What This Project Is

Scope is a minimal, Git-inspired CLI task manager written in Go. It stores tasks as plain JSON in a `.scope/` directory (created per-project via `scope init`), supports partial ID matching (Docker-style), priorities, due dates, tags (`+tag`, `@context`), subtasks, in-progress state and notes. It is operated mostly by AI agents via `--json`, while humans follow along through live views (`watch`, `serve`, `statusline`) and the activity feed.

## Build, Test, Release

```bash
go build -ldflags "-X main.version=4.1.0" -o scope   # local build; without ldflags version is "dev"
sudo cp scope /usr/local/bin/scope

go test ./... -v                        # all tests (main_test.go, features_test.go, tui_test.go)
go test -run TestSortTasks ./... -v     # tests matching a regex
go test -race ./...                     # locking/concurrency tests are meaningful under -race
go vet ./... && GOOS=windows go vet ./...   # lock_windows.go only compiles for windows
```

- Releases are cut by pushing a `v*` tag: `.github/workflows/release.yml` runs tests, then cross-compiles linux/darwin (amd64, arm64) and windows/amd64 with the version taken from the tag, and attaches binaries + `checksums.txt` to a GitHub Release. Also bump the version badge and examples in `README.md`.
- `go.mod` pins `go 1.25.4`; CI's setup-go (1.21) auto-downloads that toolchain. Newer `golang.org/x/*` releases require newer Go — `go get ...@latest` will silently bump the `go` directive, so pin versions and check `go.mod` afterwards (`GOTOOLCHAIN=local` makes this fail loudly).
- The compiled `scope` binary at the repo root is tracked in git; rebuilding it shows up as a diff.
- `.scope/` is gitignored. Running the CLI from the repo root reads/writes the project's own live task list. Use a temp directory when manually testing mutating commands.

## Agent-Oriented JSON Contract

Every command except `init`, `watch`, `serve`, `statusline` supports `--json` (no ANSI codes):
- Success: the affected task(s), stats or events as JSON on stdout, exit 0.
- Error: `{"error": "message"}` on stdout, exit 1 (via `die(asJSON, msg)`; without `--json` errors go to stderr as `Error: ...`).
- `scope next --json` returns `null` when nothing is left. It returns an in-progress task first, and skips parents that still have open subtasks.
- `status --json` is the `Stats` struct in `model.go`.

Preserve this contract when changing commands. Agents learn it from `.claude/commands/scope.md` (the user also keeps a copy at `~/.claude/commands/scope.md`); update that file whenever commands, flags or JSON shapes change, or agents won't use the feature.

## Architecture

- **`main.go`** — `main()` dispatches `os.Args[1]` to `handleX(args)`. No flag library: handlers peel flags off the arg slice with `extractBoolFlag` / `extractFlag` (first occurrence only); what remains is the ID/description, with `+`/`@` tokens as tags. Handler pattern: extract `--json` → `requireInit(asJSON)` → other flags → call an op from `ops.go` (writes) or `mustLoadTasks` (reads) → output. `start`/`stop`/`note`/`done`/`undo` share `patchFromArgs` and accept trailing free text that becomes a note.
- **`ops.go`** — The only place tasks are mutated: `opAdd(AddSpec)`, `opPatch(ref, TaskPatch)`, `opRemove(ref)`. The CLI, the TUI and the web API all call these, so validation, state transitions (`transition`) and activity events are identical everywhere. `TaskPatch` uses pointer fields (nil = untouched, `""` = clear); `FromState` makes a state change conditional (`scope stop`), `Reopen` lets done → in_progress (boards; the CLI `start` errors instead). Add new mutations here, not in a handler.
- **`storage.go`** — All writes go through `UpdateTasks(fn)`: takes an exclusive lock on `.scope/lock` (`lock_unix.go` flock, `lock_windows.go` LockFileEx, `lock_other.go` no-op), loads, runs `fn`, saves atomically (temp file + rename), appends the events `fn` returned, unlocks. If `fn` errors nothing is written. Never call `SaveTasks` directly — it would bypass the lock and the activity log. Paths are relative to the CWD (no upward search for `.scope/`). `LoadTasks` normalizes legacy zero-value `completed_at` — keep loading backward-compatible when changing the schema.
- **`events.go`** — Append-only `.scope/events.jsonl` (`Event`: ts, actor, action, task_id, task snapshot, detail). `currentActor()` = `$SCOPE_ACTOR`, else `claude` if `CLAUDECODE=1` (set by Claude Code), else `human`.
- **`model.go`** — `Task`, `Note`, `Stats`/`computeStats`. `Done` and `InProgress` are separate booleans; `State()` derives `done`/`in_progress`/`pending`. Optional fields are `omitempty`.
- **`tree.go`** — Subtask logic shared by every view: `orderedTree` (parent-then-children display order; tasks whose parent is filtered out become roots; tolerates hand-edited cycles), `nextTask`, `subtaskProgress`, `createsCycle`.
- **`tui.go`** — Interactive `scope watch` / `scope tui`, no TUI framework: `parseKeys` decodes raw input (CSI sequences), `lineEditor` is the input field, `tuiModel.handleKey` is the update step and `view_()` renders exactly `h` lines no wider than `w` (tested at several sizes, including input/help/activity states). It runs in the alternate screen with stdin in raw mode, so lines end in `\r\n`. It polls `fileStamp()` (mtime+size of tasks.json and events.jsonl) to reload on outside changes, keeping the selection by task ID. Tests drive it with `typeKeys`.
- **`watch.go`** — `handleWatch` dispatch, the non-interactive snapshot (`--once` / non-TTY) via the pure `renderDashboard`, and shared rendering helpers (`row`, `trunc`, `fg`, colors, `loadDashData`, `fileStamp`).
- **`serve.go` + `web/index.html`** — `scope serve`: HTTP server with the page embedded via `//go:embed`. Reads: `/api/state`, `/api/stream` (SSE, full state on each file change). Writes: `POST /api/tasks` (`AddSpec`), `PATCH /api/tasks/{id}` (`TaskPatch`), `DELETE /api/tasks/{id}`. Writes require the per-process token (substituted for `__SCOPE_TOKEN__` in the page) in `X-Scope-Token`, JSON content type and a same-origin `Origin`; all requests require a loopback `Host` (DNS rebinding). Non-loopback `--host` forces read-only. The page is a single file of vanilla JS: it builds DOM with `textContent` only (task text is untrusted, never use `innerHTML`), applies API responses optimistically, and never re-renders during a drag.
- **Interactive views record changes as `human`**: `forceHumanActor()` sets `SCOPE_ACTOR=human` unless the user set one, because these processes are often launched from inside Claude Code.
- **`statusline.go`** — `scope statusline` for Claude Code's `statusLine` setting: reads Claude Code's JSON on stdin to find the project dir, prints one line, and prints nothing (exit 0) on any error or outside a scope project.
- **`language.go`** — `LangMap` with user-facing CLI strings. Adding a command means: a `case` in `main()`, a `handleX`, a `Help*` entry here, and a row in `printHelp()`.

### ID System

IDs are the first 8 chars of a UUID v4. `findTaskIndex` accepts any unambiguous prefix and errors listing all matches on collision. `parent` always stores the full ID.

### Sort Order

`sortTasks` (sorts in place): priority rank (high → medium → low → unset), then soonest due date (nil last), then `created_at`. The web page reimplements it in JS (`cmp`, `tree`); keep both in sync.

### Dependencies

`github.com/google/uuid`, `github.com/muesli/termenv` (color, auto-disabled when not a TTY), `golang.org/x/term` (terminal size, raw mode) and `golang.org/x/sys` (Windows locking).

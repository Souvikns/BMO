# Project structure

## Go: grouped by domain

Go code lives under `internal/`, one package per responsibility. Never group by
layer: no `services/`, `handlers/`, `repositories/`, `models/`, `utils/`,
`common/` or `helpers/` packages.

```
main.go          wiring only: build dependencies, register Wails services, start the app
internal/
  app/           Wails services the frontend calls, and the events Go emits to it
  trayicon/      draws the menu bar icon and animates its eyes while BMO is busy
  github/        read-only GitHub access: polling, ETag cache, search, auth
  store/         SQLite via sqlc and goose. The only package that runs SQL
  poller/        per-repo cursors, ticker, sync of issues, PRs and timelines; the triage queue and daily run cap
  thread/        groups issues and PRs into threads; facts that need no model (pure, no I/O)
  board/         places threads in the board's columns: defaults, your columns, your drags (pure, no I/O)
  people/        builds the Contributors view from synced threads (pure, no I/O)
  profile/       learns a repo's profile from GitHub: label meanings, which labels the AI may use
  clone/         shallow clones of watched repos; fixed-string search with the system git
  gather/        builds the prompt context for one thread, including code evidence from the clone
  engine/        model backends: find and version-check `opencode`, run isolated calls
  proposal/      proposal types, strict decoding, validation, retries
  inbox/         item state machine and stale detection
  executor/      10-second send buffer, GitHub writes, audit log, undo
  trust/         per-repo, per-action approval stats and Auto eligibility
  update/        finds newer BMO releases (signed) and hands them to Wails' updater; outside the pipeline
```

BMO is one pipeline: `poller` (+ `thread`) → `gather` (+ `clone`) → `engine` → `proposal` → `inbox` →
(human approval) → `executor`. Add a package only when an existing one would
take on a second job.

## Import rules (enforced by depguard)

- Only `executor` writes to GitHub. `github` exposes read methods only, and
  only `github` and `executor` may import `go-github`.
- `engine` and `proposal` never import anything that touches GitHub or the database.
- `gather` and `profile` read; they never write to GitHub or the store.
- `thread`, `board` and `people` are pure: no GitHub, no store.
- `update` reads BMO's own releases through Wails' updater: no go-github, no store, no executor.
- `clone` only runs `git`, with fixed arguments and never through a shell: no GitHub API, no store.
- `github` reads through REST, plus one read-only GraphQL query for PR links
  and details (REST can't say which issues a PR closes).
- Nothing imports `app`; it sits at the top with `main.go`.
- No import cycles, no package-level mutable state, no `init()` side effects.

## Frontend: grouped by window

```
frontend/src/
  windows/       board/ (the main window: board, card sheet, Contributors), firstrun/, settings/ (one window with tabs, including the watched repos)
  components/    shared UI (shadcn/ui components live in components/ui/)
  lib/           non-UI helpers
```

- The frontend talks only to Go, through the Wails-generated bindings and Go
  events. It never calls GitHub or OpenCode and never sees the token.
- Go and SQLite are the source of truth. Each window is its own webview, so
  windows share nothing in JavaScript; they stay in sync through Go events.

## State

- **Board window:** Zustand. Small stores per concern (UI state, data from Go).
  Stores load from Go bindings and update from Go events. Components read
  through selectors, never the whole store. Event listeners use `getState()` /
  `setState()`.
- **Every other window:** plain React (`useState`, `useReducer`, context).
  A window gets a Zustand store only when it develops the board's needs.

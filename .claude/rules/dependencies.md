# External tools and dependencies

Use only what is listed here. Adding anything else needs the maintainer's OK
first: say what it is for and why the standard library or an existing
dependency is not enough. Pin exact versions, especially Wails v3 and OpenCode.

## Runtime

| Need | Use |
| --- | --- |
| Desktop shell, tray, windows, bindings | Wails v3 |
| GitHub API | `google/go-github` + `gregjones/httpcache` |
| GitHub login | The user's `gh` login: BMO runs `gh auth token` when it needs the token and never stores it |
| Secret storage | `zalando/go-keyring` (macOS Keychain), for the optional Anthropic API key |
| Database | `modernc.org/sqlite`, `sqlc` (generates `internal/store`; run `task generate`), `pressly/goose` |
| OpenCode client | None: `internal/engine` runs the `opencode` CLI with `os/exec` (see `docs/specs/2026-12-01-engine-design.md`) |
| Logging | `log/slog` |
| Frontend | React, Vite, TypeScript, Tailwind v4 |
| UI components | shadcn/ui (`radix-ui`, `class-variance-authority`, `cn`, `tw-animate-css`, `lucide-react` icons), `cmdk` for the command palette. Add components with `npx shadcn@4.23.1 add <name>` |
| Fonts | `@fontsource-variable/inter`, `@fontsource-variable/jetbrains-mono` |
| Frontend state | Zustand, board window only (see `architecture.md`) |
| Markdown | `react-markdown` + `remark-gfm`, through `components/Markdown.tsx` only: no raw HTML, links open in the browser, images aren't loaded |

External programs: **OpenCode** (installed by the user, found on `PATH`,
version-checked, never bundled), **`git`** (the system git, checked in First
Run; used only by `internal/clone` to keep shallow clones for code evidence)
and optionally **`gh`** (only to reuse a login).

## Development

| Purpose | Tool |
| --- | --- |
| Task runner | `task` (Taskfile.yml) |
| Go lint and format | `golangci-lint` with depguard for the import rules; `gofmt` |
| Frontend lint and format | Biome; `tsc --noEmit` for types |
| Go tests | `go test`; `dnaeon/go-vcr` only for the `github` package, plain fakes elsewhere |
| Frontend tests | Vitest |
| Git hooks | `lefthook` |
| CI | GitHub Actions, macOS runners |

## When checks run

1. **After every agent edit** — a Claude Code hook lints the changed file.
2. **Before every commit** — `lefthook` runs lint and fast tests, for everyone and every tool.
3. **In CI** — the full lint and test suite; failures block the merge.

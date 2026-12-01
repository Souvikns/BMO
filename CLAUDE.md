# BMO — context for Claude

BMO ("Be More") is an open-source macOS desktop companion for GitHub maintainers.
It watches the repos you choose, uses an open-weight model through OpenCode to
draft triage (labels, replies, duplicate links, PR process checks), and puts every
proposal in a keyboard-first inbox. **Nothing reaches GitHub until the maintainer
approves it.** Tagline: *Be more maintainer, less inbox.*

First real user: the author (`souvikns`), dogfooding on AsyncAPI repos
(asyncapi/cli, asyncapi/generator, asyncapi/glee), about 10–50 new items a day.

## Read these before designing or building anything

- `docs/product-and-architecture.md`: what the app is, the tech stack, the security model, and the decisions already made.
- `docs/ux-spec.md`: the UX, window by window. Includes wireframe layouts, keyboard map, item lifecycle and edge cases.

Project structure, allowed dependencies and coding standards are in
`.claude/rules/` and load automatically in both Claude Code and OpenCode.

## Commands

Requires Go, Node 22, `wails3` v3.1.0, `task`, `golangci-lint`, `lefthook`, `sqlc`.

- `task setup`: install frontend deps, generate Wails bindings, install git hooks (run once)
- `task dev`: run the app with live reload
- `task build`: build the macOS app into `bin/bmo`
- `task lint` / `task test`: everything; `task lint:go`, `task test:frontend` etc. for one side
- `task generate`: regenerate `internal/store` after editing its SQL; `task test:integration`: tests against real OpenCode and GitHub (read-only)
- One Go test: `go test ./internal/<pkg> -run TestName`; one frontend test: `cd frontend && npx vitest run <file>`

## Rules that must never be broken

1. **The model never has GitHub write access.** The model returns structured
   proposals only. The Go app holds the token and executes *approved* actions.
2. **The triage agent has no tools.** No shell, no file access, no web fetch,
   no MCP. The Go side gathers all the context into the prompt. This is the
   main defence against prompt injection, because issue and PR bodies are
   attacker-controlled.
3. **Human in the loop by default.** Every action starts as a suggestion.
   Only *labels* can ever be set to Auto, and only once they have earned it
   per repo (see the trust ladder in the UX spec). Comments, replies, closes,
   PR reviews and assignment can never be automatic.
4. **Never approve or merge a PR.** Those stay on GitHub.
5. **Judgments about people stay private.** "Low-effort or AI-generated PR"
   signals, reporter patterns and similar notes are shown only in the app and
   are never posted as labels or comments. Public text is always polite and
   based on the process (for example, "please link an issue per CONTRIBUTING").
6. **Every executed action is logged and, where GitHub allows, undoable.**
   Approved actions wait in a 10-second send buffer before they run.
7. **Never execute against outdated context.** If an item changed after a
   proposal was made, mark the proposal stale and analyse the item again.

## Naming and branding

- Product name: **BMO**, pronounced "Beemo", short for "Be More". The repo uses a
  more specific name because "BMO" collides with Bank of Montreal in search.
- The mascot is an **original** robot: a round, cream, pebble-shaped body, a dark
  visor with two warm amber eyes, a two-leaf green sprout on top, and short nubby
  arms and feet. Art style is warm, flat and hand-painted, with brown outlines,
  often on a butter-yellow background. **Do not** use or imitate the Adventure
  Time character's design or any Cartoon Network artwork.

## Working conventions

- This is a separate repo from `gibit`. Gibit is read-only by design; BMO
  writes to GitHub. Shared code (GitHub sync, design tokens) should become a
  shared module, not copy-paste, once both apps need it.
- Pin the exact versions of Wails v3 and OpenCode. Wrap OpenCode behind an
  adapter, because its SDK methods and permission schemas change between versions.
- Malformed model output must never reach the inbox. Decode strictly (reject
  unknown fields), retry, and otherwise send the item to "Needs you" with the
  message "AI couldn't read this".

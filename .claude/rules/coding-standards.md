# Coding standards

Write code the maintainer can review quickly and own later. Prefer the boring,
direct version. Match what the surrounding code already does.

## Abstraction: concrete first

- Write the direct version. A reader should follow a call from start to end
  without jumping through indirection.
- Add an interface only when a test needs a fake or a second implementation
  exists. Define it in the package that uses it, and keep it small.
- No `Manager`, `Factory`, `Base` or `Helper` types. No layers that only pass calls through.
- Dependencies are passed into constructors; `main.go` does the wiring. No globals.

## Tests

- **Test-first** for `proposal`, `inbox`, `executor` and `trust`: write the
  failing test, then the code.
- Every hard rule in `CLAUDE.md` has a test that fails if the rule breaks
  (for example: a stale proposal never executes; a comment can never be set to Auto).
- Everything else gets tests after, where it contains logic. Wiring and layout don't need tests.
- Tests sit next to the code (`foo_test.go`, `Foo.test.tsx`). Go tests are table-driven.
- No test calls the live GitHub API.

## Comments and size

- Every exported Go identifier and exported TS function has a one-line doc comment saying what it does.
- Inside functions, comment only the *why*: a non-obvious decision, a GitHub API
  quirk. Never narrate the *what*.
- Aim for functions under ~50 lines and files under ~400. Going over is a cue to split, not an error.

## Go

- Wrap errors with what was being attempted: `fmt.Errorf("fetch issues for %s: %w", repo, err)`.
  No `panic` outside `main`.
- `ctx context.Context` is the first parameter of anything that does I/O or waits.
- Anything with a timer (send buffer, snooze, stale follow-up, polling) takes an injected clock.
- Decode model output with `DisallowUnknownFields` and validate every field.
- Log with `slog` and structured fields. Never log the token; log issue and PR bodies only at debug level.
- Short package names, no stutter (`inbox.Item`, not `inbox.InboxItem`).

## TypeScript

- `strict` on. No `any`, no `!` to silence the compiler.
- Function components only. Logic that isn't rendering goes in hooks or `lib/`.
- Every UI action has a keyboard shortcut (see `docs/ux-spec.md`). The Desk's keymap (the page the code calls the queue) is in
  `docs/specs/2026-12-29-queue-design.md`; the board stays mouse first, with only ⌘R (sync).
- Use the design tokens; no hard-coded colours.

## Commits

Conventional Commits (`feat:`, `fix:`, `docs:`, `test:`, `refactor:`), one logical
change per commit. Don't mix refactors with behaviour changes.

No AI attribution anywhere: no `Co-Authored-By` trailers for Claude, OpenCode or
any model, and no "Generated with …" lines in commit messages or PR descriptions.
The maintainer is the only author.

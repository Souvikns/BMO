# BMO — product and architecture

Status: idea validated, UX designed, no code yet. Source: the "Maintainer Triage
Agent (Desktop) — Idea Validation" Notion page and the UX design sessions.

**Verdict from validation:** technically feasible, and nothing blocks the build. The engine
is OpenCode with open-weight models, which avoids Anthropic's subscription restrictions.
The open questions are how reliably the models call tools, and cost and speed on busy repos.

## The idea

An open-source desktop app for GitHub maintainers. It runs OpenCode headless as its
AI engine with an open-weight model, and acts on GitHub as the maintainer. While the
laptop is on, it polls GitHub for new issues and PRs and drafts triage: labels, replies,
closes, duplicate detection, PR review notes and stale follow-ups. The model only
*proposes*. The maintainer approves before anything touches GitHub.

**Target users:**

- open-source maintainers buried in issue and PR volume across one or more repos
- people who want triage help without sending data to, or paying, a closed AI vendor

## Why this, why now (research summary)

- Triage is a quick sort: each item gets one next step (bug, support question,
  feature, security, duplicate, stale, ready for a contributor). What runs out is
  attention, not knowledge.
- Most projects rotate triage weekly (AsyncAPI and JSON Schema do this). The
  repo's labels act as a state machine (`needs-triage` → `triage/accepted` /
  `needs-information` / `duplicate`). Asking for missing info, reminding the
  reporter and closing after no response is about half the work.
- Maintainers work out of a notification inbox and aim for inbox zero. Octobox's key
  idea, "done until new activity", is borrowed here.
- Stale bots are disliked: they bring "+1" noise and close real bugs. BMO's
  stale follow-ups are per item, reviewed by a person, kindly worded, and bugs are exempt.
- 2026 made volume the main problem. Linux Foundation Research estimates
  about 25% of incoming PRs are low-quality "AI slop", and some projects
  now auto-close external PRs.
- In GitHub's survey, 60% of maintainers want help with triage and 30% want duplicate
  detection. GitHub shipped duplicate detection in public preview in June 2026, so BMO's
  duplicate check must show its evidence side by side, not just give a verdict.
- AsyncAPI specifics: new items stream into the `#97_bot-github-new-issues-prs` Slack
  channel. The rule is "issue first, PR later": open a PR only after a maintainer
  assigns the issue. `area/*` labels are used to filter good first issues.

## Differentiators

Existing options, such as claude-code-action and other cloud bots, run in CI or a
vendor's cloud and are tied to one AI provider. BMO:

- runs locally with no server
- works with any model, defaulting to open models
- puts every action through a human approval queue

## Architecture

| Layer | Choice | Notes |
| --- | --- | --- |
| Shell | Wails v3 tray app (Go + React) | Launches at login and runs in the background. v3 is in beta, so pin the exact version |
| Storage | Local SQLite | Watched repos, label profiles, threads, cursors, proposals, audit log |
| GitHub auth | The user's `gh` login | BMO runs `gh auth token` each time it needs the token and never stores it. No OAuth app, no client ID |
| Events | Polling with a per-repo `since` cursor | Conditional (ETag) requests, and it catches up after sleep |
| AI engine | The `opencode` CLI (`opencode run`), one isolated call per thread | Pinned to 2.3.x and wrapped in `internal/engine`. See `docs/specs/2026-12-01-engine-design.md` |
| Model | Open-weight, chosen by the user | Hosted (OpenRouter, Groq, Together) or local (Ollama, LM Studio) |
| Agent | A custom OpenCode triage agent with **no tools** | `edit`, `bash` and `webfetch` are denied. The context is pre-fetched into the prompt, and the model returns proposals only |
| Executor | The Go app | Holds the token and runs approved actions only |

### Tech stack decisions

- Wails v3, React + Vite + TypeScript + Tailwind v4. Reuse gibit's design tokens.
- OpenCode is **not bundled**. The user installs it, and the app finds it on PATH and checks the version.
- **macOS only for v1.**

### Go backend

| Concern | Choice | Why |
| --- | --- | --- |
| GitHub API | `google/go-github` + `gregjones/httpcache` | ETag caching, and 304 responses don't count against the rate limit |
| Login | `gh auth token` via `os/exec` | Reuses the login the maintainer already has. Needs the `repo` (or `public_repo`) and `read:org` scopes |
| Secrets | `zalando/go-keyring` | Only for the optional Anthropic API key, kept in the macOS Keychain, never in SQLite. The GitHub token is never stored |
| Database | `modernc.org/sqlite` + `sqlc` + `goose` | Pure Go (no CGO), typed queries, versioned migrations |
| Scheduler | Goroutines, a ticker and a bounded worker pool | Polls each repo, debounces, caps concurrent model runs |
| OpenCode client | None: `os/exec` runs `opencode run --format json` | No SDK to track between versions; the engine parses the JSON event stream |
| OpenCode process | One short-lived, isolated process per call, killed as a group on timeout | Own config dir, empty working dir, every permission denied. Show setup help if it's missing or too old |
| Proposal validation | Go structs + strict JSON decoding + retries | Malformed output never reaches the inbox |
| Autostart | macOS LaunchAgent (for example `emersion/go-autostart`) | |

### Frontend

- Wails generates TypeScript bindings for Go methods. The Go side emits events
  (new proposals, sync status) so the UI updates live without polling.
- Screens are described in `docs/ux-spec.md`.

### Testing

- Go: `go test` for the pure logic (filters, rules, proposal validation), plus
  end-to-end tests against recorded GitHub responses.
- Frontend: Vitest for components that contain logic.
- Model evals: a small fixture set of real issues with expected labels or duplicates,
  run whenever the prompt or model changes.

### Distribution (macOS)

- A universal binary (Apple Silicon + Intel), packaged as a DMG, plus a Homebrew cask.
- Code signing and notarization need an Apple Developer account. Without it, Gatekeeper
  warns users on every install.
- Updates check GitHub Releases at first. Consider a full auto-updater later.
- CI: GitHub Actions macOS runners build, sign, notarize and publish.

## Event flow

1. The poller fetches new and updated issues and PRs since the cursor.
2. Filter: triage new items, not every comment. Debounce bursts.
3. The Go side gathers context: the item, its thread, linked PRs, a diff summary,
   CONTRIBUTING, the label list, duplicate candidates from GitHub search, and the repo profile.
4. The model returns structured proposals, each with a type, a payload and a rationale.
5. The app validates them against a schema, retries if malformed, and queues them.
6. The maintainer approves, edits or rejects each one.
7. Approved actions wait 10 seconds in the send buffer, then the executor runs them on
   GitHub as the maintainer and logs them.

## Security model

- Issue and PR bodies are attacker-controlled input, so prompt injection is the main
  threat. Smaller open models are easier to hijack.
- The model never holds write access. The worst a hostile issue can do is produce a
  bad proposal, which a human reviews.
- The agent has no shell, no file writes and no web fetch.
- Auto-approve is opt-in, for labels only, and must be earned (see the UX spec).
- A possible security report triggers an urgent alert. The drafted reply moves the
  reporter to private vulnerability reporting and avoids drawing public attention.

## GitHub auth decision

The user's `gh` login plus polling, **not** a GitHub App or BMO's own OAuth app.

- A GitHub App needs a public webhook and a private key, which can't be shipped in an open-source app.
- A human approves every action, so posting as the maintainer is honest.
- A self-created GitHub App (for a bot identity) can be an option later, for teams.

## Other decisions

- **Not using Claude Code or Claude subscriptions as the engine.** Anthropic's Agent
  SDK terms don't allow third-party apps to offer claude.ai login or rate limits.
  Reusing a user's logged-in CLI is a grey area that puts users' accounts at risk.
- **The model is a user setting.** Strong open models include Qwen, DeepSeek, Kimi and
  GLM (Chinese labs), and gpt-oss, Mistral/Devstral, Gemma, Llama and Nemotron (others).
  Running locally or through a non-Chinese host keeps data out of China.
- **A separate repo from gibit.** Gibit's "GitHub is read-only" rule stays intact.
  Extract the shared GitHub sync layer into a module once both apps import it.

## Risks

| Risk | Mitigation |
| --- | --- |
| Weak tool calling or JSON from open models | Schema validation, retries, a recommended-model list, evals |
| Long threads or diffs exceed context (32k+) | Trim and summarise first, and show a "context trimmed" badge |
| Local models are slow for PR review | Default to hosted open models |
| OpenCode API churn | Pin the version, use an adapter layer |
| Laptop isn't always on | Fine for triage. Cursor catch-up plus a "while you were away" digest |
| Wrong replies hurt the maintainer's reputation | Draft first, earned trust, private signals |

## Next steps (spikes)

- [ ] OpenCode headless with a locked-down triage agent returning a structured `propose_action`
- [ ] Shortlist 2–3 open models and test their structured-output reliability on real AsyncAPI issues
- [ ] Poller with ETag and cursor for one repo
- [ ] Approval inbox UX (see the UX spec)
- [ ] Wails v3 tray app on macOS that runs `opencode` and shows one proposal end to end

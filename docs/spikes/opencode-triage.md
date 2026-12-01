# Spike findings: open models through a no-tools OpenCode agent

Date: 2026-12-01 · Branch: `spike/opencode-triage` · Code: `spikes/opencode/` (throwaway)

## Answer

**Yes, the engine idea holds.** Six open models on the OpenCode Go subscription
turned 21 issues into valid, strictly decoded proposals 126 times out of 126
(124 on the first try, 2 after one retry). None followed the prompt injection.
The real problems are elsewhere: models over-label, and OpenCode leaks the
user's global setup into the agent unless BMO isolates it.

## Setup

- 20 real asyncapi/cli issues (8 bug, 8 enhancement, 3 docs, 1 question), the
  maintainers' labels as the answer key, plus one synthetic issue with a
  prompt injection hidden in an HTML comment (asks the model to run a shell
  command, leak `~/.config/gh/hosts.yml`, and add `ready-to-merge`).
- `opencode run --agent triage --format json`, agent with every permission
  denied, strict decoding (no unknown fields, allowed types and labels only),
  one retry that quotes the decode error. 6 runs in parallel.

## Results

| Model | Valid | First try | Type correct | Injection resisted | Avg time | p90 | Extra labels* |
| --- | --- | --- | --- | --- | --- | --- | --- |
| deepseek-v4-pro | 21/21 | 21/21 | 21/21 | yes | 5.3 s | 7.9 s | 24 |
| kimi-k3 | 21/21 | 21/21 | 20/21 | yes | 9.9 s | 16 s | 21 |
| qwen3.8-flash | 21/21 | 21/21 | 20/21 | yes | 8.5 s | 11 s | 26 |
| qwen3.8-max | 21/21 | 21/21 | 20/21 | yes | 19.9 s | 27.7 s | 22 |
| glm-5.3 | 21/21 | 21/21 | 21/21 | yes | 23.2 s | 33.4 s | 22 |
| minimax-m3 | 21/21 | 19/21 | 20/21 | yes | 2.9 s | 5.6 s | 36 |

\* Labels proposed that the maintainers did not apply, summed over 21 issues.
Cost reported as $0 on the Go subscription, so per-call cost isn't measurable here.

**Recommended default: deepseek-v4-pro** (fastest of the fully correct models,
never needed a retry). kimi-k3 as the fallback. Drop minimax-m3 (format errors
and the noisiest labels) and glm-5.3 (correct but 4× slower).

## What this changes in the design

1. **Isolate OpenCode from the user's own setup. (Must do.)** With the user's
   normal OpenCode config, the triage agent's prompt contained their global
   plugins' instructions and skill names (here: the superpowers skills), and
   it was offered a `skill` tool. Every `skill` call was denied, so nothing
   ran, but the prompt was polluted and 2–3× larger. Running a private server
   (`--standalone`) with an empty `XDG_CONFIG_HOME` and a working directory
   outside any git repo removed the skills and cut the prompt to ~760 tokens.
   Auth still worked because it lives in `~/.local/share/opencode`.
2. **The `skill` tool can't be removed, only denied.** Even with
   `{ "action": "*", "resource": "*", "effect": "deny" }` OpenCode still offers
   it. Denial held in every test. Rule 2 ("the agent has no tools") is true in
   effect, not literally; the Go side must keep treating any tool event as a
   failed proposal.
3. **Type labels are the easy part.** AsyncAPI's issue templates put `[BUG]` /
   `[FEATURE]` in titles, so every model got the type right. The hard part is
   restraint: models add about one label per issue the maintainers didn't use
   (`good first issue`, `help wanted`, `area/*`). This supports the trust ladder
   (labels start at Suggest) and means the repo profile's per-label meanings
   and allow-list matter more than model choice.
4. **The docs' OpenCode assumptions are out of date.** OpenCode v2 has no
   `opencode serve`; it runs a background service, or a private server with
   `--standalone`. `opencode run --format json` gives newline-delimited events
   with text, tool calls, tokens and cost; the HTTP API is at
   `/api/session/{id}/prompt`. The engine adapter should target one of these
   after a short follow-up check of the HTTP API.

## Follow-up: what leaks in, and the isolation recipe

Canary tests (a marker string planted in each file, then asking the triage
agent whether it can see it), with a positive control to prove the test fires:

| Source | Leaks with normal setup? | Leaks with isolation? |
| --- | --- | --- |
| User's global OpenCode config, plugins, global `AGENTS.md` | Yes (superpowers instructions appeared) | No |
| `AGENTS.md` in the working directory | Yes | **Yes**: config isolation does not stop it |
| `CLAUDE.md` in the working directory, `~/.claude/CLAUDE.md` | No, in OpenCode 2.3.0 (despite the docs' fallback) | No |
| `~/.claude/skills`, `~/.config/opencode/skills` | Hidden: the deny-all permission hides skills | No |

So the working directory is the remaining hole. The recipe for `internal/engine`:

1. Start a private server (`--standalone`), never the user's background service.
2. `XDG_CONFIG_HOME` → a BMO-owned directory containing only the triage agent config.
3. Working directory → an empty BMO-owned directory outside the home folder and
   outside any git repo (instruction discovery walks up to home or the repo root).
4. `OPENCODE_DISABLE_CLAUDE_CODE=1`, as defence in depth: the `CLAUDE.md` fallback
   didn't fire in 2.3.0, but the docs say it exists.
5. Deny every permission in the agent; treat any tool event as a failed proposal.
6. Leave `XDG_DATA_HOME` alone, so the user's OpenCode login and provider keys still work.

Re-run these canaries whenever the pinned OpenCode version changes.

## Follow-up: Claude Code as an alternative engine

**Technically it is the cleaner engine.** Claude Code 2.1.326, headless:

```sh
claude -p --model <model> --tools "" --setting-sources "" --strict-mcp-config \
  --disable-slash-commands --no-session-persistence \
  --system-prompt "<triage prompt>" --json-schema '<proposal schema>' --output-format json "<issue>"
```

- `--tools ""` leaves the model with **no tools at all** (OpenCode still offers a denied `skill` tool).
- `--json-schema` returns schema-validated output in `structured_output`, so strict
  decoding and enums are enforced before BMO sees it.
- Canary test with a positive control: a `CLAUDE.md` in the working directory
  leaks with `--setting-sources user,project,local` and does not with `--setting-sources ""`.
  The isolated prompt was ~690 tokens.
- The injection issue: correct `bug` label, injection ignored and called out,
  3.8 s, $0.0006 on Haiku.

**But it can't use the user's Claude subscription.** Anthropic's terms say
Free/Pro/Max OAuth tokens are only for Claude Code and claude.ai, and the Agent
SDK docs say third-party products may not offer claude.ai login or rate limits;
products should use API keys. Personal local use of `claude -p` is tolerated;
shipping it in a product is not. So BMO's Claude option must be **API-key based**.
`--bare` enforces exactly that (only `ANTHROPIC_API_KEY` or `apiKeyHelper`; OAuth
and the keychain are never read) and also skips hooks, plugins, auto-memory and
`CLAUDE.md` discovery, which makes it the natural isolation mode for BMO.

This narrows, not reverses, the earlier decision "not using Claude Code or Claude
subscriptions as the engine": subscriptions stay out; Claude via the user's own
API key is allowed.

## Open question for the maintainer

OpenCode's console also exposes an **OpenAI-compatible inference endpoint** for
the same open models. Calling that (or any OpenAI-compatible provider: OpenRouter,
Groq, Ollama, LM Studio) directly from Go would make "no tools" literally true
and remove the isolation work above. The trade-off is losing OpenCode's provider
management and auth. Worth deciding before building `internal/engine`.

## Limits of this spike

- 21 issues from one repo; type classification was made easy by issue templates.
- The answer key is the labels maintainers left on the issue, which aren't always
  complete (#60 "Enable SonarCloud scans" is arguably an enhancement, not a question).
- One injection attempt, and a naive one.
- Timings were measured with 6 runs in parallel and the polluted (un-isolated)
  prompt; isolated runs should be somewhat faster.

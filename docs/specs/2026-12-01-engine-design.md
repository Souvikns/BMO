# Engine design: turning an item into validated proposals

Status: OpenCode and Claude Code backends built; Settings → Engine chooses one. The proposal format here is superseded by `docs/specs/2026-12-01-triage-design.md` (`Assess` replaced `Propose`) · Date: 2026-12-01 · Based on: `docs/spikes/opencode-triage.md`

## 1. Purpose and scope

The engine takes the text context for one issue (already gathered by `gather`)
and returns **validated proposals**, or a clear failure. It is the only part of
BMO that talks to a model.

**In scope (v1):** issues only; proposals of kind `add_label`, `request_info` and
`private_note`; two backends (OpenCode, Claude Code with an API key); strict
validation; one retry; usage recording.

**Out of scope (later specs):** duplicate detection, PR review, stale follow-ups,
the model picker UI, the eval harness, a direct OpenAI-compatible backend.

## 2. Packages and boundaries

```
gather ──Input──▶ proposal.Propose ──Request──▶ engine.Backend ──▶ model
                        │  ◀──────── Reply (raw text + usage) ────────┘
                        ▼
              []Proposal or error ──▶ inbox
```

- **`internal/proposal`** owns the proposal types, the JSON schema, the prompt,
  strict decoding, validation and the retry loop. It defines the small interface
  it needs from a backend (concrete-first rule: the consumer defines it).
- **`internal/engine`** owns the backends: finding the binary, checking its
  version, isolation, starting and stopping processes, running one call, and
  parsing the backend's output into a `Reply`. It knows nothing about proposals.
- Neither package imports `github`, `store` or `executor` (depguard enforces this).

```go
// in package proposal
type Completer interface {
	Complete(ctx context.Context, req engine.Request) (engine.Reply, error)
}

// in package engine
type Request struct {
	System string // fixed triage rules
	Prompt string // repo profile + the untrusted issue text
	Model  string // e.g. "opencode-go/deepseek-v4-pro"
	// Schema []byte is added with the Claude backend, which uses it natively.
}

type Reply struct {
	Text       string        // raw model output
	ToolEvents []string      // any tool call the backend reported; must be empty
	Usage      Usage         // tokens in/out, cost (0 if unknown), duration
	Model      string        // the model that actually answered
}
```

## 3. Proposal format (v1)

The model must return exactly one JSON object:

```json
{
  "type": "bug | enhancement | question | docs | unclear",
  "confidence": 0.0,
  "summary": "one-line read shown in the inbox row",
  "proposals": [
    { "kind": "add_label", "label": "bug", "reason": "…", "evidence": "quoted text" },
    { "kind": "request_info", "missing": ["…"], "draft": "polite public reply", "reason": "…" },
    { "kind": "private_note", "text": "never posted", "reason": "…" }
  ]
}
```

**Validation rules** (any failure = invalid reply):

- Decode with unknown fields rejected; exactly one object; no trailing content.
- `type` is one of the enum values; `confidence` is within 0–1.
- `add_label.label` is in the repo's **allowed-label list** (from the repo profile,
  passed in `Input`). At most **3** `add_label` proposals; no duplicates; never a
  label the item already has.
- `evidence` must be a substring of the issue title or body (so the UI can
  highlight it, and the model can't invent quotes).
- `request_info.draft` is at most 1,500 characters and may @mention only the issue
  author. At most one `request_info`.
- `private_note` is never sent to GitHub; it is the only place for judgments about
  people (hard rule 5).
- `confidence` below **0.6**, or `type = unclear`, routes the item to **Needs you**
  rather than Ready. (Routing is done by `inbox`; the engine just reports it.)

## 4. The call: `proposal.Propose`

```go
func Propose(ctx context.Context, c Completer, in Input) (Result, error)
```

1. Build the prompt: the fixed rules (`system.md`, embedded) go in the system
   prompt; the allowed labels with their one-line meanings, then the issue
   inside `<issue-NONCE>` tags marked as untrusted data, go in the message. The
   tag carries a random nonce so the issue body can't close it.
2. Call the backend. If `Reply.ToolEvents` is non-empty → fail with
   `ErrToolUse` (no retry; logged; item goes to Needs you).
3. Decode and validate. If invalid, retry **once**: the original prompt, the
   rejected reply and the validation error, in one new call (backends are stateless).
4. Second invalid reply → `ErrUnreadable` → the item goes to Needs you as
   "AI couldn't read this", with no proposals.
5. `Result` carries the proposals, the classification, usage for both attempts,
   and the exact prompt sent (shown later as "what the model saw").

Transport errors (timeout, backend down, auth) are returned as-is and are **not**
retried here; the poller decides when to try again.

## 5. Backends

Both implement the same `Complete` method and share one isolation goal: the model
sees BMO's prompt and nothing from the user's own agent setup.

### 5.1 OpenCode (default)

- **Discovery:** look up `opencode` in `PATH`, then `/opt/homebrew/bin`,
  `/usr/local/bin`, `~/.opencode/bin` (GUI apps don't inherit the shell `PATH`).
  Require the pinned version range (initially `>= 2.3.0, < 2.4.0`).
- **Isolation recipe** (from the spike's canary tests):
  1. A private server (`--standalone`), never the user's background service.
  2. `XDG_CONFIG_HOME` → `~/Library/Application Support/BMO/opencode-config/`,
     containing only BMO's `opencode/opencode.jsonc` with the `triage` agent.
  3. Working directory → an empty BMO-owned directory **outside the home folder
     and any git repo** (e.g. under `os.TempDir()`), recreated if anything appears in it.
  4. `OPENCODE_DISABLE_CLAUDE_CODE=1`.
  5. The agent denies every permission: `{ "action": "*", "resource": "*", "effect": "deny" }`.
  6. `XDG_DATA_HOME` untouched, so the user's OpenCode login and provider keys work.
- **Transport:** `opencode run --standalone --agent triage --model … --format json --archived`
  per call, parsing the newline-delimited events (text, tool parts, step-finish usage).
  Parsing fails closed: any event type BMO doesn't recognise counts as a tool event.
  Measured start-up cost: **~3 s per call** (model time excluded). Kept anyway for
  v1, because triage runs in the background; switching to one long-lived private
  server and its HTTP API (`POST /api/session/{id}/prompt`) stays possible behind
  the same `Complete` method if it starts to matter.
- **Environment:** every inherited `OPENCODE_*` variable and `XDG_CONFIG_HOME` is
  dropped (they could point at the user's config). The agent config is written
  once per distinct system prompt, to its own directory, so concurrent calls
  never read a half-written file. On timeout the whole process group is killed.
- **Default model:** `opencode-go/deepseek-v4-pro`; fallback `opencode-go/kimi-k3`.
  The user picks any model `opencode models` lists.

### 5.2 Claude Code (optional, API key only)

- **Never** uses the user's Claude subscription login (Anthropic's terms).
  The user enters an Anthropic API key in Settings; it is stored in the macOS
  Keychain and passed to the child process as `ANTHROPIC_API_KEY` only.
- **Command:** `claude -p --bare --model … --tools "" --setting-sources "" --strict-mcp-config
  --disable-slash-commands --no-session-persistence --system-prompt … --json-schema … --output-format json`.
  `--bare` refuses OAuth and the keychain, and skips hooks, plugins, memory and `CLAUDE.md`.
- **Working directory:** the same empty BMO-owned directory as OpenCode.
- `structured_output` from the JSON result is used as `Reply.Text`; BMO still
  runs its own validation (the schema can't express the label allow-list or
  the evidence-substring rule).
- **Default models:** `claude-haiku-5-5` for the quick pass, `claude-sonnet-5-5` for
  deep looks; configurable in Settings → Model.

**As built:**
- The user's installed `claude` is used (found on `PATH`, `~/.local/bin`,
  `~/.claude/local`, Homebrew). Claude Code updates itself, so instead of pinning a
  version BMO checks `claude --help` lists every isolation flag it passes.
- The key is read from the Keychain (`zalando/go-keyring`, service `BMO`) at each call
  and passed only as `ANTHROPIC_API_KEY`. Without a key the call fails with `ErrAuth`
  and `claude` isn't run. Verified: with `--bare` and no key, Claude Code answers
  "Not logged in" rather than using the subscription login.
- `CLAUDE_CONFIG_DIR` points at BMO's own folder, so the user's `~/.claude` is never
  read or written. Inherited `ANTHROPIC_*`, `CLAUDE_*`, `AWS_*`, `GOOGLE_*` and
  `CLOUD_ML_*` variables are dropped, so no other endpoint or credential is used.
- The prompt goes in on stdin; the system prompt is `--system-prompt`.
- Fails closed: more than one turn, or any permission denial, counts as a tool event.
- `--json-schema` isn't used yet (BMO has no JSON Schema for the assessment); the
  reply's `result` text goes through BMO's usual strict decoding and one retry.

## 6. Operational limits

| Setting | Default |
| --- | --- |
| Timeout per call | 90 s |
| Concurrent calls | 2 (the poller's worker pool enforces it) |
| Daily run cap | 200 (counted by the poller, shown in the inbox sidebar) |
| Max issue body sent | 12,000 characters; longer bodies are trimmed and flagged "context trimmed" |

## 7. Errors

| Error | Meaning | What the user sees |
| --- | --- | --- |
| `ErrEngineMissing` | binary not found | Setup help with the install command |
| `ErrEngineVersion` | version outside the pinned range | "Update OpenCode to 2.3.x" |
| `ErrAuth` | provider rejected the credentials | Fix button that opens Settings › Model |
| `ErrTimeout` | call exceeded the timeout | Retried by the poller later |
| `ErrToolUse` | the backend reported a tool call | Item in Needs you; logged as a security event |
| `ErrUnreadable` | invalid reply twice | Item in Needs you: "AI couldn't read this" |

## 8. Testing

- **`proposal` (test-first):** table tests for decoding and every validation rule,
  using spike replies as fixtures (valid, extra content, unknown field, unknown
  label, fake evidence, too many labels). Retry behaviour tested with a fake `Completer`.
- **`engine`:** parsing tests against recorded OpenCode NDJSON and Claude JSON
  output in `testdata/`. The command builder is tested to assert every isolation
  flag and environment variable is present.
- **Integration (build tag `integration`, run manually and before bumping a
  pinned version):** one real call per backend, plus the canary tests (marker
  `AGENTS.md` / `CLAUDE.md` / skill in the working directory and fake home; the
  model must not see them; a positive control must).
- **Hard-rule tests:** a reply containing a tool event never yields proposals; a
  label outside the allow-list never passes validation.

## 9. Open questions

1. Transport for OpenCode: CLI per call (~3 s start-up) is v1; revisit if the
   start-up cost becomes visible to the user.
2. Should `confidence < 0.6` be configurable per repo?
3. A direct OpenAI-compatible backend (OpenCode console, OpenRouter, Ollama) would
   remove the isolation work entirely. Deferred until after v1.

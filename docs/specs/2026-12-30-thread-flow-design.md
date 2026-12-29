# Thread flow: where it stands, bug checks, light PR reviews

Status: approved 2026-12-30. Builds on the triage design (`2026-12-01-triage-design.md`,
§15 two passes) and the queue (`2026-12-29-queue-design.md`).

## 1. The flow

The issue is the unit of work. A PR stands alone only when it links no issue (a
rogue PR); linked PRs sit under their issue. Both already hold (`internal/thread`).

- **Issue:** opened → labels checked → type identified → next step by type.
  - **Bug:** are the steps complete, is it reproducible, will the reporter fix it?
  - **Anything else:** may need maintainers and the community to discuss it first
    (`needs_decision`, as today).
- **Issue with history** (a long discussion or PRs): a recap of where things stand,
  which PR to review first, and each PR's light review in the same view.
- **Every PR**, linked or rogue, gets a light review: what it does, and what the
  maintainer should check themselves. Never a full review, never an approval.

## 2. What the model returns

Three new fields on `proposal.Assessment`, decoded strictly like the rest. They
live in `assessments.result` (JSON), so there is no migration; older rows show
nothing for them.

```json
"standing": "where things stand, ≤600 chars: one sentence for a new thread, a short recap of the discussion and its PRs otherwise",
"bug": null | {
  "steps": "complete" | "missing",
  "missing": "what's missing (only with missing)",
  "reproducible": "yes" | "no" | "unclear",
  "why": "one sentence",
  "evidence": [{"source": "code", "ref": "path:line", "quote": "…"}],
  "will_fix": "yes" | "no" | "not_said"
},
"prs": [{"number": 1851, "does": "one sentence", "check": ["one to five things"], "first": true}]
```

- `standing` is required in both passes.
- `bug` is null for a PR with no issue. In the quick pass it's required when
  `report` is bug, and `reproducible` must be `unclear` with no evidence: the
  quick pass sees no code. In the deep pass it's required when the verdict is
  `valid_bug`, and allowed for any issue.
- `reproducible` yes or no needs at least one `code` quote from the snippets
  shown (the clone). With no code evidence it can only be `unclear`.
- `will_fix` comes from the thread only: yes when the reporter offered or opened
  a PR, no when they declined, otherwise not_said. BMO never asks about it on
  its own.
- `prs` is deep only (the quick pass sees no diffs) and lists every PR shown,
  once, with exactly one `first`. The quick pass leaves it out or sends `[]`.

## 3. The next move for a reproducible bug

Enforced in `proposal` validation, so a reply that breaks it is sent back to
the model. They apply in the deep pass when the issue has no assignee and no
PR yet.

| Reproducible | Will fix | Must suggest | May not suggest |
| --- | --- | --- | --- |
| yes | yes | assign the reporter | assigning anyone else |
| yes | no / not_said | a comment with purpose `ask`: a question to the reporter or the community, plus notes with options | assigning the reporter |
| no / unclear | any | (free, as today) | assigning the reporter unless will_fix is yes |

`ask` is a new comment purpose, deep only. Every one of these is a suggestion:
assignment and comments can never be Auto (CLAUDE.md rule 3), and nothing here
changes the executor.

## 4. Deep looks start by themselves

After each quick pass, every thread that `WantsDeep` (a bug report, a thread
with an open PR, or one the quick pass couldn't read) and isn't already queued
gets a deep look request on the existing deep worker. The 30-per-day deep cap
per repo stays; past it, requests wait for the next day's syncs. `H` still runs
one with a hint. Once the deep look lands, the thread no longer `WantsDeep`, so
it isn't queued again until it changes.

## 5. The queue's right pane

Four tabs between the fixed header and the pinned action bar. A new thread opens on
Triage; `[` and `]` step through the tabs.

1. **Triage**: the summary (quick read or deep look, effort), **Where it stands**, the
   next step, the **Suggestions** with their ticks and what was already done.
   Everything needed to approve or skip.
2. **Checks** (only once BMO wrote some): the **Bug checks** (Steps ✓ / missing what ·
   Reproducible yes / no / unclear with the quoted code, or "deep look running…" ·
   Will fix) and the **PRs**, the review-first one on top and marked: *Does* ·
   *Check yourself*. An amber dot on the tab when a bug check came back no.
3. **Conversation**: the issue and its replies, or the timeline for a PR with no issue.
4. **Activity**: the **Timeline**, the **PR changes**, the **People** and what the
   model saw.

Ticking (1–9) and editing a reply (E) switch to Triage, so they are never blind.
(The first build had one scroll with folded sections; its blocks ran together.)

The board's card sheet keeps its tabs and shows the same new blocks in Triage.

## 6. Build

1. `feat:` the model fields: types, validation (table tests for every row in §2
   and §3, test first), both system prompts, and the view in `app.AssessmentView`.
2. `feat:` deep looks queue themselves after the quick pass (poller test).
3. `feat:` the right pane as one scroll.

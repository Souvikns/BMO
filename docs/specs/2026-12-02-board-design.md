# Board: the triage board that replaces the inbox

Status: built on branch `board` (steps 1–4 of §8); see §10 for where the build
differs from this design. Wireframes:
`temp/Maintainer Triage Agent — Wireframes-png/` (Board, Issue opened from the board,
Contributors).

## 1. What changes

- The **Board** replaces today's inbox as the main window. It's the maintainer's own
  project board: columns, moves and custom columns live in BMO only and are never
  synced to GitHub Projects.
- **One card per thread.** An issue and every PR that closes it share one card; each PR
  is a line on it. A rogue PR (no linked issue) is its own card. This is what
  `thread.Group` already builds.
- **Nothing is automatic on GitHub.** Every label, comment, close, assign and review
  request, whether it came from the model or from the maintainer's own rules, is a
  suggestion inside the card, approved with one click. CLAUDE.md rule 3 is unchanged.
  Only board-only actions (placing a card in a column) happen without approval.
- **Effort, not priority.** Each card says how much of the maintainer's time it takes to
  get the thread merged or closed: **2 min · 15 min · 1 h · Big**, with one line why.
- **Mouse first.** The current inbox shortcuts are removed; `⌘R` (sync) stays. A new
  keymap is designed later. Until then the coding standard "every UI action has a
  keyboard shortcut" is paused for the board.

Research behind the columns and fields (live public boards, read 2026-12-02): Godot's
Editor Issue Triage (Status + Priority + **Complexity**), Jupyter's bot-filled PR triage
board (computed fields + saved views), Kubernetes SIG Node PRs (columns by whose turn it
is), AsyncAPI CLI Kanban (Status + Priority + Size).

## 2. The card

A card only answers "do I need to open this now?". It shows no suggestions.

```
cli #1852 · issue · 40 min · first-timer
`start studio` hangs on Node 23
bug  area/cli                                  ← labels on GitHub only
Likely regression of #1744; missing OS and logs.   ← triage note (one line)
↳ PR #1851 · CI passing · +12/−3               ← one line per linked PR
~15 min · stalled 12 d                         ← effort + fact badges
```

- Badges come from Go facts: author kind (first-timer, maintainer, bot), CI, conflicts,
  stalled, competing PRs ("2 PRs"), rogue PR (amber edge).
- Before the first assessment the note reads "BMO is reading…"; after an unreadable run,
  "AI couldn't read this"; after a tool-use attempt, a security flag.

## 3. Columns

Each card is in exactly one column. Go places it; the model never does. First match wins:

1. **Dragged by you**, and the thread hasn't changed since: it stays.
2. **Your columns**, in board order. A column's rule mixes Go facts (label, repo,
   assignee, PR status, milestone, age, effort, author kind) with AI rule matches (§5).
   A column either takes matching cards itself or only suggests the move.
3. **Defaults:**

| Column | Whose move | A card lands here when |
| --- | --- | --- |
| Inbox | BMO | not assessed yet, or the last run failed |
| Needs your OK | you | a suggested close, low confidence, unreadable, or a tool-use flag. Other suggestions show as a count on the card wherever it sits |
| Needs a decision | you | the model flags a feature or idea that needs a yes/no or a design first |
| Waiting on author | author | the author's move; shows "Nudge in N days" |
| Needs review | you | a PR is ready for review, or new commits since your review |
| In progress | contributor | assigned, or a draft PR |
| Up for grabs | anyone | `help wanted` / `good first issue`, unassigned, no PR |
| Done | — | closed or merged; hidden by default |

Above the board: repo and label filters, sort (**quickest first**, waiting longest,
newest, last activity, 👍), and saved views over the same cards, borrowed from Jupyter:
"Reviewable, untouched" (CI passing, no maintainer has engaged), "Approved, not merged",
"First-time contributors", "Bot PRs", "Docs only".

New column dialog (wireframe): name, conditions, "let BMO move matching cards here" or
"manual only", place after, card limit, and a live preview of matching cards.

## 4. The card sheet

Opening a card slides a sheet over the board (wireframe "Issue opened from the board").

- Header: repo, number, author, age; labels on GitHub; column picker; Open on GitHub.
- Tabs: **Triage** · Story · Issue (or PR changes) · People.
- Triage tab: BMO's read with confidence; effort and why; template check; similar
  issues; **What BMO already did** (sent actions, each with Undo, from the `sends` log).
- Right side: numbered suggestions, ticked by default, each tagged **GitHub** or
  **Board only**, and naming the rule that produced it when there is one. A private
  note sits at the bottom, never posted.
- Footer: **Approve ticked**, Edit, Reject, **Deep look**, **Re-run with a hint**.
  GitHub actions go through the executor (10 s buffer, stale check, undo); board-only
  ones apply at once.

## 5. Your rules

Rules are per repo, written in plain language, and checked by the model in the same
quick-pass call, so they cost nothing extra.

- A rule has an **AI condition** ("reads like a parser bug", "asks to be assigned") and
  one or more **actions**:
  - suggest adding or removing a label (from the repo's labels);
  - suggest a comment from **your own template** (e.g. "cc @fmvilas, this looks like a
    parser issue"): the model only decides that the rule matched, never the text;
  - place the card in one of your columns (board only, so automatic).
- The prompt lists rules as `R1: …`; the reply names the matches with a short reason
  each (`rule_matches: [{rule: "R3", why: "…"}]`), validated strictly: unknown rule ids
  are rejected. Go builds the suggested actions from the rule, so a prompt injection can
  at most make a rule match, which the maintainer still has to approve.

## 6. Pipeline changes

The pipeline in docs/specs/2026-12-01-triage-design.md stays. The quick pass gains four
outputs, all validated like the rest:

| Field | Values |
| --- | --- |
| `note` | one sentence for the card, ≤ 140 characters |
| `effort` | `{level: "2m" \| "15m" \| "1h" \| "big", why}`; Go facts (lines changed, files, CI, conflicts, review state) are given as hints |
| `rule_matches` | `[{rule, why}]`, only ids from the prompt |
| `needs_decision` | boolean: a feature or idea that needs a yes/no or a design |

A deep look can refine all four. Column placement (§3) and nudge timers are Go.

Thread lifecycle after a decision: BMO's write changes the thread, the next sync
re-triages it, and the card moves (usually to Waiting on author, In progress or Done).
An author reply flips the move to you and the card returns to Needs your OK. A nudge
timer running out adds a suggested nudge, later a kind close; both need approval.

## 7. Contributors

A third view, from the wireframe: one row per person across watched repos with role
(maintainer, regular, returning, first-timer), what they're working on, what's waiting
on you and for how long, last active, track record (merged PRs, from one cached GitHub
search per person), and one BMO suggestion that opens the card. Tiles: waiting on you,
work in progress, stalled > 10 days, first-timers this week. Built from synced data.

## 8. Build order

1. **Board + card sheet** on today's pipeline: columns from Go facts, cards, sheet with
   suggestions and the executor, filters and sorts. Remove the old inbox and its keys.
2. **Pipeline outputs:** note, effort, needs decision; Quickest first sort.
3. **Rules and custom columns:** rule storage and editor, prompt and validation, the New
   column dialog, saved views.
4. **Contributors** view.

Then, from the earlier list: activity log, tray popover and notifications, settings,
keymap.

## 9. Decisions on the open questions

- **Inbox list** is dropped; the board is the only view of the cards.
- **Stale policy** is per repo, set in Settings → Repos: a nudge after 14 days by
  default, a kind close (`not_planned`) after 28; 0 turns either off. Threads with an
  exempt label (`bug` by default) and PRs nobody has reviewed (they may have gone stale
  waiting on us) get nudges but never a close.
  Both are Go templates and need approval. They appear when the thread is next read,
  which for a quiet thread is the stall re-read (every 7 days).
- **Dismiss** hides a card until its thread changes (same fingerprint rule as a drag).

## 10. As built

- Packages: `internal/board` (columns, placement, conditions, saved views, nudge
  timer) and `internal/people` (Contributors) are pure; `app.Board` replaces
  `app.Inbox`; the frontend is `windows/board`.
- Column order when nothing else applies: a thread BMO has read, with nothing to
  suggest and nobody on it, goes to **Needs a decision** ("take it, open it up or
  close it"), not Needs your OK. A thread where you approved a comment or close goes
  to **Waiting on author** until the next read.
- Conditions: label, repo, kind, assignee, PR status, age, quiet days, effort, author
  kind, rule matched. **Milestone** isn't synced yet, so it isn't a condition.
- Sorts: quickest first, waiting longest, newest, last activity. **👍** needs
  reactions, which aren't synced yet.
- Rules are checked in the quick pass and in deep looks. A rule's ref is its
  database id (`R12`), so matches stay meaningful when rules are edited. The model
  can't set an action's `rule` field or use the `rule` comment purpose; only Go does.
- A rule's column move is board-only and automatic, so it isn't listed as a
  suggestion. Suggestions are tagged **GitHub** or **Recorded, not sent yet**
  (assign and review requests, until the executor sends them).
- Triage tab: BMO's read, effort, whose move, blocker and next step, rules matched,
  evidence, what BMO already did. The wireframe's **template check** and **similar
  issues** need data the pipeline doesn't keep yet.
- **Re-run with a hint** runs a deep look with the maintainer's hint in the trusted
  header of the prompt.
- Track records: one search per person (`is:pr is:merged author:… repo:…`),
  cached for a day, fetched in the background 3 s apart.

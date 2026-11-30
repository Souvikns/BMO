# BMO — UX spec

The AI handles the reading. The maintainer keeps everything that speaks for the
project. BMO should feel like a well-briefed teammate handing you a stack of
decisions, not a bot you have to supervise.

Design target: one maintainer on AsyncAPI repos, about 10–50 items a day, with a
keyboard-first inbox and a daily habit of reaching inbox zero in about 10 minutes.

---

## 1. What BMO does, in plain steps

1. **Watches** the chosen repos while the laptop is on, polling every few minutes.
2. **Reads** each new issue or PR: body, thread, labels, templates, CONTRIBUTING, similar past issues.
3. **Drafts proposals**, each with a reason: a label, a reply, a possible duplicate, a PR process check.
4. **Shows them in an inbox.** One row per item. `a` approves, `e` edits, `x` rejects, `s` snoozes.
5. **Acts as you**, after a 10-second undo window: applies labels, posts the reply, closes or links.
6. **Follows up.** Asking for info parks the item. It comes back when the author replies or a timer runs out.
7. **Learns.** Edits and rejections teach the repo profile. Accurate actions (labels only) can earn Auto.

## 2. What BMO does on your behalf (the automation boundary)

**Always automatic, and only inside the app (nothing visible on GitHub)**
- Polls repos, reads items, searches for duplicates, checks PRs against CONTRIBUTING.
- Drafts labels, replies and comments.
- Sorts the inbox and tracks timers for items waiting on an author.

**On GitHub, only after the user presses approve.** These post as the user, after the 10-second buffer.
- Add or remove labels, post a reply or review comment, close (as a duplicate or after no response),
  link issues, assign someone, request changes on a PR.

**On GitHub without asking.** Only if the user turns it on, per repo and per action.
- **Labels only**, once they've earned it: by default 95% approved without edits over at least 40 decisions.
- These actions still appear in Done and the activity log, and can be undone.

**Never, even if asked**
- Posting comments or replies without approval. Closing anything on its own. Approving or merging PRs.
- Saying publicly that something looks AI-generated or low-effort.
- Running code, touching files or browsing the web. The model only receives text and returns proposals.

## 3. Automation map (job → level)

Levels: **Auto (earned)** · **One key** (a one-keystroke approval) · **Draft** (text to edit or read) ·
**Private note** (never posted) · **Human only** (the AI summarises, the human decides).

| Triage job | What the AI does | Level |
| --- | --- | --- |
| Type label (bug / enhancement / question / docs) | Proposes it from the repo's own labels, citing template fields | One key, then Auto (earned) |
| Area label (`area/*`) | Proposes it from the files, commands or keywords mentioned | One key |
| Missing-info check | Compares the issue with its template and drafts a polite request for exactly what's missing | Draft |
| Duplicate detection | Finds candidates (open and closed) and shows them side by side with the matching text | One key to link, Draft to close |
| First response to a newcomer | Drafts a welcome that points to the right doc or channel | Draft |
| Support question in the tracker | Drafts an answer with doc links, or a redirect to Slack or Discussions | Draft |
| PR summary and risk flags | Summarises the diff, flags risky files, checks CONTRIBUTING | Private note |
| PR process checks (linked issue, assigned first, conventional title, tests) | Drafts a request-changes comment listing the failed checks | One key |
| Low-effort or AI-generated PR signal | Lists the reasons privately | Private note, never posted |
| `good first issue` | Proposes it for small, well-scoped fixes (the Glee rule is under 10 lines) | One key |
| Possible security report | Urgent alert. Drafts a move to private vulnerability reporting | Draft, urgent |
| Stale follow-up | Nudge after N days waiting for info, then a kind close with a reopen invitation. Bugs are exempt | Draft |
| Priority, roadmap fit, "not planned" | Summarises the thread and the opinions in it | Human only |
| Assignment | Suggests people who recently touched those files | One key |

## 4. UX principles

1. **The unit is the item, not the action.** One row per issue or PR, with all its proposals
   bundled. Approve them all, or switch individual ones on and off with 1–9. Batching by
   action type is still available as a saved filter ("label-only proposals").
2. **Show the reason next to every proposal**, with evidence: a quoted template field, a
   duplicate side by side, a file path. If it can't be checked in about 2 seconds, it isn't ready.
3. **Keyboard first, mouse never required.** `⌘K` opens everything else, and `?` shows all keys.
4. **Nothing is instant, everything is undoable.** A 10-second send buffer, then undo in the
   activity log where GitHub allows it.
5. **Private by default, public by decision.** Only approved text reaches GitHub.
6. **Trust is earned per repo and per action.** Everything starts at Suggest. Comments and
   closes can never be automatic.
7. **Done means done until something changes.** A new reply or a timer brings the item back
   with a fresh proposal.
8. **Be honest about uncertainty.** A low-confidence item goes to "Needs you" with a
   question ("bug or support?"), not a weak guess.
9. **Batch on a calm cadence, alert on emergencies.** One digest notification per sync. The
   only interruption is a possible security report.
10. **Respect the reporter.** Kind, specific wording, gentler with first-time contributors. Never
    post anything that reads like a bot unless the user wants it to.

## 5. Item lifecycle (state machine)

```
New issue/PR --polled--> AI analyzing --drafted--> Ready for you --> [Your call]
                              ^                                      |  |  |
                              |                 ask info (approved)  |  |  | approve
                              +--author replies or timer ends-- Waiting on author
                                                                        |  v
                                                         reject         | Send buffer (10 s, undoable)
                                                           +------------+  |
                                                           v               v runs on GitHub
                                                          Done <-----------+
Done --new activity--> AI analyzing
Ready for you --snooze--> Snoozed --timer--> Ready for you
```

States stored per item: `new`, `analyzing`, `ready`, `needs_you`, `waiting_author`,
`snoozed`, `sending`, `done`. A `ready` proposal becomes `stale` when the item
changes before it is approved.

## 6. Windows

There are two surfaces the user lives in: the **tray popover**, which they glance at, and the
**Inbox window**, where they work. Everything else is a sheet over the Inbox or a tab in
one Settings window.

### 6.1 Tray popover (menu bar)

Job: answer "do I need to look?" in one second.

```
┌──────────────────────────────────────┐
│ 10 items need you                    │
│ Synced 2 min ago · next sync 14:32   │
│ ┌───────┐ ┌──────────┐ ┌─────────┐   │
│ │ 7     │ │ 3        │ │ 2       │   │
│ │ Ready │ │ Needs you│ │ Replies │   │
│ └───────┘ └──────────┘ └─────────┘   │
│ asyncapi/cli            6 · 1 reply  │
│ asyncapi/generator      4            │
│ asyncapi/glee           0 · caught up│
│ ──────────────────────────────────── │
│ ▸ Open Inbox                  ⌘⇧T    │
│   Sync now                           │
│   Pause triage…   1 h · until tmrw   │
│   Settings                    ⌘,     │
│   Quit                               │
└──────────────────────────────────────┘
```

- Badge = the number of items that need the user. **Red only** for a possible security report, with a
  banner above the counts: "asyncapi/cli #1845 may be a vulnerability report — review now".
- States: syncing (spinner), offline (dimmed, "catching up when online"),
  OpenCode down (warning with a Fix button), paused (pause glyph), rate-limited ("next sync 14:32").
- Closing the Inbox window never quits the app. `⌘⇧T` is a global hotkey.

### 6.2 First run (one window, five steps)

Job: from install to the first useful proposal in under 5 minutes, building trust before anything touches GitHub.

1. **Engine check.** Find `opencode` on PATH and check the version. If missing, show a copy-paste install command and a Re-check button.
2. **Sign in to GitHub.** Device flow, or "Use my `gh` login" if it's detected.
3. **Pick repos.** Repos where the user has triage permission or higher, sorted by activity, with weekly volume. Nothing pre-selected.
4. **Pick a model.** Hosted by default, local optional. A live test on one real recent issue shows the proposal it would make.
5. **Learn the repo.** Read the labels, templates, CONTRIBUTING, saved replies and the last ~50 triaged items, then show the result for confirmation.

Wireframe for step 5:

```
 ✓ Engine  ✓ GitHub  ✓ Repos  ✓ Model  (5) Learn the repo
 ───────────────────────────────────────────────────────────────────
 Here's what I learned about asyncapi/cli
 From 31 labels, 3 issue templates, CONTRIBUTING.md and the last 50 triaged items.

 ┌ LABEL ─────────── MEANING (editable) ──────────────── AI MAY USE ┐  ┌ Rules found in CONTRIBUTING ┐
 │ bug              Something is broken; Bug template      [x] Yes   │  │ · Open an issue before a PR  │
 │ enhancement      New feature or request                 [x] Yes   │  │ · PR only after assignment   │
 │ question         Support; often redirected to Slack     [x] Yes   │  │ · Conventional commit titles │
 │ good first issue Small, well-scoped fix                 [x] Yes   │  └──────────────────────────────┘
 │ area/*           Technical area                         [x] Yes   │  ┌ Bots already active ────────┐
 │ stale            Set by the stale workflow              [ ] No    │  │ Welcome message, stale       │
 │ released         Set by the release bot                 [ ] No    │  │ workflow. BMO stays quiet     │
 └───────────────────────────────────────────────────────────────────┘  │ where they already act.       │
                                                                          └──────────────────────────────┘
 HOW TO START
 (•) Dry-run the last 7 days: shadow mode, compare with what humans did. Nothing can run.
 ( ) Start from now

 [Back]                                  Re-learn any time in Settings › Repos   [Looks right — start dry run]
```

The dry run fills the Inbox in **shadow mode**. Proposals sit next to what humans actually
did, and nothing can execute. It's the risk-free way to judge the model.

### 6.3 Inbox (main window)

Job: take the user from N items to zero quickly, without losing judgment. Three panes, which can collapse to two (`⌘\`).

```
┌ Triage — Inbox ─────────────────────────────────── Synced 2 min ago · next 14:32  [Search or run a command ⌘K] ┐
│ VIEWS               │ Ready  7 items · oldest first   [Batch approve labels ⌘A] │ `asyncapi validate` crashes on $ref…      │
│ Needs you        3  │───────────────────────────────────────────────────────────│ asyncapi/cli #1842 · @newdev · first       │
│▸Ready            7  │▌asyncapi/cli #1842 · issue · 2h · first-timer             │ contribution · no labels · Open on GitHub │
│ Replies          2  │▌`asyncapi validate` crashes on $ref to a remote file      │───────────────────────────────────────────│
│ Waiting on author 5 │▌Bug · repro included  [+bug] [+area/cli] [reply]           │ │ [Bug report] Steps to reproduce: …      │
│ Snoozed          1  │───────────────────────────────────────────────────────────│ │ Actual: [TypeError: Cannot read …]      │
│ Done today      14  │ asyncapi/generator #1311 · PR · 3h                        │ │ Version: CLI 2.3.0 · Node 22 · macOS    │
│                     │ fix: handle empty channels in template                    │                                           │
│ REPOS               │ Process · no linked issue [request changes] [+area/gen…]  │ Proposals            3 of 4 · toggle 1–4  │
│ asyncapi/cli     6  │───────────────────────────────────────────────────────────│ [1][x] Add label bug                      │
│ asyncapi/generator 4│ asyncapi/cli #1840 · issue · 5h                           │        Bug template; stack trace · evidence│
│ asyncapi/glee    2  │ How do I bundle multiple files into one document?         │ [2][x] Add label area/cli                 │
│                     │ Support question · docs exist [+question] [reply] [close] │ [3][x] Post reply    Saved reply · warm   │
│ SAVED FILTERS       │───────────────────────────────────────────────────────────│   ┌ Thanks for the clear report… ┐        │
│ Label-only proposals│ asyncapi/cli #1839 · issue · 6h                           │   └───────────────────────────────┘        │
│ First-time contribs │ Validation error with 3.0 message traits                  │ [4][ ] Assign @souvikns                    │
│                     │ Likely duplicate of #1790  [dup?] [+bug]                  │ ┌ Private · never posted ─────────────┐   │
│                     │ … (glee #612 feature, generator #1309 docs typo)          │ │ First-time contributor → warm tone   │   │
│ Model: <model>      │───────────────────────────────────────────────────────────│ └──────────────────────────────────────┘  │
│ Runs today 41 / 200 │ j k move · a approve · e edit · x reject · s snooze · ?   │ [Approve 3 of 4 a] [Edit e] [Reject x]    │
│                     │                                                           │ [Snooze s]  Actions wait 10 s · ⌘Z undo   │
└─────────────────────┴───────────────────────────────────────────────────────────┴───────────────────────────────────────────┘
```

**Sidebar views:**
- **Needs you:** low confidence, a question to answer, or a human-only decision
- **Ready:** high-confidence proposals, approvable with one key
- **Replies:** authors answered a needs-info request
- **Waiting on author:** with a countdown
- **Snoozed**
- **Done**
- then the per-repo list and saved filters

**Each list row shows:**
- repo, `#number` and an issue/PR icon
- the title
- the AI's one-line read ("Bug · repro included")
- proposal chips
- age
- an author badge (first-timer, maintainer, bot)

**Sorting:** Needs you first, then security, then oldest first, so no reporter waits forever.

**Batch mode:** filter (for example "label-only proposals in asyncapi/cli"), press `⌘A`, review a summary
sheet ("14 items · 22 labels"), confirm. **Comments and closes can't be batch-approved**
without opening each draft. That's a deliberate speed bump.

**Inbox zero:** "All caught up · next sync in 4 min", plus a quiet summary of what was done today.

#### Keyboard map

| Key | Action |
| --- | --- |
| `j` / `k` | Next / previous item |
| `a` | Approve all selected proposals on this item, then move to the next |
| `1`–`9` | Toggle a single proposal before approving |
| `e` | Edit the reply draft (`⌘↵` to approve) |
| `x` | Reject, with an optional reason key (wrong label, not a dup, tone, other) |
| `s` | Snooze (tomorrow, next week, until the author replies) |
| `o` | Open on GitHub |
| `d` | Open the duplicate compare sheet |
| `r` | Re-run the AI with a hint ("it's a docs issue") |
| Shift-select + `a` / `x` | Bulk approve or reject |
| `⌘A` | Batch-approve labels in the current filter |
| `⌘Z` | Undo within the 10-second send buffer |
| `⌘K` | Command palette |
| `⌘\` | Collapse the sidebar |
| `g` then `i` / `r` / `w` | Go to Inbox / Replies / Waiting |
| `?` | Show all keys |

### 6.4 Item detail (right pane, or full window with `↵`)

- **Header:**
    - title, repo and number
    - author context: first contribution? past items? AI disclosure present?
    - current labels and state
- **Body:** rendered, with the **parts the AI relied on highlighted**. The thread is collapsed to the last 3
  comments, with an "AI summary of N earlier comments" toggle. Linked issues and PRs are shown.
- **Proposal stack:** one card per proposal, each with:
    - a checkbox and number (`1`–`9`)
    - the action
    - a one-line rationale
    - an evidence link that scrolls to the quoted text
- **Reply draft:** an inline editor. Shows the saved reply it's based on (swap with `⌘;`) and a tone
  toggle (concise / warm / firm). First-time contributors get the warm tone by default.
- **Private panel** (lock icon, dashed border): signals that are never posted.
- **Footer:**
    - Approve N of M (`a`) · Edit (`e`) · Reject (`x`) · Snooze (`s`)
    - "Actions wait 10 s · ⌘Z undo"

### 6.5 PR view (the same layout, with PR sections)

```
┌ Ready (list, sidebar collapsed) ┬ fix: handle empty channels in template ────────────────────────────────────────┐
│▌generator #1311 · PR · +42 −6   │ asyncapi/generator #1311 · @contrib42 · 1 earlier PR (closed) · CI passing      │
│ cli #1840 …                     │ ┌ Summary (private) ────────────┐ ┌ Risk flags (private) ──────────────────┐   │
│ cli #1839 …                     │ │ · Guards docs with no channels│ │ ! No test covers the new branch        │   │
│                                 │ │ · 1 helper + 1 fixture changed│ │ · No config, CI or public API touched  │   │
│                                 │ │ · No new tests                │ │ · Small diff                           │   │
│                                 │ └───────────────────────────────┘ └────────────────────────────────────────┘   │
│                                 │ ┌ CONTRIBUTING checks ──────────┐ ┌ Private signals · never posted ───────┐   │
│                                 │ │ ✕ Linked issue                │ │ No linked issue, template empty, the   │   │
│                                 │ │ ✕ Author assigned first       │ │ earlier PR closed after unanswered     │   │
│                                 │ │ ✓ Conventional title          │ │ review. A signal, not a verdict.       │   │
│                                 │ │ ✕ Tests touched               │ └────────────────────────────────────────┘   │
│                                 │ │ ✓ CI passing                  │                                               │
│                                 │ └───────────────────────────────┘                                               │
│                                 │ [1][x] Request changes with this comment (from failed checks; never mentions AI)│
│                                 │   "Thanks for the fix! Per CONTRIBUTING, PRs start from an issue a maintainer   │
│                                 │    assigned to you. Could you open or link one and add a test? …"              │
│                                 │ [2][x] Add label area/generator                                                │
│                                 │ [Approve 2 of 2 a] [Edit e] [Reject x]   Approve and merge stay on GitHub.     │
└─────────────────────────────────┴─────────────────────────────────────────────────────────────────────────────────┘
```

- The summary and risk flags are private notes. The process checklist comes from the repo profile.
- **BMO never approves or merges.** It can only draft review comments and request changes.

### 6.6 Duplicate compare (sheet over the Inbox, opened with `d`)

```
┌ Is #1839 a duplicate?   3 candidates · open and closed                                         esc close ┐
│ CANDIDATES ↑↓            │ NEW · cli #1839 · 6h                 │ CANDIDATE · cli #1790 · open · 4 👍      │
│▌#1790 · open             │ Validation error with 3.0 message    │ Message traits rejected by validate in v3│
│ same error · same command│ traits                               │ Using traits in an [AsyncAPI 3.0.0] file │
│ · same spec version      │ … ["must NOT have additional         │ fails with ["must NOT have additional    │
│ #1622 · closed as fixed  │ properties"] … [version 3.0.0] …      │ properties"].                            │
│ fixed in 2.1.0; reporter │                                      │ Label: bug · no assignee · 9 days idle   │
│ is on 2.3.0              │                                      │                                          │
│ #1504 · closed           │                                      │                                          │
├──────────────────────────┴──────────────────────────────────────┴──────────────────────────────────────────┤
│ DRAFT COMMENT: "Thanks for reporting! This looks like the same problem as #1790, so I'm closing this one…" │
│ [Close as duplicate of #1790  a]  [Link only  l]  [Not a duplicate  n]     "Not a duplicate" teaches the    │
│                                                                              repo profile                    │
└──────────────────────────────────────────────────────────────────────────────────────────────────────────────┘
```

- Matching sentences are highlighted in both panes. Each candidate lists its similarity reasons.
- If the best candidate was closed as fixed, the proposal changes to "Fixed in vX — ask the reporter to upgrade".

### 6.7 Activity log

- A timeline of executed actions, newest first. Filters: repo, action type, auto vs approved.
- Each entry shows:
    - what ran
    - who approved it (the user, or a rule)
    - the original draft vs. what was sent, if edited
    - **"what the model saw"** (the prompt context)
- An Undo button where GitHub allows it (remove a label, reopen, delete a comment). Comments link to the thread.

### 6.8 Settings (one window with tabs)

- **Repos**, one page per repo:
    - watch triggers (new only, or new plus updates)
    - **label map** (which labels the AI may use, plus a one-line meaning each, editable)
    - saved replies
    - reply tone and sign-off
    - stale policy (days to nudge, days to close, exempt labels)
    - Re-learn repo
- **Rules (trust ladder):** see the wireframe below.
- **Model:**
    - provider and model
    - a test button
    - a daily run cap (default shown: 200)
    - max items per sync
    - context budget
- **Engine:** OpenCode version, status, logs, restart.
- **Account:** GitHub identity, token scopes, sign out.
- **App:**
    - launch at login
    - poll interval
    - notification quiet hours
    - send-buffer length

```
 Settings   Repos  [Rules]  Model  Engine  Account  App
 Trust is earned per action, per repo
 Everything starts at Suggest. Auto unlocks at 95% approved unedited over ≥ 40 decisions.
 Comments and closes can never run on Auto.

 ACTION               asyncapi/cli                 asyncapi/generator           asyncapi/glee
 Type labels          Off | Suggest | [Auto]       Off | [Suggest] | Auto       Off | [Suggest] | Auto🔒
                      47 ok · 2 edited · 1 rej     Eligible: 41 ok · 1 edited   12 decisions, needs 40
 Area labels          Off | [Suggest] | Auto🔒     Off | [Suggest] | Auto🔒     [Off] | Suggest | Auto🔒
                      38 ok · 6 edited (86%)       22 decisions                 No area labels in repo
 Link duplicates      Off | [Suggest] | Auto🔒     …                            …
 Replies and comments Off | [Suggest]  (always reviewed)
 Close issues or PRs  Off | [Suggest]  (always reviewed)

 ┌ asyncapi/generator type labels are eligible for Auto. Auto actions stay in Done and are undoable. [Turn on Auto] ┐
```

The "Link duplicates" row is a placeholder that shows how the lock works. Under the hard rules,
only **labels** can ever reach Auto in v1.

### 6.9 Command palette (`⌘K`)

A fuzzy search over items, views, repos and commands ("pause asyncapi/glee", "re-learn repo",
"open settings: rules"). It's the escape hatch for anything without a key.

### 6.10 Notifications

- **Digest:** one notification per sync batch that produced items ("5 new in asyncapi/cli · 3 ready").
  Clicking it opens that view.
- **Urgent:** a possible security report, even during quiet hours.
- Nothing per item or per comment.

## 7. Key flows to prototype first

1. **Morning pass.** A notification ("9 waiting"), then `⌘⇧T` opens Ready, then `a a j e … ⌘↵ a`,
   then Needs you (3 judgment calls), then inbox zero in about 10 minutes.
2. **Needs-info loop.** Approve the drafted ask, and the item moves to Waiting (14-day countdown). The author
   replies, and it lands in Replies with a re-analysis ("repro now present → +bug, remove needs-info").
   With no reply, there's a nudge draft, then a kind close draft with a reopen invitation.
3. **Duplicate.** The `dup?` chip, then `d`, then the compare sheet, then close with the drafted comment, or mark it "not a dup".
4. **AI-slop PR.** Private reasons, plus a polite public request based on the process. It never mentions AI.
5. **Security report.** The tray goes red, plus an immediate notification. The draft moves the reporter to private
   vulnerability reporting and proposes no labels that would draw attention.

## 8. Edge cases

- **The item changes while a proposal is pending** (edited, new comment, labelled by someone else):
  mark the proposal stale and re-analyse. Never execute against old context.
- **Another maintainer acts first on GitHub:** drop the proposals that no longer apply, and show "handled by @x" in Done.
- **Executing fails** (permissions, rate limit, locked): keep the item in Ready with an error banner and a retry button. Never fail silently.
- **Malformed model output twice:** move the item to Needs you as "AI couldn't read this", with no proposals.
- **A huge thread or diff:** summarise first and show a "context trimmed" badge.
- **A burst of 50+ items after a release:** batch them, respect the daily cap, and show "18 queued · resumes 09:00" in the tray.
- **The laptop sleeps for days:** catch up via the cursor, then send one "while you were away" digest.
- **A non-English reporter:** draft in their language with an English preview, and let the user choose.
- **A bot author** (Dependabot, Renovate): skip by default, with a per-repo toggle.

## 9. Visual direction for the wireframes

- Low-fi and neutral: off-white surfaces (`#F6F6F5`), light borders (`#E3E3E0`), near-black text (`#1C1C1A`),
  muted text (`#66665F`), one accent blue (`#2F5BD3`), amber for a possible duplicate (`#B4540A`),
  red only for security (`#B42318`).
- Inter for the UI and JetBrains Mono for keycaps. Keycap chips appear next to every action
  so the keyboard is learned through use.
- Private notes always have a dashed border, a muted background and the "Private · never posted" label.
- Evidence highlights use a soft yellow (`#FFF1C2`).
- The mascot (an original sprout robot) appears only on empty or inbox-zero states and in the tray icon,
  never inside decision UI.

## 10. Open questions (not yet decided)

- [ ] **Shared rotation:** should two maintainers see each other's pending approvals? Or is v1 single-player?
- [ ] **Slack:** should BMO replace watching `#97_bot-github-new-issues-prs`, or post "triaged by" back to it?
- [ ] **Existing bots:** stay quiet where welcome and stale bots act, or offer to replace them?
- [ ] **Signature:** a "drafted with BMO" footer on replies, or none?
- [ ] **Backlog:** a one-time sweep mode for the existing open backlog, or new items only in v1?
- [ ] **PR scope:** process checks only in v1, or full diff summaries too, given the context limits?
- [ ] **Discussions:** is GitHub Discussions in scope?

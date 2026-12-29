# BMO — UX spec

The AI handles the reading. The maintainer keeps everything that speaks for the
project. BMO should feel like a well-briefed teammate handing you a stack of
decisions, not a bot you have to supervise.

Design target: one maintainer on AsyncAPI repos, about 10–50 items a day, with a
keyboard-first inbox and a daily habit of reaching inbox zero in about 10 minutes.

---

## 1. What BMO does, in plain steps

1. **Watches** the chosen repos while the laptop is on, polling every few minutes. Issues and PRs are both in scope for v1.
2. **Groups them into threads.** A thread is an issue plus the PRs linked to it. A PR with no linked issue is a
   **rogue PR** and is a thread on its own (see §4a).
3. **Reads** each thread: issue and PR bodies, comments, the timeline, labels, assignees, CI, the diff,
   templates, CONTRIBUTING, CODEOWNERS and similar past issues.
4. **Drafts proposals**, each with a reason and a target (the issue or one of its PRs): a label, a reply,
   an assignment, a review request, a possible duplicate, a PR process check.
5. **Shows them in an inbox.** One row per thread. `a` approves, `e` edits, `x` rejects, `s` snoozes.
6. **Acts as you**, after a 10-second undo window: applies labels, posts the reply, assigns, closes or links.
7. **Follows up.** Asking for info parks the thread. It comes back when the author replies or a timer runs out.
8. **Learns.** Edits and rejections teach the repo profile. Accurate actions (labels only) can earn Auto.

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
| PR process checks (linked issue, assigned first, template filled, conventional title, tests, CI) | Drafts a polite comment listing the failed checks | One key |
| Rogue PR (no linked issue) | Searches open and closed issues for the closest match and drafts "could you link #N?" | Draft |
| Unanswered "can I take this?" | Spots a contributor who asked to work on an issue and got no maintainer answer; proposes assigning them | One key |
| PR linked to an issue | Proposes copying the issue's labels to the PR, and a note on the issue so people waiting on it see the PR | One key / Draft |
| Competing PRs on one issue | Flags them side by side in the thread; the maintainer picks | Human only |
| Review request | Proposes requesting review from the CODEOWNER of the changed paths | One key |
| Low-effort or AI-generated PR signal | Lists the reasons privately | Private note, never posted |
| `good first issue` | Proposes it for small, well-scoped fixes (the Glee rule is under 10 lines) | One key |
| Possible security report | Urgent alert. Drafts a move to private vulnerability reporting | Draft, urgent |
| Stale follow-up | Nudge after N days waiting for info, then a kind close with a reopen invitation. Bugs are exempt | Draft |
| Priority, roadmap fit, "not planned" | Summarises the thread and the opinions in it | Human only |
| Assignment | Suggests people who recently touched those files | One key |

## 4. UX principles

1. **The unit is the thread, not the action.** One row per issue together with its linked PRs
   (or per rogue PR), with all its proposals bundled. Each proposal names its target (`ISSUE #1842`,
   `PR #1851`). Approve them all, or switch individual ones on and off with 1–9. Batching by
   action type is still available as a filter ("label-only proposals").
2. **Show the reason next to every proposal**, with evidence: a quoted template field, a
   duplicate side by side, a file path. If it can't be checked in about 2 seconds, it isn't ready.
3. **Keyboard first, mouse never required.** `⌘K` opens everything else, and `?` shows all keys.
4. **Nothing is instant, everything is undoable.** A 10-second send buffer, then undo in the
   activity log where GitHub allows it.
5. **Private by default, public by decision.** Only approved text reaches GitHub.
6. **Trust is earned per repo and per action.** Everything starts at Suggest. Comments and
   closes can never be automatic.
7. **Done means done until something changes.** A new reply, a new or updated PR, or a timer brings the thread back
   with a fresh proposal.
8. **Be honest about uncertainty.** A low-confidence thread goes to "Needs your judgment" with a
   question ("bug or support?"), not a weak guess.
9. **Batch on a calm cadence, alert on emergencies.** One digest notification per sync. The
   only interruption is a possible security report.
10. **Respect the reporter.** Kind, specific wording, gentler with first-time contributors. Never
    post anything that reads like a bot unless the user wants it to.

## 4a. Threads

**What goes in a thread**
- An issue plus every **open** PR linked to it. An issue with no PRs is a thread of one.
- A PR is linked to an issue when GitHub reports it (a closing keyword such as "Fixes #1842" in the PR
  body, or a manual link in the Development sidebar). A plain mention ("see #1842") is not a link; it
  shows in the Story as a reference.
- A PR that closes several issues joins the thread of the first one it names. The others are shown
  as references.
- A PR linked to an issue in another repo is not rogue. It forms its own thread in its own repo, with
  the cross-repo link shown.
- **Rogue PR:** an open PR with no linked issue. It is a thread on its own and gets the rogue checks.
- Closed and merged PRs stay in the Story as history but don't count as members.

**What BMO works out without the model** (plain Go over GitHub data; cheap and checkable)
- links between issues and PRs, rogue PRs, and competing PRs (two or more open PRs on one issue)
- CI status, draft or open, diff size (+/− lines, files)
- first contribution to the repo or the org, the author's merged PRs in the org
- assignees, and whether a maintainer has commented since the author's last comment
- CODEOWNERS for the changed paths
- CONTRIBUTING checks that are mechanical: linked issue, author assigned first, conventional title,
  tests touched, CI passing
- candidate issues for a rogue PR (a GitHub search on its title and changed paths)
- bot comments, which are hidden by default

**What the model judges** (from the context above; it still has no tools)
- "BMO's read": a short summary of where the thread stands and what's blocking it
- "What the PR does": a plain summary of the diff
- whether a comment is someone asking to work on the issue
- which candidate issue, if any, a rogue PR belongs to
- whether the PR template sections are really filled in
- low-effort signals (private only)
- the proposals and their drafts

## 5. Thread lifecycle (state machine)

The thread is what moves between states. A change to **any** member (the issue or one of its PRs)
brings the thread back for re-analysis.

```
New thread --polled--> AI analyzing --drafted--> Ready for you --> [Your call]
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

States stored per thread: `new`, `analyzing`, `ready`, `needs_you`, `waiting_author`,
`snoozed`, `sending`, `done`. A `ready` proposal becomes `stale` when its target (or any
member of the thread) changes before it is approved.

The sidebar names these states for people: `needs_you` → **Needs your judgment**, `ready` →
**Ready to approve**, a `waiting_author` thread whose author replied → **Authors replied**,
`waiting_author` → **Waiting on authors**, `done` today → **Done today**.

## 6. Windows

There are two surfaces the user lives in: the **tray popover**, which they glance at, and the
**Inbox window**, where they work. Everything else is a sheet over the Inbox or a tab in
one Settings window.

### 6.1 Tray popover (menu bar)

Job: answer "do I need to look?" in one second. It is a small window attached to the tray icon,
not a plain menu.

![Tray popover and icon states](wireframes/tray-popover.png)

```
┌──────────────────────────────────────────────┐
│ ┌ Possible security report ────────────────┐ │   ← only when there is one
│ │ asyncapi/cli #1845 · opened 4 min ago ·   │ │
│ │ Review now                                │ │
│ └───────────────────────────────────────────┘ │
│ (bmo) 10 things need you                      │
│       Synced 2 min ago · next sync 12:32      │
│ Needs your judgment                        3  │
│ Ready to approve                           5  │
│ Authors replied                            2  │
│ Waiting on authors                         5  │   ← muted; not counted in "need you"
│ Rogue PRs (no linked issue)                2  │   ← amber count
│ ───────────────────────────────────────────── │
│ REPOS                                         │
│ asyncapi/cli                               6  │
│ asyncapi/generator                         4  │
│ asyncapi/glee                  all caught up  │
│ Today: 14 handled · 3 labels applied automatically │
│ ───────────────────────────────────────────── │
│ ▸ Open Inbox                           ⌘⇧T    │
│   Sync now                                    │
│   Pause BMO…              1 h · until tomorrow│
│   Settings                              ⌘,    │
│   Quit BMO                                    │
└──────────────────────────────────────────────┘
```

- "Need you" = Needs your judgment + Ready to approve + Authors replied. Waiting on authors is shown
  but not counted. Rogue PRs is a cross-cutting count (they are already inside the other counts).
- Clicking a view or repo opens the Inbox on it. The security banner opens that thread.
- The banner sits above everything else; counts, repos and actions stay the same.
- Closing the Inbox window never quits the app. `⌘⇧T` is a global hotkey.

**Menu bar icon states** (the mascot glyph plus an optional count):

| State | Icon |
| --- | --- |
| Items waiting | glyph + count ("10") |
| All caught up | glyph alone |
| Syncing | hollow/spinning glyph + count |
| Paused | dimmed glyph + pause bars |
| Offline | dimmed glyph |
| Engine down | glyph + "!" · clicking opens the fix |
| Security report | red glyph + count on a red pill (the only use of red) |

Rate limits show in the popover as "next sync 12:32", not as an icon state.

### 6.2 First run (one window, four steps)

Job: from install to watching repos in a few minutes, building trust before anything touches GitHub.
The window opens on launch while no repo is watched. Steps: **Engine → GitHub → Repos → Labels**,
with a stepper at the top.

1. **Check the engine.** Find `opencode` on PATH and check it's 2.3.x. If it's missing or the wrong
   version, show the problem and a command to copy (`curl -fsSL https://opencode.ai/install | bash`,
   or `opencode upgrade 2.3.0`). It also finds `git`, which BMO uses to check issues against the code
   (`xcode-select --install` when missing). `r` checks again, `↵` continues.
2. **Check GitHub.** BMO reuses the GitHub CLI login: "Using your gh login as @souvikns". It asks `gh`
   for the token each time it needs one and never stores it. There is no BMO sign-in. Problems come with
   a command to copy: `brew install gh`, `gh auth login`, or `gh auth refresh -s read:org` when a scope is
   missing. `r` checks again, `↵` continues, `esc` goes back.
3. **Pick repos.** Every repo from the user's account and organisations where they have triage
   permission or higher. Archived repos are left out.
    - Rows show `owner/name`, Private and Fork badges, open issue count and last push.
    - An owner dropdown (`o`) and a search box (`/`) narrow the list. `↑↓` or `j k` move.
    - Nothing is picked for you. `⌘↵` saves and continues.
    - If an organisation hides repos behind SSO, a note says so.
4. **Confirm labels**, one repo at a time ("Repo 2 of 3").
    - BMO reads the repo's labels, the last 100 issues, its CONTRIBUTING.md and issue templates (falling
      back to the owner's `.github` repo, as GitHub does).
    - The header says what it read: "From 39 labels, 4 issue templates, CONTRIBUTING.md and the last 100 issues."
    - A table of labels: **AI may use** (checkbox), colour, name, an editable one-line **meaning** that the
      model reads, and how often it was used.
    - "AI may use" starts on for labels used recently or common triage labels (bug, enhancement, question,
      docs, good first issue, help wanted). It starts off for process and bot labels (stale, release,
      dependencies, duplicate, wontfix, security, and similar).
    - A side panel shows where CONTRIBUTING.md and the issue templates were found.
    - The footer counts what the AI may use and how many of those have no meaning yet.
      `⌘↵` saves and moves to the next repo; the last one finishes setup.

Wireframe for step 4:

```
 ✓ Engine  ✓ GitHub  ✓ Repos  (4) Labels
 ───────────────────────────────────────────────────────────────────────────────
 Here's what I learned about asyncapi/cli
 Repo 1 of 3. From 39 labels, 4 issue templates, CONTRIBUTING.md and the last 100 issues.

 ┌ AI MAY USE ─ LABEL ──────────── MEANING (THE AI READS THIS) ─────── USED ┐  ┌ Contributing guide ─────────┐
 │ [x]          ● bug              Something is broken                  41× │  │ asyncapi/.github:           │
 │ [x]          ● enhancement      New feature or request               22× │  │ CONTRIBUTING.md             │
 │ [x]          ● question         Support; often redirected to Slack    6× │  └─────────────────────────────┘
 │ [x]          ● good first issue Small, well-scoped fix                3× │  ┌ Issue templates · asyncapi/.github ┐
 │ [ ]          ● stale            Set by the stale workflow            12× │  │ bug.yml · enhancement.yml … │
 │ [ ]          ● released         Set by the release bot                —  │  └─────────────────────────────┘
 └──────────────────────────────────────────────────────────────────────────┘  BMO only proposes labels marked
                                                                                "AI may use".
 [Back]          The AI may use 10 of 39 labels. 2 have no meaning yet.      [Looks right — next repo ⌘↵]
```

**Not built yet**
- **Model:** there is no model step. The model is chosen in Settings › Model.
- **Dry run:** a choice after the last repo between "Dry-run the last 7 days" (shadow mode: proposals sit
  next to what humans actually did, and nothing can execute) and "Start from now".
- **Rules found in CONTRIBUTING** and **bots already active**: the panel lists where the files are,
  not what they say.

### 6.2a Watched Repos (window, from the tray)

The tray's **Watched Repos…** opens a list of what BMO watches, so first run is never shown twice.

- Each row: `owner/name`, when it was added, and either "AI may use 10 of 39 labels" or a
  **Labels not confirmed** badge.
- `a` adds repos: the same picker as first run, listing only repos not already watched, then the label
  step for the new ones.
- `e` edits the focused repo's labels (the step 4 table, with the user's earlier choices kept; labels
  deleted on GitHub drop out).
- `⌫` removes a repo after an inline confirm ("Stop watching and forget its labels?" `↵` / `esc`).
- `↑↓` or `j k` move. `esc` goes back, then closes the window.

### 6.3 Inbox (main window)

Job: take the user from N threads to zero quickly, without losing judgment. Three panes, which can
collapse to two (`⌘\`).

![Inbox: an issue with its linked PR](wireframes/inbox-thread.png)

```
┌ BMO — Inbox ──────────────────────────────────── Synced 2 min ago · next 12:32 · ⌘K search ┐
│ REPOS              │ Ready to approve · 3      │ Title                                     │
│ All repos       10 │ [All] Issue+PR Issue Rogue│ [Issue #1842] → [PR #1851] · o            │
│ ▾ asyncapi/cli   6 │───────────────────────────│ Story  Issue  PR changes  People          │
│   Needs judgment 1 │▌issue #1842 · @newdev · 2d├──────────────────────────┬────────────────┤
│ ▸ Ready to appr. 3 │▌title                     │ timeline (issue + PRs)   │ Proposals 3/4  │
│   Authors repl.  1 │▌ ↳ PR #1851 · CI passing  │ · What the PR does       │ [1][x] ISSUE…  │
│   Waiting on au. 2 │▌one-line read · chips     │ · bot comments hidden    │ [2][x] PR …    │
│   Done today     8 │───────────────────────────│ ┌ BMO's read ┐           │ ┌ Private ┐    │
│ ▸ asyncapi/gen.  4 │ next thread …             │ └────────────┘           │ └─────────┘    │
│ ▸ asyncapi/glee  ✓ │                           │                          │                │
│ + Add repo         │ j k · a · e · x · s · ?   ├──────────────────────────┴────────────────┤
│                    │                           │ [Approve 3 of 4 a] [Edit e] [Reject x] [s]│
└────────────────────┴───────────────────────────┴───────────────────────────────────────────┘
```

**Sidebar**
- **All repos** (total), then one entry per watched repo with its count, or ✓ when caught up.
- A repo expands to its views: **Needs your judgment**, **Ready to approve**, **Authors replied**,
  **Waiting on authors**, **Done today**. **Snoozed** appears only when something is snoozed.
- All repos expands to the same views across every repo.
- **Not triaged yet** sits above the views while threads haven't been analysed (before AI triage runs, it
  holds every open thread). It disappears when empty.
- **+ Add repo** at the bottom opens the Watched Repos add flow.

**List header:** the view name, the repo (or "all repos"), the thread count and the sort. Filter tabs
below it: **All · Issue + PR · Issue · Rogue PR** (`f` cycles them).

**Each list row shows:**
- repo, issue or PR number, author, age and comment count
- the title
- each linked PR on its own `↳` line: number, author, draft/open, CI, +/− lines
- the one-line read ("PR fixes it · author was never assigned", "Support question · docs exist")
- flags ("2 competing PRs", "Rogue PR · no linked issue", "closest issue: #1288") and proposal chips
- a rogue PR row has an amber left edge and background

**Sorting:** security first, then oldest first, so no reporter waits forever.

**Batch mode:** filter (for example "label-only proposals in asyncapi/cli"), press `⌘A`, review a summary
sheet ("14 threads · 22 labels"), confirm. **Comments, assignments and closes can't be batch-approved**
without opening each draft. That's a deliberate speed bump.

**Inbox zero:** "All caught up · next sync in 4 min", plus a quiet summary of what was done today.

#### Keyboard map

| Key | Action |
| --- | --- |
| `j` / `k` | Next / previous thread |
| `a` | Approve all selected proposals on this thread, then move to the next |
| `1`–`9` | Toggle a single proposal before approving |
| `e` | Edit the selected draft (`⌘↵` to approve) |
| `x` | Reject, with an optional reason key (wrong label, not a dup, tone, other) |
| `s` | Snooze (tomorrow, next week, until the author replies) |
| `o` | Open on GitHub (the issue, or the PR for a rogue PR) |
| `f` | Cycle the filter tabs (All · Issue + PR · Issue · Rogue PR) |
| `[` / `]` | Previous / next detail tab (Story · Issue · PR changes · People) |
| `d` | Open the duplicate compare sheet |
| `r` | Re-run the AI with a hint ("it's a docs issue") |
| Shift-select + `a` / `x` | Bulk approve or reject |
| `⌘A` | Batch-approve labels in the current filter |
| `⌘Z` | Undo within the 10-second send buffer |
| `⌘K` | Command palette |
| `⌘\` | Collapse the sidebar |
| `⌘R` | Sync now |
| `g` then `i` / `r` / `w` | Go to Inbox / Authors replied / Waiting on authors |
| `?` | Show all keys |

### 6.4 Thread detail (right pane, or full window with `↵`)

- **Header:**
    - the title (the issue's, or the PR's for a rogue PR)
    - chips for the members: `Issue #1842 · open · bug` → `PR #1851 · open · CI passing`, or
      `Rogue PR` · `PR #1311 · open · CI passing` → "no linked issue"
    - Open on GitHub (`o`)
- **Tabs:**
    - **Story** (default): one timeline that merges the issue and its PRs, oldest first.
        - Each event: who, what, when, plus context ("first contribution", "says 'Fixes #1842'").
        - Process gaps are marked in amber on the event ("no maintainer answered").
        - A PR-opened event carries a **What the PR does** box: the change in plain words, files, +/−, CI, review state.
        - Bot comments are collapsed ("2 bot comments hidden · show").
        - Long histories collapse the middle, with an "AI summary of N earlier events" toggle.
        - Ends with **BMO's read** (blue box): where the thread stands and what's blocking it.
    - **Issue:** the issue body and comments, rendered, with the **parts the AI relied on highlighted**.
      Hidden for a rogue PR.
    - **PR changes:** per PR, the changed files, the diff, the private summary and risk flags. With
      competing PRs, one section per PR.
    - **People:** for each participant: role (author, maintainer, CODEOWNER, bot), first contribution or
      history in the org, what they asked for, assignment.
- **Proposals column** (right of the tabs). As built in the triage slice: the assessment's summary, a
  verdict chip with confidence and quoted evidence (code evidence links to the file at the cloned
  commit), whose move it is with reasons and a "stalled N days" chip, the blocker and the next step,
  then one card per action with Approve `a`, Edit `e` (⌘↵ saves) and Reject `x`; `J`/`K` move between
  cards. Approved labels, comments and closes count down 10 seconds, then go to GitHub; `u` takes
  one back inside the buffer or undoes it once sent, `r` retries a failed send, and sent actions
  whose proposal was replaced stay under "Sent by BMO" (docs/specs/2026-12-02-executor-design.md).
  In a development build (`task dev`) the header shows **Dry run** and nothing is written unless
  it's started with `BMO_SEND=1`; a built app sends. A footer shows the model,
  attempts, cost, "What the model saw", and why there was no code evidence when there wasn't.
  The fuller design below (toggles `1`–`9`, tone toggle, saved replies) is still to come:
    - number (`1`–`9`) and checkbox
    - the **target** (`ISSUE #1842`, `PR #1851`)
    - the action (Assign @x, Comment, Add label, Request review, Note the PR on the issue, Close with a kind note)
    - a one-line rationale ("They asked on Nov 29 and already opened the fix", "Copied from the issue")
    - for a comment: the draft inline, editable with `e`
    - an evidence link that scrolls to the quoted text
- **Reply drafts:** show the saved reply they're based on (swap with `⌘;`) and a tone toggle
  (concise / warm / firm). First-time contributors get the warm tone by default.
- **Private panel** (dashed border, muted, "Private · never posted"): signals that are never posted,
  below the proposals.
- **Footer:**
    - Approve N of M (`a`) · Edit (`e`) · Reject (`x`) · Snooze (`s`)
    - "Actions wait 10 s · ⌘Z undo · BMO never merges"
    - when a selected proposal posts text on a PR: "Public text is about process only. It never mentions AI"

**Proposal kinds in v1**

| Kind | Target | Notes |
| --- | --- | --- |
| Add label | issue or PR | Only labels the repo profile lets the AI use. Can earn Auto. |
| Comment | issue or PR | Draft; always reviewed. |
| Request info | issue | A comment that parks the thread in Waiting on authors. |
| Assign | issue | Usually the person who asked to work on it. |
| Request review | PR | From the CODEOWNER of the changed paths. |
| Note the PR on the issue | issue | A short comment so people waiting on the issue see the PR. |
| Close with a kind note | issue or PR | **Off by default.** For when the author doesn't respond. Never Auto. |
| Private note | — | Never posted. |

### 6.5 Rogue PR (a PR with no linked issue)

Same layout as 6.4. The Issue tab is hidden; the Story adds three boxes.

![Inbox: a rogue PR](wireframes/inbox-rogue-pr.png)

- **Why it's flagged** is an amber box at the top of the Story.
- **Is there an issue for this?** shows the closest candidates BMO found, with the reasons they match.
  If none match well, it says so and the comment asks the author to open an issue.
- **CONTRIBUTING checks** come from the repo profile; each is ✓ or ✕. The mechanical ones are computed
  in Go (§4a); "template filled" is judged by the model.
- The low-effort signal stays in the private panel. Public text only cites process.
- **BMO never approves or merges.** It drafts comments and can request changes; approve and merge stay on GitHub.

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
- **Account:** the GitHub identity from the `gh` login and its scopes. BMO has no sign-out of its own; `gh auth logout` or switching the `gh` account changes it.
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

**As built (v1):** Settings replaces the Watched Repos window and opens from the tray.
- **Repos:** add or remove repos, edit labels, and each repo's stale policy (nudge days,
  close days, exempt labels). Watch triggers, saved replies and tone wait until the
  pipeline uses them.
- **Rules:** per repo, Off or Suggest for labels, comments, closes, assign and review
  requests, with the decisions so far. Off drops that kind from BMO's suggestions; the
  maintainer's own rules still apply. Auto shows as locked or eligible; turning it on
  for labels comes later (`internal/trust` already computes eligibility).
- **Model:** quick and deep model, daily caps, timeouts, and a Test button that sends
  one tiny call with no issue text, through the chosen engine.
- **Engine:** OpenCode or Claude Code, whichever is installed, with "Use for triage".
  Claude Code runs with an Anthropic API key kept in the Keychain, never the Claude
  subscription login. **Account** shows the same `gh` check as First Run. **App:** the sync interval, and whether sending is on or a dry run. The
  send buffer stays at 10 seconds (CLAUDE.md rule 6).
- Settings are read at each pass and model call, so changes apply without a restart.

### 6.9 Command palette (`⌘K`)

A fuzzy search over threads, views, repos and commands ("pause asyncapi/glee", "re-learn repo",
"open settings: rules"). It's the escape hatch for anything without a key.

### 6.10 Notifications

- **Digest:** one notification per sync batch that produced items ("5 new in asyncapi/cli · 3 ready").
  Clicking it opens that view.
- **Urgent:** a possible security report, even during quiet hours.
- Nothing per item or per comment.

## 7. Key flows to prototype first

1. **Morning pass.** A notification ("9 waiting"), then `⌘⇧T` opens Ready, then `a a j e … ⌘↵ a`,
   then Needs you (3 judgment calls), then inbox zero in about 10 minutes.
2. **Needs-info loop.** Approve the drafted ask, and the thread moves to Waiting on authors (14-day countdown). The author
   replies, and it lands in Authors replied with a re-analysis ("repro now present → +bug, remove needs-info").
   With no reply, there's a nudge draft, then a kind close draft with a reopen invitation.
3. **Duplicate.** The `dup?` chip, then `d`, then the compare sheet, then close with the drafted comment, or mark it "not a dup".
4. **AI-slop PR.** Private reasons, plus a polite public request based on the process. It never mentions AI.
5. **Security report.** The tray goes red, plus an immediate notification. The draft moves the reporter to private
   vulnerability reporting and proposes no labels that would draw attention.

## 8. Edge cases

- **A thread changes while a proposal is pending** (edited, new comment, new or updated PR, labelled by someone else):
  mark the proposal stale and re-analyse. Never execute against old context.
- **A linked PR is merged or closed:** it leaves the thread's members and stays in the Story. Proposals that targeted it are dropped.
- **A PR gets linked later** (the author edits in "Fixes #N"): the rogue PR joins that issue's thread, and the thread is re-analysed.
- **Another maintainer acts first on GitHub:** drop the proposals that no longer apply, and show "handled by @x" in Done.
- **Executing fails** (permissions, rate limit, locked): keep the thread in Ready to approve with an error banner and a retry button. Never fail silently.
- **Malformed model output twice:** move the thread to Needs your judgment as "AI couldn't read this", with no proposals.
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
- [ ] **Discussions:** is GitHub Discussions in scope?

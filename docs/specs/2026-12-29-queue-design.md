# Queue: a quick-wins list for clearing the backlog

> Shown as **Desk** since 2026-12-30; the code and these specs still call it the queue.

Status: approved 2026-12-29, being built on branch `queue`. Sits beside the board
(docs/specs/2026-12-02-board-design.md), which stays as a second view.

## 1. Why

The board doesn't scan well: eight columns don't fit, so you scroll sideways; cards
carry too many lines; and "whose move" columns aren't how the maintainer decides
what to do next. The job is clearing a big backlog, **quick wins first**, from the
keyboard.

## 2. The window

- The main window has two tabs: **Queue** (default) and **Board**; Contributors stays
  in the header. The Board and its card sheet are unchanged.
- **The queue** holds every open, undismissed thread where it's your move: the board
  would place it in Needs your OK, Needs a decision or Needs review, or it has
  suggestions waiting for approval. Threads BMO hasn't read yet (the Inbox column)
  are in it too, in their own group.
- **Groups**, in this order: **2 min · 15 min · 1 h · Big · Not read yet**. A thread
  BMO has read but gave no effort goes in Big. Oldest first within a group.
- **Layout** is a mail-style split, always: the list in a 340 px left column, the
  selected thread filling the right. The first row opens when the queue loads, and
  the right pane follows the cursor. A repo filter and a search box sit at the top.
- **Rows** are two lines. On the left, an icon in a circle: grey for an issue,
  amber for a rogue PR (a PR with no issue). Then the title
  (bold until you've opened it this session) with an effort chip (⚡ 2m green, ⏱ 15m blue,
  🕒 1h violet, ⛰ Big slate; amber is kept for rogue PRs), and below it `cli#1852 · 3d` with icons for needs a decision and
  re-reading. An issue's linked PRs sit under it as small cards: "PR #n" and the title,
  then CI, draft, conflict and +/− badges. Labels show in the right pane. Group headings use the effort icon and colour.
- **The right pane** shows the thread's header and everything about it in one scroll
  (`2026-12-30-thread-flow-design.md` §5), with Approve · Skip · Dismiss · Open on GitHub
  pinned in a bar at the bottom. The left column's header counts
  "12 of 87 · 31 quick wins left".
- Empty queue: "All caught up", with a link to the Board.

## 3. Keyboard (the Queue only; the Board stays mouse first)

| Key | Does |
| --- | --- |
| `J` / `K`, `↓` / `↑` | next / previous |
| `[` / `]` | previous / next tab in the right pane |
| `Esc` | close the keys, cancel an edit or hint, or clear the search |
| `1`–`9` | tick or untick that suggestion |
| `A` | approve the ticked suggestions |
| `E` | edit the reply text; `⌘⏎` saves and approves |
| `S` | skip: move on, the item stays |
| `D` | dismiss until the thread changes |
| `O` | open on GitHub |
| `H` | deep look with a hint |
| `U` | take back the last approval |
| `R` | review the approved changes; `⌘⏎` sends all (docs/specs/2026-12-30-approve-review-design.md) |
| `/` · `⌘R` · `?` | search · sync · show keys |

Keys don't fire while typing in a field, except `Esc` and `⌘⏎`.

## 4. Approving

- Approve goes through the existing `Decide` and the executor: the 10 s send buffer,
  audit log and undo. The cursor moves to the next item at once; the approved row
  stays greyed with "Sending… · U undo" until its thread leaves the queue.
- `A` with nothing ticked does nothing and says "Nothing ticked: S skips, D dismisses".
- A stale thread (changed since BMO read it) shows "Changed, re-reading" and Approve is
  off until the new read lands (CLAUDE.md rule 7). No hard rule changes: every action
  still needs approval.
- When the item under the cursor leaves the queue, the cursor moves to the next row,
  not to the top.

## 5. Build

- `board.NeedsYou(column)` (pure): the one definition of "your move" columns, shared
  with the tray popover's count.
- `board.QueueGroup` and `board.SortQueue` (pure): group by effort, Not read yet last,
  oldest first. Table-driven tests.
- `app.Board.Queue(ctx)`: from the existing `snapshot()` and `card()`; returns the
  rows in order with their group.
- The right pane reuses `Thread`, `Decide`, `UndoSend`, `Dismiss`
  and `DeepLook`. No new GitHub paths, no executor changes.
- Frontend in `windows/board/`: `QueueView.tsx`, `QueueRail.tsx`, `QueuePane.tsx`; the
  sheet's tabs are shared, not copied. The keymap is a pure `lib/queue-keys.ts`
  (key + state → action) with a Vitest table. `UIState.page` gains `"queue"`, the new
  default, plus the cursor.

Order: (1) Go queue, test-first; (2) the split view and keys. (A first build had a
one-line list with rows that opened in place and a separate focus mode; the split
replaced both.)

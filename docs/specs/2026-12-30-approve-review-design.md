# Approve, then review, then send

Date: 2026-12-30. Status: agreed with the maintainer.

## 1. The flow

1. **Approve** (A in the queue, or Approve in the card sheet) *stages* the ticked
   suggestions. Nothing goes to GitHub; the queue moves on as before.
2. The thread's row **stays in the queue, strongly marked**: a green left edge, a
   light green tint and "✓ Approved · n changes" where the effort was. J/K still land
   on it; U still takes back the last approval.
3. A **floating pill**, bottom right, on the Queue and the Board: "n changes approved ·
   Review (R)". Hidden when nothing is staged.
4. The pill or **R** opens a **large centered overlay**, one card per thread: repo,
   number, title, then each change in full (the label, the whole comment, the close
   and its comment). Per change: **Drop** (back to a pending suggestion) and, for
   text, **Edit**. Per thread: **Drop all**. Esc closes.
5. **Send all** (⌘⏎) queues exactly the changes shown. From there nothing changes:
   the 10-second send buffer, the audit log, per-action undo, and the stale check
   before each write (CLAUDE.md rules 6 and 7).

Only what BMO sends is staged: labels, comments and closes. Assign, review requests
and notes are recorded on approval as before and don't appear in the review.

## 2. Data: staged is derived, no migration

A proposal is **staged** when its decision is approved or edited, its kind is sent
by BMO, and it has no send that is live or done (only cancelled or undone ones).

- `executor.Decide`: approving or editing records the decision and no longer queues
  a send. Pending on a sent action still undoes it.
- `executor.SendApproved(ids)`: queues a send behind the buffer for each id that is
  still staged and whose assessment isn't stale; returns how many were queued.
- `store.SaveAssessment`: when a thread's new assessment has a different
  fingerprint, staged proposals of its older assessments become stale with the
  pending ones. The approval was made on outdated context (rule 7); the thread
  comes back with fresh suggestions. Same fingerprint (a deep look after a quick
  read) carries them over as today.
- `Card.Staged`: staged changes on the thread's current assessment. The queue keeps
  a thread while it has any; a staged comment doesn't count as "you replied" yet.
- `Board.Staged()`: the staged changes grouped by thread, each thread flagged stale
  when it changed since; stale threads are shown but left out of Send all.

## 3. Frontend

- `QueueRail`: the staged marking replaces the session-only "Sending…" greying.
- `ReviewPill` and `ReviewOverlay` in `windows/board/`, shown on the Queue and the Board.
- Keys: `R` opens the review; inside it `⌘⏎` sends all and `Esc` closes. The queue's
  other keys are off while it is open.

## 4. Tests

Test-first in `executor` and `store`: approving never sends; Send all queues only
the listed, still-staged, non-stale changes, and only after the buffer; dropping
returns a change to pending; a changed thread's staged changes go stale; a deep
look on an unchanged thread keeps them. Vitest for the keys.

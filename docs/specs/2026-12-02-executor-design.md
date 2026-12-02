# Executor: sending approved actions

Status: built on branch `executor`. Implements CLAUDE.md rules 1, 4, 6 and 7 for
labels, comments and closes, on issues and PRs alike.

## 1. Flow

```
approve (a / e) ──► sends row: queued, send_at = now + 10 s
                      │  u / x inside the buffer → cancelled, nothing leaves
                      ▼
                 stale check ── changed ──► stale: nothing sent, proposal stale, sync + re-triage
                      │ fresh
                      ▼
                 GitHub write ── error ──► failed (r retries; parts that worked are kept)
                      │ ok
                      ▼
                    sent ── u ──► reverse on GitHub ──► undone, proposal pending
```

- The proposal decision and the send change in one transaction
  (`store.DecideProposal`). A proposal whose send is sending or sent can't be
  re-decided; `u` on a sent card undoes it instead.
- `executor.Run` sleeps until the next `send_at`, or until a decision wakes it.
- On start, a send left `sending` fails ("check GitHub before you retry") rather
  than going out twice; an interrupted undo goes back to `sent`.

## 2. What is sent

| Action | Issue | PR | Undo |
| --- | --- | --- | --- |
| label add / remove | yes | yes | remove / add it back |
| comment | yes | yes | delete the comment |
| close | comment, then close with the reason (`duplicate` links the duplicate) | comment, then close (PRs have no reason) | reopen, delete the comment |
| note | never: private (rule 5) | never | — |
| assign, request_review | recorded, not sent yet | recorded, not sent yet | — |

`executor.GitHub` is the only write surface: one method per call above, plus
`UpdatedAt` for the stale check. It has no approve, merge or review method, and a
test fails if one is added (rule 4). Adding an action kind means a method there, a
case in `write` and `reverse`, and a row in this table; `Sends` decides what is queued.

## 3. Stale check (rule 7)

At send time, in order:

1. The proposal's assessment isn't stale, and the thread's fingerprint in the store
   still matches the assessment (no sync has brought a change).
2. For every issue and PR in the thread, GitHub's `updated_at` is no later than the
   later of the stored `updated_at` and BMO's own last write to it (`seen_at`, read
   back right after each write). A push to the linked PR stales a comment on the issue.

`seen_at` is what lets two approved actions on one thread both go out: BMO's own
label moves `updated_at`, and the comment after it isn't mistaken for someone else's
change. If the read-back fails, the next action there is stale, which is the safe side.

## 4. Data

`sends` (migration 00007) is the queue and the audit log: the action as sent (edits
included), queued and send times, state, receipt (the comment id undo needs), error,
`sent_at`, `seen_at`, `undone_at`. Rows outlive their proposal (`ON DELETE SET NULL`).

States: `queued`, `cancelled`, `sending`, `sent`, `failed`, `stale`, `undoing`, `undone`.

## 5. Dry run

A built app sends. `task dev` sets `BMO_DRY_RUN=1`, so a development build uses
`executor.DryRun`: it reads from GitHub (so the stale check is real) and only logs
writes. The inbox header shows a **Dry run** chip and sent cards say "sent · dry run".
`BMO_SEND=1 task dev` overrides it and writes for real. No test writes to GitHub: the
executor tests use a fake, and `API` is tested against a local server.

## 6. Inbox

The board (docs/specs/2026-12-02-board-design.md) replaced the inbox and its keys;
the same states show in the card sheet, with buttons.


- A queued card counts down ("Sending in 7 s") with Undo `u`.
- Sent: "Sent 14:02" with "Undo on GitHub" `u`. Failed: the error, Retry `r`, Undo.
  Stale: why it wasn't sent.
- Once BMO's own write changes the thread and it's assessed again, the old
  proposal leaves the pane; its send stays under **Sent by BMO** with Undo.

## 7. Later

- `assign` and `request_review` (both have a clean undo).
- PR review comments (`COMMENT` / `REQUEST_CHANGES`): a submitted review can't be
  deleted, only dismissed, so it needs a "can't be undone" confirmation.
- A per-repo audit log view, and the trust ladder's Auto for labels.

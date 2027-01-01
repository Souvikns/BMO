-- name: GetProposalToSend :one
-- A proposal with what sending it needs: its thread and the assessment it belongs to now.
SELECT p.id, p.action, p.edited, p.decision, a.repo, a.anchor, a.fingerprint, a.stale
FROM proposals p JOIN assessments a ON a.id = p.assessment_id WHERE p.id = ?;

-- name: GetLatestSend :one
SELECT * FROM sends WHERE proposal_id = ? ORDER BY id DESC LIMIT 1;

-- name: GetSend :one
SELECT * FROM sends WHERE id = ?;

-- name: CancelQueuedSends :exec
UPDATE sends SET state = 'cancelled' WHERE proposal_id = ? AND state = 'queued';

-- name: InsertSend :one
INSERT INTO sends (proposal_id, repo, anchor, target, action, queued_at, send_at)
VALUES (?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: ListDueSends :many
SELECT * FROM sends WHERE state = 'queued' AND send_at <= ? ORDER BY send_at, id;

-- name: GetNextSendAt :one
SELECT send_at FROM sends WHERE state = 'queued' ORDER BY send_at LIMIT 1;

-- name: ClaimSend :execrows
-- Moves a send from one state to another, only if it's still in the first;
-- 0 rows means someone else got there first.
UPDATE sends SET state = sqlc.arg(to_state) WHERE id = sqlc.arg(id) AND state = sqlc.arg(from_state);

-- name: FinishSend :exec
UPDATE sends SET state = ?, receipt = ?, error = ?, sent_at = ?, seen_at = ? WHERE id = ?;

-- name: FinishUndo :exec
UPDATE sends SET state = ?, error = ?, undone_at = ?, seen_at = ? WHERE id = ?;

-- name: RequeueSend :execrows
UPDATE sends SET state = 'queued', send_at = ?, error = '' WHERE id = ? AND state = 'failed';

-- name: GetLastSeen :one
-- When BMO last saw an issue or PR right after writing to it.
SELECT seen_at FROM sends WHERE repo = ? AND target = ? AND seen_at IS NOT NULL
ORDER BY seen_at DESC LIMIT 1;

-- name: FailInterruptedSends :exec
UPDATE sends SET state = 'failed', error = 'BMO stopped while sending this; check GitHub before you retry'
WHERE state = 'sending';

-- name: RestoreInterruptedUndos :exec
UPDATE sends SET state = 'sent', error = 'BMO stopped while undoing this; check GitHub'
WHERE state = 'undoing';

-- name: StaleProposal :exec
UPDATE proposals SET decision = 'stale' WHERE id = ?;

-- name: ReopenProposal :exec
UPDATE proposals SET decision = 'pending', decided_at = NULL WHERE id = ?;

-- name: ListThreadSends :many
-- A thread's sends, newest first, leaving out ones cancelled in the buffer.
SELECT * FROM sends WHERE repo = ? AND anchor = ? AND state != 'cancelled'
ORDER BY id DESC LIMIT 50;

-- name: ListStagedProposals :many
-- Approved changes waiting for Send all (docs/specs/2026-12-30-approve-review-design.md, section 2):
-- a kind BMO sends (executor.Sends) with no send that is live or done.
SELECT p.id, p.action, p.edited, a.repo, a.anchor, a.fingerprint, a.stale
FROM proposals p JOIN assessments a ON a.id = p.assessment_id
WHERE p.decision IN ('approved', 'edited')
  AND json_extract(p.action, '$.kind') IN ('label', 'comment', 'close')
  AND NOT EXISTS (SELECT 1 FROM sends s WHERE s.proposal_id = p.id AND s.state NOT IN ('cancelled', 'undone'))
ORDER BY a.repo, a.anchor, p.seq;

-- name: CountInFlightSends :one
-- Sends still in the buffer or being written or undone right now.
SELECT COUNT(*) FROM sends WHERE state IN ('queued', 'sending', 'undoing');

-- name: StaleThreadAssessments :exec
UPDATE assessments SET stale = 1 WHERE repo = ? AND anchor = ? AND stale = 0;

-- name: StalePendingProposals :exec
UPDATE proposals SET decision = 'stale'
WHERE decision = 'pending' AND assessment_id IN (SELECT id FROM assessments WHERE repo = ? AND anchor = ?);

-- name: InsertAssessment :one
INSERT INTO assessments (repo, anchor, fingerprint, created_at, outcome, error, model, attempts, cost,
    input_tokens, output_tokens, move, result, prompt, trimmed, no_code, code_at, pass)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: InsertProposal :exec
INSERT INTO proposals (assessment_id, seq, action) VALUES (?, ?, ?);

-- name: SetThreadState :exec
UPDATE threads SET state = ? WHERE repo = ? AND anchor = ?;

-- name: GetLatestAssessment :one
SELECT * FROM assessments WHERE repo = ? AND anchor = ? AND outcome != 'failed'
ORDER BY id DESC LIMIT 1;

-- name: ListProposals :many
SELECT * FROM proposals WHERE assessment_id = ? ORDER BY seq;

-- name: ListTriageMarks :many
SELECT a.anchor, a.fingerprint, a.created_at, a.move, a.pass, a.outcome, a.result FROM assessments a
WHERE a.repo = ? AND a.id = (
    SELECT MAX(b.id) FROM assessments b WHERE b.repo = a.repo AND b.anchor = a.anchor AND b.outcome != 'failed'
);

-- name: CountRunsSince :one
SELECT CAST(COALESCE(SUM(attempts), 0) AS INTEGER) AS runs FROM assessments
WHERE repo = ? AND pass = ? AND created_at >= ?;

-- name: ListCarriedProposals :many
-- The decided proposals of a thread's latest assessment, when it was made
-- from the same fingerprint: the thread hasn't changed, so they still hold.
SELECT p.* FROM proposals p
WHERE p.decision IN ('approved', 'edited', 'rejected') AND p.assessment_id = (
    SELECT a.id FROM assessments a
    WHERE a.repo = ? AND a.anchor = ? AND a.outcome != 'failed' AND a.fingerprint = ?
      AND a.id = (SELECT MAX(b.id) FROM assessments b WHERE b.repo = a.repo AND b.anchor = a.anchor AND b.outcome != 'failed')
)
ORDER BY p.seq;

-- name: MoveProposal :exec
UPDATE proposals SET assessment_id = ?, seq = ? WHERE id = ?;

-- name: GetProposalDecision :one
SELECT p.decision, a.stale FROM proposals p JOIN assessments a ON a.id = p.assessment_id WHERE p.id = ?;

-- name: SetProposalDecision :exec
UPDATE proposals SET decision = ?, edited = ?, decided_at = ? WHERE id = ?;

-- name: UpsertPRDiff :exec
INSERT INTO pr_diffs (repo, number, head_sha, diff) VALUES (?, ?, ?, ?)
ON CONFLICT (repo, number) DO UPDATE SET head_sha = excluded.head_sha, diff = excluded.diff;

-- name: GetPRDiff :one
SELECT head_sha, diff FROM pr_diffs WHERE repo = ? AND number = ?;

-- name: ListRepoMaintainers :many
SELECT DISTINCT actor AS login FROM item_events
WHERE item_events.repo = ? AND is_bot = 0 AND association IN ('OWNER', 'MEMBER', 'COLLABORATOR')
UNION
SELECT DISTINCT author AS login FROM items
WHERE items.repo = ? AND author_is_bot = 0 AND author_association IN ('OWNER', 'MEMBER', 'COLLABORATOR')
ORDER BY login;

-- name: StaleStagedProposals :exec
-- Approved changes still waiting for Send all, made on an older version of the
-- thread: the approval no longer holds (CLAUDE.md rule 7).
UPDATE proposals SET decision = 'stale'
WHERE decision IN ('approved', 'edited')
  AND json_extract(action, '$.kind') IN ('label', 'comment', 'close')
  AND NOT EXISTS (SELECT 1 FROM sends s WHERE s.proposal_id = proposals.id AND s.state NOT IN ('cancelled', 'undone'))
  AND assessment_id IN (
    SELECT a.id FROM assessments a WHERE a.repo = sqlc.arg(repo) AND a.anchor = sqlc.arg(anchor) AND a.fingerprint != sqlc.arg(fingerprint)
  );

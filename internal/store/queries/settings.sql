-- name: GetSetting :one
SELECT value FROM settings WHERE key = ?;

-- name: PutSetting :exec
INSERT INTO settings (key, value) VALUES (?, ?)
ON CONFLICT (key) DO UPDATE SET value = excluded.value;

-- name: GetStalePolicy :one
SELECT nudge_days, close_days, stale_exempt FROM watched_repos WHERE full_name = ?;

-- name: SetStalePolicy :execrows
UPDATE watched_repos SET nudge_days = ?, close_days = ?, stale_exempt = ? WHERE full_name = ?;

-- name: ListActionModes :many
SELECT action, mode FROM action_modes WHERE repo = ?;

-- name: PutActionMode :exec
INSERT INTO action_modes (repo, action, mode) VALUES (?, ?, ?)
ON CONFLICT (repo, action) DO UPDATE SET mode = excluded.mode;

-- name: ListDecisionCounts :many
SELECT CAST(json_extract(p.action, '$.kind') AS TEXT) AS kind, p.decision, COUNT(*) AS n
FROM proposals p
JOIN assessments a ON a.id = p.assessment_id
WHERE a.repo = ? AND p.decision IN ('approved', 'edited', 'rejected')
GROUP BY 1, 2;

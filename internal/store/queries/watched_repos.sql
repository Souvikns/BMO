-- name: ListWatchedRepos :many
SELECT full_name, added_at FROM watched_repos ORDER BY full_name;

-- name: WatchRepo :exec
INSERT INTO watched_repos (full_name, added_at) VALUES (?, ?)
ON CONFLICT (full_name) DO NOTHING;

-- name: UnwatchRepo :exec
DELETE FROM watched_repos WHERE full_name = ?;

-- name: ListWatchedRepoSummaries :many
SELECT w.full_name,
       w.added_at,
       w.learned_at,
       COUNT(l.name) AS labels,
       CAST(COALESCE(SUM(l.ai_may_use), 0) AS INTEGER) AS ai_labels
FROM watched_repos w
LEFT JOIN repo_labels l ON l.repo = w.full_name
GROUP BY w.full_name
ORDER BY w.full_name;

-- name: ListWatchedRepos :many
SELECT full_name, added_at FROM watched_repos ORDER BY full_name;

-- name: WatchRepo :exec
INSERT INTO watched_repos (full_name, added_at) VALUES (?, ?)
ON CONFLICT (full_name) DO NOTHING;

-- name: UnwatchRepo :exec
DELETE FROM watched_repos WHERE full_name = ?;

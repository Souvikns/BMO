-- name: ListUnlearnedRepos :many
SELECT full_name FROM watched_repos WHERE learned_at IS NULL ORDER BY full_name;

-- name: ListRepoLabels :many
SELECT name, meaning, ai_may_use FROM repo_labels WHERE repo = ? ORDER BY name;

-- name: DeleteRepoLabels :exec
DELETE FROM repo_labels WHERE repo = ?;

-- name: InsertRepoLabel :exec
INSERT INTO repo_labels (repo, name, meaning, ai_may_use) VALUES (?, ?, ?, ?);

-- name: MarkRepoLearned :execrows
UPDATE watched_repos SET learned_at = ? WHERE full_name = ?;

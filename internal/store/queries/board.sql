-- name: ListBoardCards :many
SELECT * FROM board_cards;

-- name: UpsertBoardCard :exec
INSERT INTO board_cards (repo, anchor, fingerprint, column_id, dismissed, at) VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT (repo, anchor) DO UPDATE SET
    fingerprint = excluded.fingerprint, column_id = excluded.column_id,
    dismissed = excluded.dismissed, at = excluded.at;

-- name: DeleteBoardCard :exec
DELETE FROM board_cards WHERE repo = ? AND anchor = ?;

-- name: ListBoardColumns :many
SELECT * FROM board_columns ORDER BY created_at, id;

-- name: UpsertBoardColumn :exec
INSERT INTO board_columns (id, name, after, conditions, auto, card_limit, created_at) VALUES (?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET
    name = excluded.name, after = excluded.after, conditions = excluded.conditions,
    auto = excluded.auto, card_limit = excluded.card_limit;

-- name: DeleteBoardColumn :exec
DELETE FROM board_columns WHERE id = ?;

-- name: MoveColumnsAfter :exec
-- Columns that sat after a deleted column take its place.
UPDATE board_columns SET after = sqlc.arg(to_after) WHERE after = sqlc.arg(from_after);

-- name: ClearCardsInColumn :exec
DELETE FROM board_cards WHERE column_id = ? AND dismissed = 0;

-- name: ClearRuleColumn :exec
UPDATE rules SET column_id = '' WHERE column_id = ?;

-- name: ListRules :many
SELECT * FROM rules WHERE repo = ? ORDER BY id;

-- name: ListAllRules :many
SELECT * FROM rules ORDER BY repo, id;

-- name: InsertRule :one
INSERT INTO rules (repo, condition, add_labels, remove_labels, comment, column_id, created_at)
VALUES (?, ?, ?, ?, ?, ?, ?)
RETURNING id;

-- name: UpdateRule :execrows
UPDATE rules SET condition = ?, add_labels = ?, remove_labels = ?, comment = ?, column_id = ?
WHERE id = ? AND repo = ?;

-- name: DeleteRule :exec
DELETE FROM rules WHERE id = ?;

-- name: GetNudgeDays :one
SELECT nudge_days FROM watched_repos WHERE full_name = ?;

-- name: SetNudgeDays :execrows
UPDATE watched_repos SET nudge_days = ? WHERE full_name = ?;

-- name: ListPeople :many
SELECT * FROM people;

-- name: UpsertPerson :exec
INSERT INTO people (login, merged, fetched_at) VALUES (?, ?, ?)
ON CONFLICT (login) DO UPDATE SET merged = excluded.merged, fetched_at = excluded.fetched_at;

-- name: ListActivity :many
-- When each person last acted in a repo: comments, reviews and other events.
SELECT actor AS login, CAST(MAX(at) AS TEXT) AS last_at FROM item_events
WHERE repo = ? AND is_bot = 0 AND actor != ''
GROUP BY actor;

-- name: UpsertLabelColor :exec
INSERT INTO label_colors (repo, name, color) VALUES (?, ?, ?)
ON CONFLICT (repo, name) DO UPDATE SET color = excluded.color;

-- name: ListLabelColors :many
SELECT * FROM label_colors;

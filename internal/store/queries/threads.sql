-- name: GetSyncCursor :one
SELECT synced_through, synced_at FROM watched_repos WHERE full_name = ?;

-- name: SetSyncCursor :exec
UPDATE watched_repos SET synced_through = ?, synced_at = ? WHERE full_name = ?;

-- name: GetItemUpdatedAt :one
SELECT updated_at FROM items WHERE repo = ? AND number = ?;

-- name: UpsertItem :exec
-- Saves what the issues list reports. PR details and last_human are kept;
-- they come from other calls.
INSERT INTO items (repo, number, kind, title, body, author, author_association, author_is_bot,
                   state, labels, assignees, comments, url, created_at, updated_at, draft)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT (repo, number) DO UPDATE SET
    kind = excluded.kind, title = excluded.title, body = excluded.body, author = excluded.author,
    author_association = excluded.author_association, author_is_bot = excluded.author_is_bot,
    state = excluded.state, labels = excluded.labels, assignees = excluded.assignees,
    comments = excluded.comments, url = excluded.url, created_at = excluded.created_at,
    updated_at = excluded.updated_at, draft = excluded.draft;

-- name: SetPRDetails :exec
UPDATE items
SET draft = ?, additions = ?, deletions = ?, changed_files = ?, ci = ?, files = ?, closes = ?,
    review_decision = ?, mergeable = ?, review_requests = ?, reviews = ?, head_sha = ?, head_at = ?
WHERE repo = ? AND number = ?;

-- name: SetLastHuman :exec
UPDATE items SET last_human = ? WHERE repo = ? AND number = ?;

-- name: ListItems :many
SELECT * FROM items WHERE repo = ? ORDER BY number;

-- name: DeleteItemEvents :exec
DELETE FROM item_events WHERE repo = ? AND number = ?;

-- name: InsertItemEvent :exec
INSERT INTO item_events (repo, number, seq, kind, actor, association, is_bot, at, body, detail, ref)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: ListItemEvents :many
SELECT * FROM item_events WHERE repo = ? AND number = ? ORDER BY seq;

-- name: ListThreadStates :many
SELECT repo, anchor, state FROM threads;

-- name: InsertThread :exec
INSERT INTO threads (repo, anchor, first_seen) VALUES (?, ?, ?)
ON CONFLICT (repo, anchor) DO NOTHING;

-- name: ListRepoThreadAnchors :many
SELECT anchor FROM threads WHERE repo = ?;

-- name: DeleteThread :exec
DELETE FROM threads WHERE repo = ? AND anchor = ?;

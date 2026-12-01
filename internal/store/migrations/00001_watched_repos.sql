-- +goose Up
-- Repos the user chose to watch, as "owner/name".
CREATE TABLE watched_repos (
    full_name TEXT PRIMARY KEY NOT NULL,
    added_at  DATETIME NOT NULL
);

-- +goose Down
DROP TABLE watched_repos;

-- +goose Up
-- When the repo's profile was last confirmed; NULL until the user has done it.
ALTER TABLE watched_repos ADD COLUMN learned_at DATETIME;

-- The repo profile: what each label means, and whether the AI may propose it.
CREATE TABLE repo_labels (
    repo       TEXT    NOT NULL REFERENCES watched_repos (full_name) ON DELETE CASCADE,
    name       TEXT    NOT NULL,
    meaning    TEXT    NOT NULL,
    ai_may_use BOOLEAN NOT NULL,
    PRIMARY KEY (repo, name)
);

-- +goose Down
DROP TABLE repo_labels;
ALTER TABLE watched_repos DROP COLUMN learned_at;

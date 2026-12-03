-- +goose Up
-- Each label's colour on GitHub, as six hex digits, learned from the labels on
-- synced issues and PRs and from the repo profile. The board draws labels in it.
CREATE TABLE label_colors (
    repo  TEXT NOT NULL REFERENCES watched_repos (full_name) ON DELETE CASCADE,
    name  TEXT NOT NULL,
    color TEXT NOT NULL,
    PRIMARY KEY (repo, name)
);

-- +goose Down
DROP TABLE label_colors;

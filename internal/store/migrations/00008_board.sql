-- +goose Up
-- The board (docs/specs/2026-12-02-board-design.md). It's the maintainer's
-- own: nothing here is synced to GitHub.

-- A card the maintainer dragged to a column, or dismissed. Either holds only
-- while the thread is unchanged: the fingerprint is the thread's at the time.
CREATE TABLE board_cards (
    repo        TEXT     NOT NULL REFERENCES watched_repos (full_name) ON DELETE CASCADE,
    anchor      INTEGER  NOT NULL,
    fingerprint TEXT     NOT NULL,
    column_id   TEXT     NOT NULL DEFAULT '', -- '' when only dismissed
    dismissed   BOOLEAN  NOT NULL DEFAULT 0,
    at          DATETIME NOT NULL,
    PRIMARY KEY (repo, anchor)
);

-- The maintainer's own columns. The default columns are built in.
CREATE TABLE board_columns (
    id         TEXT     PRIMARY KEY,
    name       TEXT     NOT NULL,
    after      TEXT     NOT NULL,             -- the column this one sits after
    conditions TEXT     NOT NULL DEFAULT '[]', -- [{field, op, value}], all must hold
    auto       BOOLEAN  NOT NULL DEFAULT 1,    -- BMO moves matching cards here, or only suggests it
    card_limit INTEGER  NOT NULL DEFAULT 0,    -- 0 = none
    created_at DATETIME NOT NULL
);

-- The maintainer's rules, per repo: a plain-language condition the model
-- checks in the quick pass, and what Go suggests when it matches.
CREATE TABLE rules (
    id            INTEGER  PRIMARY KEY,
    repo          TEXT     NOT NULL REFERENCES watched_repos (full_name) ON DELETE CASCADE,
    condition     TEXT     NOT NULL,
    add_labels    TEXT     NOT NULL DEFAULT '[]',
    remove_labels TEXT     NOT NULL DEFAULT '[]',
    comment       TEXT     NOT NULL DEFAULT '', -- a comment template, posted as written once approved
    column_id     TEXT     NOT NULL DEFAULT '', -- a board column to place matching cards in
    created_at    DATETIME NOT NULL
);

-- How long a thread waits on its author before BMO suggests a nudge; a kind
-- close is suggested after twice as long.
ALTER TABLE watched_repos ADD COLUMN nudge_days INTEGER NOT NULL DEFAULT 14;

-- A person's merged PRs across the watched repos, from one cached GitHub search.
CREATE TABLE people (
    login      TEXT     PRIMARY KEY,
    merged     INTEGER  NOT NULL,
    fetched_at DATETIME NOT NULL
);

-- +goose Down
DROP TABLE people;
ALTER TABLE watched_repos DROP COLUMN nudge_days;
DROP TABLE rules;
DROP TABLE board_columns;
DROP TABLE board_cards;

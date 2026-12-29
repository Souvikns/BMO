-- +goose Up
-- App-wide settings from the Settings window, as JSON under one key each.
-- A missing key means the built-in default.
CREATE TABLE settings (
    key   TEXT PRIMARY KEY NOT NULL,
    value TEXT NOT NULL
);

-- Each repo's stale policy: a kind close is suggested close_days after the
-- thread started waiting on its author (0 = never), and never for a thread
-- carrying one of the exempt labels.
ALTER TABLE watched_repos ADD COLUMN close_days INTEGER NOT NULL DEFAULT 28;
ALTER TABLE watched_repos ADD COLUMN stale_exempt TEXT NOT NULL DEFAULT '["bug"]';

-- Which kinds of action BMO suggests per repo. A missing row means suggest.
CREATE TABLE action_modes (
    repo   TEXT NOT NULL REFERENCES watched_repos (full_name) ON DELETE CASCADE,
    action TEXT NOT NULL CHECK (action IN ('label', 'comment', 'close', 'assign', 'request_review')),
    mode   TEXT NOT NULL CHECK (mode IN ('off', 'suggest')),
    PRIMARY KEY (repo, action)
);

-- +goose Down
DROP TABLE action_modes;
ALTER TABLE watched_repos DROP COLUMN stale_exempt;
ALTER TABLE watched_repos DROP COLUMN close_days;
DROP TABLE settings;

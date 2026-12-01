-- +goose Up
-- The sync cursor: the newest updated_at seen, and when the last sync finished.
ALTER TABLE watched_repos ADD COLUMN synced_through DATETIME;
ALTER TABLE watched_repos ADD COLUMN synced_at DATETIME;

-- Issues and PRs as GitHub last reported them. List columns hold JSON.
CREATE TABLE items (
    repo               TEXT     NOT NULL REFERENCES watched_repos (full_name) ON DELETE CASCADE,
    number             INTEGER  NOT NULL,
    kind               TEXT     NOT NULL CHECK (kind IN ('issue', 'pr')),
    title              TEXT     NOT NULL,
    body               TEXT     NOT NULL,
    author             TEXT     NOT NULL,
    author_association TEXT     NOT NULL,
    author_is_bot      BOOLEAN  NOT NULL,
    state              TEXT     NOT NULL CHECK (state IN ('open', 'closed', 'merged')),
    labels             TEXT     NOT NULL, -- ["bug", …]
    assignees          TEXT     NOT NULL, -- ["login", …]
    comments           INTEGER  NOT NULL,
    url                TEXT     NOT NULL,
    created_at         DATETIME NOT NULL,
    updated_at         DATETIME NOT NULL,
    last_human         TEXT     NOT NULL DEFAULT 'null', -- the latest comment by a person, or null
    -- PR only; filled from the PR details query.
    draft              BOOLEAN  NOT NULL DEFAULT 0,
    additions          INTEGER  NOT NULL DEFAULT 0,
    deletions          INTEGER  NOT NULL DEFAULT 0,
    changed_files      INTEGER  NOT NULL DEFAULT 0,
    ci                 TEXT     NOT NULL DEFAULT '',
    files              TEXT     NOT NULL DEFAULT '[]', -- [{path, additions, deletions}]
    closes             TEXT     NOT NULL DEFAULT '[]', -- [{repo, number}], in GitHub's order
    PRIMARY KEY (repo, number)
);

-- Each item's timeline, replaced whenever the item changes.
CREATE TABLE item_events (
    repo        TEXT     NOT NULL,
    number      INTEGER  NOT NULL,
    seq         INTEGER  NOT NULL,
    kind        TEXT     NOT NULL,
    actor       TEXT     NOT NULL,
    association TEXT     NOT NULL,
    is_bot      BOOLEAN  NOT NULL,
    at          DATETIME NOT NULL,
    body        TEXT     NOT NULL,
    detail      TEXT     NOT NULL,
    ref         TEXT     NOT NULL, -- {repo, number, isPR, title} or null
    PRIMARY KEY (repo, number, seq),
    FOREIGN KEY (repo, number) REFERENCES items (repo, number) ON DELETE CASCADE
);

-- Open threads and where each one is in the triage lifecycle. Membership is
-- worked out from items on every read; only the state needs keeping.
CREATE TABLE threads (
    repo       TEXT     NOT NULL REFERENCES watched_repos (full_name) ON DELETE CASCADE,
    anchor     INTEGER  NOT NULL,
    state      TEXT     NOT NULL DEFAULT 'new'
        CHECK (state IN ('new', 'analyzing', 'ready', 'needs_you', 'waiting_author', 'snoozed', 'sending', 'done')),
    first_seen DATETIME NOT NULL,
    PRIMARY KEY (repo, anchor)
);

-- +goose Down
DROP TABLE threads;
DROP TABLE item_events;
DROP TABLE items;
ALTER TABLE watched_repos DROP COLUMN synced_at;
ALTER TABLE watched_repos DROP COLUMN synced_through;

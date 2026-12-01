-- +goose Up
-- SQLite can't alter a CHECK constraint, so threads is rebuilt to add 'replied'.
CREATE TABLE threads_new (
    repo       TEXT     NOT NULL REFERENCES watched_repos (full_name) ON DELETE CASCADE,
    anchor     INTEGER  NOT NULL,
    state      TEXT     NOT NULL DEFAULT 'new'
        CHECK (state IN ('new', 'analyzing', 'ready', 'needs_you', 'waiting_author', 'replied', 'snoozed', 'sending', 'done')),
    first_seen DATETIME NOT NULL,
    PRIMARY KEY (repo, anchor)
);
INSERT INTO threads_new SELECT repo, anchor, state, first_seen FROM threads;
DROP TABLE threads;
ALTER TABLE threads_new RENAME TO threads;

-- One model run over a thread. The latest row that didn't fail is current.
CREATE TABLE assessments (
    id            INTEGER  PRIMARY KEY,
    repo          TEXT     NOT NULL REFERENCES watched_repos (full_name) ON DELETE CASCADE,
    anchor        INTEGER  NOT NULL,
    fingerprint   TEXT     NOT NULL,
    created_at    DATETIME NOT NULL,
    outcome       TEXT     NOT NULL CHECK (outcome IN ('ok', 'unreadable', 'tool_use', 'failed')),
    error         TEXT     NOT NULL DEFAULT '',
    model         TEXT     NOT NULL DEFAULT '',
    attempts      INTEGER  NOT NULL,
    cost          REAL     NOT NULL DEFAULT 0,
    input_tokens  INTEGER  NOT NULL DEFAULT 0,
    output_tokens INTEGER  NOT NULL DEFAULT 0,
    move          TEXT     NOT NULL, -- thread.Move as JSON
    result        TEXT     NOT NULL, -- proposal.Assessment as JSON
    prompt        TEXT     NOT NULL, -- what the model saw
    trimmed       TEXT     NOT NULL DEFAULT '[]',
    no_code       TEXT     NOT NULL DEFAULT '', -- why there was no code evidence
    code_at       TEXT     NOT NULL DEFAULT '', -- the commit the snippets came from
    stale         BOOLEAN  NOT NULL DEFAULT 0
);
CREATE INDEX assessments_thread ON assessments (repo, anchor, id);

-- The actions an assessment proposed, and what the maintainer decided.
CREATE TABLE proposals (
    id            INTEGER  PRIMARY KEY,
    assessment_id INTEGER  NOT NULL REFERENCES assessments (id) ON DELETE CASCADE,
    seq           INTEGER  NOT NULL,
    action        TEXT     NOT NULL, -- proposal.Action as JSON
    decision      TEXT     NOT NULL DEFAULT 'pending'
        CHECK (decision IN ('pending', 'approved', 'edited', 'rejected', 'stale')),
    edited        TEXT     NOT NULL DEFAULT 'null', -- the edited proposal.Action, or null
    decided_at    DATETIME
);

-- A PR's diff, kept until its head moves.
CREATE TABLE pr_diffs (
    repo     TEXT    NOT NULL REFERENCES watched_repos (full_name) ON DELETE CASCADE,
    number   INTEGER NOT NULL,
    head_sha TEXT    NOT NULL,
    diff     TEXT    NOT NULL,
    PRIMARY KEY (repo, number)
);

-- +goose Down
-- threads keeps the wider CHECK; 'replied' rows are harmless to older code.
DROP TABLE pr_diffs;
DROP TABLE proposals;
DROP TABLE assessments;

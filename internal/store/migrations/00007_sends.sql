-- +goose Up
-- Approved actions on their way to GitHub, and what happened to each: the
-- send buffer and the audit log in one table (docs/specs/2026-12-02-executor-design.md).
-- Rows outlive their proposal, so the log survives a re-triage.
CREATE TABLE sends (
    id          INTEGER  PRIMARY KEY,
    proposal_id INTEGER  REFERENCES proposals (id) ON DELETE SET NULL,
    repo        TEXT     NOT NULL,
    anchor      INTEGER  NOT NULL,
    target      INTEGER  NOT NULL, -- the issue or PR the action is on
    action      TEXT     NOT NULL, -- the proposal.Action sent, edits included, as JSON
    queued_at   DATETIME NOT NULL,
    send_at     DATETIME NOT NULL, -- queued_at plus the send buffer
    state       TEXT     NOT NULL DEFAULT 'queued'
        CHECK (state IN ('queued', 'cancelled', 'sending', 'sent', 'failed', 'stale', 'undoing', 'undone')),
    receipt     TEXT     NOT NULL DEFAULT '{}', -- what GitHub returned that undo needs, as JSON
    error       TEXT     NOT NULL DEFAULT '',
    sent_at     DATETIME,
    seen_at     DATETIME, -- the target's updated_at on GitHub right after BMO wrote to it
    undone_at   DATETIME
);
CREATE INDEX sends_due ON sends (state, send_at);
CREATE INDEX sends_proposal ON sends (proposal_id, id);
CREATE INDEX sends_target ON sends (repo, target, seen_at);

-- +goose Down
DROP TABLE sends;

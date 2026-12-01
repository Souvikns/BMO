-- +goose Up
-- Two passes: a quick one over every thread, a deep one for bugs and PRs
-- (docs/specs/2026-12-01-triage-design.md §15). Earlier runs were all deep.
ALTER TABLE assessments ADD COLUMN pass TEXT NOT NULL DEFAULT 'deep' CHECK (pass IN ('quick', 'deep'));

-- +goose Down
ALTER TABLE assessments DROP COLUMN pass;

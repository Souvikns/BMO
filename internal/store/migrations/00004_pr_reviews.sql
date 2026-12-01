-- +goose Up
-- Review state of open PRs, for working out whose move it is.
ALTER TABLE items ADD COLUMN review_decision TEXT NOT NULL DEFAULT '';
ALTER TABLE items ADD COLUMN mergeable       TEXT NOT NULL DEFAULT '';
ALTER TABLE items ADD COLUMN review_requests TEXT NOT NULL DEFAULT '[]'; -- ["login", …]
ALTER TABLE items ADD COLUMN reviews         TEXT NOT NULL DEFAULT '[]'; -- [{author, state, at}]
ALTER TABLE items ADD COLUMN head_sha        TEXT NOT NULL DEFAULT '';
ALTER TABLE items ADD COLUMN head_at         DATETIME;

-- +goose Down
ALTER TABLE items DROP COLUMN head_at;
ALTER TABLE items DROP COLUMN head_sha;
ALTER TABLE items DROP COLUMN reviews;
ALTER TABLE items DROP COLUMN review_requests;
ALTER TABLE items DROP COLUMN mergeable;
ALTER TABLE items DROP COLUMN review_decision;

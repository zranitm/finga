-- +goose Up
-- A listing keeps the level its weapon had when it was listed, so a sold listing shows what was sold, not what its buyer has made of it since.
ALTER TABLE listings ADD COLUMN enhancement smallint NOT NULL DEFAULT 0 CHECK (enhancement BETWEEN 0 AND 15);

-- +goose Down
ALTER TABLE listings DROP COLUMN enhancement;

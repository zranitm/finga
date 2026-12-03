-- +goose Up
-- A charge is found by its cause: a join looks for the next paid reset's, and trades and the market will look for theirs.
CREATE INDEX wallet_events_by_cause ON wallet_events (character_id, cause_type, cause_id) WHERE cause_id IS NOT NULL;

-- +goose Down
DROP INDEX wallet_events_by_cause;

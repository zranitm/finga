-- +goose Up
-- A piece an admin unlocked (outfits.md section 4a-2): the test accounts' wardrobes hold every piece, whatever its source. cause_ref names why, as a rank, quest or feat does; the entry makes no item event.
ALTER TABLE account_pieces DROP CONSTRAINT account_pieces_cause;
ALTER TABLE account_pieces ADD CONSTRAINT account_pieces_cause CHECK (cause_type IN ('item', 'rank', 'quest', 'feat', 'admin'));

-- +goose Down
ALTER TABLE account_pieces DROP CONSTRAINT account_pieces_cause;
ALTER TABLE account_pieces ADD CONSTRAINT account_pieces_cause CHECK (cause_type IN ('item', 'rank', 'quest', 'feat'));

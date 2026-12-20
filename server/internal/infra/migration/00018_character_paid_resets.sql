-- +goose Up
-- How many stat resets after the free one the character has paid for and had applied (economy.md section 2): the next reset's charge is keyed by this count plus one, so a charge the world missed the reply of is found and applied at the next join, and never taken twice.
ALTER TABLE characters ADD COLUMN paid_resets integer NOT NULL DEFAULT 0 CHECK (paid_resets >= 0);

-- +goose Down
ALTER TABLE characters DROP COLUMN paid_resets;

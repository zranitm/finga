-- +goose Up
-- A character's gold (economy.md section 6): one wallet row, never below 0, and an append-only history of every change, each with the balance it left, as item_events keeps the items'.
CREATE TABLE wallets (
  character_id uuid PRIMARY KEY,    -- character; no foreign key, as modules refer to each other by ID only
  balance      bigint NOT NULL CHECK (balance >= 0),
  created_at   timestamptz NOT NULL,
  updated_at   timestamptz NOT NULL
);

CREATE TABLE wallet_events (
  id            bigserial PRIMARY KEY,
  character_id  uuid NOT NULL,
  delta         bigint NOT NULL CHECK (delta <> 0),
  balance_after bigint NOT NULL CHECK (balance_after >= 0),
  cause_type    text NOT NULL,      -- drop | quest | boss | shop | trade | market | fee | reset
  cause_id      uuid,               -- the drop, quest, trade or listing
  occurred_at   timestamptz NOT NULL,
  created_at    timestamptz NOT NULL,
  updated_at    timestamptz NOT NULL,
  -- Gold is made only by a drop, a quest, a boss's box or a shop, and destroyed only by a shop, a reset or the fee; trades and the market move it.
  CHECK ((delta > 0 AND cause_type IN ('drop', 'quest', 'boss', 'shop', 'trade', 'market')) OR (delta < 0 AND cause_type IN ('shop', 'reset', 'fee', 'trade', 'market')))
);
CREATE INDEX wallet_events_by_character ON wallet_events (character_id, id);

-- +goose Down
DROP TABLE wallet_events;
DROP TABLE wallets;

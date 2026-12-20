-- +goose Up
-- Weapon enhancement (enhancement.md section 4): a weapon's level, 0 to 15, kept on the item, and a record of every try with its chances and rolls, so a complaint can be checked. Above 0 only on weapons, which the module and an invariant check, as the database knows no templates.
ALTER TABLE items ADD COLUMN enhancement smallint NOT NULL DEFAULT 0;
ALTER TABLE items ADD CONSTRAINT items_enhancement CHECK (enhancement BETWEEN 0 AND 15);

CREATE TABLE enhance_tries (
  id            bigserial PRIMARY KEY,
  key_id        uuid NOT NULL,                  -- the call's key, which is the cause of its wallet debit and its events
  character_id  uuid NOT NULL,                  -- no foreign key, as modules refer to each other by ID only
  item_id       uuid NOT NULL REFERENCES items(id),
  template_id   text NOT NULL,                  -- the weapon's, kept after it breaks
  from_level    smallint NOT NULL CHECK (from_level BETWEEN 0 AND 14),
  result        text NOT NULL CHECK (result IN ('succeeded', 'failed', 'broken')),
  chance        smallint NOT NULL CHECK (chance BETWEEN 1 AND 100), -- percent chance of success
  roll          smallint NOT NULL CHECK (roll BETWEEN 0 AND 99),    -- a success when below the chance
  break_chance  smallint NOT NULL CHECK (break_chance BETWEEN 0 AND 100), -- percent chance a failure breaks the weapon
  break_roll    smallint CHECK (break_roll BETWEEN 0 AND 99),       -- rolled only after a failure that can break
  gold          bigint NOT NULL CHECK (gold > 0),
  stone         text NOT NULL,                  -- the whetstone item
  stones        smallint NOT NULL CHECK (stones > 0),
  essence       boolean NOT NULL,               -- whether a spirit essence was taken too
  tried_at      timestamptz NOT NULL,
  created_at    timestamptz NOT NULL,
  updated_at    timestamptz NOT NULL,
  CHECK ((result = 'succeeded') = (roll < chance)),
  CHECK ((break_roll IS NOT NULL) = (result <> 'succeeded' AND break_chance > 0)),
  CHECK ((result = 'broken') = (break_roll IS NOT NULL AND break_roll < break_chance))
);
CREATE UNIQUE INDEX enhance_tries_by_key ON enhance_tries (character_id, key_id);
CREATE INDEX enhance_tries_by_item ON enhance_tries (item_id);

-- Gold the forge destroys is a debit of its own.
ALTER TABLE wallet_events DROP CONSTRAINT wallet_events_check;
ALTER TABLE wallet_events ADD CONSTRAINT wallet_events_check CHECK ((delta > 0 AND cause_type IN ('drop', 'quest', 'boss', 'shop', 'trade', 'market')) OR (delta < 0 AND cause_type IN ('shop', 'reset', 'fee', 'trade', 'market', 'enhance')));

-- +goose Down
ALTER TABLE wallet_events DROP CONSTRAINT wallet_events_check;
ALTER TABLE wallet_events ADD CONSTRAINT wallet_events_check CHECK ((delta > 0 AND cause_type IN ('drop', 'quest', 'boss', 'shop', 'trade', 'market')) OR (delta < 0 AND cause_type IN ('shop', 'reset', 'fee', 'trade', 'market')));
DROP TABLE enhance_tries;
ALTER TABLE items DROP COLUMN enhancement;

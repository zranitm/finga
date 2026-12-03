-- +goose Up
-- The marketplace (economy.md sections 5 and 6): a listing offers a whole item or stack for a price. The item stays a row of items, in the listed location (no tab or slot, owned by the seller) until it sells, when it moves to the buyer's inventory, or comes back to its seller's inventory, or to the collect location when the inventory has no room. seller_id and buyer_id have no foreign key to another module.
CREATE TABLE listings (
  id          uuid PRIMARY KEY,
  seller_id   uuid NOT NULL,
  item_id     uuid NOT NULL REFERENCES items(id),
  template_id text NOT NULL,
  quantity    int NOT NULL CHECK (quantity > 0),
  price       bigint NOT NULL CHECK (price >= 1),  -- for the whole listing
  -- What a browse filters on, kept as the template read when it was listed, so each filter has an index.
  kind        text NOT NULL,                       -- an equip slot's kind, potion, material or piece
  min_level   int NOT NULL,
  stars       int NOT NULL,
  class       text NOT NULL,                       -- a weapon's class; empty for any
  name        text NOT NULL,                       -- lower-cased
  state       text NOT NULL CHECK (state IN ('open', 'sold', 'cancelled', 'expired')),
  listed_at   timestamptz NOT NULL,
  expires_at  timestamptz NOT NULL,
  buyer_id    uuid,
  sold_at     timestamptz,
  fee         bigint NOT NULL CHECK (fee >= 0),    -- what the sale destroyed; 0 until it sold
  created_at  timestamptz NOT NULL,
  updated_at  timestamptz NOT NULL,
  CHECK ((state = 'sold') = (buyer_id IS NOT NULL AND sold_at IS NOT NULL))
);
-- Each filter of a browse, and each sort, over the open listings; the seller's own listings and the sweeper's expiries.
CREATE INDEX listings_open_by_kind ON listings (kind, price) WHERE state = 'open';
CREATE INDEX listings_open_by_level ON listings (min_level) WHERE state = 'open';
CREATE INDEX listings_open_by_stars ON listings (stars) WHERE state = 'open';
CREATE INDEX listings_open_by_class ON listings (class) WHERE state = 'open';
CREATE INDEX listings_open_by_price ON listings (price, id) WHERE state = 'open';
CREATE INDEX listings_open_by_newest ON listings (listed_at DESC, id DESC) WHERE state = 'open';
CREATE INDEX listings_open_by_expiry ON listings (expires_at) WHERE state = 'open';
CREATE INDEX listings_by_seller ON listings (seller_id, listed_at DESC);
CREATE UNIQUE INDEX listings_one_open_per_item ON listings (item_id) WHERE state = 'open';
-- What waits at Collect, by owner.
CREATE INDEX items_collect_by_owner ON items (owner_id) WHERE location = 'collect';

-- +goose Down
DROP INDEX items_collect_by_owner;
DROP TABLE listings;

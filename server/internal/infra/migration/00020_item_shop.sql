-- +goose Up
-- What a character sold to a shop (economy.md section 3), kept for the buy-back list: the item sold is destroyed with a sold event, and its sale stays here, open until the character buys it back or logs out. The roll of an item sold is in item_rolls still, for the item bought back to be made with. character_id and item_id's owner have no foreign key to another module.
CREATE TABLE shop_sales (
  id           uuid PRIMARY KEY,
  key_id       uuid NOT NULL,                   -- the sell call's key, which is the cause of its one wallet credit
  character_id uuid NOT NULL,
  item_id      uuid NOT NULL REFERENCES items(id),
  template_id  text NOT NULL,
  quantity     int NOT NULL CHECK (quantity > 0),
  price        bigint NOT NULL CHECK (price > 0), -- what the shop paid, and asks to give it back
  state        text NOT NULL CHECK (state IN ('open', 'bought_back', 'cleared')),
  sold_at      timestamptz NOT NULL,
  created_at   timestamptz NOT NULL,
  updated_at   timestamptz NOT NULL
);
CREATE INDEX shop_sales_open ON shop_sales (character_id, sold_at DESC, id) WHERE state = 'open';
CREATE INDEX shop_sales_by_key ON shop_sales (key_id);

-- +goose Down
DROP TABLE shop_sales;

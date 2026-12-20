-- name: InsertShopSale :exec
INSERT INTO shop_sales (id, key_id, character_id, item_id, template_id, quantity, price, state, sold_at, created_at, updated_at)
VALUES (sqlc.arg(id), sqlc.arg(key_id), sqlc.arg(character_id), sqlc.arg(item_id), sqlc.arg(template_id), sqlc.arg(quantity), sqlc.arg(price), 'open', sqlc.arg(sold_at), sqlc.arg(now), sqlc.arg(now));

-- name: ListOpenShopSales :many
-- The character's sales still open, newest first: the buy-back list.
SELECT sqlc.embed(s), to_jsonb(r) AS roll
FROM shop_sales s LEFT JOIN item_rolls r ON r.item_id = s.item_id
WHERE s.character_id = sqlc.arg(character_id) AND s.state = 'open' ORDER BY s.sold_at DESC, s.id DESC LIMIT sqlc.arg(max);

-- name: LockOpenShopSale :one
-- One open sale of the character, locked so two buy-backs of it never both pass.
SELECT * FROM shop_sales WHERE id = sqlc.arg(id) AND character_id = sqlc.arg(character_id) AND state = 'open' FOR UPDATE;

-- name: SetShopSaleState :execrows
UPDATE shop_sales SET state = sqlc.arg(state), updated_at = sqlc.arg(now) WHERE id = sqlc.arg(id);

-- name: CloseOpenShopSales :execrows
-- A character's open sales no longer to buy back, at log-out and at login.
UPDATE shop_sales SET state = 'cleared', updated_at = sqlc.arg(now) WHERE character_id = sqlc.arg(character_id) AND state = 'open';

-- name: TrimOpenShopSales :execrows
-- The open sales past the character's newest max, which the list never holds.
UPDATE shop_sales SET state = 'cleared', updated_at = sqlc.arg(now)
WHERE shop_sales.character_id = sqlc.arg(character_id) AND shop_sales.state = 'open' AND shop_sales.id NOT IN (
  SELECT o.id FROM shop_sales o WHERE o.character_id = sqlc.arg(character_id) AND o.state = 'open' ORDER BY o.sold_at DESC, o.id DESC LIMIT sqlc.arg(max)
);

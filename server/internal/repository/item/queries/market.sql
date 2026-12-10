-- name: InsertListing :exec
INSERT INTO listings (id, seller_id, item_id, template_id, quantity, price, kind, min_level, stars, class, name, state, listed_at, expires_at, fee, created_at, updated_at)
VALUES (sqlc.arg(id), sqlc.arg(seller_id), sqlc.arg(item_id), sqlc.arg(template_id), sqlc.arg(quantity), sqlc.arg(price), sqlc.arg(kind), sqlc.arg(min_level), sqlc.arg(stars), sqlc.arg(class), sqlc.arg(name), 'open', sqlc.arg(listed_at), sqlc.arg(expires_at), 0, sqlc.arg(now), sqlc.arg(now));

-- name: CountOpenListings :one
SELECT count(*) FROM listings WHERE seller_id = $1 AND state = 'open';

-- name: LockListing :one
-- One listing, locked, whatever its state: the buy, the cancel and the sweeper all take this row first, so only one of them wins.
SELECT * FROM listings WHERE id = $1 FOR UPDATE;

-- name: SellListing :execrows
UPDATE listings SET state = 'sold', buyer_id = sqlc.arg(buyer_id), sold_at = sqlc.arg(sold_at), fee = sqlc.arg(fee), updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND state = 'open';

-- name: CloseListing :execrows
-- Cancelled or expired.
UPDATE listings SET state = sqlc.arg(state), updated_at = sqlc.arg(now) WHERE id = sqlc.arg(id) AND state = 'open';

-- name: ListExpired :many
-- Open listings past their expiry, oldest first, with their sellers; the sweeper locks each, after the seller's inventory, before it acts.
SELECT id, seller_id FROM listings WHERE state = 'open' AND expires_at <= $1 ORDER BY expires_at LIMIT $2;

-- name: ListSellerListings :many
-- A seller's own: those open, and those sold, newest first.
SELECT sqlc.embed(l), i.enhancement, to_jsonb(r) AS roll
FROM listings l JOIN items i ON i.id = l.item_id LEFT JOIN item_rolls r ON r.item_id = l.item_id
WHERE l.seller_id = sqlc.arg(seller_id) AND l.state IN ('open', 'sold') ORDER BY l.listed_at DESC, l.id DESC LIMIT sqlc.arg(max);

-- name: SearchListings :many
-- A browse: every filter optional (an empty list, 0 or '' leaves it out), the rolled stat read from the item's roll, 3 sorts, a page of the size asked.
SELECT sqlc.embed(l), i.enhancement, to_jsonb(r) AS roll
FROM listings l LEFT JOIN item_rolls r ON r.item_id = l.item_id JOIN items i ON i.id = l.item_id
WHERE l.state = 'open' AND l.expires_at > sqlc.arg(now)
  AND i.enhancement >= sqlc.arg(min_enhancement)::int
  AND (cardinality(sqlc.arg(kinds)::text[]) = 0 OR l.kind = ANY(sqlc.arg(kinds)::text[]))
  AND (sqlc.arg(name)::text = '' OR position(lower(sqlc.arg(name)::text) in l.name) > 0)
  AND l.min_level >= sqlc.arg(min_level)::int AND (sqlc.arg(max_level)::int = 0 OR l.min_level <= sqlc.arg(max_level)::int)
  AND l.stars >= sqlc.arg(min_stars)::int AND (sqlc.arg(max_stars)::int = 0 OR l.stars <= sqlc.arg(max_stars)::int)
  AND (sqlc.arg(class)::text = '' OR l.class = sqlc.arg(class)::text OR l.class = '')
  AND l.price >= sqlc.arg(min_price)::bigint AND (sqlc.arg(max_price)::bigint = 0 OR l.price <= sqlc.arg(max_price)::bigint)
  AND (sqlc.arg(stat)::text = '' OR coalesce(CASE sqlc.arg(stat)::text
    WHEN 'str' THEN r.str WHEN 'dex' THEN r.dex WHEN 'int' THEN r."int" WHEN 'agi' THEN r.agi WHEN 'vit' THEN r.vit
    WHEN 'physical_attack' THEN r.physical_attack WHEN 'magic_attack' THEN r.magic_attack
    WHEN 'physical_defense' THEN r.physical_defense WHEN 'magic_defense' THEN r.magic_defense
    WHEN 'max_hp' THEN r.max_hp WHEN 'accuracy' THEN r.accuracy WHEN 'evasion' THEN r.evasion
    WHEN 'crit_rate' THEN r.crit_rate WHEN 'crit_damage' THEN r.crit_damage WHEN 'penetration' THEN r.penetration
    WHEN 'hp_regen' THEN r.hp_regen WHEN 'cooldown_speed' THEN r.cooldown_speed WHEN 'move_speed' THEN r.move_speed
  END, 0) >= sqlc.arg(min_stat)::int)
ORDER BY (CASE sqlc.arg(sort)::text WHEN 'price' THEN l.price::numeric WHEN 'unit_price' THEN l.price::numeric / l.quantity END) ASC NULLS LAST, l.listed_at DESC, l.id DESC
LIMIT sqlc.arg(page_size) OFFSET sqlc.arg(page_offset);

-- name: LockItemIn :one
-- An item in a location (inventory, listed or collect), locked.
SELECT * FROM items WHERE id = $1 AND location = $2 FOR UPDATE;

-- name: LockCollect :many
-- What waits at Collect for the owner, oldest first, locked.
SELECT * FROM items WHERE owner_id = $1 AND location = 'collect' ORDER BY created_at, id FOR UPDATE;

-- name: InsertListedItem :exec
-- The part of a split stack that is listed.
INSERT INTO items (id, template_id, owner_id, location, quantity, created_at, updated_at)
VALUES (sqlc.arg(id), sqlc.arg(template_id), sqlc.arg(owner_id), 'listed', sqlc.arg(quantity), sqlc.arg(now), sqlc.arg(now));

-- name: SetListed :execrows
UPDATE items SET location = 'listed', tab = NULL, slot = NULL, equip_slot = NULL, updated_at = sqlc.arg(now) WHERE id = sqlc.arg(id);

-- name: SetCollect :execrows
UPDATE items SET location = 'collect', tab = NULL, slot = NULL, equip_slot = NULL, updated_at = sqlc.arg(now) WHERE id = sqlc.arg(id);

-- name: HandItem :execrows
-- Puts an item in an inventory slot of an owner, which a sale gives it to a buyer by.
UPDATE items SET owner_id = sqlc.arg(owner_id), location = 'inventory', tab = sqlc.arg(tab), slot = sqlc.arg(slot), equip_slot = NULL, updated_at = sqlc.arg(now) WHERE id = sqlc.arg(id);

-- name: ListCollect :many
-- What waits at Collect for the owner, oldest first, each with its roll if it has one.
SELECT sqlc.embed(i), to_jsonb(r) AS roll
FROM items i LEFT JOIN item_rolls r ON r.item_id = i.id
WHERE i.owner_id = $1 AND i.location = 'collect' ORDER BY i.created_at, i.id;


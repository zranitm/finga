-- name: InsertEnhanceTry :exec
INSERT INTO enhance_tries (key_id, character_id, item_id, template_id, from_level, result, chance, roll, break_chance, break_roll, gold, stone, stones, essence, tried_at, created_at, updated_at)
VALUES (sqlc.arg(key_id), sqlc.arg(character_id), sqlc.arg(item_id), sqlc.arg(template_id), sqlc.arg(from_level), sqlc.arg(result), sqlc.arg(chance), sqlc.arg(roll), sqlc.arg(break_chance), sqlc.narg(break_roll), sqlc.arg(gold), sqlc.arg(stone), sqlc.arg(stones), sqlc.arg(essence), sqlc.arg(tried_at), sqlc.arg(now), sqlc.arg(now));

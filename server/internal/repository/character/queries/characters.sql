-- name: InsertCharacter :one
INSERT INTO characters (
  id, account_id, name, class, level, exp,
  str_points, dex_points, int_points, agi_points, vit_points, unspent_points, free_reset_used,
  hp, map_id, pos_x, pos_y, pos_z, yaw, created_at, updated_at
) VALUES (
  sqlc.arg(id), sqlc.arg(account_id), sqlc.arg(name), sqlc.arg(class), sqlc.arg(level), sqlc.arg(exp),
  sqlc.arg(str_points), sqlc.arg(dex_points), sqlc.arg(int_points), sqlc.arg(agi_points), sqlc.arg(vit_points), sqlc.arg(unspent_points), sqlc.arg(free_reset_used),
  sqlc.arg(hp), sqlc.arg(map_id), sqlc.arg(pos_x), sqlc.arg(pos_y), sqlc.arg(pos_z), sqlc.arg(yaw), sqlc.arg(now), sqlc.arg(now)
)
RETURNING *;

-- name: LockAccountCharacters :exec
-- Serialises one account's creates until the transaction ends.
SELECT pg_advisory_xact_lock(hashtextextended('character.account:' || sqlc.arg(account_id)::text, 0));

-- name: CountCharactersByAccount :one
SELECT count(*) FROM characters WHERE account_id = $1;

-- name: ListCharactersByAccount :many
SELECT * FROM characters WHERE account_id = $1 ORDER BY created_at, id;

-- name: GetOwnedCharacter :one
SELECT * FROM characters WHERE id = $1 AND account_id = $2;

-- name: ListCharactersByID :many
SELECT * FROM characters WHERE id = ANY(sqlc.arg(ids)::uuid[]) ORDER BY id;

-- name: SaveCheckpoint :execrows
UPDATE characters
SET class = sqlc.arg(class), map_id = sqlc.arg(map_id), pos_x = sqlc.arg(pos_x), pos_y = sqlc.arg(pos_y), pos_z = sqlc.arg(pos_z), yaw = sqlc.arg(yaw), hp = sqlc.arg(hp), energy = sqlc.arg(energy),
    level = sqlc.arg(level), exp = sqlc.arg(exp),
    str_points = sqlc.arg(str_points), dex_points = sqlc.arg(dex_points), int_points = sqlc.arg(int_points),
    agi_points = sqlc.arg(agi_points), vit_points = sqlc.arg(vit_points), unspent_points = sqlc.arg(unspent_points),
    free_reset_used = sqlc.arg(free_reset_used), paid_resets = sqlc.arg(paid_resets), unspent_skill_points = sqlc.arg(unspent_skill_points), updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id);

-- name: SaveLevelUp :execrows
UPDATE characters
SET level = sqlc.arg(level), exp = sqlc.arg(exp),
    str_points = sqlc.arg(str_points), dex_points = sqlc.arg(dex_points), int_points = sqlc.arg(int_points),
    agi_points = sqlc.arg(agi_points), vit_points = sqlc.arg(vit_points),
    hp = sqlc.arg(hp), updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id);

-- name: ListQuests :many
SELECT quest_id, status, progress, times_finished FROM character_quests WHERE character_id = $1 ORDER BY quest_id;

-- name: SaveQuests :exec
-- Each quest's progress comes as its counts joined by commas, as arrays of arrays can't be ragged; a row already as given is left alone.
INSERT INTO character_quests (character_id, quest_id, status, progress, times_finished, created_at, updated_at)
SELECT sqlc.arg(character_id), (sqlc.arg(quest_ids)::text[])[k], (sqlc.arg(statuses)::text[])[k],
       string_to_array((sqlc.arg(progress)::text[])[k], ',')::int[], (sqlc.arg(times_finished)::int[])[k], sqlc.arg(now), sqlc.arg(now)
FROM generate_subscripts(sqlc.arg(quest_ids)::text[], 1) AS k
ON CONFLICT (character_id, quest_id) DO UPDATE
SET status = EXCLUDED.status, progress = EXCLUDED.progress, times_finished = EXCLUDED.times_finished, updated_at = EXCLUDED.updated_at
WHERE (character_quests.status, character_quests.progress, character_quests.times_finished) IS DISTINCT FROM (EXCLUDED.status, EXCLUDED.progress, EXCLUDED.times_finished);

-- name: DropOtherQuests :exec
DELETE FROM character_quests WHERE character_id = sqlc.arg(character_id) AND quest_id <> ALL(sqlc.arg(quest_ids)::text[]);

-- name: ListSkills :many
SELECT skill_id, points, trait FROM character_skills WHERE character_id = $1 ORDER BY skill_id;

-- name: SaveSkills :exec
-- Points are never taken back, so a skill not listed keeps its row; a row already as given is left alone.
INSERT INTO character_skills (character_id, skill_id, points, trait, created_at, updated_at)
SELECT sqlc.arg(character_id), (sqlc.arg(skill_ids)::text[])[k], (sqlc.arg(points)::int[])[k], (sqlc.arg(traits)::text[])[k], sqlc.arg(now), sqlc.arg(now)
FROM generate_subscripts(sqlc.arg(skill_ids)::text[], 1) AS k
ON CONFLICT (character_id, skill_id) DO UPDATE
SET points = EXCLUDED.points, trait = EXCLUDED.trait, updated_at = EXCLUDED.updated_at
WHERE (character_skills.points, character_skills.trait) IS DISTINCT FROM (EXCLUDED.points, EXCLUDED.trait);

-- name: SetSkillBar :execrows
UPDATE characters SET skill_bar = sqlc.arg(skill_bar)::text[], updated_at = sqlc.arg(now)
WHERE id = sqlc.arg(id) AND account_id = sqlc.arg(account_id);

-- name: ListWaypoints :many
SELECT waypoint_id, found_at FROM character_waypoints WHERE character_id = $1 ORDER BY waypoint_id;

-- name: SaveWaypoints :exec
-- A waypoint already found keeps its row as it is, with when it was found.
INSERT INTO character_waypoints (character_id, waypoint_id, found_at, created_at, updated_at)
SELECT sqlc.arg(character_id), (sqlc.arg(waypoint_ids)::text[])[k], (sqlc.arg(found_ats)::timestamptz[])[k], sqlc.arg(now), sqlc.arg(now)
FROM generate_subscripts(sqlc.arg(waypoint_ids)::text[], 1) AS k
ON CONFLICT (character_id, waypoint_id) DO NOTHING;

-- name: ListSkillTimers :many
SELECT skill_id, kind, until, points, trait FROM character_skill_timers WHERE character_id = $1 ORDER BY skill_id, kind;

-- name: SaveSkillTimers :exec
-- A timer already as given is left alone; one used again since moves its end, points and trait.
INSERT INTO character_skill_timers (character_id, skill_id, kind, until, points, trait, created_at, updated_at)
SELECT sqlc.arg(character_id), (sqlc.arg(skill_ids)::text[])[k], (sqlc.arg(kinds)::text[])[k], (sqlc.arg(untils)::timestamptz[])[k], (sqlc.arg(points)::int[])[k], (sqlc.arg(traits)::text[])[k], sqlc.arg(now), sqlc.arg(now)
FROM generate_subscripts(sqlc.arg(skill_ids)::text[], 1) AS k
ON CONFLICT (character_id, skill_id, kind) DO UPDATE
SET until = EXCLUDED.until, points = EXCLUDED.points, trait = EXCLUDED.trait, updated_at = EXCLUDED.updated_at
WHERE (character_skill_timers.until, character_skill_timers.points, character_skill_timers.trait) IS DISTINCT FROM (EXCLUDED.until, EXCLUDED.points, EXCLUDED.trait);

-- name: DropOtherSkillTimers :exec
-- A timer not listed has ended, or ended early, as a buff does at death.
DELETE FROM character_skill_timers AS t
WHERE t.character_id = sqlc.arg(character_id)
  AND NOT EXISTS (
    SELECT 1 FROM generate_subscripts(sqlc.arg(skill_ids)::text[], 1) AS k
    WHERE (sqlc.arg(skill_ids)::text[])[k] = t.skill_id AND (sqlc.arg(kinds)::text[])[k] = t.kind
  );

-- name: GetExplored :one
SELECT cells, explored FROM explored WHERE character_id = $1 AND place_id = $2;

-- name: SaveExplored :exec
-- The world holds the whole set from the moment it loaded the row, so a save replaces it.
INSERT INTO explored (character_id, place_id, cells, explored, created_at, updated_at)
VALUES ($1, $2, $3, $4, $5, $5)
ON CONFLICT (character_id, place_id) DO UPDATE SET cells = EXCLUDED.cells, explored = EXCLUDED.explored, updated_at = EXCLUDED.updated_at;

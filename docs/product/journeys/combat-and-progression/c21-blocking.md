# C21. Blocking: journey

PRD: [C21. Blocking](../../prd/combat-and-progression/c21-blocking.md)

## Blocking an attack

```mermaid
flowchart TD
  start([Mob winds up an attack]) --> read(Read the wind-up)
  read --> press(Press the block key)
  press --> up[Guard raised toward the lock or facing]
  up --> hit{Attack lands while guard is up?}
  hit -- no --> over([Guard ends, cooldown runs])
  hit -- yes --> kind{Blockable and from the front?}
  kind -- no --> lands[Attack lands as usual]
  kind -- yes --> blocked[BLOCK, no damage, 2 energy]
  blocked --> counter[Key turns into the counter, glowing]
  counter --> use(Press the key within 1.5 s)
  use --> point{Counter has a point?}
  point -- yes --> done([Counter used])
  point -- no --> over
  lands --> over
```

## Boss warning areas and interruptions

```mermaid
flowchart TD
  boss([Field boss winds up]) --> area[Area fills on the ground]
  area --> colour{Colour?}
  colour -- yellow --> yellow[Can be blocked]
  colour -- red --> red[Dodge or step out]
  red --> escaped([Escapes only by dodge or leaving])
  yellow --> guarded([Block works])
  guard(Guard up) -. "stun · hard status" .-> cut([Block ends, leap cancelled])
```

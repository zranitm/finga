# C11. Combat feel: journey

PRD: [C11. Combat feel](../../prd/combat-and-progression/c11-combat-feel.md)

```mermaid
flowchart TD
  start([In a fight]) --> pick(Attack or press a skill)
  pick --> kind{Basic attack or skill?}
  kind -- attack --> swing[Strike, follow-through, ready]
  kind -- skill --> busy{Another skill running?}
  busy -- yes --> waits[Waits until it ends]
  waits --> skill
  busy -- no --> skill[Skill flashes, plays over 1 second]
  swing --> move(Walk, jump or turn freely)
  skill --> move
  skill --> cut{Cancelable and past 0.45 s?}
  cut -- yes --> press(Press attack or hold the key)
  press --> cancelled[Beats cut off, new strike at once]
  cut -- no --> ends[Skill plays to its end]
  move --> done([Back to ready])
  cancelled --> done
  ends --> done
```

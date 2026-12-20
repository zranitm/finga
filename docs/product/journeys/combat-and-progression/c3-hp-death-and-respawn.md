# C3. HP, death, and respawn: journey

PRD: [C3. HP, death, and respawn](../../prd/combat-and-progression/c3-hp-death-and-respawn.md)

## Losing HP and coming back

```mermaid
flowchart TD
  start([In a fight]) --> hit[A mob hits you]
  hit --> bar[HP bar drops]
  bar --> zero{HP at zero?}
  zero -- no --> go([Fight goes on])
  zero -- yes --> dead[You died overlay shows]
  dead --> penalty[Death penalty takes EXP]
  penalty --> wait[Wait a few seconds]
  wait --> up[Get up at nearest town point]
  up --> back([Back in the game with part of HP])
```

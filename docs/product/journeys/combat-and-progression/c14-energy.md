# C14. Energy: journey

PRD: [C14. Energy](../../prd/combat-and-progression/c14-energy.md)

## Building and spending

```mermaid
flowchart TD
  start([In a fight]) --> swing(Basic attack)
  swing --> reaches{Reaches a mob?}
  reaches -- no --> none[No energy gained]
  reaches -- yes --> gain[Plus 2 energy, up to 10]
  gain --> pips[Pips shown under HP bar]
  none --> pips
  pips --> skill(Press a skill)
  skill --> enough{Enough energy?}
  enough -- no --> refused[Short notice, nothing spent]
  enough -- yes --> spend[Cost spent at once, skill used]
  refused --> start2([Attack to build more])
  spend --> start2
```

## Keeping and losing it

```mermaid
flowchart TD
  held[Energy held] --> kept([Kept between fights, maps and logins])
  held -. "death" .-> zero[Energy drops to 0]
  zero --> fresh([Build again with attacks])
```

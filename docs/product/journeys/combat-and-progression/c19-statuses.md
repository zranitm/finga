# C19. Abnormal statuses: journey

PRD: [C19. Abnormal statuses](../../prd/combat-and-progression/c19-statuses.md)

## A status landing and ending

```mermaid
flowchart TD
  start([Skill or mob attack inflicts a status]) --> who{Target an elite or boss?}
  who -- yes, hard control --> shrug([Shrugged off])
  who -- yes, other status --> same{Same status already on?}
  who -- no --> same
  same -- yes --> restart[Time restarts]
  same -- no --> applied[Status applied, mark and icon shown]
  restart --> applied
  applied --> kind{Which group?}
  kind -- hard or soft control --> limits[Target's moves or skills limited]
  kind -- damage over time --> tick[Ticks, damage counts for the attacker]
  kind -- weakened --> weak[Defense or attack lowered]
  limits --> ends([Time runs out])
  tick --> ends
  weak --> ends
  applied -. "freeze hit · sleep woken by damage" .-> ends
```

## Breaking free

```mermaid
flowchart TD
  held([Player stunned, frozen, asleep, knocked down or pinned]) --> key[Escape key turns into break-free skill, glowing]
  key --> press(Press the key)
  press --> ready{Off cooldown?}
  ready -- no --> stay([Stays held until it ends])
  ready -- yes --> free[Control ends, player dodges]
  free --> back([Key goes back to the escape skill])
  held -. "knocked down 1 s · time runs out" .-> over([Control ends on its own])
```

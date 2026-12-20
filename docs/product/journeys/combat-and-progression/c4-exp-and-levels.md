# C4. EXP and levels: journey

PRD: [C4. EXP and levels](../../prd/combat-and-progression/c4-exp-and-levels.md)

## Gaining EXP and levelling

```mermaid
flowchart TD
  start([Mob beaten]) --> exp[EXP added, bar fills]
  exp --> channel[Combat channel shows EXP]
  channel --> enough{Threshold reached?}
  enough -- no --> more([Keep hunting])
  enough -- yes --> level[Level rises, HP restored]
  level --> points[5 stat points and 5 skill points]
  points --> badges[Badges show on the HUD]
  badges --> spend([Spend points in C5 and C6])
```

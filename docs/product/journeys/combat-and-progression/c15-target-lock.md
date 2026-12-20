# C15. Target lock: journey

PRD: [C15. Target lock](../../prd/combat-and-progression/c15-target-lock.md)

```mermaid
flowchart TD
  start([Mobs on screen]) --> locked{Something locked?}
  locked -- no --> auto[Nearest living mob locked]
  locked -- yes --> shown[Gold ring and target window]
  auto --> shown
  shown --> tab(Press Tab)
  tab --> more{Mob not yet locked this run?}
  more -- yes --> nextfar[Next nearest mob locked]
  more -- no --> restart[Run starts again from the nearest]
  nextfar --> shown
  restart --> shown
  shown --> act(Attack or use a skill)
  act --> aim[Aimed at lock, player turns for the strike]
  aim --> reach{Lock in reach?}
  reach -- no --> missed[Swing goes toward it and misses]
  reach -- yes --> hits[Arc or area hits every mob it covers]
  missed --> closein(Close in)
  closein --> shown
  hits --> shown
  shown -. "lock dies · leaves the screen" .-> auto
```

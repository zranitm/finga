# B5. Towns: journey

PRD: [B5. Towns](../../prd/world-and-movement/b5-towns.md)

```mermaid
flowchart TD
  start([Walk into a town]) --> calm[No mobs appear there]
  calm --> choice{What to do?}
  choice -- practise --> swing(Use attacks and skills)
  swing --> none[They land on no one]
  choice -- shop --> market(Go to the marketplace)
  market --> open[Marketplace opens]
  choice -- die --> dead(Character dies elsewhere)
  dead --> up[Gets up at the nearest waypoint]
  none --> choice
  open --> done([Back in town])
  up --> done
```

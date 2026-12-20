# B1. Maps: journey

PRD: [B1. Maps](../../prd/world-and-movement/b1-maps.md)

```mermaid
flowchart TD
  start([Arrive on a map]) --> banner[Name banner shown]
  banner --> hunting{Hunting area?}
  hunting -- yes --> levels[Banner adds level range]
  hunting -- no --> explore
  levels --> explore(Walk and jump about)
  explore --> reach{Low enough to jump onto?}
  reach -- yes --> up[Player climbs onto it]
  reach -- no --> round[Player walks round it]
  up --> goal([Reach portal, NPC or mob spot])
  round --> goal
  explore -. "step into another area" .-> banner
```

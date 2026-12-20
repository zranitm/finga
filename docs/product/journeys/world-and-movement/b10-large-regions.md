# B10. Large regions: journey

PRD: [B10. Large regions](../../prd/world-and-movement/b10-large-regions.md)

## Walking a region

```mermaid
flowchart TD
  start([Player enters a region]) --> join[Joins least busy channel]
  join --> full{Channel full?}
  full -- yes --> open[Another channel opens]
  open --> walk
  full -- no --> walk(Walk or sprint along roads)
  walk --> area[Area name and levels shown]
  area --> town{In a town?}
  town -- yes --> safe[No mob attacks, no fighting]
  town -- no --> camp(Fight a camp or field boss)
  safe --> walk
  camp --> walk
  walk --> edge{At a gate in a pass?}
  edge -- yes --> load[Loading, next region]
  load --> next([Arrive in the next region])
  edge -- no --> walk
```

## Dying and chasing

```mermaid
flowchart TD
  camp(Fighting in an area) --> hp{HP gone?}
  hp -- yes --> back[Back at nearest waypoint or town]
  back --> penalty[Usual death penalty]
  penalty --> ended([Playing on in the region])
  hp -- no --> chase{Chasing mob reaches a town edge?}
  chase -- yes --> gives[Mob gives up]
  gives --> ended
  chase -- no --> camp
  camp -. "teleport · gate · dive spot" .-> load([Loading screen])
```

# I3. Battlefield: 15v15: journey

PRD: [I3. Battlefield: 15v15](../../prd/pvp/i3-battlefield.md)

## The battle

```mermaid
flowchart TD
  start([Match accepted]) --> base[In base, gate shut, 20 s]
  base --> build(Look over map, change build)
  build --> open[Gates open, enemy base closed]
  open --> field(Fight and stand in points)
  field --> point{Only your side in a point?}
  point -- no one, or both sides --> still[Point does not move]
  point -- yes, held by enemy --> back0[Point turns to no one first]
  point -- yes, not held by enemy --> turn[Point turns to you, 8 s or faster]
  back0 --> turn
  turn --> score[Held points add 1 a second, downs add 5]
  still --> score
  score --> done{First to 1000 or 12 min up?}
  done -- no --> field
  done -- yes --> result[Result card, higher score wins]
  result --> back([Taken back after 10 s])
```

## Going down and leaving

```mermaid
flowchart TD
  field(Fight on the map) --> down[Player downed, enemy side scores]
  down --> up[Back up in own base after 10 s]
  up --> heal[Newest build worn, base heals 10 percent a second]
  heal --> field
  field -. "leaves match or logs out" .-> left[Leaver counts as loss]
  field -. "connection lost" .-> held[Place held 20 s]
  held --> returned{Back in time?}
  returned -- yes --> field
  returned -- no --> left
  left --> others{Another player on their side?}
  others -- yes --> bot[A bot takes the place]
  others -- no --> concede([Their side concedes, match ends])
  bot --> go([Match goes on])
```

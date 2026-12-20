# I3. Battlefield: 15v15: journey

PRD: [I3. Battlefield: 15v15](../../prd/pvp/i3-battlefield.md)

## The battle

```mermaid
flowchart TD
  start([Match accepted]) --> base[In base, gate shut, 20 s]
  base --> open[Gates open]
  open --> field(Fight and stand in points)
  field --> point{Any enemy in the point?}
  point -- no, held by enemy --> back0[Point turns to no one first]
  point -- no, not held by enemy --> turn[Point turns to your side in 8 s]
  point -- yes --> still[Point does not move]
  back0 --> turn
  turn --> score[Held points and downs add score]
  still --> score
  score --> end1{First to 1000 or 12 min up?}
  end1 -- no --> field
  end1 -- yes --> result[Result screen]
  result --> ret(Return, or wait 10 s)
  ret --> back([Back where queued from])
```

## Going down and leaving

```mermaid
flowchart TD
  field(Fight on the map) --> down[Player downed]
  down --> up[Back up in own base after 10 s]
  up --> heal[Base heals 10 percent a second]
  heal --> field
  field -. "leaves match" .-> bot[A bot takes the place]
  field -. "connection lost" .-> held[Place held 20 s]
  held --> returned{Back in time?}
  returned -- yes --> field
  returned -- no --> bot
  bot --> go([Match goes on])
```

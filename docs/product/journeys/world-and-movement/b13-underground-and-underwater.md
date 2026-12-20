# B13. Underground and underwater: journey

PRD: [B13. Underground and underwater](../../prd/world-and-movement/b13-underground-and-underwater.md)

## Going down and hunting

```mermaid
flowchart TD
  start([At a cave mouth or dive spot]) --> talk(Press talk key in the ring)
  talk --> load[Short load]
  load --> arrive[Arrive beside the waypoint inside]
  arrive --> kind{Cave or shrine?}
  kind -- cave --> torch[Torch light, dim between]
  kind -- shrine --> sea[Blue-green light, no air bar]
  torch --> hunt(Fight camps and boss)
  sea --> hunt
  hunt --> map[Map shows the place inside]
  map --> back(Press talk key at the way back)
  back --> same{Same channel has room?}
  same -- yes --> out[Arrive outside, same channel]
  same -- no --> least[Arrive in the least full channel]
  out --> done([Back on the land])
  least --> done
```

## Dying and the rules below

```mermaid
flowchart TD
  hunt(Fighting inside) --> hp{HP gone?}
  hp -- yes --> penalty[Usual death penalty]
  penalty --> up[Up at the waypoint inside]
  up --> hunt
  hp -- no --> rules[Combat, lock and pouches as on land]
  rules --> hunt
```

# B3. Portals: journey

PRD: [B3. Portals](../../prd/world-and-movement/b3-portals.md)

```mermaid
flowchart TD
  start([Near a portal]) --> ring[Glowing ring labelled with its map]
  ring --> stand(Step into the ring)
  stand --> prompt[Talk key prompt shown]
  prompt --> press(Press the talk key)
  press --> inside{Standing in a portal?}
  inside -- no --> nothing[Nothing happens]
  inside -- yes --> hop[Linked spot on connected map]
  hop --> kept[HP, items, currency and party kept]
  kept --> done([Arrive on the connected map])
  nothing --> start
```

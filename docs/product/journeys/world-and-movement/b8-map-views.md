# B8. Minimap and world map: journey

PRD: [B8. Minimap and world map](../../prd/world-and-movement/b8-map-views.md)

## Minimap and This map

```mermaid
flowchart TD
  start([On a map]) --> mini[Minimap in the corner]
  mini --> shown{Hidden in Settings?}
  shown -- yes --> gone[Minimap not drawn]
  shown -- no --> marks[Ground, portals, NPCs and party shown]
  marks --> m(Press M)
  m --> win[Map window opens on This map]
  win --> full[Whole map with labels and spawn areas]
  full --> close(Press M or Esc)
  close --> done([Game kept running behind])
```

## World tab

```mermaid
flowchart TD
  win([Map window open]) --> tab(Click the World tab)
  tab --> chart[Every map charted, linked by portals]
  chart --> point(Point at a map)
  point --> card[Mobs and levels listed]
  chart --> pick(Pick a map)
  pick --> layout[Its layout shown, party named]
  layout --> go{Teleport here chosen?}
  go -- yes --> tele([Teleport starts])
  go -- no --> back(Click Back)
  back --> chart
```

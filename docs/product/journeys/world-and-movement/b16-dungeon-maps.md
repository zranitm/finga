# B16. Dungeon maps: journey

PRD: [B16. Dungeon maps](../../prd/world-and-movement/b16-dungeon-maps.md)

```mermaid
flowchart TD
  start([Player enters a dungeon]) --> visit{First visit?}
  visit -- yes --> dark[Map dark but for the entrance]
  visit -- no --> kept[Own saved map shown]
  dark --> walk(Walk about)
  kept --> walk
  walk --> reveal[Uncovers 16 m round them]
  reveal --> rock{Rock in the way?}
  rock -- yes --> hidden[Ground behind it stays dark]
  rock -- no --> shown[Camps, gates and waypoints show]
  hidden --> walk
  shown --> pct[Window shows percent explored]
  pct --> full{First time at 100 percent?}
  full -- yes --> notice[Notice: fully explored]
  full -- no --> walk
  notice --> done([Map kept for the character])
  walk -. "leave · death · logout · teleport" .-> done
```

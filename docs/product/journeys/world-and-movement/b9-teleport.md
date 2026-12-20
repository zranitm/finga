# B9. Teleport: journey

PRD: [B9. Teleport](../../prd/world-and-movement/b9-teleport.md)

```mermaid
flowchart TD
  start([World tab of the map window]) --> pick(Pick a waypoint)
  pick --> alive{Player alive?}
  alive -- no --> nobutton[No Teleport here button]
  alive -- yes --> found{Found, or a main town?}
  found -- no --> nobutton
  found -- yes --> press(Press Teleport here)
  press --> bar[Window closes, 3 s bar and glow]
  bar --> keep{Anything cancels it?}
  keep -- no --> arrive[Fade, arrive beside the waypoint]
  arrive --> done([Player on the new map])
  keep -- yes --> notice[Notice says why]
  notice --> stopped([Stays where they were])
  bar -. "moving · jumping · attack · skill · hit" .-> notice
  bar -. "potion · NPC talk · a MISS" .-> bar
```

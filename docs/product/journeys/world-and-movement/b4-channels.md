# B4. Channels: journey

PRD: [B4. Channels](../../prd/world-and-movement/b4-channels.md)

```mermaid
flowchart TD
  start([On a map with channels]) --> mine[Own channel shown]
  mine --> open(Open the map window)
  open --> list[Open channels listed with load]
  list --> pick(Pick another channel)
  pick --> room{Channel open with room?}
  room -- no --> refused[Switch refused]
  refused --> list
  room -- yes --> wait[3 second channel starts]
  wait --> held{Channel left alone?}
  held -- yes --> landed[Same spot in the other channel]
  landed --> kept[State and party kept]
  kept --> done([See only the new channel])
  held -- no --> stopped([Switch cancelled])
  wait -. "move · act · hit taken" .-> stopped
```

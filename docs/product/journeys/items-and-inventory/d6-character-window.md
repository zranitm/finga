# D6. Character window: journey

PRD: [D6. Character window](../../prd/items-and-inventory/d6-character-window.md)

```mermaid
flowchart TD
  start([In the world]) --> open(Press C or open window)
  open --> win[Character window opens]
  win --> show[Name, class, level, EXP, HP, stats, slots]
  show --> act{What next?}
  act -- hover a worn item --> card[Item card alone]
  card --> act
  act -- change equipment --> equip(Drag or double-click a slot)
  equip --> refresh[Numbers update at once]
  refresh --> act
  act -- points unspent --> points(Click + beside a stat)
  points --> staged[Preview shown, then applied]
  staged --> act
  act -- drag from inventory --> equip
  act -- close --> closed([Window closes])
  win -. "level-up · damage · healing" .-> refresh
```

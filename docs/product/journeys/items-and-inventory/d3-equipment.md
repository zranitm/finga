# D3. Equipment: journey

PRD: [D3. Equipment](../../prd/items-and-inventory/d3-equipment.md)

## Wearing and taking off

```mermaid
flowchart TD
  start([Item in the Equip tab]) --> equip(Double-click or drag to slot)
  equip --> dead{Alive?}
  dead -- no --> refused[Nothing moves, player told why]
  dead -- yes --> fits{Slot, level, class and stats fit?}
  fits -- no --> refused
  fits -- yes --> filled{Slot already filled?}
  filled -- yes --> swap[Worn item takes the freed slot]
  filled -- no --> worn[Item worn]
  swap --> worn
  worn --> stats[Stats change right away]
  stats --> hp{Max HP below current HP?}
  hp -- yes --> clamp[Current HP drops to the new max]
  hp -- no --> kept([Wearing the item])
  clamp --> kept
  kept --> off(Double-click worn item or drag back)
  off --> deadoff{Alive?}
  deadoff -- no --> refused
  deadoff -- yes --> tab{Equip tab has room?}
  tab -- no --> refused
  tab -- yes --> back[Item back in the Equip tab]
  back --> stats
  refused --> stopped([Nothing changed])
```

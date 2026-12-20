# D1. Drops and loot: journey

PRD: [D1. Drops and loot](../../prd/items-and-inventory/d1-drops-and-loot.md)

## From a kill to the inventory

```mermaid
flowchart TD
  start([Mob or boss defeated]) --> roll{Pouch chance passes or quest item?}
  roll -- no --> none([Nothing drops])
  roll -- yes --> pouch[Own pouch or box appears]
  pouch --> near(Walk within about 2 m)
  near --> prompt[Loot key shows over it]
  prompt --> open(Press T)
  open --> list[Loot window lists items in reach]
  list --> pick{Take one or all?}
  pick -- one --> click(Click an item)
  pick -- all --> all(Take all or press T)
  click --> room{Tab has room?}
  all --> room
  room -- no --> stays[Item stays, reason shown]
  room -- yes --> added[Item to inventory, combat channel line]
  stays --> list
  added --> list
```

## Interruptions

```mermaid
flowchart TD
  list[Loot window open] --> alive{Alive and in reach?}
  alive -- yes --> go([Taking goes on])
  alive -- no --> closed([Loot window closes])
  list -. "Esc · walk away" .-> closed
  pouch[Pouch or box on the ground] -. "60 s pouch · 2 min box" .-> left[Leftovers gone, channel says what]
  left --> over([Loot over])
```

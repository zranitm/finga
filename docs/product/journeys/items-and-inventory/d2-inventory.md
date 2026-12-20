# D2. Inventory: journey

PRD: [D2. Inventory](../../prd/items-and-inventory/d2-inventory.md)

## Browsing and discarding

```mermaid
flowchart TD
  start([In the game]) --> open(Open Inventory)
  open --> window[Window with Equip, Use, Etc tabs]
  window --> act{What to do?}
  act -- Browse --> tab(Pick a tab)
  tab --> window
  act -- Move item --> drag(Drag to another slot)
  drag --> sametab{Same tab?}
  sametab -- no --> stay[Items stay in their tab]
  sametab -- yes --> moved[Item moves to the slot]
  stay --> window
  moved --> window
  act -- Discard one --> one(Select item, click Discard)
  one --> confirm1[Confirm asks once, naming an item of four stars or more]
  confirm1 --> gone1[Item discarded]
  act -- Discard several --> sel(Click Select, tick items)
  sel --> selall(Select all or Clear)
  selall --> confirmn[Confirm gives the count, and names each item of four stars or more]
  confirmn --> goneN[All ticked items discarded]
  gone1 --> window
  goneN --> window
  window -. "log out and back in" .-> same([Inventory unchanged])
```

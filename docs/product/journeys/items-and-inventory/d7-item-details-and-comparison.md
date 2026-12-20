# D7. Item details and comparison: journey

PRD: [D7. Item details and comparison](../../prd/items-and-inventory/d7-item-details-and-comparison.md)

```mermaid
flowchart TD
  start([Inventory or character window open]) --> hover(Hover an item)
  hover --> card[Details card beside pointer]
  card --> kind{Equipment in the inventory?}
  kind -- no --> alone([Card shown alone])
  kind -- yes --> slot{Slot holds an item?}
  slot -- yes --> both[Worn card shown beside it]
  slot -- no --> none[Card says nothing is worn]
  both --> marks[Gains green, losses red]
  none --> marks
  marks --> done([Compared])
  card -. "pointer leaves · item dragged" .-> gone([Card disappears])
```

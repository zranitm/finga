# D4. Consumables: journey

PRD: [D4. Consumables](../../prd/items-and-inventory/d4-consumables.md)

## Drinking a potion

```mermaid
flowchart TD
  start([Alive, HP below max]) --> how{Key or inventory?}
  how -- Key --> key(Press the potion key)
  how -- Inventory --> inv(Double-click potion or press Use)
  key --> have{Any potion carried?}
  have -- no --> none[Told no potions]
  have -- yes --> pick[Smallest that fills, else largest]
  inv --> full{HP already full?}
  pick --> full
  full -- yes --> refused[Refused, nothing used]
  full -- no --> ask[Server takes one from the stack]
  ask --> alive{Still alive when it applies?}
  alive -- no --> lost[Potion lost, no heal]
  alive -- yes --> healed[HP rises, green number, Combat tab line]
  healed --> again([Key can drink again])
  none --> stopped([Nothing used])
  refused --> stopped
  lost --> stopped
```

# D5. Item integrity: journey

PRD: [D5. Item integrity](../../prd/items-and-inventory/d5-item-integrity.md)

## An item request and its retry

```mermaid
flowchart TD
  start([Player moves, equips, uses or discards]) --> send(Request sent with a unique key)
  send --> answer{Answer arrives?}
  answer -- yes --> done[Change applied once]
  answer -- no --> pending[Item shown pending, Retry offered]
  pending --> retry(Click Retry)
  retry --> seen{Key already applied?}
  seen -- yes --> replay[Stored answer replayed, nothing repeated]
  seen -- no --> done
  done --> log[Event added to the item history]
  replay --> settled([Item neither copied nor lost])
  log --> settled
```

# E1. Map chat: journey

PRD: [E1. Map chat](../../prd/social/e1-map-chat.md)

## Sending and reading a line

```mermaid
flowchart TD
  start([In the world]) --> open(Press Enter or click chat)
  open --> type(Type a line)
  type --> send(Press Enter)
  send --> conn{Connection open?}
  conn -- no --> unsent[Notice, draft stays]
  unsent --> type
  conn -- yes --> fast{Sending too fast?}
  fast -- yes --> refused[Line refused, toast]
  refused --> type
  fast -- no --> heard[Line sent to the map and channel]
  heard --> general[Shown in General tab]
  general --> done([Back in game])
```

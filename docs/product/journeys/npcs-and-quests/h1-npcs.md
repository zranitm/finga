# H1. NPCs: journey

PRD: [H1. NPCs](../../prd/npcs-and-quests/h1-npcs.md)

## Talking to an NPC

```mermaid
flowchart TD
  start([Walk up to an NPC]) --> mark[Name and marker shown above NPC]
  mark --> reach{Within reach?}
  reach -- no --> idle[Talk does nothing]
  reach -- yes --> talk(Press Talk)
  talk --> dialog[Dialog opens with what NPC offers]
  dialog --> offers(Choose an offer)
  offers --> done([Back in game])
  dialog -. "walk out of reach · die · change map" .-> closed([Dialog closes])
```

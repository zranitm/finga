# C8. Class promotion: journey

PRD: [C8. Class promotion](../../prd/combat-and-progression/c8-class-promotion.md)

## Promoting at a trainer

```mermaid
flowchart TD
  start([Beginner near a trainer]) --> talk(Talk to the trainer)
  talk --> offer[Class and conditions shown]
  offer --> met{Every condition met?}
  met -- no --> wait([Stay a Beginner and keep levelling])
  met -- yes --> button(Press the promote button)
  button --> confirm[Dialog says it is permanent]
  confirm --> sure{Confirm?}
  sure -- not yet --> wait
  sure -- yes --> promoted[New class, weapon handed over]
  promoted --> kept[Level, points, items, party stay]
  kept --> seen[Everyone sees the new class]
  seen --> done([Play on as the class])
```

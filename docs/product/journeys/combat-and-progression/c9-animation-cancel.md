# C9. Animation cancel: journey

PRD: [C9. Animation cancel](../../prd/combat-and-progression/c9-animation-cancel.md)

```mermaid
flowchart TD
  start([In a fight]) --> act(Attack or use a skill)
  act --> busy[Action runs, movement free]
  busy --> next(Press next move at any time)
  next --> kind{Other kind of action?}
  kind -- no --> wait[Waits for the action's end]
  kind -- yes --> skillcut{Skill cutting an attack?}
  skillcut -- yes --> point[Goes at the cancel point]
  skillcut -- no --> cancelable{Skill marked cancelable?}
  cancelable -- no --> wait
  cancelable -- yes --> point
  point --> energy{Energy counted for the skill?}
  energy -- waiting on count --> point
  energy -- yes --> cut[Old action cut, new strike at once]
  wait --> after[Next action starts at the end]
  cut --> chain([Chain goes on])
  after --> chain
  busy -. "hold attack key" .-> held[Attacks again at each action's end] --> chain
```

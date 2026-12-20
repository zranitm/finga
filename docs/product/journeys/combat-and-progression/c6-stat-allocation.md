# C6. Stat allocation: journey

PRD: [C6. Stat allocation](../../prd/combat-and-progression/c6-stat-allocation.md)

## Spending stat points

```mermaid
flowchart TD
  start([Stat point badge on HUD]) --> open(Open character window)
  open --> plus[Plus shows by each stat]
  plus --> how{Spend by hand or auto?}
  how -- by hand --> stage(Press plus to stage points)
  stage --> preview[Window previews derived stats]
  preview --> choice{Apply or undo?}
  choice -- undo --> open
  choice -- apply --> applied[Points take effect at once]
  how -- auto --> klass{Has a class?}
  klass -- no --> beginner[No auto-assign for a Beginner]
  beginner --> stage
  klass -- yes --> split[Points spent by class split]
  split --> applied
  applied --> done([Stats grow in combat])
```

## Resetting

```mermaid
flowchart TD
  open(Open character window) --> reset(Press Reset)
  reset --> confirm[Reset confirm dialog]
  confirm --> free{Free reset left?}
  free -- yes --> refund[All spent points unspent]
  free -- no --> cost{Can pay the cost?}
  cost -- no --> refused([Refused, nothing changes])
  cost -- yes --> paid[Currency taken, points unspent]
  refund --> done([Spend them again])
  paid --> done
```

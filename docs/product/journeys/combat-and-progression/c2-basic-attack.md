# C2. Basic attack: journey

PRD: [C2. Basic attack](../../prd/combat-and-progression/c2-basic-attack.md)

## Swinging at a mob

```mermaid
flowchart TD
  start([In the field]) --> press(Press attack)
  press --> locked{A mob locked?}
  locked -- yes --> toward[Swing turns to the mob]
  locked -- no --> facing[Swing goes the way you face]
  toward --> shape[Shape picks the mobs it covers]
  facing --> shape
  shape --> reached{Any mob reached?}
  reached -- no --> miss([Swing ends, nothing hit])
  reached -- yes --> damage[Damage from both sides stats]
  damage --> numbers[Numbers show over the target]
  numbers --> same([Every player sees the same result])
```

# C13. Combat effects: journey

PRD: [C13. Combat effects](../../prd/combat-and-progression/c13-combat-effects.md)

```mermaid
flowchart TD
  start([Player acts in a fight]) --> act(Attack or use a skill)
  act --> look[Effect drawn in its own look]
  look --> lands{Hit lands?}
  lands -- no --> puff[Small grey puff]
  lands -- yes --> ranged{Ranged shot?}
  ranged -- yes --> flies[Shot flies to its target]
  flies --> impact
  ranged -- no --> impact[Spark, number, hit-stop]
  impact --> crit{Crit?}
  crit -- yes --> big[Bigger spark and number]
  crit -- no --> normal[Normal spark and number]
  puff --> cancel
  big --> cancel
  normal --> cancel{Action cut short by a cancel?}
  cancel -- yes --> ghost[Afterimage of cut pose fades]
  cancel -- no --> ready([Pose back to ready])
  ghost --> ready
```

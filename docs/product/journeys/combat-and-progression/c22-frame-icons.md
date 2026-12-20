# C22. Buffs and hidden cooldowns on the frame: journey

PRD: [C22. Buffs and hidden cooldowns on the frame](../../prd/combat-and-progression/c22-frame-icons.md)

## The icon row

```mermaid
flowchart TD
  start([Something runs on the player]) --> kind{Which kind?}
  kind -- buff --> buff[Green edge icon with seconds]
  kind -- status --> status[Status colour icon with seconds]
  kind -- follow-up cooling down --> shown{Shown on a key?}
  shown -- yes --> onkey[Cooldown stays on its key]
  shown -- no --> cool[Dimmed icon, grey edge, seconds]
  buff --> row[Row under own HP bar, soonest first]
  status --> row
  cool --> row
  row --> full{More than 12 of a kind?}
  full -- yes --> more[Shows plus N]
  full -- no --> hover(Hover an icon)
  more --> hover
  hover --> tip[Name, time left and where it comes up]
  tip --> end1([Icon leaves when it ends])
  onkey --> end1
```

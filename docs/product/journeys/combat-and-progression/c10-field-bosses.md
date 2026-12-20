# C10. Field bosses: journey

PRD: [C10. Field bosses](../../prd/combat-and-progression/c10-field-bosses.md)

## Finding and fighting the boss

```mermaid
flowchart TD
  start([On a hunting map]) --> up{Boss up?}
  up -- no --> marked[Map window shows time back]
  marked --> back[Boss returns, map told it appeared]
  up -- yes --> stands[Boss stands at its spot]
  back --> stands
  stands --> hit(Hit the boss)
  hit --> fight[Boss fights, HP bar shown to all]
  fight --> dodge(Dodge attacks and slam)
  dodge --> fell{Boss beaten?}
  fell -- no --> dodge
  fell -- yes --> rewards[Boss falls, rewards paid]
  rewards --> alive{Alive on the map?}
  alive -- no --> nothing([Nothing paid])
  alive -- yes --> exp[EXP split by damage]
  exp --> share{Damage reached 1 percent of HP?}
  share -- no --> expOnly([EXP only])
  share -- yes --> box[Own treasure box where it fell]
  box --> open(Open box with T)
  open --> loot([Loot and maybe outfit piece])
```

## Respawn

```mermaid
flowchart TD
  fell[Boss beaten] --> wait[Down for 5 minutes]
  wait --> raised[Boss back at its spot]
  raised --> told[Players on the map told]
  told --> stays([Stays until beaten])
```

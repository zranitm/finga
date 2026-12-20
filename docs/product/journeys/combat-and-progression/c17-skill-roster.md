# C17. A fuller skill roster: journey

PRD: [C17. A fuller skill roster](../../prd/combat-and-progression/c17-skill-roster.md)

## Learning and using a skill

```mermaid
flowchart TD
  start([Player reaches a skill's level]) --> learn(Spend first point in skill window)
  learn --> keys(Drag skill onto a key)
  keys --> use(Press the key)
  use --> kind{What kind of skill?}
  kind -- Approach --> lock{Mob locked?}
  lock -- yes --> toMob[Moves to the mob, then swings]
  lock -- no --> facing[Moves the way player faces]
  kind -- Escape --> dodge[Leaps away, mobs' attacks pass through]
  kind -- Control --> status[Status lands on mobs]
  kind -- Buff --> buff[Buff on player, party within 8 m for War Cry]
  kind -- Damage --> hit[Hits the mobs in its shape]
  toMob --> wall{Blocked by wall or rock?}
  facing --> wall
  wall -- yes --> stopped[Stops short]
  wall -- no --> done([Skill ends, cooldown runs])
  stopped --> done
  dodge --> done
  buff --> done
  hit --> done
  status --> elite{Elite or boss?}
  elite -- yes, hard control --> shrug[Shrugs it off]
  elite -- no --> held[Mob held, mark shown]
  shrug --> done
  held --> done
```

## Interruptions

```mermaid
flowchart TD
  press(Press a skill key) --> ok{Enough energy and off cooldown?}
  ok -- yes --> runs([Skill runs])
  ok -- no --> refused([Nothing happens])
  press -. "stunned · frozen · asleep · silenced" .-> refused
```

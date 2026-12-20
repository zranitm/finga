# C12. Mobs fight back: journey

PRD: [C12. Mobs fight back](../../prd/combat-and-progression/c12-mobs-fight-back.md)

## A mob attacks

```mermaid
flowchart TD
  start([Player near a mob]) --> sees{Mob sees player?}
  sees -- no --> wander[Mob wanders its area]
  sees -- yes --> chase[Mob walks over]
  chase --> reach{Player in reach?}
  reach -- no --> chase
  reach -- yes --> engage[Short random wait, then wind-up]
  engage --> area[Red area fills on the ground]
  area --> out(Step out of the area)
  out --> stayed{Still in the area?}
  stayed -- no --> missed([Attack misses])
  stayed -- yes --> dodged{Evasion decides}
  dodged -- miss --> nothing([MISS, no damage])
  dodged -- hit --> guard{Hit guard active?}
  guard -- yes --> safe([No hit for 0.5 s])
  guard -- no --> hurt[Damage, knockback, blink]
  hurt --> after([Land and jump free])
```

## Hitting back and getting away

```mermaid
flowchart TD
  start([Player hits a mob]) --> armor{Super armor?}
  armor -- yes --> goes([Attack goes on])
  armor -- no --> flinch[Flinch and push, wind-up broken]
  flinch --> burst{3 hits within 1.5 s?}
  burst -- no --> normal([Mob fights on])
  burst -- yes --> down[Knocked down for 1 s]
  down --> up([Gets up unstoppable])
  start --> walk(Walk away or take a portal)
  walk --> gaveup{Mob gives up?}
  gaveup -- no --> follows([Mob keeps following])
  gaveup -- yes --> evade[Full HP, walks home, Evade]
  walk -. "mob never enters a portal" .-> out([Player is free])
  evade --> out
```

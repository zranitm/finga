# C1. Mobs: journey

PRD: [C1. Mobs](../../prd/combat-and-progression/c1-mobs.md)

## Meeting and fighting mobs

```mermaid
flowchart TD
  start([On a hunting map]) --> see[Mobs patrol at their spots]
  see --> kind{Normal, elite or boss?}
  kind -- normal --> meet(Approach a mob)
  kind -- elite --> elite[Bigger, slower, gold HP bar]
  kind -- field boss --> boss[Boss stands at its spot]
  elite --> meet
  boss --> meet
  meet --> hurt[Mob attacks, no touch damage]
  meet --> hit(Attack the mob)
  hit --> bar[HP bar shows 5 s after a hit]
  bar --> beaten{Mob beaten?}
  beaten -- no --> hit
  beaten -- yes --> gone[Mob gone, EXP and drops]
  gone --> back{Camp or boss?}
  back -- camp --> camp[Back after 24 to 45 s]
  back -- boss --> late[Back after 5 min]
  camp --> see
  late --> see
```

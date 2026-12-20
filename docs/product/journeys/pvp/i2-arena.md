# I2. Arena: 1v1 and 3v3: journey

PRD: [I2. Arena: 1v1 and 3v3](../../prd/pvp/i2-arena.md)

```mermaid
flowchart TD
  start([Match accepted]) --> prep[Own side, 10 s prep]
  prep --> build(Look over foes, change build)
  build --> count[3 s countdown, no one acts]
  count --> fight(Fight the round)
  fight --> mode{Which mode?}
  mode -- 1v1 --> duel{One fighter down?}
  mode -- 3v3 --> team{One team all down?}
  duel -- no, 60 s up --> time
  team -- no, 90 s up --> time
  duel -- yes --> won
  team -- yes --> won
  time{Larger share of HP left?} -- one side --> won[Round goes to that side]
  time -- even --> even[Round counts for neither]
  won --> twice{A side has two rounds?}
  even --> five{Five rounds played?}
  twice -- yes --> result[Result screen]
  twice -- no --> between[5 s between rounds, build can change]
  five -- yes --> result
  five -- no --> between
  between --> count
  result --> ret(Return, or wait 10 s)
  ret --> back([Back where queued from])
```

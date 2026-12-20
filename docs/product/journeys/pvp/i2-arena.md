# I2. Arena: 1v1 and 3v3: journey

PRD: [I2. Arena: 1v1 and 3v3](../../prd/pvp/i2-arena.md)

## Prep and arrival

```mermaid
flowchart TD
  start([Match accepted]) --> prep[Own side behind a wall, 10 s]
  prep --> build(Look over foes, change build)
  build --> came{All players arrived?}
  came -- yes --> count[3 s countdown, wall stays, no one acts]
  came -- some missing --> left([Missing ones count as left, see I1])
  came -- nobody came --> closed([Match closed, no result])
  count --> round([First round starts])
```

## Rounds and result

```mermaid
flowchart TD
  start([Round starts]) --> fight(Fight the round)
  fight --> side{A whole side down?}
  side -- one side --> won[Round goes to the other side]
  side -- both on one tick --> even[Round counts for neither]
  side -- no, time up --> time{Larger share of HP left?}
  time -- one side --> won
  time -- even --> even
  won --> over{Two wins, or five rounds?}
  even --> over
  over -- two wins --> result[Result card, 10 s]
  over -- five rounds, none with two --> cap{More round wins?}
  cap -- one side --> result
  cap -- level --> draw[A draw] --> result
  over -- neither --> between[5 s between, downed stay down]
  between --> build(Change build, worn at countdown)
  build --> reset[All reset, full HP, wall up]
  reset --> count[3 s countdown, no one acts]
  count --> fight
  result --> back([Taken back where queued from])
```

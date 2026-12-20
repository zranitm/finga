# I1. PvP matches: journey

PRD: [I1. PvP matches](../../prd/pvp/i1-pvp-matches.md)

## Queueing and fighting

```mermaid
flowchart TD
  start([Promoted player, anywhere]) --> open(Open Arena window)
  open --> pick(Pick a mode and queue)
  pick --> cls{Has a class?}
  cls -- no --> refused([Queue refused])
  cls -- yes --> party{Party queuing?}
  party -- yes, not leader or not all ready --> refused
  party -- no, or all ready --> queued[Queue tag shows time waited]
  queued --> play(Play on while waiting)
  play --> found{Match found?}
  found -- waited 15 s --> bots[Bots fill empty places]
  found -- players close in rating --> offer
  bots --> offer[Match found card, 10 s]
  offer --> alive{Alive and accepted?}
  alive -- declined or timed out --> left([Queue left])
  alive -- everyone accepted --> enter[Taken into the match]
  enter --> build(Change arena build)
  build --> fight(Fight with equal stats)
  fight --> over[Result screen]
  over --> back([Back where queued from])
```

## Leaving and interruptions

```mermaid
flowchart TD
  fight(Fight in match) --> leave(Press Leave match)
  leave --> sure{Confirms leaving?}
  sure -- no --> fight
  sure -- yes --> forfeit[Forfeit counts as loss]
  fight -. "log out" .-> forfeit
  fight -. "connection lost" .-> held[Place held, shown Reconnecting]
  held --> returned{Back within 20 s?}
  returned -- yes --> resume([Straight back in the match])
  returned -- no --> forfeit
  forfeit --> mode{Which mode?}
  mode -- 1v1 --> win[Opponent wins at once]
  mode -- 3v3 or 15v15 --> bot[A bot takes the place]
  win --> home([Back where queued from])
  bot --> home
```

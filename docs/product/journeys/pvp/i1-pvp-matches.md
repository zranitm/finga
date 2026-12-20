# I1. PvP matches: journey

PRD: [I1. PvP matches](../../prd/pvp/i1-pvp-matches.md)

## Queueing and the offer

```mermaid
flowchart TD
  start([Promoted player, anywhere]) --> open(Open Arena window)
  open --> pick(Pick a mode and queue)
  pick --> ok{Promoted, alive, not queued?}
  ok -- no --> refused([Queue refused])
  ok -- yes --> party{Queuing as a party?}
  party -- not leader, not ready, too big --> refused
  party -- alone, or whole party --> queued[Queue tag shows time waited]
  queued --> play(Play on while waiting)
  play --> found{Match found?}
  found -- players in range, or 15v15 filled --> offer
  found -- waited 15 s --> room{Room for the bots?}
  room -- no --> waiting[Tag shows waiting for room]
  waiting --> found
  room -- yes --> offer[Match found card, 10 s]
  offer --> answer{Everyone accepted in time?}
  answer -- declined or no answer --> out([Decliner or silent one leaves queue])
  answer -- declined or no answer --> again[Others wait on, wait kept]
  again --> found
  answer -- yes --> opens{Match opens?}
  opens -- no --> failed([Offer gone, all leave queue])
  opens -- yes --> enter([Taken into the match])
```

## In the match, leaving and interruptions

```mermaid
flowchart TD
  start([Match opens]) --> arrive{All players arrived?}
  arrive -- yes --> fight(Fight with equal stats)
  arrive -- a transfer failed --> left
  fight --> over[Result card, 10 s]
  over --> back([Taken back where queued from, 10 s after the result])
  over --> close(Close button closes the card, nothing else)
  fight --> leave(Press Leave match)
  leave --> sure{Confirms leaving?}
  sure -- no --> fight
  sure -- yes --> left[Leaver goes home, counts as loss]
  fight -. "log out" .-> left
  fight -. "connection lost" .-> held[Place held, shown Reconnecting]
  held --> returned{Back within 20 s?}
  returned -- yes --> resume([Straight back in the match])
  returned -- match ended first --> missed([Result counts, told at next login])
  returned -- no --> left
  left --> others{Another player on their side?}
  others -- no --> concede[Their side concedes at once]
  others -- yes --> bot[A bot takes the place]
  concede --> over
  bot --> go([Match goes on])
```

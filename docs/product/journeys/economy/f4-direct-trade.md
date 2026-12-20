# F4. Direct trade: journey

PRD: [F4. Direct trade](../../prd/economy/f4-direct-trade.md)

## Asking, offering and swapping

```mermaid
flowchart TD
  start([Two players within 10 m, out of combat]) --> open(Open Party, Nearby list)
  open --> ask(Click Trade)
  ask --> invite[Invite shown, 30 s]
  invite --> answer{Accepted in time?}
  answer -- no --> lapsed([Invite ends])
  answer -- yes --> window[Trade window opens for both]
  window --> offer(Each offers items and gold)
  offer --> valid{Offer valid and offerable?}
  valid -- no --> refused[Offer refused] --> offer
  valid -- yes --> lock(Both lock)
  lock --> confirm(Both confirm)
  confirm --> room{Room and gold on both sides?}
  room -- no --> window
  room -- yes --> swap[Items and gold swap, no fee]
  swap --> done([Both back in game])
```

## Changes and interruptions

```mermaid
flowchart TD
  offer(Offers made) --> locked(Both lock)
  offer -. "an offer changes" .-> unlock[Both sides unlock] --> locked
  locked --> within{Both still within 10 m?}
  within -- yes --> go([Trade goes on])
  within -- no --> ended([Trade ends, nothing swapped])
  locked -. "cancel · combat · death · leave · channel change · disconnect" .-> ended
```

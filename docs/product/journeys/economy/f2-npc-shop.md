# F2. NPC shop: journey

PRD: [F2. NPC shop](../../prd/economy/f2-npc-shop.md)

## Buying and selling

```mermaid
flowchart TD
  start([Near a shopkeeper in town]) --> talk(Press the talk key)
  talk --> dialog[NPC window opens]
  dialog --> shop(Click Shop)
  shop --> window[Shop window: Buy, Sell, Buy back]
  window --> tab{Which tab?}
  tab -- Buy --> pick(Pick item and quantity)
  pick --> buyok{Enough gold and room?}
  buyok -- no --> refused[Refused, nothing changes]
  buyok -- yes --> bought[Item added, gold falls]
  tab -- Sell --> sell(Pick items to sell)
  sell --> worn{Item worn?}
  worn -- yes --> refused
  worn -- no --> sold[Gold rises, item to buy-back list]
  bought --> window
  sold --> window
  refused --> window
```

## Buying back, and interruptions

```mermaid
flowchart TD
  window[Shop window] --> back(Open Buy back tab)
  back --> list[Last 10 sales listed]
  list --> again(Click Buy back)
  again --> ok{Enough gold and room?}
  ok -- no --> refused[Refused, nothing changes]
  ok -- yes --> returned[Item returns as it was, gold falls]
  returned --> window
  refused --> window
  list -. "logout clears the list" .-> empty[List starts empty]
  window -. "close · walk out of reach · die · change map" .-> closed([Shop window closes])
```

# F3. Marketplace: journey

PRD: [F3. Marketplace](../../prd/economy/f3-marketplace.md)

## Listing and buying

```mermaid
flowchart TD
  start([Near a broker in a main town]) --> talk(Press the talk key)
  talk --> dialog[NPC window opens]
  dialog --> open(Click Marketplace)
  open --> window[Market window opens]
  window --> tab{Which tab?}
  tab -- Browse --> search(Filter, sort, search)
  search --> buy(Click Buy on a listing)
  buy --> gone{Listing still open?}
  gone -- no --> refused[Refused, nothing changes]
  gone -- yes --> funds{Enough gold and room?}
  funds -- no --> refused
  funds -- yes --> bought[Item bought, seller gets price less 5%]
  tab -- Sell --> choose(Choose item, count, price)
  choose --> cap{Under 20 listings?}
  cap -- no --> refused
  cap -- yes --> listed[Item leaves bag, open 7 days]
```

## My listings, collecting and interruptions

```mermaid
flowchart TD
  window[Market window] --> mine(Open My listings)
  mine --> state{Listing sold?}
  state -- yes --> sold[Sold row, gold already credited]
  state -- no --> takeback(Click Take back)
  takeback --> room{Room in the bag?}
  room -- yes --> bag[Item back in the bag]
  room -- no --> collect[Item waits at Collect]
  mine -. "7 days pass" .-> collect
  window --> col(Open Collect)
  collect --> col
  col --> take(Click Collect)
  take --> placed[Items placed where they fit, the rest stay]
  sold -. "seller online" .-> toast[Toast with price and fee]
  window -. "close · walk out of reach · die · change map" .-> closed([Market window closes])
```

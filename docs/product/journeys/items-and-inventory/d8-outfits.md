# D8. Outfits and wardrobe: journey

PRD: [D8. Outfits and wardrobe](../../prd/items-and-inventory/d8-outfits.md)

## Trying on and wearing

```mermaid
flowchart TD
  start([In the world]) --> open(Press O)
  open --> ward[Wardrobe lists every piece by slot]
  ward --> pick(Pick a piece)
  pick --> tried[Character shown wearing it]
  tried --> have{Piece collected?}
  have -- no --> stays[Uncollected picks stay as worn]
  have -- yes --> wear(Press Wear)
  stays --> wear
  wear --> state{Alive and out of combat?}
  state -- no --> refused[Change refused]
  state -- yes --> worn[Look set, everyone sees it]
  worn --> done([Look kept for this character])
  tried --> reset(Press Reset)
  reset --> ward
```

## Outfit items and promotion

```mermaid
flowchart TD
  start([Outfit item in Etc tab]) --> select(Select the item)
  select --> actions[Preview and Add to wardrobe]
  actions --> added{Piece already collected?}
  added -- yes --> kept([Stays an item, to trade])
  added -- no --> ask[Asks first, no trading after]
  ask --> confirm{Confirmed?}
  confirm -- no --> back([Item kept])
  confirm -- yes --> into[Item gone, piece in wardrobe]
  into --> notice([New piece notice])
  select -. "promotion to a class that cannot use a weapon look" .-> own([Weapon look back to class own])
```

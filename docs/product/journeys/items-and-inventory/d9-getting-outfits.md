# D9. Getting outfits: journey

PRD: [D9. Getting outfits](../../prd/items-and-inventory/d9-getting-outfits.md)

```mermaid
flowchart TD
  start([Play the game]) --> source{Which source?}
  source -- field boss --> boss(Beat a field boss)
  boss --> roll{Own rare roll won?}
  roll -- no --> nothing([No piece])
  roll -- yes --> item[Piece drops as an item]
  item --> etc([Item in Etc tab, tradeable])
  source -- PvP rank --> rank(Reach a new rank)
  rank --> first{First time on the account?}
  first -- no --> nothing
  first -- yes --> direct[Piece goes to the wardrobe]
  source -- quest --> quest(Hand in a quest)
  quest --> direct
  source -- feat --> feat(Do a deed)
  feat --> once{First time on the account?}
  once -- no --> nothing
  once -- yes --> direct
  direct --> notice[New in your wardrobe notice]
  notice --> done([Piece collected, not tradeable])
```

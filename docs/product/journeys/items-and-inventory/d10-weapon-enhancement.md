# D10. Weapon enhancement: journey

PRD: [D10. Weapon enhancement](../../prd/items-and-inventory/d10-weapon-enhancement.md)

```mermaid
flowchart TD
  start([In a region main town]) --> talk(Talk to the blacksmith)
  talk --> forge[Forge shows next level, odds, cost, attack]
  forge --> choose(Choose a weapon)
  choose --> max{Already at +15?}
  max -- yes --> top([Highest level, no try])
  max -- no --> afford{Enough gold and materials?}
  afford -- no --> short([Enhance disabled])
  afford -- yes --> risk{Try can break, from +11?}
  risk -- no --> try(Press Enhance)
  risk -- yes --> warn[Warning names weapon and chance]
  warn --> go{Try anyway?}
  go -- no --> forge
  go -- yes --> try
  try --> roll{Try succeeds?}
  roll -- yes --> up[Weapon one level higher, glow may change]
  roll -- no --> fail{Break roll from +11 hit?}
  fail -- no --> kept[Gold and materials spent, level kept]
  fail -- yes --> broken[Weapon broken for good]
  up --> forge
  kept --> forge
  broken --> gone([Weapon gone])
  forge -. "map change" .-> closed([Forge closes])
```

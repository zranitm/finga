# F1. Currency wallet: journey

PRD: [F1. Currency wallet](../../prd/economy/f1-currency-wallet.md)

```mermaid
flowchart TD
  start([Player in game, any map]) --> look(Look under the minimap)
  look --> shown[Balance shown, and in inventory footer]
  shown --> pvp{In a PvP match?}
  pvp -- yes --> none([No gold earned or spent])
  pvp -- no --> act{Earn or spend?}
  act -- earn --> source{Where from?}
  source -- mob kill --> party{In a party?}
  party -- no --> rises[Balance rises, combat line]
  party -- yes --> split[Drop split evenly among the living on the map] --> rises
  source -- boss box or quest --> rises
  source -- shop sale or listing sold --> rises
  act -- spend --> enough{Enough gold?}
  enough -- yes --> falls[Balance falls, combat line]
  enough -- no --> refused[Refused, balance unchanged]
  rises --> back([Back to play])
  falls --> back
  refused --> back
```

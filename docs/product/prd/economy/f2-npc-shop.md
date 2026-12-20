# F2. NPC shop

- **Feature:** F2. NPC shop
- **Group:** F. Economy
- **Priority:** P1
- **Status:** Agreed

**Story:** As a player, I buy potions and basic gear from a shopkeeper in town, and sell what I don't need.

## Use cases

- **Open a shop.** A shopkeeper stands at the market stall in every town. Talking to them opens their shop.
- **Buy potions.** Red everywhere, Orange from the desert, White in the snow region.
- **Buy basic gear.** Weapons and armour for the shopkeeper's region's levels.
- **Sell.** Anything from the inventory, at a quarter of its price.
- **Buy back.** The last 10 things sold can be bought back at what they sold for.

## Edge cases

- **What a shop doesn't sell:** never jewellery, and nothing over 4★.
- **Shop gear is plain:** every stat at the bottom of its range, so a dropped copy is never worse.
- **What a shop doesn't buy:** what's worn.
- **Prices are fixed.** A shop always buys for less than it sells, so it can't be used to make gold.
- **A purchase or sale happens fully or not at all:** gold and items change together, and only with room and enough gold.
- **Buy back lasts until logging out.**

## Rules

[Systems → Economy](../systems/economy.md)

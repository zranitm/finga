# D10. Weapon enhancement

- **Feature:** D10. Weapon enhancement
- **Group:** D. Items and inventory
- **Priority:** P1
- **Status:** Agreed

**Story:** As a player, I take my weapon to a blacksmith and push it up from +1 to +15 for gold and materials. Each level makes it stronger and makes it glow brighter, and from +11 every try risks breaking it.

## Use cases

- **Visit a blacksmith.** A blacksmith stands in each region's main town. Talking to them opens the forge.
- **Read the forge.** The forge shows the weapon's next level, the chance of success, the chance of breaking, the cost against what the player has, and the attack before and after.
- **Enhance from +1 to +15.** Each level adds to the weapon's attack: +15% by +5, +35% by +10, +65% by +15. Success falls from 100% at +1 to 10% at +15.
- **Pay for a try:**
  - gold, more for higher weapons and levels;
  - whetstones of the weapon's grade (Rough, Fine or Starsteel, by region);
  - from +11, a Spirit Essence.
- **Find the materials.** Whetstones drop from monsters in their region and from field bosses' boxes, and essences from field bosses' boxes and, rarely, elites. The marketplace sells them.
- **Keep the level.** The level stays with the weapon: "+7 Iron Sword", in trades and on the marketplace, where it can be searched for.
- **Watch the glow grow:**
  - +5 white;
  - +8 blue, with a blue swing trail;
  - +11 purple, with sparks;
  - +14 orange, with embers;
  - +15 gold.

  It shows on any weapon look from the wardrobe, and other players see it.
- **Try it on a test account.** The test accounts have +15 weapons, a spare weapon, gold and materials to try the forge.

## Edge cases

- **A failed try up to +10** costs the gold and materials only, and the weapon keeps its level.
- **A failed try from +11** can break the weapon for good: 5% of failures at +11, rising to 25% at +15.
- **Warning before a risky try.** Before any try that can break, a warning names the weapon and the chance. It can be turned off until the player leaves the world.
- **Shops don't sell the materials.**
- **PvP matches:** stats are equal, so enhancement only shows.

## Not in this feature

- Enhancing armour or jewellery.
- An item that protects a weapon from breaking.

## Rules

[Systems → Items](../systems/items.md); [Systems → Economy](../systems/economy.md).

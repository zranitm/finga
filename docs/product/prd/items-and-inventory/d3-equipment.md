# D3. Equipment

- **Feature:** D3. Equipment
- **Group:** D. Items and inventory
- **Priority:** P1
- **Status:** Draft

**Story:** As a player, I can equip weapons, armor, and accessories to get stronger.

## Use cases

- **Wear gear.** A character has ten equipment slots: a weapon, five armor slots, and four accessory slots ([Systems → Items](../systems/items.md)).
- **Equip.** Equip an item from the inventory with a double-click, or by dragging it onto its slot in the character window (D6).
- **Swap.** Equipping into a filled slot swaps the two: the worn item goes back to the inventory, into the slot the new one left.
- **Unequip.** Unequip with a double-click on the worn item, or by dragging it back to the inventory.
- **Stats follow.** Stats change right away, in combat and in the character window. Every player sees the same results in combat.
- **Gear stays.** What a character wears is unchanged after a map change, a death, a disconnect, or logging out and back in.

## Edge cases

- **An item goes only into the slot its type names.** A ring fits either ring slot.
- **Unequip with a full Equip tab:** nothing moves and the player is told why.
- **An item above the character's level, for another class, or needing more of a stat than the character has, can't be equipped.** Nothing moves and the player is told why.
- **A reset (C6)** that leaves the character below a worn item's stat requirement leaves the item worn but adds none of its stats until the requirement is met again (proposal).
- **A worn item is never duplicated or lost,** even if the game disconnects in the middle of a swap (D5).
- **A dead character can't change equipment** (proposal).
- **When unequipping lowers max HP below the current value,** the current value drops to the new maximum (proposal).

## Not in this feature

- Equipment changing how the character looks: gear never shows. Outfits are the look (D8), and other players see those.

## Rules

[Systems → Items](../systems/items.md)

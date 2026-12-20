# D4. Consumables

- **Feature:** D4. Consumables
- **Group:** D. Items and inventory
- **Priority:** P1
- **Status:** Draft

**Story:** As a player, I can use potions to restore HP.

## Use cases

- **Potions.** A potion is a Use-tab item that restores HP. There are no MP potions, since skills cost energy (C14). Using one restores up to its amount, never past the maximum, and removes one from the stack.
- **Drink with a key.** A key drinks a potion (1 by default, and rebindable). It picks the smallest potion carried that fills what is missing, or the largest when none does.
- **Drink from the inventory.** Double-click a potion, or select it and press Use.
- **No cooldown.** The key drinks again once the last potion it drank has applied.
- **Potions work in towns.**
- **Feedback.** The HP bar moves, the amount restored rises over the drinker in green, and the Combat tab says "Drank a Red Potion."

## Edge cases

- **HP already full:** a potion is refused. The player is told why, and nothing is used.
- **No potion:** the player is told so.
- **A dead character can't drink.**
- **A character who dies while the potion is being used** loses it and is not healed.
- **One press uses one potion and heals once,** even if the game disconnects and the request is sent again (D5).

## Not in this feature

- Buffs and other effects over time.
- Assigning potions to other keys (remappable keys, P2).

# D2. Inventory

- **Feature:** D2. Inventory
- **Group:** D. Items and inventory
- **Priority:** P0
- **Status:** Draft

**Story:** As a player, I keep my items in an inventory that stays with my character.

## Use cases

- **Browse by tab.** Tabs by item type (Equipment, Use, Etc).
- **Stack.** Use and Etc items stack.
- **Discard.** Items can be discarded, one at a time or several at once.
- **Select several.** In select mode the player ticks items in the open tab, or all of them with Select all, which reads Clear once every item is ticked, and one confirm discards them all.
- **Keep it.** The inventory is unchanged after logging out and back in.

## Edge cases

- **Each tab has a fixed number of slots.**
- **The discard confirm** gives the count and names any item of four stars or more (the user's call of 2026-11-12).

## Rules

[Systems → Items](../systems/items.md)

# D6. Character window

- **Feature:** D6. Character window
- **Group:** D. Items and inventory
- **Priority:** P1
- **Status:** Draft

**Story:** As a player, I can open a window that shows my character's stats and everything they wear.

## Use cases

- **Open and close.** The C key, by default (B6), opens and closes the window; so does its close button.
- **See who I am.** It shows the character's name, class, level, EXP toward the next level, and current and maximum HP.
- **Read the stats.** It shows the five primary stats and the thirteen derived stats ([Progression](../systems/progression.md)), grouped as offense, defense, and speed. Move speed is marked as applying in combat maps only.
- **Spend stat points.** While stat points are unspent, it shows them, with a **+** beside each primary stat (C6).
- **See what gear adds.** Each stat shows its total and, beside it, the part that comes from equipment and skills, for example "STR 25 (+4)".
- **See what I wear.** It shows all ten equipment slots, arranged around a figure of the character (proposal). A worn item shows its icon framed in its star colour; an empty slot shows the slot's name.
- **Inspect a worn item.** Hovering a worn item shows its details (D7).
- **Change equipment.** Equipment changes from this window as D3 describes.
- **Move items between windows.** The window can be open at the same time as the inventory, and items can be dragged between the two.

## Edge cases

- **Numbers stay current.** Every number updates right away, and also on a level-up, damage, or healing while the window is open.
- **Window and fight agree.** The numbers are the ones combat uses: the window and the fight never disagree.

## Not in this feature

- Looking at another player's character.

## Rules

[Systems → Progression](../systems/progression.md) and [Systems → Items](../systems/items.md)

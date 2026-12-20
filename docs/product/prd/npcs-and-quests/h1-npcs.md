# H1. NPCs

- **Feature:** H1. NPCs
- **Group:** H. NPCs and quests
- **Priority:** P1
- **Status:** Draft

**Story:** As a player, I can talk to NPCs placed around the world, for promotions, quests, and later shops.

## Use cases

- **Find an NPC.** NPCs stand at set places in towns and hunting maps, the same for everyone.
- **Talk.** Standing within reach, about 1.9 metres, and pressing Talk (Z by default, and rebindable) opens the NPC's dialog with what it offers.
- **See what an NPC has for me.** A marker above an NPC shows when it has something for this player: a quest to give, a quest to hand in, or a promotion ready (proposal). A quest to give shows "!", one to hand in "?", and one in progress "…".

## Edge cases

- **NPCs can't be attacked** and don't block anyone.
- **Nobody in reach.** Talk does nothing when no NPC is in reach.
- **The dialog closes** when the player walks out of reach, dies, or changes maps.

## Rules

[Systems → NPCs and quests](../systems/npcs-and-quests.md)

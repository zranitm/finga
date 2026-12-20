# H2. Task quests

- **Feature:** H2. Task quests
- **Group:** H. NPCs and quests
- **Priority:** P1
- **Status:** Draft

**Story:** As a player, I take tasks from NPCs, complete them while hunting, and hand them in for rewards.

## Use cases

- **Accept.** Take a quest at its NPC when its conditions are met. The NPC shows what the quest asks and what it gives.
- **Use the quest log.** The quest log (J) lists active quests with each objective's progress, and lets the player abandon one.
- **Make progress.**
  - It counts as it happens.
  - The combat channel shows each step.
  - Kills count for everyone who gets EXP from them.
- **Hand in.**
  - At the named NPC, once every objective is done.
  - Items the quest collects are taken, and the rewards arrive at once: EXP, items, gold, and outfit pieces.
  - A quest can give an outfit piece, which goes straight into the wardrobe (D9).
- **Repeat.** A repeatable quest can be taken again once finished.

## Edge cases

- **Progress is kept** across map changes, deaths, and logouts.
- **A reward item that doesn't fit** refuses the hand-in, with nothing taken.
- **A one-time quest can't be taken again** once finished.
- **At most 20 quests are active at once** (`max_active` in `server/data/quests.yaml`).
- **Finished quests are kept,** since promotions and later quests can require them.

## Not in this feature

- Story, dialogue trees, or cutscenes.
- Daily quests (later).

## Rules

[Systems → NPCs and quests](../systems/npcs-and-quests.md)

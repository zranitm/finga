# C1. Mobs

- **Feature:** C1. Mobs
- **Group:** C. Combat and progression
- **Priority:** P0
- **Status:** Draft

**Story:** As a player, I fight mobs that appear, move around, and attack me.

## Use cases

- **Meet mobs.** Mobs appear at set spots up to a maximum per map and patrol.
- **Be hurt by their attacks.** Mobs hurt players with their attacks (C12).
- **See the same mobs as everyone.** Every player on the map sees the same mobs in the same places.
- **Fight an elite.** An elite is bigger and slower than its map's normal mob, takes about 2.5 times the hits, and gives more EXP and better drops. Its HP bar has a gold frame.
- **See a mob's HP.** A mob's HP bar shows over its head while it's locked, or for 5 seconds after it last lost HP (B10).
- **Fight a field boss.** Each hunting map also has a field boss, standing at its spot (C10).

## Edge cases

- **Mobs are solid.** Players can't walk through them.
- **No touch damage.** Mobs hurt players with their attacks, not by touch.
- **Defeated mobs come back** 24 to 45 seconds after they're beaten, depending on the camp. That leaves time to take a pouch before the camp refills (D1).
- **A defeated field boss is back** 5 minutes after it's beaten (C10).

## Rules

[Systems → Combat](../systems/combat.md)

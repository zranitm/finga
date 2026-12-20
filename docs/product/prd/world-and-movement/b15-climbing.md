# B15. Climbing

- **Feature:** B15. Climbing
- **Group:** B. World and movement
- **Priority:** P1
- **Status:** Agreed

**Story:** As a player out of combat, I climb whatever stands in the world: cliffs, rocks, pillars, walls and houses. From the top I look out, jump off, and glide.

## Use cases

- **Grab.** Out of combat, walking into something climbable and pushing for a moment grabs it.
- **Climb whatever is climbable:** cliff faces, boulders and rocks, pillars, walls, giant mushrooms, the market stall and houses.
- **Move on the wall.** Pushing into it climbs up, pulling away climbs down, and the other directions move along it, round a rock or a corner. Climbing goes at 2 m a second; a house or a terrace takes 6 or 7 seconds.
- **Reach the top.** The player pulls up onto it. On a house, that's the roof's ridge, and they stand on the roof where it really is.
- **Jump off.** Jump pushes off the wall. Out of combat, the player can then fly (B14).
- **Keys:** no grip meter, and no new keys.

## Edge cases

- **Brushing past doesn't grab.**
- **Only what's too tall to jump onto:** a low rock is still jumped onto.
- **Not climbable:**
  - trees, since their tops are inside the leaves;
  - torches;
  - the mountains round a region, which are the world's edge;
  - river banks and other steep ground.
- **Letting go:** being hit, held by a status, or pressing attack or a skill lets go, and the player falls.
- **Where:** out of combat only (the combat window is 5 seconds), not in PvP matches, and not in caves or underwater (B13).
- **Monsters give up** on a player they can't reach (C12): after 3 seconds, a monster turns to someone it can reach, or walks home at full HP, taking no damage until it's back. A blow on it then shows "Evade". So climbing a rock to hit monsters below gains nothing.

## Not in this feature

- Climbing trees.
- Monsters climbing or leaping after players.
- Climbing in combat.

## Rules

B14 for flight; C12 for how monsters choose and chase their targets.

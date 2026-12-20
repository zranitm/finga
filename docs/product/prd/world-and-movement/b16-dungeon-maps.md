# B16. Dungeon maps

- **Feature:** B16. Dungeon maps
- **Group:** B. World and movement
- **Priority:** P1
- **Status:** Agreed

**Story:** As a player, I enter a dungeon with no map. It fills in round me as I explore, and next time I come back, it remembers everything I've found.

## Use cases

- **Enter a dungeon:** the caves and places below the regions (B13), and private party dungeons (C7) when they come.
- **Start dark.** On a first visit the map window and the minimap are dark but for the spot round the entrance. The 3D view is as always.
- **Uncover by walking.** Walking uncovers about 16 metres round the player, spreading over open ground. The dark's edge is soft.
- **See what's found.** Camps, the boss's area, gates and waypoints show once their spot is uncovered. The player's own dot and their party's always show.
- **Come back.** Leaving, dying, logging out or teleporting keeps the map. The next visit adds only new ground.
- **See the progress.** The map window shows how much is explored, as a percentage of the ground a player can reach. At 100% for the first time, a notice says the place is fully explored.
- **Test accounts** start with empty dungeon maps.

## Edge cases

- **Never through rock:** a tunnel behind a wall stays hidden until it's found.
- **The big regions keep their full maps.**
- **Each character explores for themselves,** in a party too. The map is kept for good, per character.

## Not in this feature

- A reward for exploring a place fully.
- Sharing a map within a party.
- A dark map over the big regions.

## Rules

B8 for the map views; B13 for places below.

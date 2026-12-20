# B1. Maps

- **Feature:** B1. Maps
- **Group:** B. World and movement
- **Priority:** P0
- **Status:** Draft

**Story:** As a player, I explore 3D maps of open ground and hills, with rocks, trees, walls, and houses to walk round or jump onto.

Large regions replace maps one at a time ([B10. Large regions](./b10-large-regions.md)). Every rule here holds for a region: reachability runs from its start to every area, waypoint, NPC, camp and gate, and walking into an area shows its name and level range.

## Use cases

- **Explore the map.** Maps contain ground and hills, solids such as rocks, trees, walls, and houses, portals, and spots where mobs appear.
- **Walk and jump anywhere that matters.** From wherever a player arrives on a map, they can walk and jump to every portal, every NPC, and every spot where mobs appear.
- **See where you are.** Entering a map shows its name and, on a hunting map, its mobs' level range.

## Edge cases

- **Maps behave the same for every player.**
- **Nowhere traps a player.**
- **Every move speed works.** Moving faster lowers a jump slightly, so anything a player has to jump onto is low enough for the fastest character.

## Rules

[Systems → World](../systems/world.md)

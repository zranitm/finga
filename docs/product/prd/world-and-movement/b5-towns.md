# B5. Towns

- **Feature:** B5. Towns
- **Group:** B. World and movement
- **Priority:** P0
- **Status:** Draft

**Story:** As a player, I can rest in towns where no mobs attack, respawn there, and reach the marketplace.

In a large region ([B10. Large regions](./b10-large-regions.md)) towns are areas inside it: no mob attacks and no one fights there, and a mob chasing a player gives up at the edge. A character who dies gets back up beside the nearest waypoint in the region, found or not ([B11](./b11-sprint-and-waypoints.md)).

## Use cases

- **Rest in town.** No mobs appear in towns.
- **Practise combos.** Skills and attacks can be used in town, but land on no one.
- **Respawn.** Characters who die respawn beside the nearest waypoint, found or not (each town holds one), or at the map's spawn if it has none.
- **Reach the marketplace.** The marketplace is reachable from towns, once F3 exists.

## Edge cases

- **No combat in towns.** Nothing lands on anyone there.

## Rules

[Systems → World](../systems/world.md); [Systems → Combat](../systems/combat.md)

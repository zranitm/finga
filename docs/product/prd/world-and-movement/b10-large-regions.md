# B10. Large regions

- **Feature:** B10. Large regions
- **Group:** B. World and movement
- **Priority:** P0
- **Status:** Agreed

**Story:** As a player, I explore a few big, open regions, as in Blade & Soul, instead of many small maps. I walk from a town across meadows and hills to a camp on a ridge I could see from far off, meeting other players on the way, with no loading until I cross into the next region.

## Use cases

- **Explore three regions,** each about 1 km across: a green region for levels 1–12, a desert for 12–22, and snow mountains for 22–30, in areas of 22–24, 25–27 and 28–30, with the endgame Fallen Keep at 31–33 (World).
- **Cross a region seamlessly.** A region is one place. Walking, sprinting (B11) and fighting cross it with no loading screen.
- **See area names.** Each region is divided into about five named areas, each with its mob levels and its field boss. Walking into an area shows its name and, outside towns, its level range, as entering a map does today.
- **Use the towns.** A region has a main town and smaller ones along its roads.
- **Hunt in camps.** Mobs live in camps across each area: a few of one kind, or a normal mob with its elite. They come back after they're beaten, as today.
- **Fight a field boss** (C10). Each belongs to an area and stands at its spot there. The area's players hear of it, see its bar and share its rewards.
- **Get around.**
  - Roads link towns and areas. Rivers have bridges and fords, and mountains are crossed by passes.
  - Waypoints along the way are found by walking past them (B11).
  - Sprint, out of combat, covers the distances (B11).
- **Take a gate** in a pass to the next region.
- **See the world.**
  - The land, far off: mountains, ridges and the shapes of distant woods.
  - Other players, mobs and drops within about 100 m.
  - The camera zooms out for the view (B12).
- **Join a crowd.**
  - Each region runs in channels of up to 150 players (B4).
  - A player joins the least busy channel, with their party if there's room.
  - Names show over the 40 nearest other players, and over party members and the locked enemy wherever they stand. A mob's HP bar shows while it's locked or for 5 seconds after it last lost HP. The same holds on every map.
- **Chat in the region.** The General tab reaches everyone in the same region and channel (E1).
- **Start on a retired map** at the green region's main town.

## Edge cases

- **Loads happen only** at a gate to another region, a teleport to another region, going underground or underwater (B13), or dying in a region not yet built.
- **Towns are safe:** inside a town no mob attacks and no one fights. A mob chasing a player gives up at the town's edge.
- **Field bosses come back** 5 minutes after they're beaten.
- **Region edges:** mountains and cliffs ring each region.
- **A full region opens another channel.** A spare one with no one in it closes.
- **Dying** brings the player back beside the nearest waypoint in the region, with the usual death penalty (C3).
- **Fairness:** the server decides every move, hit, count and channel, as today.

## How it is built

- **Regions are generated** from a plan that names their areas, mountains, rivers, roads, towns and camps (World). Towns, ruins and landmarks are placed by hand on top.
- **Rollout:**
  - The green region comes first and replaces Town, Forest and Cave.
  - The desert comes next and replaces the mushroom woods and the desert maps, through a gate at the green region's north edge.
  - The snow maps and the keep stay, behind a pass at the desert's edge, until the snow region replaces them.

## Not in this feature

- Mounts, gliding and swimming. Deep water can't be entered. Underwater places are reached through a dive spot (B13).
- Dungeons and instanced areas.
- Weather and day and night.
- One seamless world with no loads between regions.

## Rules

[Systems → World](../systems/world.md); B11 for sprint and waypoints; B12 for the camera.

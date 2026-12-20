# B13. Underground and underwater

- **Feature:** B13. Underground and underwater
- **Group:** B. World and movement
- **Priority:** P1
- **Status:** Agreed

**Story:** As a player, I go down into a cave lit only by torches, or dive to a shrine sunk under the lake, and hunt there. These places look and feel unlike the land above, but fights work the same way.

## Use cases

- **Visit the places below.** Two to start, both in the green region (B10):
  - **The cave,** under the northern cliffs. It holds today's Cave's bats, boars and Vampire Bat, and the Thief's trainer, at the top of the region's levels.
  - **The sunken shrine,** under the region's lake, with new sea mobs and a sea boss.
  - **The desert has two,** both underground: a fungus cave under its mushroom gorge, with the old Spore Hollow's moths, rats and Moth Empress, and a temple buried under its mesa, with the old Sunken Ruins' rats, wisps and Crypt Warden.
- **Hunt there with everyone.**
  - Each is one of its region's hunting areas, with its own levels, camps, field boss (C10), quests and pouches (D1).
  - Everyone in the channel shares it, as they share the land.
- **Go in.**
  - The cave's mouth is an opening in the cliffs. The dive spot is a marked stone on the lake shore.
  - The talk key in its ring goes in, as at a gate, after a short load.
- **Come out.** Inside, the way back is beside the arrival: the cave mouth's daylight, or a column of rising bubbles. It returns the player to the spot outside.
- **Use the waypoint inside.** Each has a waypoint inside, by its entrance, found and teleported to like any other (B11).
- **Underground:**
  - The only light comes from torches, mounted on the walls along every tunnel and standing round the camps and the boss.
  - Their flames flicker, and the light pools round them.
- **Underwater:**
  - Players walk on the sea floor and breathe freely. There's no air bar.
  - Moving and fighting work as on land: speed, sprint, jumps, skills and reach.
  - It looks underwater:
    - blue-green light and fog;
    - light rippling on the ground and rays from above;
    - kelp swaying, coral and shells;
    - bubbles rising, and fish swimming by.
- **Fight sea mobs.**
  - Four new fish, each using an attack mobs already have, and a boss, all picked from previews:
    - a piranha that bites, and a goblin shark, the bigger one, whose bite reaches further;
    - a lionfish that stings from afar with poison;
    - a swordfish that charges;
    - the anglerfish, the boss, which slams and spits.
  - They swim above the floor as bats fly.
- **Play by the same rules.** Combat, statuses, the lock, pouches and the death penalty all work as on the land.
- **See the map views** (B8):
  - While a player is inside, the minimap and the map window show the cave or the shrine.
  - The region's map marks the cave mouth and the dive spot, with their names and levels.
  - A party member inside shows at its entrance on the region's map. A member outside shows at the way back on the map inside.
- **Read notices and chat.**
  - The boss's notices go to the players inside (C10).
  - The General tab reaches the players in the same place and channel (E1). Each place has its own.

## Edge cases

- **The snow mountains have none:** all four of their areas are on the mountain.
- **Not a private copy.** Party dungeons stay C7.
- **Coming back** a player arrives in the channel with the same number as the one they left, so the players they saw go in are there. If that channel is full, they go to the least full one.
- **Dying inside** brings the player back at the waypoint inside.
- **Underground** between torches it's dim, never black, so mobs, players and warnings always show. There's no sky: above the walls there's only darkness.

## Design

- **Designed with the region:** their layouts, levels and names are designed with the green region's layout, from previews (B10).

## Not in this feature

- Swimming, or entering deep water from the land. Deep water still blocks (B10).
- An air bar, drowning, or swimming up and down.
- Darkness that hides mobs, or a light the player carries.
- Underground or underwater places in the snow mountains. An ice cave with new monsters could come later, under the glacier.
- Private copies for a party (C7).

## Rules

[Systems → World](../systems/world.md); B10 for regions; B11 for waypoints.

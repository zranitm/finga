# B14. Flight

- **Feature:** B14. Flight
- **Group:** B. World and movement
- **Priority:** P1
- **Status:** Agreed

**Story:** As a player out of combat, I take to the air by jumping again and again, or by jumping off a high place. I glide slowly down to where I want to go, and plunge onto the mobs below to start a fight.

## Use cases

- **Take off.**
  - Jump, then press jump again in the air. Each press is a wingbeat that lifts the player about 1.2 m, and the first one spreads their wings.
  - There are three beats from leaving the ground to landing. Beats pressed at the top of each rise take the player about 5.5 m up from flat ground. Pressing as fast as possible flies too, a little lower.
  - Jumping off a high place, with 4 m or more of drop below, spreads the wings by themselves.
  - A player who walks off a drop falls, and can press jump in the air to spread them.
- **Glide.** The player sinks slowly, 2 m a second, and moves at sprint speed, steered by the move keys. With no key held, they sink straight down.
- **Plunge.**
  - The attack key in flight folds the wings and dives straight down, fast.
  - Landing, it strikes every mob within 3 m for twice a basic attack, and the fight starts.
  - With nothing below, it's just the quick way down.
- **Show the wings.**
  - Every flier has faint spirit wings, shown only while flying.
  - A player wearing wings from the wardrobe (D8) spreads those instead.
  - The body leans into the way it glides.
  - Other players see all of it.
- **Keys:** none new. Jump flies, and attack plunges (B6).

## Edge cases

- **Every flight comes back down.** Nothing climbs after the third beat. From flat ground a flight lasts about 4 seconds; off a 12 m terrace about 6.
- **Fliers land on whatever they come down on,** rocks and roofs included. Flight never crosses the mountains at a region's edge, or a lake or a river.
- **Monsters give up** on a flier they can't reach (C12, B15).
- **The flight ends,** and the player falls the rest of the way, when they land, are hit or hit something, use a skill, or a status holds them.
- **Where:** out of combat only (the combat window is 5 seconds), as with sprint (B11). Not in PvP matches, and not in caves or underwater (B13).

## Not in this feature

- Staying still in the air: planned next.
- Flying in combat, or attacking from the air but by the plunge.
- A key to fold the wings, a stamina bar, mounts.

## Rules

B11 for the combat clock that also stops sprinting; B10 and B13 for regions and places below.

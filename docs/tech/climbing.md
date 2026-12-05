# Climbing

> **Status: approved · 2026-12-03.** The design for [B15. Climbing](../product/features/world-and-movement/b15-climbing.md): out of combat, a player climbs cliffs, rocks, pillars, walls and houses, and monsters give up on a player they can't reach. It changes the sim of [3D world](./3d-world.md) section 5, the chase of [Mobs fight back](./mobs-fight-back.md), and the map rules of [Flight](./flight.md) section 3, which it was designed with.

## 1. What was picked

- **The user's words** (2026-12-03): "next we'll need to add climbing also, that would exploit the advantages of 3D games".
- **Offered:** cliff faces only; cliffs plus tall rocks, pillars, walls and houses; or only marked spots such as vines. **The user picked** "b. climb anything style", then said "sounds OK" to the details below.
- **What it takes:**
  - Every top a player can climb to is a spot a monster may not reach. So monsters give up on a player they can't reach (section 4), which covers flight and a later hover too.
  - With that rule in place, flight drops its wall over tall solids, and the region's mountain ring becomes a wall at any height (flight.md section 3).
- **No new keys:** a player walks into a wall to climb it, and jumps to leave it.

## 2. How it plays

- **Grabbing:** out of combat, walk into something climbable and keep pushing for 0.3 s. Brushing past never grabs.
- **Only what a jump can't reach:** a top more than 2.2 m above the feet is climbed. A lower one is jumped onto, as today.
- **On the wall:**
  - The direction pushing into the surface climbs up, and the one pulling away climbs down. The other directions move along it: round a rock or a pillar, round a house's corners, along a cliff. A diagonal does both.
  - Everything goes at 2 m/s, faster with move speed. A 12 m terrace takes about 6 s, a house about 7.
- **At the top,** the player pulls up onto it over 0.4 s. At the foot, they stand.
- **Jump pushes off the wall,** away from it with a jump's rise. Out of combat the player can then beat their wings and fly (flight.md). Climb a house, jump off, glide, plunge.
- **Letting go:** being hit, being held by a status, or pressing attack or a skill lets go, and the player falls as from a jump. The attack or skill plays as it would in a jump.
- **Where:** out of combat only, like sprint and flight, so a wall is never an escape from a fight. Not in PvP matches, and not in places below.
- **No grip meter:** the tallest climbs take about 7 s, and hanging on a wall is harmless, since nothing can be attacked from there.

## 3. What can be climbed

- **Cliff faces:** the raised cliffs of plateaus, which carry the face mark flight introduces (flight.md section 3): terraces, the mesa, the ledges and buttes. The road stays the only way to walk up.
- **Solids:** every model in the kit with a solid, unless it's marked `climb: false`. That covers boulders, rocks, pillars, rock and sandstone walls, giant and ring mushrooms, the market stall and houses.
- **Not climbable:**
  - **Trees** (`climb: false`): their solid is a trunk 6.5 m tall inside the leaves, so a climber would vanish into the canopy and stand inside it.
  - **Torches** (`climb: false`): a thin pole.
  - **The mountain ring:** the world's edge. It carries no face mark, and it's a wall at any height (flight.md section 3).
  - **Other steep ground:** river banks, the ring's slopes and pits' sides. They carry no face mark.
  - **Pieces with no solid,** such as crags, cacti, coral and bushes, which bodies walk through.
- **Houses' roofs:**
  - Today a house's solid is a box up to its ridge, so a top would be a flat lid in the air over the roof.
  - Now a house's box rises to its eaves, and above them a gable rises to the ridge along the house's long side. The kit gives each house model its eaves height, measured from the model.
  - The ground on a roof follows its slope. A roof steeper than `max_slope` is climbed as a wall up to the ridge, where a player can stand and walk along it.
  - The roof is a new solid shape in the sim, made by Go and read by the client from the bake, as a box's axis is.

## 4. Monsters give up on a player they can't reach

This changes [Mobs fight back](./mobs-fight-back.md) section 5, "it picks a target", and closes its known case: "A player stands on a block or a platform above a mob: The mob can't reach them, and they can hit it".

- **Today:**
  - A chase that gets nowhere for 3 s gives up and walks home, blind to players (`giveUp` in `mobs/walk.go`; 3d-world.md, slice PR 5).
  - A mob waiting at its spot with its target out of its reach doesn't count as getting nowhere. It attacks whoever it can reach, and stays.
  - A blow on the way home provokes it again, and it comes home with the HP it had.
- **Can't reach:** a mob can't reach its target when no spot on its rings round them is inside its leash and on ground it walks, with its attacks reaching the target from there. Its attacks reach as their shapes do, 1.25 m above its feet for most bites and hops, so a player on a 1.13 m rock is still reached and one on a 2.31 m boulder isn't.
- **After 3 s** of not reaching its target, counted in ticks, waiting at its spot included, a mob turns to another player it can reach:
  - one whose blow reached it within `provoke`;
  - else one in its sight.
- **With nobody, it gives up** through today's `giveUp`, with three things added to every give-up (below):
  - It's back to full HP at once, and its statuses end. It walks home as today.
  - Until it's back inside its spawn circle, it takes no damage. A blow that reaches it shows "Evade", gives no energy, and doesn't provoke it.
  - The players it gave up on are out of its reckoning until then.
- **The same for field bosses.** A boss that gives up is at full HP with its treasure unchanged.
- **Every give-up heals** (the user's call, 2026-12-03, "ok go ahead" to the suggestion): a chase past the leash, out of sight, or stuck gives up the same way, at full HP and untouchable until home. So kiting a mob past its leash and wearing it down ends too. A blow no longer provokes a mob walking home.
- **Why this and not mobs climbing after players:** a mob's body is too big for most tops, and a mob that leaps to every ledge is a new kind of fight. "Mobs jumping onto raised ground" stays on combat's later list, and can come for some mobs.
- **The maps keep their props:** their "nothing a player can stand on near mobs that charge or spit" rule was there because nothing covered it at run time. The maps' design tests keep checking that every mob reaches a player anywhere in its leash on ground walked and jumped to, so ordinary play never ends in a give-up. Spots climbed or flown to are the give-up's.

## 5. The sim

The same rules in `server/internal/shared/sim` and `web/src/sim`, op for op, pinned by the shared vectors.

- **`Params.Climb`,** from a new `climb` block in `movement.yaml`:

  ```yaml
  climb:                   # out of combat, push into a climbable surface to grab it (climbing.md)
    grab: 0.3              # s of pushing into it
    speed: 2               # m/s up, down and along
    above: 2.2             # m: only a top this far over the feet is climbed; a lower one is jumped onto
    mantle: 0.4            # s to pull up onto a top
  ```

  - The zero `Climb` never climbs. `Fighting()` zeroes it with `Sprint` and `Flight`, and a match or a place below steps with it zeroed.
  - `Faster(f)` scales `speed` by f, and `grab` and `mantle` by 1/f, as it scales the jump's time.
- **The geometry:** a solid carries `Climb`, from the kit. A box carries its roof: eaves height, ridge height and the ridge's axis. The terrain's face mark is flight's.
- **`State` gains `Climb`:**
  - the surface: a face (the cell and its uphill axis), a box's side, a roof, or a cylinder;
  - the grab's count of sub-steps pushing;
  - the mantle's sub-steps left.
- **In `Step`:**
  1. **Pushing:** a move cut short by a climbable surface whose top is more than `above` over the feet, with the keys pressing into it and `Climb` allowed, counts a sub-step, and any other sub-step resets the count. At `grab`'s count the body grabs on. Velocity zeroes, `Flying` and `Beats` clear as landing clears them, and the body is held at the surface, a radius out.
  2. **Climbing:** the keys' direction splits into its part into the surface, which climbs up (out of it, down), and its part along it, which moves along. Both go at `speed`, with no gravity. Moving along follows a cylinder's rim, turns a box's corner onto the next side, and stops where a cliff's face ends.
  3. **The top:** feet reaching a solid's top or a face's highest sample start the mantle. Over `mantle`, the body moves onto the top, 0.6 m in from its edge, and stands. On a roof, the top is the ridge.
  4. **The foot:** feet reaching the ground below end the climb on the ground.
  5. **Pushing off:** a jump press sets the jump's rise and a push of the walk speed straight out from the surface, and ends the climb. A press is told from a hold by flight's `Pressed`.
  6. **Letting go:** a hold (`Held`) or zeroed `Climb` (combat) ends the climb, and the body falls.
- **`EndClimb`** lets go on the input the world and the client mark at an attack or skill press, as `EndSprint` and `EndFlight` do.
- **Flight's ceiling** counts from where the body left a surface: the ground, a top, or the wall it pushed off from (flight.md section 4).

## 6. The world and the wire

- **Which params:** as flight's. `Climb` is out of combat on a region only.
- **Combat:** the combat clock zeroes `Climb` from the next sub-step, so a hit lets go.
- **Presses:** an attack or a skill message lets go from the first input past the newest the world holds.
- **Mobs:** the give-up of section 4. Its count and its state (walking home, untouchable) live in the instance's mob, and a mob's view gains `evading` so the client shows "Evade" and draws the walk home.
- **The wire:** `PlayerView` gains the `Climb` state for the player's own reconcile. Others get `climbing` alone, in views and in `PlayerStep` as an optional field. The surface's side is known from where the body is and which way it faces. `client.proto` changes, so the web `src/protocol` tests run.

## 7. The client

- **Prediction:** the shared sim, with `Climb` zeroed as the world zeroes it.
- **The pose:**
  - The figure faces the surface and plays a climbing loop while it moves, and holds still when it doesn't.
  - Pulling up plays a short pull-up, and pushing off plays the jump's start.
  - **The clips:** the player models have no climbing clip. KayKit's animation pack, CC0, lists one on OpenGameArt, though the maker's own page calls climbing "planned". The look step checks the current download first, and that it fits the models' rig. If no clip fits, the arms and legs reach in turn, turned in code as the wings' hinges are.
- **Keeping a climber in sight:** the camera faces north, so a climber on the far side of a house or a rock would be hidden. The cut-away that opens the ground round the player (#207) also fades a solid standing between the camera and a climber.
  - **As built:** it needed no new code. The fade that steps a solid to 30% when it crosses the camera's line to the player's head (`fade` in `place.ts`) reads the player's own place, so it fades a solid between the camera and a climber on its far face at every height, and leaves one on the near face whole; a test pins that. The place's cut-away opens round the chest wherever it is, a climber's included. The "Evade" over a mob walking home is the Damage event's `evade` flag, drawn with the other hit marks.
- **Monsters giving up:** "Evade" over a mob a blow reaches while it walks home, in the hit marks' place.
- **Controls:** nothing new on the key list. Settings' hints and the screens-and-controls page say climbing is walking into a wall.

## 8. Tests

- **The shared vectors:**
  - a grab after pushing for 0.3 s, and no grab after 0.25 s or when brushing past;
  - no grab in combat, at a top within 2.2 m (it's jumped instead), at a tree, at the ring, or at a river bank;
  - climbing up, down and along a boulder's rim, a pillar, a box's side and round its corner, and a cliff face to its end;
  - pulling up onto a rock's top, a box's top, a roof's ridge and a terrace's top;
  - walking along a ridge, and falling off a roof's slope when walking down it;
  - reaching the foot;
  - a push off the wall, then beats under the ceiling counted from the push;
  - letting go at a hold, at combat, and at an attack press;
  - at the slowest and the fastest move speed.
- **The world:**
  - **Giving up:** a player on a boulder hits a slime, the slime can't reach them, and 3 s later it gives up. It's back at full HP, walks home, shows "Evade" to blows, gives no energy, and fights again once home.
  - **Turning instead:** the same slime turns to another player who hit it and is on the ground, rather than giving up.
  - **Staying:** a player on a 1.13 m rock is reached, so no give-up.
  - **A field boss** gives up the same way.
  - A match and a place below never climb.
  - An attack press lets go on the marked input.
- **The maps** (nav), on every shipped region, with climbing and flight both in the player's flood:
  - nothing reaches the ring (`TestNoPlayerReachesARegionsRingOrDeepWater`, `TestNoMoveGetsOntoARegionsRing` from the tallest climbable top, by flight to its ceiling and every skill's move);
  - every cell reached leads back to the start (`TestNoRegionHasAOneWayPocket`).
  - The cliff, plateau and design tests keep today's walking and jumping flood. Climbing up a face is meant, and the give-up covers what's climbed to.
- **e2e:** on the test region, a climb up a rock to its top, judged by acks and ticks, and a mob giving up on a player on that rock.

## 9. The build

With flight (flight.md section 9), in this order:

1. **Monsters give up** (section 4): the rule, `evading` on the wire, "Evade" in the client and the world tests. It closes the known case today, before anyone can climb.
2. **Flight's rules,** with flight off in data.
3. **Climbing's rules:**
   - the sim on both sides with its vectors, roofs and the kit's `climb` marks;
   - the world, the wire and the prediction;
   - the map tests above.
   
   Then the `flight` and `climb` blocks go into `movement.yaml`: both go live together.
4. **The look,** both features: flight's pose, wings and plunge, and climbing's clips (sourced first), pull-up and the cut-away. It can start once step 2's wire is in.

**Then:** preview stills of a climber on a cliff, a pillar and a roof, and the flight stills. Then a live test of climbing a terrace, a pillar and a house, pushing off into flight, and a mob giving up on a player on a rock. Both are heavy runs, approved by the user first.

## 10. Decisions

The user picked climbing anything (section 1). These calls were made in design and logged for the user to push back on:

- **Monsters give up** on a player they can't reach for 3 s, at full HP and untouchable until home, rather than climbing or leaping after them.
- **Out of combat only,** and not in matches or places below, as flight.
- **Not trees, torches, the ring or other steep ground.**
- **Houses get real roofs,** so a climber stands on the roof, not on a lid over it.
- **No grip meter,** and no new keys.
- **Tops within a jump's reach are jumped onto, not climbed,** so walking into a low rock never starts a climb.

## 11. Alternatives considered

- **Cliff faces only:** every map's mobs would keep reaching every top with no new rule, but rocks, pillars and houses, the most of what a player sees, would stay flat walls.
- **Only marked spots,** vines or ladders: the safest, but no free climbing.
- **Mobs climbing or leaping after players:** most tops are too small for a mob's body, and every map would need its mobs' new reach tested. It can come later for some mobs.
- **A grip meter:** nothing climbable is tall enough to need one, and hanging is harmless.
- **A key to grab:** walking into a wall is how climbing reads in most 3D games, and the 0.3 s push keeps it from happening by accident.
- **Trees climbable:** their tops are inside the leaves. A tree with a branch to stand on could come with new models.

# Flight

> **Status: approved · 2026-12-03.** The design for [B14. Flight](../product/features/world-and-movement/b14-flight.md): out of combat, a player takes off by jumping again in the air, or by jumping off a high place, and comes down slowly. It changes the sim of [3D world](./3d-world.md) section 5, the map rules and tests of [Large regions](./large-regions.md) section 3, and the wings of [Outfits](./outfits.md) section 6. It was designed with [Climbing](./climbing.md), whose monsters' give-up rule keeps both fair.

## 1. What was picked

- **The user's words** (2026-12-03): "i'd like to add the ability to fly", taken off "by jumping many times" or when you "jump from a high area". Also: "the height should be lowered slowly to avoid staying in the air for too long, we'll add mechanism to stay still in the air later".
- **The user picked** these from the proposal ("ok, i'll take your suggestion"):
  - **Three wingbeats take a player about 5.5 m up** from flat ground. That's below every cliff that keeps a plateau to its roads, the lowest of which is 8 m, so the regions stay as built.
  - **Spirit wings for everyone:** faint wings, shown only in flight, made in code like the wardrobe's. A worn pair spreads in their place.
- **The model** is Blade & Soul's glide, a press of jump in the air, which sinks slowly and never climbs. Beats add a short climb to it, so flight works from flat ground too.
- **Coming down fast:** the user asked for "a mech to fall down quickly, like a plung attack or sth". The attack key in flight is a plunge: a dive straight down that strikes round where it lands (section 2).
- **No new keys:** jump flies and attack plunges.

## 2. How it plays

- **Taking off by jumping many times:**
  - Jump, then press jump again in the air. Each press is a wingbeat that lifts the player about 1.2 m. The first beat opens the wings.
  - There are three beats from leaving the ground to landing. From flat ground, three beats, each pressed at the top of the last rise, take the feet about 5.5 m up.
  - A press while the player still rises faster than a beat would lift them does nothing and spends nothing. So pressing as fast as possible still flies, while beats timed at the top of each rise climb highest.
- **Taking off from a high place:** a player who jumps off a high place gets wings that open by themselves, once the ground is 4 m or more below their feet. This spends no beat. A player who walks off a drop falls as today, and a press in the air beats the wings open.
- **In the air:**
  - The player sinks at 2 m/s at most and moves at sprint speed, 8 m/s, steered by the move keys as walking is. With no key held, they sink straight down.
  - A wing opening while the player falls faster than that slows the fall to 2 m/s at gravity's rate, 38 m/s², so a fall doesn't stop dead.
  - Nothing climbs after the third beat, so every flight comes down.
- **How long a flight lasts, at 1×:**
  - from flat ground, about 4 s over 30 m;
  - off Hoarfell's 12 m terraces, about 6 s over 50 m;
  - from the Fallen Keep down to the foot of the mountain, about 17 s.
- **A flight ends**, and the player falls the rest of the way at the normal fall speed, when they:
  - land;
  - enter combat, from either side of a hit;
  - press a skill;
  - are held by a status.
- **The plunge, the attack key in flight:**
  - The wings fold and the player dives straight down at 25 m/s, faster than any fall. The move keys don't steer it. A player lines up over the spot first, then plunges.
  - At 25 m/s, a dive from 5.5 m takes about 0.2 s, and from the Fallen Keep to the foot about 1.4 s.
  - **On landing, a strike:** every mob within 3 m of the landing spot takes twice the class's basic attack, in its damage type, as one hit. So a normal mob flinches as it does from any hit, and the strike counts toward its knockdown.
  - The strike counts as a basic attack that reached a mob, so it gives energy (+2) and starts combat. A plunge with nothing below just lands: it's the quick way down, and it starts no fight.
  - The player is busy for the dive and for 0.5 s after landing, while the strike plays. A skill may cut the strike from its cancel point, as it cuts any basic attack.
  - The plunge only comes from flight. An attack in a plain jump plays as today.
- **Where flight works:**
  - **out of combat only**, the 5 s combat clock that also stops sprinting (large-regions.md section 7);
  - **not in PvP matches,** where jumping an enemy's body is a mechanic of its own (pvp.md section 19);
  - **not in places below:** caves have rock all round, and the shrine is underwater.

## 3. The map rules

Flight was designed with [Climbing](./climbing.md), which lets a player reach the top of every rock and plateau. So play stays fair because monsters give up on a player they can't reach (climbing.md section 4), not because of where players can get. Three rules keep fliers inside the world:

- **The ceiling:** a flight never lifts the feet more than 5.5 m above where the body left a surface: the ground, a solid's top, or a wall it pushed off from. Nothing climbs higher, so flight stays a glide with a short climb.
- **The ring and deep water are walls at any height:**
  - The mountain ring round a region is its edge. Today its cliff, 10 m over the highest ground inside, keeps players out (large-regions.md section 3). A glide from a roof or a climbed terrace starts higher than that, so the ring's cells become a wall at any height, as deep water and a cave's rock already are.
  - So a flier never glides onto the mountains, or crosses a lake or a river and lands in deep water.
- **A cliff's face lets a flier through from above:**
  - Today a raised cliff's face is a barrier at any height (large-regions.md section 3, as built at #400), so nobody can leave a plateau over its edge.
  - Now a body in the air that may fly (flight allowed and out of combat) passes into a face cell when its feet are at or above that cell's highest sample. So a jump off a plateau's edge carries over the face, the ground falls away, and the wings open.
  - A body on the ground, or one in combat, is stopped at the face as today, so nobody walks or is knocked off a terrace mid-fight.
- **Two kinds of mark:** today one barrier mark covers faces, deep water and cave rock. The terrain now tells a face, which a flier passes from above and a climber climbs, from a wall, which nothing passes: deep water, cave rock and the ring. Go makes both marks when it generates a region, and the client reads them from the bake.
- **Rocks, pillars and houses** are as today: a flier lands on any top it comes down on.
  - As first designed, tall solids were walls at any height, so nobody could stand on one.
  - Climbing made their tops reachable anyway, and the give-up covers them, so that rule was dropped.

## 4. The sim

The same rules in `server/internal/shared/sim` and `web/src/sim`, op for op, pinned by the shared vectors.

- **`Params.Flight`,** from a new `flight` block in `movement.yaml`:

  ```yaml
  flight:                  # out of combat, a jump pressed in the air beats the wings (flight.md)
    beats: 3               # wingbeats from leaving the ground to landing
    beat: 9.9              # m/s upward: about 1.2 m a beat as the sim plays it
    ceiling: 5.5           # m: the feet never rise further over the ground the body left
    sink: 2                # m/s: the fastest a flier falls
    open: 4                # m: ground this far below a jump opens the wings by themselves
    plunge: 25             # m/s: an attack pressed in flight dives straight down this fast
  ```

  - The zero `Flight` never flies, as the zero `Sprint` never sprints. `Fighting()` zeroes it with the sprint, and a match or a place below steps its players with it zeroed.
  - `Faster(f)` scales `beat`, `sink` and `plunge` by f, as it does the jump and the fall, so a beat rises as high at any speed and the glide keeps its slope. `ceiling` and `open` are heights and don't scale.
  - Flying moves at the sprint's speed, `sprint.speed` × the walk speed, move speed and all, from the moment the wings open.
- **`State` gains:**
  - `Flying`;
  - `Beats`, spent since leaving the ground;
  - `Ceiling`, the height of the surface the body left plus `ceiling`;
  - `Jumped`, whether the body left the ground by a jump;
  - `Pressed`, the jump key at the last sub-step, so a press is told from a hold. A held key still jumps again on landing, as today;
  - `Plunging`, a plunge under way.
- **In `Step`:**
  1. **Leaving a surface** by a jump or a walk, or pushing off a wall (climbing.md), sets `Ceiling` from the height of what the feet left, sets `Jumped` for a jump, and zeroes `Beats`.
  2. **A beat:** a press in the air (jump held, `Pressed` not) with flight allowed and beats left, while `VY` is below `beat`, sets `VY` to `beat`, spends one and sets `Flying`.
  3. **Opening by itself:** in the air after a jump, with flight allowed, ground (as `Ground` reads it) `open` or more below the feet sets `Flying`.
  4. **Gravity:** flying, `VY` falls by gravity as before, but a fall faster than `sink` slows toward it by gravity × dt instead, and never falls past it.
  5. **The walk:** flying, the keys move the body at the flying speed.
  6. **The moves:** a wall cell (deep water, cave rock, the ring) stops it at any height. A face cell lets it in on the rule in section 3.
  7. **The ceiling:** a body rising past `Ceiling` stops there, its `VY` zeroed.
  8. **Folding:** landing, a hold (`Held`), or zeroed `Flight` (combat) clears `Flying`. Landing also clears `Jumped` and `Beats`.
  9. **A plunge:** `VY` is `-plunge` and the keys move nothing, until the body lands, which clears `Plunging`. Gravity and the fall's clamp don't touch it. Solids and walls stop it as they stop any move, and it lands on a top as on the ground. A hold ends it, and the body falls on as usual.
- **`EndFlight`** clears `Flying` as `EndSprint` ends the sprint's count. The world and the client mark the same input at a skill press, as they do for sprint (large-regions.md section 7). Beats left stay spent or unspent as they are, and they can be used again only out of combat.
- **`Plunge`** starts a plunge from flight, on the input the world and the client mark at an attack press, the same way.

## 5. The world

- **Which params:** the instance steps a player with `Flight` out of combat on a region, zeroed in combat, in a match and in a place below (`gamedata.Map.Under` set).
- **Combat:** the combat clock, set for both sides of every `Damage`, zeroes `Flight` from the next sub-step, so a hit folds the wings. The client's predictor already keeps the same clock for sprint, so both sides fold on the same sub-step.
- **Presses:** a skill message ends the flight from the first input past the newest the world holds, as it ends the sprint's count. An attack message from a flier starts a plunge on that input in place of the class's basic attack.
- **The plunge's strike** is judged on the tick the body lands:
  - a circle of 3 m round the landing spot, at the ground, hitting each mob whose body it touches, as an arc's shape does;
  - twice the class's basic attack damage, in its damage type, through the same rolls (evasion, critical hits, damage types) as a basic attack, and one hit's flinch, push and knockdown count;
  - +2 energy if it reaches a mob, and combat for both sides through the `Damage` events, as any hit;
  - the action's length is the dive plus 0.5 s, with the basic attack's cancel point (30%) counted from the landing.
- **It's data:** `plunge: {radius: 3, damage: 2, after: 500ms}` in `actions.yaml`, one for every class.
- **Teleport and death:** a teleport's channel is cancelled by moving, as today. Death, a respawn, a teleport's arrival and a map change all start on the ground, with the new fields zero.
- **Bots** never press jump in the air, so they never fly.
- **Mobs** are unchanged. A flier above a mob's top passes over its circle, as a jump does. A mob that sees a flier chases the spot under it, and reaches the flier when they land.

## 6. The wire

- The player's own reconcile gets the new `State` fields in `OwnState` (`beats`, `ceiling`, `jumped`, `pressed`), as `held` and `walk` carry theirs.
- Other players are sent `flying` alone, in views and in `PlayerStep` as an optional field, to draw the wings and the pose. A beat shows as the body's rise.
- **The plunge** needs no new message: the client sends `Attack` as always, and the world turns it into a plunge for a flier. The strike goes out as a basic attack's action and its `Damage` events do. Others see the dive from the body's speed.
- `client.proto` changes, so the web `src/protocol` tests run and the codec's pinned sizes are updated.

## 7. The client

- **Prediction:** the shared sim, with the map's `Flight` as the world picks it: zeroed in a match, a place below, and in combat by the clock it keeps for sprint.
- **The pose:** KayKit's in-air clip, `Jump_Idle`, leaning 20° into the way the body moves while it glides, and upright as it rises from a beat or sinks with no key held. The figure eases between the two over 150 ms. The player models have no flying clip, so the lean is turned in code, as the wings' hinges are.
- **The wings in flight:** a new wing state, *Flying*, beside the five in outfits.md section 6:

  | State | Beat | Swing | Open |
  | --- | --- | --- | --- |
  | Flying, gliding | 2 s | ±8° | 90° |
  | Flying, a beat | one stroke, 0.3 s | down to 20° and back | — |

  - It eases in and out over 150 ms, as the others do. These are a start, tuned on the preview.
- **Spirit wings:**
  - A new pair, `wings_spirit`, made in code by `web/scripts/wings.ts` with the others: the feathered shape in pale sky-blue and white swatches, marked `glow` so it reads from afar.
  - It's shown only in flight, on a figure that wears no pair. It grows from the back over 150 ms as the wings open, and shrinks as they fold.
  - While it shows, the cape hides, as it does under worn wings.
  - It isn't a wardrobe piece and has no `outfits.yaml` entry. A worn pair takes the Flying state in its place.
- **Others:** a remote figure with `flying` set draws the pose and the wings the same way. A beat plays when its rise turns up.
- **The plunge:**
  - The dive: the wings fold at once, and the figure plays `Jump_Idle` upright, with a streak behind it.
  - The strike: on landing, the class's overhead chop (`2H_Melee_Attack_Chop`, or `1H_Melee_Attack_Chop` for a one-handed weapon), a ring of dust spreading 3 m over the ground, and the hit-stop and hit marks of any basic attack's hit (combat-effects.md).
  - The predictor plays the dive from the press, as it plays a jump. The strike waits for the world's action, as a basic attack's hits do.
- **No HUD:** the wings show the flight, and the beats left aren't counted on screen.
- **Controls:** the key bindings' Jump row reads "Jump; again in the air to fly", and Attack's reads "Attack; in flight, plunge".

## 8. Tests

- **The shared vectors** (Go and TypeScript, `server/testdata/movement`):
  - a beat, three beats each pressed at the top of the last rise, a fourth press doing nothing, and a press while rising faster than a beat spending nothing;
  - the ceiling: three beats from a jump off a boulder's top stopping 5.5 m over that top;
  - the sink, and a wing opening mid-fall slowing to it;
  - a jump off a cliff's edge passing over the face and opening the wings by itself;
  - a walk to the same edge stopped by the face, and a jump there in combat stopped too;
  - a walk off a hill's drop falling, then a press beating the wings open;
  - deep water and the ring stopping a flier at any height;
  - a flier landing on a boulder's top and on a roof;
  - a hold, and combat, folding the wings mid-flight;
  - a plunge diving at its speed whatever keys are held, landing on a boulder's top, and ended by a hold;
  - landing ending the flight and giving back the beats;
  - a held jump key jumping again on landing and beating nothing in the air;
  - flight at the slowest and the fastest move speed.
- **The map tests, with flight** (nav): the player's flood flies and climbs (climbing.md section 8). Over it, on every shipped region:
  - nothing reaches the ring (`TestNoPlayerReachesARegionsRingOrDeepWater`, and `TestNoMoveGetsOntoARegionsRing` from the tallest climbable top, by a flight to its ceiling and every skill's move at its peak);
  - every cell reached leads back to the start (`TestNoRegionHasAOneWayPocket`): a player who glides off a terrace can walk back.
  - The cliff, plateau and design tests keep today's walking and jumping flood. What's flown or climbed to is the monsters' give-up's.
  - The flood is wider, so its tests go on the race-only list if they slow the race run, as the region checks did (#496). The PR gives CI times against main.
- **The world:**
  - the combat clock folds a flier, and a skill press folds one on the marked input;
  - a match and a place below never fly;
  - a respawn and a teleport's arrival start with no flight;
  - **the plunge:** an attack press in flight plunges on the marked input; the strike hits mobs within 3 m of the landing and not one just outside; twice the basic attack's damage, its energy, a flinch, and combat on a hit; nothing below gives no `Damage` and no combat; a plain jump's attack is a basic attack; a skill cuts the strike at its cancel point.
- **e2e:** on the test region, a jump off a cliff's edge opens the wings, and the body lands where the sim says. Then a flight's plunge onto a camp strikes its mobs. Both are judged by acks and ticks.
- **The client:** the wing state from a figure's state; the spirit wings' file held to the script's bytes, as the other pairs are; a remote figure's `flying`; the plunge's dive predicted from the press.

## 9. The build

With climbing, in the order of climbing.md section 9:

1. **Monsters give up** on a player they can't reach (climbing.md section 4).
2. **Flight's rules:** the sim on both sides with its vectors, the terrain's two marks with the ring as a wall, the world with the plunge's strike, the wire and the prediction. `movement.yaml` gets no `flight` block yet.
3. **Climbing's rules and the map tests.** Then the `flight` and `climb` blocks go in, and both go live together.
4. **The look,** both features: the pose, the Flying wing state, the spirit wings, the plunge's dive and strike, remote figures, and climbing's clips. It can start once step 2's wire is in.

**Then:** preview stills of the spirit wings and a worn pair in flight, on two classes at close and far zoom, and of a plunge's strike. Then a live test of taking off, gliding off a terrace, plunging onto a camp and folding in a fight. Both are heavy runs, approved by the user first. The live numbers (beat, sink, speed, the plunge's speed, reach and damage) are tuned from the live test.

## 10. Later: staying still in the air

- The user asked for a way to stay still in the air later. Whatever it is keeps the ceiling and the ring's wall, so it reaches nothing new.
- A flier who stays up near mobs could hit them from where they can't reach. Monsters give up on such a player (climbing.md section 4), so a hover gains nothing there, and it stays out of combat like flight.
- A hover pairs well with the plunge: hold still over a camp, then plunge onto it.

## 11. Decisions

The user asked for flight and picked the climb and the look (section 1). These calls were made in design and logged for the user to push back on:

- **Out of combat only,** like sprint, so fights play as today: no extra jump to escape a crowd, and no attacks from the air but the plunge, which ends on the ground in the mobs' reach.
- **The plunge:** straight down at 25 m/s with no steering, a 3 m strike for twice a basic attack, an opener once per fight since it needs flight. With nothing below, it's the quick way down.
- **No flight in PvP matches or places below.**
- **Water stays a wall in the air,** as on foot, since there's no swimming.
- **The ring is a wall at any height,** so nobody glides onto the mountains from a roof or a climbed cliff.
- **Monsters give up** on a player they can't reach, from climbing (climbing.md section 4), which also covers fliers who land on a top.
- **A face lets a flier out from above,** so "jump from a high area" works off the terraces, while nobody walks off one or is knocked off mid-fight.
- **No new keys,** no fold key and no HUD count: jump flies and attack plunges.
- **Beats timed at the top of a rise climb highest,** while pressing fast still flies.

## 12. Alternatives considered

- **No climbing, the wings only slowing a fall,** like Blade & Soul's glide: the smallest change, but from flat ground it's a long hop, not flight.
- **A higher climb, 10 to 15 m:** it reaches the ledges and terraces from below, so every region's cliffs and roads would be reworked.
- **Jumps in a row on the ground** as the take-off: a beat in the air reads more like flying, and it's how Blade & Soul starts a glide.
- **Flight in combat:** a free escape from every crowd and a way to hit mobs from above. Combat keeps its feel without it.
- **The wings opening on every fall:** a walk off a drop is often a choice to come down fast, so only a jump opens them by itself.
- **A pose with no wings unless worn:** a flier would barely read from afar, and most players wear none.
- **Tall solids as walls at any height:** designed first, so nobody could land on a rock. Dropped when climbing made every top reachable and the give-up rule covered them.
- **Faces as walls for fliers too:** every high place in the regions is a plateau behind a face, so taking off from a high place would never happen.
- **A plain drop with no strike,** on a key of its own: a new key for one thing, where the attack key already means "stop flying and fight".
- **A plunge aimed at the locked mob:** it would curve toward a target, so the dive's line would be hard to read. Straight down, lined up in flight, is clearer and leaves the aim to the player.
- **A strike that grows with height:** it would reward climbing to the ceiling before every plunge. One strength keeps the opener simple.

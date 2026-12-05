# Dungeon maps: explored as you walk

> **Status: approved · 2026-12-05.** The design for [B16. Dungeon maps](../product/features/world-and-movement/b16-dungeon-maps.md): inside a place below, the minimap and the map window show only the ground a character has walked near. What they've uncovered is kept for good, so each visit only adds to it. It changes the place-below maps of [Minimap and world map](./map-views.md) and [Underground and underwater](./underground-and-underwater.md).

## 1. What was picked

- **The user's words** (2026-12-05): "when you enter one, theres no map, only until you set foot on the area to unlock the view, for next time you enter the dungeon, the map progress is saved, you only enlarge the map as you explore new area in the dungeon".
- **Offered for what a step reveals:** a whole hall or tunnel at once when stepped into, or a circle round the player as they walk. **The user picked the circle.**
- **Offered for where:** dungeons only, or the big regions too. **The user picked dungeons only:** the four places below today (Greyfang Cave, the Sunken Shrine, Spore Hollow and the Sunken Ruins), and party dungeons (C7) when they're built. The three regions keep their full maps.
- **The 3D view is unchanged:** only the minimap and the map window are dark where nothing is explored.

## 2. How it plays

- **A first visit starts dark:** the map window and the minimap show nothing of the place but what's round the player at the gate.
- **Walking reveals a circle of 16 m round the player,** spreading over open ground and never through a cave's rock. So a tunnel on the far side of a wall stays hidden until the player finds the way to it. Where open ground meets rock, the rock's edge is drawn, so walls read as walls.
- **The edge is soft:** the dark fades over a couple of metres, so the map reads as uncovered, not cut out.
- **Markers wait too.** A camp's circle, the boss's area, a gate or a waypoint shows once its spot is uncovered. The player's own dot and their party's dots always show.
- **Saved for good, per character:** leaving, dying, logging out or teleporting keeps what's uncovered. The next visit opens with it, and only new ground adds to it.
- **Progress:** the map window shows "Explored 64%" for the place. The share counts only ground a player can reach from the place's gates, so 100% is always possible.
- **Fully explored:** the first time a character reaches 100% in a place, a notice says "<place> fully explored". No reward in this step; one could come later.
- **Each character explores for themselves,** in a party too.
- **Test accounts start with empty dungeon maps,** so the feature can be tried. Their regions' maps and waypoints are as before.

## 3. The rule

- **Cells:** a place's ground is cut into 2 m cells. A 384 × 256 m place is 192 × 128 cells: 24,576 bits, 3 kB a character a place, less once compressed.
- **Reveal:**
  - Each time a body moves into a new cell, every cell reachable from it within 16 m is uncovered: a flood over cells that aren't cave rock, its distance capped by the straight line from the player.
  - So rock stops it as walls stop sight, and a cell across a thin wall stays dark.
  - The rock cells touching an uncovered open cell are uncovered too, to draw the walls.
- **What's reachable:** a cell is rock when two of the four points a half-cell in from its corners are a barrier (deep water, a cave's rock). A place's reachable cells are the open cells a 4-way flood reaches from each gate's cell (`explore.PlaceOf`). The bake works them out once, `region.json` carries the grid's size and their count, and the count is the percentage's.
- **One rule, two places:** the server runs it to keep the record, and the client runs it to draw the map as the player walks, so nothing is sent while walking. Both are `explore.Reveal`, in Go and TypeScript, pinned by shared vectors, as the sim is.

## 4. The server

- **The record:** `explored(character_id, place_id, cells bytea, explored int, updated_at)`, one row per character per place, beside `character_waypoints`. `explored` is the count of reachable cells uncovered.
- **The world:**
  - loads a character's row when they enter a place below;
  - runs the reveal when they move into a new cell;
  - writes the row, when changed, as part of a checkpoint: at once on a change, then at most every 10 s while it keeps changing, and when they leave the place or log out. Every checkpoint within two checkpoint intervals of a change carries it too, so a newer checkpoint replacing an unsaved one never loses it.
  - A crash loses at most the last 10 s of uncovering, which the next walk uncovers again.
- **Which places:** every map whose plan has `under:` set, and later any whose plan says `explore: true`, as C7's dungeons will. A region never runs it.
- **Cost:** a flood of at most about 200 cells when a player enters a new cell, and one small write every 10 s while they explore.

## 5. The wire and the client

- **On entering a place below,** the place's join carries `Explored{place, cells, explored, reachable}`, the bitmap as `explore.Encode` writes it, once, after the Snapshot. The stored row, or a save still pending, is read as they enter, by login or by a gate; a row that can't be read fails the join, which is tried again. Nothing more is sent while the player walks.
- **The client:**
  - keeps the bitmap, runs the same reveal on its own predicted moves, and draws with it;
  - draws the minimap and the map window's place map through a mask from the bitmap, dark where nothing is uncovered and feathered at the edge, over the place's baked tiles (map-views.md sections 5 and 6);
  - hides markers on dark cells;
  - shows "Explored N%" in the map window's header;
  - shows the notice at 100%.
  - **As built:** `state/explored.ts` holds the server's map from `Explored` (cut into the place's grid once the scene has drawn the place and its size is known) and runs `sim/explore.ts`'s reveal on the scene's predicted position whenever its cell changes, once the ground within 22 m is loaded. The rock the reveal reads is worked out from the baked barrier marks as it is near (two of four points a half-cell in, as `explore.PlaceOf`; `place-long-hall.json` pins the two readers to each other), and the count rises by each open cell a flood adds, which is as the server counts the reachable ones. The dark is `features/map/ExploredMask.tsx`, one image a pixel a cell, drawn once when the cells change and stretched over the map's metres, so the browser's smooth scaling gives the soft edge and a position update runs no filter and draws nothing (an SVG blur over the whole map ran ten times a second while walking and stuttered every step); it lies over the ground and under the labels and the moving marks; camps, gates, NPCs and crowns are drawn only where their cell is uncovered, labels and waypoint marks by their anchor's cell; the percentage is the count over the reachable cells, rounded down so 100% is only everything; the notice is a toast when the count first reaches the reachable cells in this visit, and none when the place joins already complete.
- **A rejoin** takes the server's bitmap, which may be up to 10 s behind the client's after a crash. The next steps uncover the rest again.
- **The World tab is unchanged.** It charts regions, not the inside of places.

## 6. Tests

- **The shared vectors** (Go and TypeScript): a walk down a tunnel uncovering its width and not the tunnel behind its wall; the 16 m bound; a circle at the gate; the rock edge drawn; a full walk of a test place reaching 100%.
- **The bake:** every shipped place's reachable count, held by the bake hashes as other baked data is.
- **The world:** a character's row loaded on entry and written on leaving, at log-out and after 10 s; a second visit opening with the first's bitmap; a region never writing one; two characters keeping separate maps; the notice once.
- **The client:** the mask from a bitmap, markers hidden on dark cells, the percentage, and the client's reveal matching the server's after a scripted walk.
- **e2e:** enter a place, walk to its first camp, leave, come back: the camp's ground is uncovered on the second visit, judged by acks.

## 7. The build

One PR for the rule and the server (the shared reveal, the table, the world, the wire and the bake's reachable count), then one for the client (the mask, markers, the percentage and the notice).

**Then:** a live check in a cave, with stills of a first visit, part-explored and fully explored maps, as a heavy run approved by the user first.

## 8. Decisions

The user picked the circle and dungeons only (section 1). These calls were made in design and logged for the user to push back on:

- **16 m, not through rock,** so walls hide what's behind them.
- **The percentage counts only reachable ground,** so 100% can always be reached.
- **Each character explores for themselves,** with no sharing in a party.
- **A notice at 100%, no reward yet.**
- **Test accounts start with empty dungeon maps.**
- **Saved every 10 s and on leaving,** so a crash costs at most 10 s of uncovering.

## 9. Alternatives considered

- **A whole hall or tunnel at once:** clear moments of discovery, and fewer cells to keep. The user picked the circle, which grows with the path walked.
- **The regions too:** a fog over 1 km would take long to clear, and the regions' waypoints and quests lean on a full map.
- **Sharing in a party:** a map uncovered together would be faster, but each character's map is then not their own record.
- **The server sending what's uncovered as the player walks:** one rule fewer, but a stream of small messages while exploring. Running the same rule on the client sends nothing.

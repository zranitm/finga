# Proof session: the Stage 1 exit criteria

Stage 1 is done when the four criteria below hold on `make up` from a clean
clone. This page is the checklist for the playtest and the record of the
session run for it. Numbers come from the server's own `/metrics` and from
the test clients; the bot that drives the session is `server/cmd/tools/bot`
(`make bots`).

## Checklist

| # | Criterion | How it is shown | Where |
|---|-----------|-----------------|-------|
| 1 | A 30 to 60 minute session with 3 to 4 players: walk, fight, level up, loot, travel, party, chat, no crash, no desync | `make bots` plays 4 bots for 30 minutes (`BOTS_DURATION`), each a Beginner working toward its own first class: hunting the forest, then the cave, at a level under their own, their drops flying to them, map chat, a party, trips back to the town; stat points spent on the promotion's stat first, then by the class's split, and skill points on the promotion's skill, a point in each skill the level opens, and the rest on its main skill; at level 10 the class's trial taken, worked (the Thief hunts the cave's bats for their wings) and handed in, and the promotion taken at the trainer once its dialog shows every condition met, an Equip-tab item discarded first when the tab has no room for the trainer's weapon; the report counts kills, items collected, hops, chat lines, spends, refused commands and reconnects, gives each bot's class, level and when it promoted, and reads the grant batch sizes and the item module's `AddMany` times | the session record below |
| 2 | Tick p99 under 25 ms with the session's players on | `finga_tick_duration_seconds` per map, read by the bot at the end from the game's `/metrics` (its ops port, 9100) and computed the way `histogram_quantile` does | the session record below |
| 3 | A hard kill of the game server never creates or loses an item | `TestCrashDuringTakes` (server/test/loot_e2e_test.go): the game built and run as its own process, three clients hunting while they take their pouches and their swords are swapped through an item module beside it, the game killed without warning (kill -9) mid-grant and started again, `itemtest.CheckInvariants` passing after the kill and after the restart, and each player welcomed back with exactly the items the database holds | `make test`, in CI |
| 4 | A double pickup and a retried pickup each give exactly one item | end-to-end rows in server/test/loot_e2e_test.go: a take grants each item of a pouch once, one item event per item under its own key; a grant retried under an item's key, regrouped beside a new one, answers its stored reply and adds nothing. The world's own tests take the same item over and over and refuse every take but the first (loot/ground_test.go) | `make test`, in CI |

Before the playtest with people:

- [ ] `make up` from a clean clone, `make smoke` green
- [ ] four accounts created, one per tester, on the same LAN: each opens `http://<the host's LAN address>:4173`, the client served by nginx under `make up` (the page and the server share an origin)
- [ ] `/metrics` scraped or the bot's report run at the end for the tick p99
- [ ] the crash test and the loot rows green on the commit being played (`make test`)

## Session record

This record is from the 2D game. The 3D game's bots have played three
40-minute runs of four bots, with every tick's p99 at 0.5 ms and three of four
promoted in the last (#154); a full session for the 3D game is still to run.

Run on 2026-10-22 against `make up` (commit `8bb7244`), on the developer's
Windows machine with Docker Desktop, with four bots and no human players
(none were available; the bots are the record). The game server ran the
whole session without a restart, a warning or an error in its log.

```txt
proof session: 4 bots for 30m0s against http://localhost:8080

bot1010140     kills 467  pickups 176  deaths  0  hops   7  chat  53  messages   39395  refused   0  reconnects 0  login failures 0
bot1010141     kills 470  pickups 180  deaths  2  hops   7  chat  54  messages   39395  refused   0  reconnects 0  login failures 0
bot1010142     kills  18  pickups  14  deaths  7  hops  15  chat  52  messages   38730  refused   0  reconnects 0  login failures 0
bot1010143     kills 443  pickups 329  deaths  0  hops   5  chat  54  messages   39499  refused   0  reconnects 0  login failures 0
total          kills 1398  pickups 699  deaths  9  hops  34  chat 213  messages  157019  refused   0  reconnects 0  login failures 0

cave     ticks    36245  p50 0.25 ms (bucket ≤ 0 ms)  p99 0.50 ms (bucket ≤ 0 ms)  overruns 0
forest   ticks    36245  p50 0.34 ms (bucket ≤ 0 ms)  p99 1.48 ms (bucket ≤ 2 ms)  overruns 0
town     ticks    36245  p50 0.25 ms (bucket ≤ 0 ms)  p99 0.50 ms (bucket ≤ 0 ms)  overruns 0
all      ticks   108735  p50 0.27 ms (bucket ≤ 0 ms)  p99 0.97 ms (bucket ≤ 1 ms)  overruns 0
```

Two things the bot of that commit printed wrong, fixed since:

- **"kills"** counted every `ExpGained`, so a party kill counted once per member on the map, and a death's EXP loss once more. The bot now counts its own killing blows.
- **"bucket ≤ 0 ms"** is the 0.5 ms bucket, rounded to whole milliseconds.

| # | Criterion | Result |
|---|-----------|--------|
| 1 | 30 to 60 minute session, 3 to 4 players | 30 minutes, 4 bots: 1,398 EXP awards (the "kills" above), 699 pickups, 9 deaths with respawns in the town, 34 map changes, 213 chat lines, a party of four, 157,019 messages received, 0 refused commands, 0 disconnects; the bowman bot that kept walking into the mushrooms died seven times and came back each time |
| 2 | Tick p99 under 25 ms | forest 1.48 ms, town and cave 0.50 ms, all maps 0.97 ms; 0 overruns in 108,735 ticks (the histogram's 25 ms bucket was never reached, so the real p99 is at most the 2 ms bucket's upper edge) |
| 3 | A hard kill never creates or loses an item | `TestCrashDuringPickups` green in `make test` on this commit |
| 4 | Double and retried pickups give one item | the D1/D2/D5 rows of `TestLootAndKeep` green in `make test` on this commit |

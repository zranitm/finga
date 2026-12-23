# Quality

How well the game has to run, for every feature. The numbers are targets for a full channel of a region unless a row says otherwise.

| Area | Requirement | Status |
| --- | --- | --- |
| Capacity | 150 players in one channel of a region. | Designed for. A test with 150 bots in one channel has run, in a region with about 25 mobs, far fewer than the 400 of the target; not yet shown at full size. |
| Smoothness | The world updates 20 times a second, with 99% of updates computed in under 20 ms on a full channel with about 400 mobs. | Designed for; no update time recorded from the 150-bot test, so not yet shown at full size. |
| Bandwidth | Under 40 kB/s down for each player in a busy fight with 150 in view. | Missed in the last 150-bot test (61 to 64 kB/s in the busiest second); reduced since, and not tested again at full size. |
| Lag | Playable up to 200 ms ping. | A proposed starting value, untested. |
| Items and gold | Anything in a player's inventory, equipment or wallet is never lost or duplicated, even when the server crashes. Drops still on the ground, and loot or gold not yet saved, can be lost. | Tested on every change. |
| Other progress (position, health, energy, EXP within a level, quest counts) | A crash loses at most about 30 seconds of it. A database outage at the time of the crash can lose more. | Built: saved every 30 seconds, and at once after big changes such as a level, a promotion or a quest. |
| Deploy | One disconnect of 30 to 60 seconds, then the client reconnects by itself. | Built. |
| Disaster (the server's disk is lost) | At most one day lost. | A nightly backup. |
| Uptime | No target while the game is a demo that is torn down between showings. | None. |
| Platforms | The latest desktop Chrome, Edge, Firefox and Safari. No mobile or console. | Only Chrome is tested. |

A feature's own page states a limit only when it differs from these, such as the 15v15 battlefield.

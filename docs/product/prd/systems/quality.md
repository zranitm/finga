# Quality

How well the game has to run, for every feature. The numbers are targets for a full channel of a region unless a row says otherwise.

| Area | Requirement | Status |
| --- | --- | --- |
| Capacity | 150 players in one channel of a region. | Designed for; not yet shown by a full-size test. |
| Smoothness | The world updates 20 times a second, with 99% of updates computed in under 20 ms on a full channel with about 400 mobs. | Designed for; not yet shown by a full-size test. |
| Bandwidth | Under 40 kB/s down for each player in a busy fight with 150 in view. | A target; no full-size run recorded. |
| Lag | Playable up to 200 ms ping. | A proposed starting value, untested. |
| Items and gold | Never lost or duplicated, even when the server crashes. | Tested on every change. |
| Other progress (position, EXP, quests) | A crash loses at most about 30 seconds. A database outage at the time of the crash can lose more. | Built: saved every 30 seconds. |
| Deploy | One disconnect of 30 to 60 seconds, then the client reconnects by itself. | Built. |
| Disaster (the server's disk is lost) | At most one day lost. | A nightly backup. |
| Uptime | No target while the game is a demo that is torn down between showings. | None. |
| Platforms | The latest desktop Chrome, Edge, Firefox and Safari. No mobile or console. | Only Chrome is tested. |

A feature's own page states a limit only when it differs from these, such as the 15v15 battlefield.

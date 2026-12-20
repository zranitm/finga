# I4. PvP rating and ranks: journey

PRD: [I4. PvP rating and ranks](../../prd/pvp/i4-pvp-rating.md)

```mermaid
flowchart TD
  start([Player opens Arena window]) --> play(See each mode card)
  play --> board(Open Leaderboard tab)
  board --> top[Top 100 placed, own place below]
  play --> queue(Queue and play a rated match)
  queue --> mode{Which mode?}
  mode -- 15v15 --> unrated[Result only, no rating]
  mode -- 1v1 or 3v3 --> moved[Rating moves by result]
  moved --> placed{Five matches played?}
  placed -- no --> placing[Rank shows Placing]
  placed -- yes --> rank[Rank shown]
  rank --> higher{Reached Silver or higher?}
  higher -- first time --> piece[Account gets rank outfit piece]
  higher -- no --> shown[Result shows rating change]
  placing --> shown
  piece --> shown
  unrated --> done([Back to the game])
  shown --> done
```

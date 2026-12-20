# I4. PvP rating and ranks: journey

PRD: [I4. PvP rating and ranks](../../prd/pvp/i4-pvp-rating.md)

## The Arena window

```mermaid
flowchart TD
  start([Player opens Arena window]) --> play(See each mode card)
  play --> board(Open Leaderboard tab)
  board --> top[Top 100 placed, own place below]
  top --> done([Back to the game])
  play --> queue(Queue for a match)
  queue --> next([Play the match, see I1])
```

## After a match

```mermaid
flowchart TD
  start([Match ends]) --> mode{Which mode?}
  mode -- 15v15 --> norate[Result shown, no rating change]
  mode -- 1v1 or 3v3 --> stored{Result recorded in time?}
  stored -- no --> norate
  stored -- yes --> moved[Rating moves, a leaver counts a loss]
  moved --> placed{Five matches played?}
  placed -- no --> placing[Rank shows Placing]
  placed -- yes --> rank[Rank shown]
  rank --> higher{Silver or higher, piece not owned?}
  higher -- yes --> piece[Account gets rank outfit pieces]
  higher -- no --> shown[Result shows rating change]
  placing --> shown
  piece --> shown
  norate --> won{Won without leaving?}
  shown --> won
  won -- yes --> feat[Account may earn win-count piece]
  won -- no --> done([Back to the game])
  feat --> done
```

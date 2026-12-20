# B2. Movement and presence: journey

PRD: [B2. Movement and presence](../../prd/world-and-movement/b2-movement-and-presence.md)

```mermaid
flowchart TD
  start([On a map]) --> keys(Hold direction keys or jump)
  keys --> speed{Within allowed speed?}
  speed -- no --> held[Server holds player back]
  speed -- yes --> moves[Character moves at once]
  held --> moves
  moves --> solid{Wall, mob or map edge ahead?}
  solid -- yes --> blocked[Movement stops there]
  solid -- no --> free[Walks on over hills]
  moves --> act(Attack or use a skill)
  act --> go[Movement carries on]
  moves --> seen[Others see the character with name label]
  seen --> done([Others see join, leave and moves])
  blocked --> done
  free --> done
  go --> done
```

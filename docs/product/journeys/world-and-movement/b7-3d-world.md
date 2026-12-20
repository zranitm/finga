# B7. 3D world: journey

PRD: [B7. 3D world](../../prd/world-and-movement/b7-3d-world.md)

## Playing in the world

```mermaid
flowchart TD
  start([Enter the 3D world]) --> view[Camera above and behind]
  view --> walk(Walk with the arrow keys)
  walk --> face[Character faces its way]
  face --> cover{Something between camera and player?}
  cover -- yes --> fade[It fades or opens round the player]
  cover -- no --> clear[View stays as is]
  fade --> aim
  clear --> aim[Nearest mob locked]
  aim --> tab(Press Tab)
  tab --> next[Next closest mob locked]
  next --> hit(Attack or use a skill)
  hit --> lock{Mob locked?}
  lock -- yes --> toward[Aimed at the locked mob]
  lock -- no --> facing[Aimed the way player faces]
  toward --> done([Fight on])
  facing --> done
```

## Mob attacks

```mermaid
flowchart TD
  wind([A mob winds up]) --> area[Red area drawn on the ground]
  area --> step(Step out of the area)
  step --> out{Out before the hit?}
  out -- yes --> safe([Not hit])
  out -- no --> struck([Hit lands])
```

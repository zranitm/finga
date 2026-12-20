# B15. Climbing: journey

PRD: [B15. Climbing](../../prd/world-and-movement/b15-climbing.md)

## Climbing and the top

```mermaid
flowchart TD
  start([Out of combat, at a wall]) --> push(Push into it)
  push --> climbable{Climbable and too tall to jump?}
  climbable -- no --> nograb[No grab]
  climbable -- yes --> held{Pushed for a moment?}
  held -- no --> nograb
  held -- yes --> grab[Player grabs the wall]
  grab --> move(Push up, down or along)
  move --> top{At the top?}
  top -- no --> move
  top -- yes --> pull[Pulls up onto it]
  pull --> stand([Standing on top])
  move --> jump(Press jump)
  jump --> off[Pushes off the wall]
  off --> fly([May fly, see B14])
```

## Letting go and monsters

```mermaid
flowchart TD
  grab[On the wall] --> fall[Player falls]
  fall --> ended([Back on the ground])
  grab -. "hit · status hold · attack · skill" .-> fall
  grab --> reach{Can a monster reach them?}
  reach -- yes --> fights[Monster fights as usual]
  reach -- no --> three[After 3 s monster turns away]
  three --> home[Walks home at full HP, shows Evade]
  home --> safe([Climbing gains nothing])
```

# C5. Skills: journey

PRD: [C5. Skills](../../prd/combat-and-progression/c5-skills.md)

## Spending points and setting the bar

```mermaid
flowchart TD
  start([Skill point badge on HUD]) --> open(Open skill window)
  open --> list[Class and earlier class skills listed]
  list --> hover(Hover a skill)
  hover --> card[Card shows points and next evolution]
  card --> add(Press plus to stage a point)
  add --> choice{Apply or undo?}
  choice -- undo --> back[Staged points returned]
  choice -- apply --> applied[Points take effect]
  back --> list
  applied --> evolve{Evolution total reached?}
  evolve -- yes --> evolved[Skill turns into evolved form]
  evolved --> announce[Combat channel announces it]
  evolve -- no --> drag(Drag active skill to the bar)
  announce --> drag
  drag --> bar([Skill sits on the bar])
```

## Using a skill, and refusals

```mermaid
flowchart TD
  bar([Skill on the bar]) --> press(Press the skill key)
  press --> ok{Energy, cooldown ready, alive?}
  ok -- no --> refused[Refused with a short notice]
  ok -- yes --> cast[Energy spent, cooldown starts]
  cast --> town{In a town?}
  town -- yes --> nobody[Plays but lands on no one]
  town -- no --> lands[Hits or misses by combat rules]
  nobody --> done([Skill done])
  lands --> done
  refused --> bar
  passive(Passive skill with a point) --> always[Works without being pressed]
```

# B14. Flight: journey

PRD: [B14. Flight](../../prd/world-and-movement/b14-flight.md)

## Taking off and gliding

```mermaid
flowchart TD
  start([Out of combat on the land]) --> how{How does it start?}
  how -- jump again in the air --> beat(Press jump for a wingbeat)
  how -- drop of 4 m or more --> open[Wings spread by themselves]
  beat --> wings[Wings spread, player rises]
  wings --> more{Third beat used?}
  more -- no --> beat
  more -- yes --> glide[Sink slowly at sprint speed]
  open --> glide
  glide --> steer(Steer with move keys)
  steer --> glide
  glide --> attack(Press attack)
  attack --> dive[Dive straight down]
  dive --> land[Strike mobs within 3 m]
  land --> fight([Fight starts])
  glide --> ground[Land on what is below]
  ground --> done([Back on foot])
```

## Interruptions

```mermaid
flowchart TD
  start([Player wants to fly]) --> where{Out of combat on the land?}
  where -- no --> nowings[No wings]
  where -- yes --> glide[Gliding]
  glide --> mob{Can a monster reach them?}
  mob -- no --> giveup[Monster gives up]
  mob -- yes --> glide
  glide -. "landing · hit · hit something · skill · status hold" .-> falls[Falls the rest of the way]
  falls --> ends([Flight over])
```

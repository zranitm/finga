# C20. Skill traits: journey

PRD: [C20. Skill traits](../../prd/combat-and-progression/c20-skill-traits.md)

## Choosing a trait

```mermaid
flowchart TD
  start([Open the skill window]) --> grid[Grid of icons, trait buttons under each]
  grid --> hover(Hover a trait button)
  hover --> card[Trait card compares numbers]
  card --> click(Click the extra trait)
  click --> evolved{Skill at its last evolution?}
  evolved -- no --> locked[Locked, card says points needed]
  evolved -- yes --> fight{In combat?}
  fight -- yes --> dimmed[Refused, buttons dimmed]
  fight -- no --> set[Trait changes at once, no cost]
  set --> mark[Key shows trait mark and tooltip]
  mark --> next([Counts from the skill's next use])
  locked --> grid
  dimmed --> grid
```

## Combat and other limits

```mermaid
flowchart TD
  kinds{Skill kind?} -- break-free, block or passive --> none([No traits])
  kinds -- active with points --> two([Two traits, default chosen])
  act([Hit, miss, dodge or damage taken]) --> incombat[In combat for 5 s]
  incombat --> clear([Traits can change again])
  incombat -. "town" .-> clear
```

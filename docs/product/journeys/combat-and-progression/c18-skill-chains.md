# C18. Skill chains: journey

PRD: [C18. Skill chains](../../prd/combat-and-progression/c18-skill-chains.md)

## A key turning into its follow-up

```mermaid
flowchart TD
  start([Root skill on a skill bar key]) --> cond{Follow-up condition holds?}
  cond -- no --> root[Key shows the root]
  cond -- yes --> point{Follow-up has a point and is off cooldown?}
  point -- no --> root
  point -- yes --> first{Two follow-ups ready?}
  first -- yes --> listed[First listed takes the key]
  first -- no --> one[That follow-up takes the key]
  listed --> glow[Key shows its icon with a glowing frame]
  one --> glow
  glow --> press(Press the key)
  press --> server{Server confirms the condition?}
  server -- no --> refused[Follow-up refused]
  server -- yes --> used[Follow-up is used]
  refused --> root
  used --> back([Key goes back to the root])
  root --> wait([Wait for a condition])
```

## Arranging and reading chains

```mermaid
flowchart TD
  open([Open the skill window]) --> panel[Chains panel shows each chain]
  panel --> card(Hover a root icon)
  card --> shown[Card lists follow-ups and conditions]
  open --> drag(Drag a root onto a key)
  drag --> own{Is it a follow-up?}
  own -- yes --> nokey[Follow-up can't take its own key]
  own -- no --> ride[Follow-ups ride along on the key]
  nokey --> drag
  ride --> bar([Skill bar saved])
```

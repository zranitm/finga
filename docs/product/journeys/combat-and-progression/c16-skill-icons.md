# C16. Skill icons and cooldowns: journey

PRD: [C16. Skill icons and cooldowns](../../prd/combat-and-progression/c16-skill-icons.md)

```mermaid
flowchart TD
  start([Skill bar or skill window]) --> icons[Skills shown as icon tiles]
  icons --> drag(Drag a skill to a key)
  drag --> carries[Icon follows the pointer]
  carries --> placed[Skill placed or keys swapped]
  icons --> hover(Point at a key)
  hover --> named[Name shown]
  icons --> usable{Energy and points enough?}
  usable -- no --> grey[Icon greyed]
  usable -- yes --> press(Use the skill)
  press --> cool[Shade sweeps, seconds counted]
  cool --> left{Under 1 second left?}
  left -- no --> whole[Whole seconds shown]
  left -- yes --> tenths[Tenths shown]
  whole --> ready
  tenths --> ready[Icon flashes once]
  ready --> done([Skill ready again])
  start --> credits(Open Settings, Credits)
  credits --> authors([Icon authors named])
```

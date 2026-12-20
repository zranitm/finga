# C5. Skills

- **Feature:** C5. Skills
- **Group:** C. Combat and progression
- **Priority:** P1
- **Status:** Draft

**Story:** As a player, I put skill points into the skills I want, watch them evolve, and use them in combat.

## Use cases

- **Earn skill points.** Each level-up gives 5 skill points.
- **See unspent points.** The HUD shows a badge while skill points are unspent.
- **Open the skill window.** The skill window (K) lists every skill the character can learn: their class's, and every earlier class's, so Beginner skills always.
- **Read a skill.** Each skill shows its points, what each point adds, its next evolution, and how many points that needs. Since C20 the window is a grid of icons, and these show on a card when the player hovers over a skill.
- **Stage and apply points.** Points are staged with **+** and take effect on **Apply**; **Undo** returns them (proposal).
- **Evolve a skill.** Reaching an evolution total turns the skill into its evolved form at once, keeping every point. The combat channel announces it.
- **Fill the skill bar.** Active skills go on the skill bar (eight keys, Q W E R A S D F by default, B6) by dragging them from the skill window.
- **Use a skill.** Pressing a skill's key uses it: it costs energy (C14) and starts its cooldown.
- **Fight with skills.** A skill hits or misses by the combat rules, and its damage or effect follows the character's stats.
- **Mix with basic attacks.** Using a skill is an action: one at a time with basic attacks, and the two can cut each other short (C9).
- **Use passive skills.** A passive skill works while it has at least one point.
- **Practise in town.** In a town every skill can be used, damaging ones too, and plays, costs energy and starts its cooldown as anywhere.

## Edge cases

- **Unspent points are kept.**
- **A skill is refused,** with a short notice, without enough energy, during its cooldown, or while dead.
- **In a town a skill lands on no one** (see C3 towns).
- **Evolution totals and forms come from game data** and can change without a code change (Systems → Classes and skills).

## Not in this feature

- Skill resets (none for now).
- The skill sets of the first classes, which are content defined per class.

## Rules

[Systems → Classes and skills](../systems/classes-and-skills.md) and [Systems → Combat](../systems/combat.md)

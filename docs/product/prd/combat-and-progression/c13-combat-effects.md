# C13. Combat effects

- **Feature:** C13. Combat effects
- **Group:** C. Combat and progression
- **Priority:** P1
- **Status:** Draft

**Story:** As a player, every hit I land feels solid and every skill looks like itself, so chaining attacks, skills, and cancels for the most damage is satisfying. Grinding and that combat are the game's main experience.

## Use cases

- **Feel hits land hard.**
  - **Hit-stop:** when the player's own hit lands, their pose and the mob freeze for a moment, about 0.05 seconds.
  - **Impact sparks** burst where a hit lands, on mobs and players alike. Physical hits spark white and magic hits violet. A crit bursts bigger, and a MISS shows a small grey puff.
  - **Damage numbers** pop in with a bounce. Crits are bigger, and quick hits in one spot stack upward instead of overlapping, whether they land on one foe or several piled together.
  - **A ranged hit shows as its arrow, orb or stone gets there:** its spark, its number and the shooter's hit-stop wait for the drawn shot to reach the target, so the hit shows where and when it visibly lands.
- **Tell each class's basic attack by its look.**
  - the Beginner's short swing;
  - the Warrior's heavy, wide arc;
  - the Thief's quick, thin slash;
  - the Bowman's arrow with a trail;
  - the Magician's glowing orb.
- **Tell each skill by its look.**
  - Strike: a heavy overhead arc.
  - Throw: a spinning stone that can be seen flying.
  - Spark: a zig-zag bolt.
  - Slash Blast: a wide sweep.
  - Double Stab: two quick flashes.
  - Power Shot: a thick arrow with a trail.
  - Fire Arrow: a burning arrow that bursts.
  - Heal: rising sparkles.
  - The buffs: an aura in the buff's colour.
- **See each evolution look stronger than the last.** Crushing Blow cracks the ground, Volley throws three stones, and Arc's lightning leaps between foes.
- **See effects within the action's beats.** They are strong through the strike, gone by the time the pose is back to ready (C11).
- **See the cancel hint.** Right after the player cuts an action short with a cancel, an afterimage of the pose they cut off drifts back from behind the new one and fades. It reads on any map.
- **Get art and sounds later.** Every effect has a name. Sheet animations, and sounds, can later be dropped in for any effect without a code change.

## Edge cases

- **Hit-stop is drawing only:** the timing of actions and cancels never shifts.
- **The server's hit timing is unchanged** for a ranged hit; only the drawing waits. A target gone by then still gets its number where it was last seen.
- **The cancel hint shows only after a cancel,** never before one, so it confirms a cancel without hinting at when to press. Only that player sees it.
- **Until art and sounds are added,** the drawn version shows, and nothing plays a sound.
- **Effects are drawing only** and change no hit, damage, or timing.

## Not in this feature

- Screen shake.
- A combo counter.
- Attack animation frames for characters, which come with an art pass.
- Sounds themselves, and a volume setting, which come with the first sounds.

## Rules

[Systems → Combat → What players see](../systems/combat.md)

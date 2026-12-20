# C17. A fuller skill roster

- **Feature:** C17. A fuller skill roster
- **Group:** C. Combat and progression
- **Priority:** P1
- **Status:** Agreed

**Story:** As a player, my class has more than a couple of attacks. I can close in on a mob, get out of trouble, control a pack, and buff myself or my party, so each fight plays out differently and my class feels like its own.

## Use cases

- **Get 22 new skills.** Five for each first class, plus two for the Beginner, which every class keeps after promotion. They replace the "placeholder" note on each class's first two skills, which stay as they are.
- **Grow into the kit.** Each new skill takes its first point from the level the table gives, so a class grows into its kit up to the level cap of 30.
- **Carry six actives.** Players choose which six actives to carry. Since B6's key bindings the bar has eight. Skill chains (C18) put follow-ups on their root's key, so six keys carry most of a class's kit.

| Class | Skill | Kind | What it does | From level |
| --- | --- | --- | --- | --- |
| Beginner | Lunge | Approach | Lunges up to 4 m at the locked mob, then swings | 3 |
| Beginner | Roll Back | Escape | Rolls 4 m back, dodging for 0.4 s | 5 |
| Warrior | Charge | Approach | Rushes up to 7 m at the locked mob, hitting and stunning the first mob it meets for 1.5 s | 12 |
| Warrior | Ground Slam | Control | Slams the ground, hitting up to 6 mobs around and knocking them down | 15 |
| Warrior | War Cry | Buff | Raises physical and magic attack for the Warrior and their party nearby, for 30 s | 18 |
| Warrior | Taunt | Control | Makes every mob within 6 m attack the Warrior for 5 s | 20 |
| Warrior | Toughness | Passive | More max HP | 10 |
| Thief | Shadow Step | Approach | Steps behind the locked mob within 8 m, then strikes | 12 |
| Thief | Smoke Bomb | Escape | Leaps 5 m back, dodging for 0.5 s, and the mobs chasing the Thief lose sight of them for 2 s | 15 |
| Thief | Flurry | Damage | Five quick stabs at what's in front | 18 |
| Thief | Poison Blade | Buff | For 20 s, every hit also poisons, hurting for 4 s | 20 |
| Thief | Keen Edge | Passive | A higher critical rate | 10 |
| Bowman | Disengage | Escape | Leaps 5 m back, dodging for 0.4 s, and knocks the nearest mob in front back 2 m | 12 |
| Bowman | Pinning Shot | Control | A shot that pins its mob in place for 3 s | 15 |
| Bowman | Arrow Rain | Damage | Three waves of arrows on a circle round the locked mob | 18 |
| Bowman | Eagle Eye | Buff | Higher accuracy and critical damage, for 30 s | 20 |
| Bowman | Archery | Passive | More physical attack | 10 |
| Magician | Blink | Mobility | Blinks 6 m the way the Magician walks, or back if standing, dodging as it goes | 12 |
| Magician | Frost Nova | Control | Freezes up to 6 mobs around for 2 s | 15 |
| Magician | Barrier | Buff | A shield that soaks damage, for 10 s | 18 |
| Magician | Meteor | Damage | After a short wind-up, a meteor hits a circle round the locked mob and knocks it down | 20 |
| Magician | Arcane Mind | Passive | More magic attack | 10 |

- **Dodge.** Escape skills and Blink give a dodge: for a moment, mobs' attacks pass through the player, who shows faded.
- **Control mobs.** Control on mobs is now part of C19, Abnormal statuses, which also covers mobs' statuses on players:
  - **Stun and freeze:** the mob can't move or attack.
  - **Pin:** the mob can't move, but still attacks what it reaches.
  - **Knockdown:** as three quick hits do today.
  - **Knockback:** the mob is pushed away.
  - **Taunt:** the mob attacks the taunter.
  - **Losing sight:** the mob stops chasing.
  - Each shows on the mob: stars, ice, roots, and so on.
- **Buff the party.** Party buffs (War Cry) reach party members within 8 m of the Warrior.
- **Poison.** It hurts once a second for its 4 s and shows green on the mob. Its damage counts as the Thief's, for kills and EXP.
- **Shield.** Barrier's shield shows as a bubble round the Magician and a pale bar over their HP. Damage takes the shield first.
- **Every new skill** has its icon (C16), costs 2 or 3 energy, has a cooldown, and evolves once at 10 points into a stronger form.

## Edge cases

- **Approach skills need a lock.** With none, they go the way the player faces, as far as they reach.
- **Moving skills stop** at walls, rocks, and the map's edge, and an approach stops at its mob.
- **The dodge is a skill on a cooldown,** not a dash key, so the no-dash rule stands for plain movement.
- **Elites and bosses shrug off** stuns, pins, knockdowns, and knockbacks, as they shrug off knockdowns today. Taunt and losing sight still work on them.
- **Fairness:** the server moves players and mobs, applies every effect, and decides every hit, as for today's skills.

## Not in this feature

- Skill traits, and the skill window's new layout: [C20. Skill traits](./c20-skill-traits.md)
- More than six keys.
- Second promotions and their skills.
- Effects on other players outside PvP matches. In a match they work on enemies as on mobs (I1).

## Rules

[Systems → Classes and skills](../systems/classes-and-skills.md) and [Systems → Combat](../systems/combat.md)

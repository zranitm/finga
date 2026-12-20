# C15. Target lock

- **Feature:** C15. Target lock
- **Group:** C. Combat and progression
- **Priority:** P1
- **Status:** Agreed

**Story:** As a player, I lock onto a mob and my attacks and skills go to it, wherever I'm facing or walking. I can switch to the next mob with one key, so I fight a pack on my own terms and move freely while I do.

## Use cases

- **Get an auto-lock.** With nothing locked, the game locks the nearest living mob on screen, measured across the ground. It may be in any direction, behind the player included.
- **Keep the lock.** The lock stays on that mob until it dies, leaves the screen, or the player switches. So a locked mob is always one the player can see.
- **Lock again at once.** When the lock ends, the nearest mob is locked again at once.
- **Switch with Tab.** Tab, by default (B6), locks the next closest mob: the nearest one other than the current lock.
  - Each Tab after it goes one farther out: to the nearest mob not yet locked since that first Tab.
  - Once every mob on screen has had a turn, the next Tab starts again from the nearest.
  - It counts the mobs on screen, in every direction.
- **Aim at the lock.** A basic attack or skill aims at the locked mob, not the way the player faces.
- **Hit everything in an arc or area.** An arc or an area still hits every mob it covers, not only the locked one.
- **Face the lock for the strike.** A basic attack or a skill turns the player toward the lock for its strike only. Once it has struck, they face the way they walk again, while the rest of a skill plays.
- **See the lock.** The locked mob has a gold ring on the ground under it, plus the gold outline that marked the auto-aim's pick before.
- **Read the target window.** It sits at the top centre of the screen, under the match bar when one shows. The field boss's bar is in the right column, so the window is never mistaken for a boss's HP.
  - It shows the locked mob's name, level, an Elite tag for an elite, and its HP as a bar with numbers.
  - Under the HP, it shows the mob's stats: attack (physical or magic), defense, magic defense, accuracy, and evasion. Pointing at a stat shows its full name, as the Character window names it.
  - It looks like the player's own status frame. A red edge and a red ✕ mark it as an enemy, where the player's frame and the party's have a green edge and a green dot.
  - It updates as the mob is hit, and moves with Tab.
  - For the field boss it shows too, since the boss bar carries no stats.

## Edge cases

- **A mob that comes closer doesn't take the lock.**
- **Walls and ledges don't hide a mob from the lock,** as they don't hide players from mobs.
- **Tab never goes back** to a mob it has had, even as the pack moves and the distances change.
- **Tab starts afresh.** Attacking, using a skill, or losing the lock starts the next Tab afresh, from the nearest mob other than the lock.
- **Nothing locked.** A basic attack or skill goes the way the player faces.
- **Out of reach.** A target out of the action's reach is still aimed at, so the swing or shot goes toward it and misses. The player closes in.
- **Heal works as before.**
- **Only the player sees their own lock.**
- **The target window hides** when nothing is locked.
- **No new reach or power.** The server still decides every hit from the aim it's sent, and walking already lets a player face any way. So a lock gives no reach or power a player couldn't get by turning.

## Not in this feature

- Locking with the mouse, or locking NPCs, or players outside PvP matches. In a match the lock takes enemy players by the same rules (I1).
- Bosses taking the lock first: the lock goes by distance.
- Seeing other players' locks.

## Rules

[Systems → Combat → Aiming](../systems/combat.md), and [Controls](../../journeys/controls.md).

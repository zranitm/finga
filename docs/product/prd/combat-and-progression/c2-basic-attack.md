# C2. Basic attack

- **Feature:** C2. Basic attack
- **Group:** C. Combat and progression
- **Priority:** P0
- **Status:** Draft

**Story:** As a player, I can attack mobs and see the damage I deal.

## Use cases

- **Attack the locked mob.** An attack goes to the locked mob (C15).
- **Attack with nothing locked.** The attack goes the way the character faces.
- **Hit what the shape covers.** An attack hits the mobs its shape covers: an arc in front for melee, a lane for a shot.
- **Deal damage by stats.** Damage depends on the attacker's and the target's stats.
- **See the damage.** Damage numbers appear above the target.

## Edge cases

- **The swing turns the character** for its swing only.
- **Every player sees the same result,** and damage can't be faked.

## Rules

[Systems → Combat](../systems/combat.md)

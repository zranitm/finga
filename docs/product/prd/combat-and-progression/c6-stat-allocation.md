# C6. Stat allocation

- **Feature:** C6. Stat allocation
- **Group:** C. Combat and progression
- **Priority:** P1
- **Status:** Draft

**Story:** As a player, I spend points at each level-up on the stats I choose, to build the character I want.

## Use cases

- **Earn points.** Each level-up gives 5 stat points.
- **See unspent points.** While points are unspent, the HUD shows a badge with the count, and the character window shows a **+** beside each primary stat.
- **Spend freely.** Points can go into any of the five stats, with no limit per stat and no class restriction.
- **Stage a point.** Pressing **+** stages a point.
- **Preview.** Before Apply, the window shows what the staged points would change in the derived stats (proposal).
- **Apply or undo.** Nothing changes until **Apply**; **Undo** returns every staged point. Applied points take effect at once, in combat and in the window, and stay until a reset.
- **Auto-assign.** A button in the window spends the unspent points by the class's recommended split. A Settings option, off by default, does the same at every level-up.
- **Reset.** A reset returns every spent point to unspent.

## Edge cases

- **Unspent points are kept** across maps, deaths, and logouts.
- **Auto-assign doesn't work for a Beginner,** who has no class yet and spends their own points. This holds for both the button and the Settings option.
- **Each character has one free reset.**
- **Later resets cost currency,** more at higher levels, once currency exists (F1).
- **A fresh start:** this feature ships with an empty game. Existing accounts and characters are removed rather than converted, since the game is still in private testing.

## Not in this feature

- Skill points (C5).
- Stat requirements on equipment are in Items and D3.

## Rules

[Systems → Progression](../systems/progression.md)

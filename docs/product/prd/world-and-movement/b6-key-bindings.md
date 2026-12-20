# B6. Key bindings

- **Feature:** B6. Key bindings
- **Group:** B. World and movement
- **Priority:** P0
- **Status:** Agreed

**Story:** As a player, I set every key the way I like it in Settings. Out of the box my right hand walks on the arrows, and my left hand has my skills under it, on Q W E R and A S D F.

## Use cases

- **Play on one default layout,** in place of the Classic and WASD presets:

  | Action | Default key |
  | --- | --- |
  | Walk up, down, left, and right on screen; two together walk diagonally | Arrow keys |
  | Jump | Space |
  | Switch between walking and sprinting out of combat (B11) | Left Shift |
  | Attack | X |
  | Lock the next closest mob (C15) | Tab |
  | Talk to an NPC in reach, or enter the portal the player stands in | Z |
  | Open the pouches and boxes in reach; again to take all (D1) | T |
  | Drink an HP potion | 1 |
  | Skills on the skill bar's eight keys | Q, W, E, R, A, S, D, F |
  | Inventory | I |
  | Character window | C |
  | Skill window | K |
  | Party | P |
  | Quest log | J |
  | Map | M |
  | Zoom the camera in and out (B12) | = and −, besides the mouse wheel |
  | Arena window (I1) | V |
  | Wardrobe (D8) | O |
  | Open the chat; send or close it while typing | Enter; Esc |
  | Close the top window | Esc |

- **Use eight skill keys.** The skill bar has eight keys, up from six. Players drag skills onto them as before, and chains turn them into follow-ups (C18).
- **Open the key-binding window** from a Key bindings button in Settings. It lists every action, grouped: Movement, Combat, World, and Windows. Each shows its key.
- **Rebind a key.** Clicking an action's key and pressing another key binds it.
- **Swap keys.** A key that another action has swaps the two, and the window says what moved, such as "Q is now Attack; Skill 1 moved to X."
- **Bind a modifier.** Shift, Ctrl and Alt on their own can be bound, and the game's other keys still work while one is held.
- **Reset to default.** Puts every key back, after a confirm.
- **Read keys by your keyboard's names.** Keys show by the names on the player's keyboard where the browser can tell them, so a French keyboard shows A where its key sits. Otherwise they show US names. The skill bar shortens long ones, such as LShift for Left Shift.
- **See changes at once.** A change applies at once, in the game too, and is kept with the account, so it follows the player to another browser.
- **Read the bindings everywhere.** Every key the game names reads the bindings: the skill bar's keys, the potion's key, the hint to talk or enter a portal, and the skill window's tips.
- **Aim by lock.** Attacks and skills go to the locked mob, and the lock key switches it (C15). No mouse aiming.

## Edge cases

- **One key per action.**
- **Cancel a rebind.** Esc, or a click elsewhere, cancels.
- **Fixed keys.** Enter opens the chat and Esc closes windows, so a player can never lock themselves out of either. They show in the list, greyed.
- **Keys not allowed.** Keys the browser keeps for itself (F5, F11, F12), and the Windows or Command key. The window says why.
- **Ctrl warning.** With Ctrl bound, the window warns that Ctrl with other keys can trigger browser shortcuts, such as Ctrl+W closing the tab.
- **Settings open.** While Settings is open, the game's keys do nothing, a key held as it opens included, and Esc closes it.

## Not in this feature

- Two keys for one action.
- Key combinations, such as Shift and a letter.
- More than eight skill keys: twelve, with Z X C V, may come later.
- Gamepads.

## Rules

[Controls](../../journeys/controls.md).

# F4. Direct trade: journey

PRD: [F4. Direct trade](../../prd/economy/f4-direct-trade.md)

**Entry point:** two players are on the same map, within 10 m of each other, and neither is in combat or in a trade.

## Steps

1. **The first player opens the Party window.** The Nearby list shows the players on the map, sorted by name, or "Nobody else on this map." Each row has **Trade** beside **Invite**. *PRD: Ask for a trade.*
2. **The first player clicks Trade.** Their Trade window opens: "Waiting for {name} to answer…", with a **Cancel** button.
3. **The second player sees a toast,** "{name} invites you to trade ({N}s)", with **Accept** and **Decline**. They have 30 seconds. *PRD: Accept or let it lapse.*
4. **The second player clicks Accept.** The Trade window opens for both, titled "Trade with {name}", with two columns, "You offer" and "{name} offers".
5. **Each player makes an offer.** *PRD: Offer.*
   - **Items:** in the collapsed "Your bags" section each item has an **Offer** button, disabled once 8 are offered. An offered item shows in the player's column, with a count box for a stack and an × to take it back.
   - **Gold:** a number box, committed on blur or Enter, capped at the player's balance.
   - The other player's column is read-only: their items and "Gold N". Hovering any item shows its stars and rolled stats.
6. **Each player clicks Lock.** The status line says "You locked your side." and, for the other, "{name} locked their side." *PRD: Lock, then confirm.*
7. **Each player clicks Confirm,** once both are locked. The status says "You confirmed." and "{name} confirmed."
8. **The second confirmation lands.** The swap runs: both inventories and both balances change together. Each player sees their inventory change, their balance change, the toast "Trade complete." and the window close. *PRD: Swap.*

## Branches

- **Any change to either offer** unlocks and unconfirms both sides. *PRD edge case: Any change to either side unlocks both.*
- **Confirm before both are locked:** "Both of you lock your side before either confirms."
- **A tab with no room, or too little gold, at the swap:** the trade stays open and unlocked, and each player reads "Your Equip tab is full." (or "{name}'s Equip tab is full."), or "You don't have that much gold." (or "{name} doesn't have that much gold."). Nothing was swapped. *PRD edge case: The swap happens fully or not at all, and only if both have room.*
- **The trade ends with nothing swapped,** and a toast says why: *PRD edge case: The trade ends with nothing swapped.*
  - cancelled, from the Cancel button, closing the window, Esc or Decline: "The trade was cancelled.";
  - the invite unanswered for 30 seconds: "The trade invite ran out.";
  - either player in combat: "The trade ended: combat.";
  - either player dies: "The trade ended: a player died.";
  - either leaves the map, changes channel or disconnects: "The trade ended: a player left.";
  - the two move more than 10 m apart: "The trade ended: you moved too far apart."
- **A swap already running is not broken by these;** the item module finishes it.
- **An offer that isn't valid** (more than 8 items, a repeat, a count below 1 or negative gold): "That isn't a valid offer."
- **Offering what can't be offered:** a worn item is refused with "Unequip it first.", and an item that is gone or already listed with "That item isn't there any more." *PRD edge case: Not tradeable.* An outfit piece added to the wardrobe is used up, so it is no longer in the bags to offer.
- **Inviting someone who isn't free** (gone, dead, away or in combat): "There's no one here free to trade with." In combat yourself: "You can't trade in combat." Either already in a trade: "One of you is already in a trade." More than 10 m apart: "You're too far apart to trade."
- **Offered items are held:** they can't be used, moved, equipped, discarded, sold or listed until the trade ends. *PRD edge case: Items offered can't be used or moved.*
- **No fee** is taken. *PRD edge case: No fee.*

## Exits

- Both players are back in the game, with the swapped items and gold. The balance change is described in [F1](./f1-currency-wallet.md).

# F1. Currency wallet: journey

PRD: [F1. Currency wallet](../../prd/economy/f1-currency-wallet.md)

**Entry point:** the player is in the game, on any map.

## Steps

1. **The player looks under the minimap.** A gold line shows the balance as whole coins with thousands separators. It stays there when the minimap is hidden. *PRD: See my gold.*
2. **The player opens the inventory.** The footer shows the same balance. The shop window's header shows it too.
3. **The player kills a mob.** The balance goes up by their share, a "You gained N gold." line appears in the combat channel, and a gold-coloured "+N" floats over the mob. Higher-level mobs and elites give more. *PRD: Earn gold from mobs.*
   - **In a party,** the drop is split evenly among the members sharing the kill, and the killer gets the remainder. Each member's own balance and combat channel show their share. *PRD: Earn gold in a party.*
4. **The player opens a field boss's treasure box.** Each eligible player gets gold: the balance goes up and the combat channel says "You gained N gold.", with no floating number over the box. *PRD: Earn gold from bosses and quests.*
5. **The player hands in a quest.** The reward's gold arrives the same way: the balance goes up and the combat channel says "You gained N gold." *PRD: Earn gold from bosses and quests.*
6. **The player sells to a shop** ([F2](./f2-npc-shop.md)). The balance goes up and the combat channel says "You gained N gold." *PRD: Earn gold by selling.*
7. **Someone buys one of the player's marketplace listings** ([F3](./f3-marketplace.md)). A toast says "Sold: ..." with the price and the fee, and the balance goes up by the price less the fee. *PRD: Earn gold by selling.*
8. **The player spends gold:** buying at a shop, resetting stat points after the free reset, or paying the marketplace's fee. The balance goes down and the combat channel says "You paid N gold." *PRD: Spend gold.*

## Branches

- **The balance is shown stale or too low for a purchase:** the shop's Buy and Buy back buttons grey out when the price is above the balance. If a stale balance lets a request through anyway, the server refuses it with "You don't have that much gold." and nothing changes. *PRD edge case: The balance never goes below zero.*
- **In a PvP match** no gold is earned. *PRD edge case: No gold in PvP matches.*
- **Every change comes with its cause** (a drop, a boss, a quest, a shop, a trade, a sale, a fee or a reset) in the message the game sends; the player's channel line doesn't name it. *PRD edge case: Gold is never created or lost by mistake.*

## Exits

- To a shop: [F2](./f2-npc-shop.md). To the marketplace: [F3](./f3-marketplace.md). To a trade: [F4](./f4-direct-trade.md).

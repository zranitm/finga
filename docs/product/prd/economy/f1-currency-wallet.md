# F1. Currency wallet

- **Feature:** F1. Currency wallet
- **Group:** F. Economy
- **Priority:** P1
- **Status:** Agreed

**Story:** As a player, I earn gold from hunting, bosses and quests, and spend it in shops and on the marketplace.

## Use cases

- **See my gold.** The balance is always visible: a gold line under the minimap, and in the inventory's footer. Each character has its own gold, in one currency (a placeholder name).
- **Earn gold from mobs.** Every mob drops a little gold, more for higher levels and for elites. It's collected automatically, as drops are (D1).
- **Earn gold in a party.** Each drop is split evenly among the living members on the map, and each share shows in that member's combat channel (E5).
- **Earn gold from bosses and quests.** Each player's gold box from a field boss credits their gold at once, and quests reward gold.
- **Earn gold by selling.** To a shop (F2) and on the marketplace (F3).
- **Spend gold.** In shops (F2), on stat resets after the free one (C6), and as the marketplace's fee (F3).

## Edge cases

- **The balance never goes below zero.**
- **No gold in PvP matches** (I1).
- **Gold is never created or lost by mistake.** Every change can be traced to its cause: a drop, a boss, a quest, a shop, a trade, a sale, a fee or a reset.

## Rules

[Systems → Economy](../systems/economy.md)

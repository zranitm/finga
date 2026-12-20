# Economy

How gold, shops, trading and the marketplace work. The build's design is [Gold, shops, trading and the marketplace](../../../tech/economy.md).

## Currency

- One in-game currency, gold (a placeholder name). No real money anywhere in the game.
- Each character has its own gold. A balance never goes below zero.
- Gold is never created or lost by mistake, and every change has a traceable cause: a drop, a boss, a quest, a shop, a trade, a sale, a fee or a reset.

## Sources and sinks

- **Sources (gold enters the game):** mob drops, field bosses' boxes, quest rewards, and selling to shops.
- **Gold drops** are collected automatically like items (Items → Drops). In a party, each one is split evenly among the living members on the map (Social → Party).
- **Sinks (gold leaves the game):** buying from shops, stat resets after the free one, the marketplace's fee on each sale, and every try at the blacksmith's forge (D10).
- **Transfers (gold moves between players):** marketplace sales, and direct trades.
- **Goal:** over time, sinks roughly balance sources, so prices stay stable. The starting rates aim for an hour of hunting to pay for that hour's potions with about half left to save, and are tuned from play.

## Shops (F2)

- A shopkeeper at every town's market stall sells potions and basic gear for the region's levels, and buys anything at a quarter of its price.
- Fixed prices, and a shop always buys for less than it sells, so shops can't be used to make gold.
- Shop gear has every stat at the bottom of its range, so drops and the marketplace keep their worth.
- A town outfit vendor sells some outfit pieces as items (D9), later.

## Direct trade (F4)

- Face to face, from the Party window's Nearby list: items and gold, both lock then confirm, all or nothing, no fee.

## Marketplace (F3)

- Brokers in each region's main town open one marketplace shared by every region and channel.
- Fixed-price listings of whole items or stacks: up to 20 a character, for 7 days, with a 5% fee on each sale.
- A purchase happens fully or not at all, only one buyer can buy a listing, and proceeds reach the seller even when offline.
- Expired listings, and cancels with no room, wait at Collect.

## Later

- Price history (F5) and leaderboards (F6).
- An order book or auctions, once there are enough players.

# Gold, shops, trading and the marketplace

> **Status: approved · 2026-12-03.** The design for [F1. Currency wallet](../product/prd/economy/f1-currency-wallet.md), [F2. NPC shop](../product/prd/economy/f2-npc-shop.md), [F3. Marketplace](../product/prd/economy/f3-marketplace.md) and [F4. Direct trade](../product/prd/economy/f4-direct-trade.md), and the [Economy](../product/prd/systems/economy.md) system's first build. It adds wallets, shops, trades and listings to the item module ([Equipment and item details](./equipment-and-item-details.md)), gold to drops ([Auto pickup](./auto-pickup-and-combat-channel.md) section 9), quests and boss boxes, and shopkeepers and brokers to [NPCs](./npcs-and-quests.md).

## 1. What was picked

- **The user's words** (2026-12-03): "i think its time to add currency and stores, trading is good to have now also".
- **Today:** the economy pages are drafts, and nothing is built. No currency, no prices, no shopkeepers. Potions come only from drops, quests and the starter kit. The item tables were made ready for a marketplace (a `listed` location, `listed` and `sold` events, a `market` cause), and each main town has a market stall that's only a prop.
- **The user picked:**
  - **The marketplace now,** with currency, shops and direct trade, over leaving it for next.
  - **Shops sell potions and basic gear** for each level range, over potions only.
  - **Gold per character,** finga's pick, over shared across the account.
- **The rules the overview already set:** one in-game currency; no real money anywhere; prices come from players; no item or gold is ever lost to a bug.

## 2. Gold

- **One currency, gold** (the name is a placeholder). Each character has its own wallet, as it has its own inventory. A balance is a whole number of gold, never below 0, kept as a 64-bit integer.
- **Where it comes from:**
  - **Kills:** every mob drops gold, picked up by itself, as a drop is ([Auto pickup](./auto-pickup-and-combat-channel.md)). In a party it's split among the members who share the kill's EXP, with the remainder to the killer, as that page's section 9 planned. The combat channel shows each share.
  - **Field bosses:** each player's treasure box holds gold too.
  - **Quests:** each quest's rewards gain gold.
  - **Selling** to a shop.
- **Where it goes:**
  - shops: potions and gear;
  - stat resets after the free one, which C6 always meant to charge for;
  - the marketplace's fee, 5% of each sale;
  - weapon enhancement's tries ([Weapon enhancement](./enhancement.md)).
- **Starting values,** in `economy.yaml`, tuned after the live test against one aim: an hour of hunting pays for that hour's potions with about half left to save.

  | What | Gold |
  | --- | --- |
  | A normal mob's kill | its level × 2, rolled ±25% |
  | An elite's | its level × 5, ±25% |
  | A field boss's box, per player | its level × 30 |
  | A quest | its least level × 40 (a level-1 quest 40) |
  | A stat reset after the first | the character's level × 100 |

- **Where it shows:** a gold line under the minimap, always, and the gold in the inventory's footer. A gain shows in the combat channel, and a gold number rises over the mob that dropped it.
- **Not in matches:** PvP gives no gold, as before (I1, I4).

## 3. Shops

- **Shopkeepers:** a new NPC role, `shop`, one in every town, standing at its market stall: Willowbrook and Fernbridge in Willowmere, Palmwater in Sunreach, Emberhold and Last Hearth in Hoarfell. Talking to one (Z) opens the shop beside the dialog's lines.
- **What they sell:**
  - **Potions:** Red everywhere; Orange from Sunreach; White in Hoarfell.
  - **Basic gear for the region's levels:** weapons and armour, never jewellery, nothing over 4★.

    | Region | Gear sold |
    | --- | --- |
    | Willowmere, 1–12 | the 1★ weapons and armour (levels 1–5) and the 2★ ones (levels 8–13) |
    | Sunreach, 12–22 | the 2★ weapons and armour, and the 3★ ones up to level 21 |
    | Hoarfell, 22–30 | the 3★ weapons and armour (levels 14–24), and the 4★ weapons (level 22) |

  - **Gear from a shop is plain:** every stat at the bottom of its range. A dropped copy of the same item is never worse, so drops and the marketplace keep their worth.
  - **Stock never runs out.**
- **Prices:** every item gains a `price` in `items.yaml`, its worth. A shop sells at the price and buys at a quarter of it, so it always buys for less than it sells (F2). Starting values:

  | Item | Price |
  | --- | --- |
  | Red, Orange, White potion | 30, 120, 300 |
  | Armour and jewellery by stars, 1★ to 7★ | 150; 1,200; 5,000; 15,000; 40,000; 100,000; 250,000 |
  | A weapon | 1.5 × its stars' price |
  | A material | its mob's level × 8 |
  | An outfit piece | its stars' price |

- **Buying:** a count for stackable items, up to what fits. It's all or nothing: the gold leaves and the items arrive in one transaction, or nothing happens. There must be room, and enough gold.
- **Selling:** any item from the inventory, equipped ones excepted, one at a time or ticked together. **As built:** a row's own Sell sells that item at once, with no confirm; the ticked batch asks first, in the window the discard uses (#518), and buy-back covers a slip.
- **Buy back:** the last 10 things a character sold, at what they sold for, while they're logged in, for a misclick. The list empties at log-out.
- **The NPCs need no change in quests.** A shopkeeper may also give quests, as any NPC.

## 4. Direct trade

- **Starting one:** the Party window's Nearby list gains Trade beside Invite. The other player gets an invite, as a party invite, and has 30 s to accept.
- **The window:** two sides, each with 8 item slots and a gold amount.
  - A player puts in items from their inventory, a count for a stack, and the gold.
  - An item put in is held: it stays in its slot but can't be used, moved, equipped, discarded, sold or listed until the trade ends.
  - Each item shows its stars and rolled stats on hover, as in the inventory.
- **Agreeing:**
  1. Both players lock their side.
  2. Then both confirm.
  3. Any change to either side unlocks both, so a player always confirms what they see.
- **The swap:** one transaction in the item module, all or nothing. Both inventories must have room for what comes in, and the gold must be there. A trade that fails says why and leaves the window open.
- **It ends,** with nothing swapped, when either player cancels, enters combat, dies, changes map or channel, disconnects, or the two are more than 10 m apart.
- **What can't be traded:** outfit pieces already added to the wardrobe (D8), and equipped items. Everything else can, as nothing is bound.
- **No fee.**

## 5. The marketplace

- **Brokers:** a new NPC role, `broker`, in each region's main town: Willowbrook, Palmwater and Emberhold. All three open the same marketplace, which every region and channel shares.
- **Listing:**
  - Pick an item in the inventory, a count for a stack, and a price for the whole listing, at least 1 gold.
  - The item leaves the inventory and is `listed`.
  - Up to 20 listings a character. A listing lasts 7 days.
- **Browsing:**
  - **Kinds:** equipment by slot, potions, materials and outfit pieces.
  - **Search** by name.
  - **Filters:** level, stars, class, price, and for equipment a least value of any rolled stat. The item tables keep a column per rolled stat for this (equipment-and-item-details.md section 5).
  - **Sort** by price, by price for each one in a stack, or newest first.
  - A page holds 50 listings, each showing the item, its stars, its count, the price and the time left. Hovering one shows its rolled stats.
- **Buying:** a whole listing, as F3 says, one buyer to a listing.
  - One transaction: the buyer's gold goes down by the price; the item moves to the buyer's inventory; the seller's wallet goes up by the price less the 5% fee, offline or not; and the listing is sold.
  - The buyer needs the room and the gold. A seller can't buy their own listing.
  - Two buyers at once: one gets it, and the other is told it's gone.
- **The seller hears:**
  - a notice, if online: "Sold: <item> for <price> gold (fee <fee>)";
  - a Sold list in the broker's My listings tab, from any login.
- **Cancelling** a listing, any time before it sells, brings the item back to the inventory. If there's no room, it goes to Collect.
- **Expiring:** after 7 days the item goes to Collect, a tab at any broker. Collected items go to the inventory while there's room, and wait there as long as they need to. Nothing is ever lost.
- **The fee,** 5% of a sale, rounded down, is gold that leaves the game: the marketplace's sink.
- **Price history,** F5, comes later. The sold events already keep what it needs.

## 6. The item module

Wallets, shops, trades and listings live in the item module, beside the items they move, so one transaction changes both and every change is logged, as items are today.

- **Tables** (one new migration):
  - `wallets(character_id PRIMARY KEY, balance bigint NOT NULL CHECK (balance >= 0), …)`.
  - `wallet_events`: append-only, as `item_events`. Each row has the character, a delta, the balance after, a cause type (`drop`, `quest`, `boss`, `shop`, `trade`, `market`, `fee`, `reset`) and a cause id: the drop, quest, trade or listing.
  - `listings`:
    - its id, the seller, the item and its count, the price, the time listed and the expiry;
    - its state: `open`, `sold`, `cancelled` or `expired`;
    - the buyer and the time sold;
    - an index for each filter the browse uses.
  - `collect`: items waiting at the broker, in a new item location of the same name.
  - Item events take the new causes `shop`, `trade` and `market`, with the trade's or the listing's id.
- **The contract gains:**
  - **Wallet:** `Credit`, `Debit` and `Balance`. Every call takes an idempotency key, as `Add` does, so a retry never pays twice.
  - **Shops:** `ShopBuy`, `ShopSell` and `BuyBack`.
  - **Trade:** `Trade`, the swap, taking both sides' items and gold.
  - **Marketplace:** `List`, `Unlist`, `Search`, `Buy`, `Collect`, and `Expire`, which a sweeper runs each minute.
  - **Stat resets:** a `Debit` before a paid reset, as stat-system.md section 5 planned: the world applies the reset once the charge commits.
- **Rules, each in one transaction:**
  - A wallet never goes below 0.
  - An item is in exactly one place: an inventory, worn, listed, held in a trade, waiting at Collect, or destroyed.
  - A trade or a sale moves exactly what both sides saw, or nothing.
  - Gold is made only by a drop, a quest, a boss box or a shop buying. It leaves only to a shop selling, a stat reset, the market's fee or an enhancement's try (enhancement.md).
- **Integrity checks** (`itemtest/invariants.go` gains): every wallet's balance equals the sum of its events; every sold listing's three events (buyer's debit, seller's credit, the fee) add up to zero; nothing is lost or made in trades.

## 7. The world and the gateway

- **Gold drops** take a drop's path (auto-pickup-and-combat-channel.md sections 3 to 5). A gold drop is one share per member with its own key, and its grant credits the wallet. `Loot` gains a gold amount.
- **The shop and market commands** belong to the economy module, which sits above the world and the item module. It asks the world one question, whether the player is alive on their map and within reach of a shopkeeper or a broker, which the map answers on its tick; it checks the shop's stock and what a trade holds; then it makes one call to the item module, which tells the player the slots and the gold it changed before the command is answered, and tells a seller their gold and the sale once.
- **The NPC dialog** shows a Shop button for a `shop` NPC and a Marketplace button for a `broker`. The shop and the marketplace windows close when the player walks out of reach, as the dialog does.
- **Trade** is held in the world, which knows both players' places, combat and maps:
  - It runs the invite, both sides' offers, the locks and the confirms, and ends the trade on any rule in section 4.
  - It calls `Trade` once both confirm, under the trade's id as its key.
  - Each player's held items are marked in their inventory view.
  - The economy module refuses a move, discard or wardrobe add of an item a trade holds (`ITEM_HELD`) before it calls the item module.
- **The world's item calls** (equips, hand-ins, potions, loot) take the item module's lane (`itemcalls`), so a slow call never freezes a player's moves (#319). A shop or market call is the economy module's, bound at 3.5 s inside the command's 5 s, and takes no lane.

## 8. The protocol

All additive, in `client.proto`:

- **Gold:** `Wallet` in the welcome and `WalletChanged` after any change, with the cause, for the HUD and the channel.
- **Shops:** `ShopOpen` (the stock, prices and buy-back list), `ShopBuy`, `ShopSell` and `ShopBuyBack`, each answered.
- **Trade:** `TradeInvite`, `TradeAnswer`, `TradeOffer` (a side's items and gold), `TradeLock`, `TradeConfirm`, `TradeCancel`, and the world's `TradeState` (both sides, their locks and confirms) and `TradeEnded` (why).
- **Marketplace:** `MarketSearch` and its page of listings, `MarketList`, `MarketUnlist`, `MarketBuy`, `MarketMine` (open and sold listings), `MarketCollect`, and the seller's `MarketSold` notice.
- The protocol tests run, and the codec's pinned sizes are updated.

## 9. The client

- **The gold line** under the minimap, and the inventory's footer.
- **The shop window:** Buy, Sell and Buy back tabs. Buy lists the stock with prices and greys what the player can't afford or can't use, by class and level. Sell takes items from the inventory, one or many, with the confirm window.
- **The trade window:** both sides, the gold fields, Lock and Confirm, and a clear mark of who has locked and confirmed. Held items are dimmed in the inventory.
- **The marketplace window:** Browse, Sell, My listings and Collect tabs, the filters of section 5, and the item card on hover.
- **Every window works by mouse,** as the inventory does, and takes no game keys while open (#518's rule).
- **Icons:** gold's from game-icons.net, credited as the others are (C16).

## 10. Game data

- `economy.yaml`:
  - gold per kill by rank;
  - the boss box's, the quest's and the stat reset's rates;
  - the shop's buying share, a quarter;
  - the buy-back's length, 10;
  - the market's fee, 5%, its listing limit, 20, and its life, 7 days;
  - the trade's slots, 8, its reach, 10 m, and its invite's life, 30 s.
- `items.yaml`: a `price` on every item, checked positive.
- `npcs.yaml`:
  - `shop: {potions: [...], gear: [...]}` on shopkeepers, checked against items;
  - `broker: true` on brokers;
  - the new NPCs: five shopkeepers and three brokers, placed in their towns by the region plans, within the loader's NPC spacing.
- `quests.yaml`: gold in each quest's rewards.

## 11. When things fail

| What | The player sees | Why it's safe |
| --- | --- | --- |
| A shop or market call times out | "Try again"; nothing changed, or it went through | The idempotency key replays the stored answer |
| Two buyers take one listing | One gets it; the other is told it sold | The listing's row is locked in the buy's transaction |
| A trade's item is listed or sold elsewhere mid-trade | It can't be: a held item can't be listed or sold | Holding is checked by the economy module before `List` and `ShopSell`, and a swap finds a sold item gone |
| The world crashes mid-trade | The trade is gone, both keep their items | The swap is one transaction, run only after both confirm |
| A seller is offline | Their gold is there at login, with the Sold list | The wallet is the item module's, which tells the seller itself |
| Inventory full at a buy | Refused before any gold moves | The room check is in the transaction |
| A listing expires with a full inventory | The item waits at Collect | Collect has no limit |

## 12. Testing

- **The item module** (pgtest):
  - credit and debit under keys, with retries;
  - debit refused below 0;
  - each shop call: room, gold, the quarter price, buy-back;
  - a trade's swap, refused for room, held items and wardrobe pieces;
  - list, unlist, buy, the fee, expiry, and Collect;
  - two buyers racing for one listing, and a listing racing a shop sale of the same item;
  - the invariants after each.
- **The world:**
  - gold splitting in a party and its remainder;
  - every way a trade ends;
  - a shop or marketplace window closing out of reach;
  - a trade's combat and distance rules counted in ticks.
- **Game data:** prices positive, shop stock existing and within its region's levels, brokers in main towns only.
- **e2e:** two players trade an item for gold; a player buys a potion and sells a material; a listing bought by a second player pays the first less the fee. All judged by acks.
- **The client:** each window, the gold line, and a trade's lock reset by a change.

## 13. The build

1. **Gold:** the wallet, its events, the drops and party split, boss boxes, quest gold, the paid stat reset, the HUD line, `economy.yaml`.
2. **Shops:** prices, shopkeepers, the shop window, buy, sell and buy-back.
3. **Direct trade:** the world's trade, `Trade`, the window, Nearby's button.
4. **The marketplace:** listings, brokers, search and filters, buy, cancel, expiry, Collect, the fee and the window.

Steps 3 and 4 can be built side by side once step 2 merges.

**Then:** a live test, heavy and approved by the user first: earn gold, buy and sell at a shop, trade between two players, list and buy on the marketplace, and cancel a listing. The prices and drop rates are tuned from it.

## 14. Decisions

The user picked the scope, what shops sell and the wallet (section 1). These calls were made in design and logged for the user to push back on:

- **Shop gear at its lowest rolls,** so a drop is never worse.
- **No jewellery and nothing over 4★ in shops,** so the best gear comes from play and other players.
- **A shop buys at a quarter of the price.**
- **A buy-back of the last 10 sales,** until log-out.
- **Trade from the Nearby list,** 8 slots a side, lock then confirm, no fee, anywhere out of combat.
- **The marketplace at brokers in main towns,** shared by all regions and channels. Whole listings only, 5% fee, 20 listings, 7 days, expired items kept at Collect.
- **Gold drops by themselves,** split in a party like EXP.
- **Starting prices and rates,** tuned after the live test.

## 15. Alternatives considered

- **Potions only in shops:** a cleaner economy, but players with unlucky drops would have no way to gear up but other players. The user picked basic gear too.
- **Gold shared across an account:** handy for alts, but it makes moving gold between one's own characters free. Per character matches the inventory.
- **The marketplace from anywhere, by a key:** easier, but towns would lose a reason to be visited; "return to town, sell and restock" is the session loop the overview describes.
- **Buying part of a stack:** more flexible for buyers, but F3's one buyer to a listing keeps every sale one row and one swap. Sellers can list smaller stacks.
- **A listing fee:** it would stop throwaway listings, but the 20-listing limit does that without charging players who never sell.
- **An auction or order book:** fixed prices first, as the economy page says. An order book can follow once there are enough players.

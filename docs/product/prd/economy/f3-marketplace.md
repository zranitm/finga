# F3. Marketplace

- **Feature:** F3. Marketplace
- **Group:** F. Economy
- **Priority:** P1
- **Status:** Agreed

**Story:** As a player, I list items for sale and buy items from other players, from a broker in any main town.

## Use cases

- **Open the marketplace.** Brokers stand in each region's main town. All of them open the same marketplace, shared by every region and channel.
- **List an item.** An item, a count for a stack, and a price. The item leaves the inventory while it's listed.
- **Browse.**
  - by kind: equipment by slot, potions, materials, outfit pieces;
  - search by name;
  - filters: level, stars, class, price, and a least value of any rolled stat;
  - sort by price, price for each one in a stack, or newest.
- **Buy a listing.** A listing is bought whole: the buyer pays, the seller gets the price less a 5% fee, and the buyer gets the item.
- **See my sales.** A notice tells the seller if they're online, and the My listings tab shows the sold rows, up to 50.
- **Cancel a listing.** The item returns to the inventory.
- **Collect.** An item from an expired listing, or from a cancel with no room, is collected at any broker.

## Edge cases

- **Limits on listing:** up to 20 listings, each lasting 7 days.
- **A purchase happens fully or not at all,** and only one buyer can buy a listing.
- **Proceeds reach the seller even when offline.**
- **No room:** a listing that expires, or a cancel with no room, sends the item to Collect, where it waits as long as it needs.

## Rules

[Systems → Economy](../systems/economy.md)

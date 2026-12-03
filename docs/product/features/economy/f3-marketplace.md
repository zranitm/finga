# F3. Marketplace

- **Feature:** F3. Marketplace
- **Group:** F. Economy
- **Priority:** P1
- **Status:** Agreed

**Story:** As a player, I list items for sale and buy items from other players, from a broker in any main town.

## Acceptance

- **Brokers** stand in each region's main town. All of them open the same marketplace, shared by every region and channel.
- **Listing:** an item, a count for a stack, and a price. The item leaves the inventory while it's listed. Up to 20 listings, each lasting 7 days.
- **Browsing:**
  - by kind: equipment by slot, potions, materials, outfit pieces;
  - search by name;
  - filters: level, stars, class, price, and a least value of any rolled stat;
  - sort by price, price for each one in a stack, or newest.
- **Buying** takes a whole listing. It happens fully or not at all: the buyer pays, the seller gets the price less a 5% fee, and the buyer gets the item. Only one buyer can buy a listing.
- **Proceeds reach the seller even when offline.** A notice tells them if they're online, and a Sold list shows every sale.
- **Cancelling** returns the item. A listing that expires, or a cancel with no room, sends the item to Collect at any broker, where it waits as long as it needs.

## Rules

Systems → Economy

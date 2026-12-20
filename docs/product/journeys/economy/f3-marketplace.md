# F3. Marketplace: journey

PRD: [F3. Marketplace](../../prd/economy/f3-marketplace.md)

**Entry point:** the player stands within reach of a broker (1.9 m) in a region's town. All brokers open the same marketplace.

## Steps

1. **The player walks up to the broker and presses the talk key** (Z by default). The NPC window opens with the broker's lines and a **Marketplace** button. *PRD: Open the marketplace.*
2. **The player clicks Marketplace.** The market window opens to the right, titled with the broker's name, with four tabs, **Browse**, **Sell**, **My listings** and **Collect**, and the gold balance.
3. **On Browse,** the first view shows every listing, newest first, with no filter. *PRD: Browse.*
   - The filters are a name, a kind (each equipment slot, Potion, Material or Outfit piece), a class, a level range, a stars range, a price range, a stat with a least value, and the least enhancement level. A sort is Newest, Price or Price each.
   - **The filters apply when the player presses Search.**
   - Each row shows the item with its count, its name with enhancement and stars, "N gold", and "(M each)" for a stack. Hovering shows the item's details.
   - The list pages 50 at a time with Previous and Next. It says "Loading…" and, when nothing fits, "Nothing matches."
4. **The player clicks Buy on a row.** There is no confirmation. The buyer's gold goes down by the price, the item joins the inventory, and the list refreshes. *PRD: Buy a listing.* The button is disabled while the price is above the player's gold.
5. **On Sell,** the player clicks **Choose** on an item in the bag. A panel asks "How many" (only for a stack, defaulting to the whole stack) and "For the whole listing", the price of the whole listing, and says "A fee is taken from the price when it sells." *PRD: List an item.*
6. **The player clicks "List [N ]for P gold".** The button is disabled while the price is below 1. The item leaves the inventory (a part of a stack splits off), and the listing is open for 7 days.
7. **On My listings,** the player's open listings show with a **Take back** button, and the sold ones as "Sold, fee N gold", newest first, up to 50. With none it says "You have no listings." *PRD: See my sales. Cancel a listing.*
   - **Take back** returns the item to the bag if its tab has room; otherwise it goes to Collect.
8. **When someone buys a listing,** a toast tells the seller if they're online, "Sold: [N x ]Name for P gold (fee F)", on whatever map they are, and their balance rises by the price less the 5% fee. *PRD: See my sales.*
9. **On Collect,** the items waiting at the broker's show, or "Nothing is waiting for you." The **Collect** button moves each into the first free slot of its tab, and an item that doesn't fit stays. *PRD: Collect.* An expired listing's item always goes to Collect, whatever room the bag has.

## Branches

- **A seller who was offline** gets the gold when the sale happens, and finds the sale in My listings. *PRD edge case: Proceeds reach the seller even when offline.*
- **Two buyers at once:** the second gets "That listing is gone." *PRD edge cases: A purchase happens fully or not at all, and only one buyer can buy a listing.*
- **The player's own listing:** "You can't buy your own listing."
- **Not enough gold:** "You don't have that much gold."
- **No room** in the tab the item belongs to: "Your Equip tab is full.", "Your Use tab is full." or "Your Etc tab is full." Nothing changes, and no gold moves. *PRD edge case: A purchase happens fully or not at all.*
- **A 21st listing:** "You have the most listings already." *PRD edge case: Limits on listing.*
- **A worn item, or one offered in a trade,** can't be listed: "Unequip it first." and "That item is offered in a trade."
- **A quantity that isn't possible:** "That quantity isn't possible."
- **Out of reach:** "Move closer."
- **A listing that ran its 7 days** moves to Collect without the seller doing anything. *PRD edge case: No room.*
- **No answer in time:** "No answer yet.", and the request can be tried again.

## Exits

- The window closes when the player closes it, dies, walks out of reach or changes map.
- The sale's gold: [F1](./f1-currency-wallet.md).

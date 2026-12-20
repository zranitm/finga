# F2. NPC shop: journey

PRD: [F2. NPC shop](../../prd/economy/f2-npc-shop.md)

**Entry point:** the player stands in a town within reach of a shopkeeper (1.9 m, measured to the player's middle).

## Steps

1. **The player walks up to the shopkeeper.** A "Z Talk" prompt shows over the nearest NPC in reach. The key is the talk key (Z by default, rebindable). *PRD: Open a shop.*
2. **The player presses the talk key.** If they stand in a portal it enters the portal instead; otherwise the server answers and the NPC window opens with the shopkeeper's lines and a **Shop** button.
3. **The player clicks Shop.** The shop window opens to the right, titled with the shopkeeper's name, with three tabs, **Buy**, **Sell** and **Buy back**, and the gold balance.
4. **On the Buy tab,** each row shows the item with its stars, a quantity box (equipment is fixed at 1, other items 1 to 100), the price for that quantity, and a **Buy** button. *PRD: Buy potions. Buy basic gear.*
   - A row the player can't afford greys out, with its price in red and its Buy button disabled.
   - A grey note says "Needs level N", "Another class's weapon" or "Your stats fall short" where it applies. Buy stays enabled, and the server decides.
5. **The player clicks Buy.** The item appears in the inventory and the balance drops by the price: the combat channel says "You paid N gold." The gear is the plain kind, with every stat at the bottom of its range. *PRD edge case: Shop gear is plain.*
6. **On the Sell tab,** each item in the three inventory tabs is listed with a checkbox, its price (a quarter of the item's price, at least 1) and a **Sell** button. With nothing to sell it says "You carry nothing to sell." *PRD: Sell.*
   - **A single Sell** sells at once.
   - **Several ticked items:** "Sell N items" opens a confirmation, "Sell N items for X gold? You can buy them back until you log in again.", with **Yes, sell** and **Keep**.
7. **The sale lands.** The items leave the inventory, the balance rises and the combat channel says "You gained N gold." The shop refreshes its Buy back list.
8. **On the Buy back tab,** the last 10 sales show, newest first, each with a **Buy back** button at the price it sold for, disabled when the player lacks the gold. An empty list says "Nothing sold yet; what you sell stays here until you log in again." *PRD: Buy back.* A piece of equipment comes back as the very same item, with its rolls and level.

## Branches

- **Worn items** are not in the Sell list. If one is sent anyway, the server answers "Unequip it first." *PRD edge case: What a shop doesn't buy.*
- **Not enough gold:** "You don't have that much gold." and nothing changes. *PRD edge case: A purchase or sale happens fully or not at all.*
- **No room:** "Your Equip tab is full.", "Your Use tab is full." or "Your Etc tab is full." The gold and the items stay as they were. *PRD edge case: A purchase or sale happens fully or not at all.*
- **Out of reach,** or the NPC isn't a shopkeeper: "Move closer."
- **The item is offered in a trade:** "That item is offered in a trade."
- **A selection that is empty, over 24 items or has a repeat:** "Pick one to 24 items, each once."
- **A quantity that isn't possible:** "That quantity isn't possible."
- **No answer in time** (a lost connection, or every worker busy): "No answer yet.", and the request can be tried again. A burst of requests gets "Too fast. Wait a moment."
- **The sales list is kept until the player logs out, and logging in starts it empty.** *PRD edge case: Buy back lasts until logging out.*

## Exits

- The shop window closes when the player closes it, dies, walks out of reach or changes map.
- The NPC window's other buttons lead elsewhere: a broker's Marketplace ([F3](./f3-marketplace.md)).
- The balance change is described in [F1](./f1-currency-wallet.md).

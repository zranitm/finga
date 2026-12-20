# Social

## Chat

- **Map chat (P0):** everyone in the same region, or map, and channel (B10).
- **Party chat (P0):** members of the player's party, anywhere.
- **Whispers (P1):** one player, by name, anywhere.
- **Combat channel (P1):** not players talking but what happens to you while you play: EXP gained and lost, items you take from pouches and boxes, currency once F1 exists, level-ups, what a pouch held when it was gone, and which party member took what. Only you see your lines.
- The chat box has three tabs: **General** (everything players say, map and party), **Party** (party chat only), and **Combat** (the combat channel).
- A line over the limit, 1 a second with a burst of 3, is refused and shown as a toast. A line is at most 120 characters.

## Party

- Up to 4 members, with one leader.
- The leader invites; the invited player accepts or declines. An invite lasts 30 seconds, and the invited must be on the inviter's map. Once a party exists, only the leader can invite. A party of one still exists.
- Any member can leave. The leader can kick members and hand over leadership. If the leader leaves, leadership passes to another member.
- Members see each other's level, class, HP, and current map.
- A member who logs out stays in the party and shows as offline (proposal).
- The party stays together across maps and channels, and disbands when the last member leaves.
- EXP sharing: open (default: equal split among members on the same map, plus 10% extra for each sharer past the first).
- Loot: round-robin.
  - The living members on the same map as the kill take turns, one pouch each. A member who is dead when the mob dies is skipped, and the pouch goes to the next living member.
  - The turn moves on with every pouch and carries over from one kill to the next.
  - The order is the order members joined the party; when someone joins or leaves, the turn carries on with the next member still there (proposal).
  - A pouch waits for the member whose turn it was, and only they see it; it isn't passed on.
  - Every member on the map sees who got what in their combat channel.
- A field boss's drops don't take turns: each player gets their own box (Combat → Field bosses).
- Currency (once F1 exists) doesn't take turns: each currency drop is split evenly among the same living members on the map. What doesn't divide evenly goes to the killer (proposal).

## Later

- Friends list (P2).
- A bidding system for party loot, replacing round-robin.

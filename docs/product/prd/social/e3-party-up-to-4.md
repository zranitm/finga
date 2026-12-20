# E3. Party (up to 4)

- **Feature:** E3. Party (up to 4)
- **Group:** E. Social
- **Priority:** P0
- **Status:** Draft

**Story:** As a player, I can team up with up to 3 others to hunt together and share rewards.

## Use cases

- **Manage the party.** Create a party, invite, accept or decline, leave, kick, and hand over leadership.
- **See the members.** Each member's level, HP, and current map.
- **Party chat.**
- **Share EXP.** Members on the same map share EXP from kills.
- **Share pouches.** Living members on the same map take turns getting the pouches kills drop, one pouch each (round-robin). Every member on the map sees who took what in the combat channel (E5).
- **Stay together.** The party stays together across maps and channels.

## Edge cases

- **A dead member is skipped** when the pouches go round: a member who is dead when the mob dies gets no turn.
- **The party disbands** when the last member leaves.

## Later

- A bidding system for party loot, replacing round-robin.

## Rules

[Systems → Social](../systems/social.md)

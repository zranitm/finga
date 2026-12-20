# E5. Combat channel

- **Feature:** E5. Combat channel
- **Group:** E. Social
- **Priority:** P1
- **Status:** Draft

**Story:** As a player, I can follow what I earn while I fight, without watching every drop.

## Use cases

- **Three chat tabs.** The chat box has three tabs:
  - **General:** everything players say, map and party lines, each tagged as today;
  - **Party:** party lines only;
  - **Combat:** the lines below.
- **Type where the tab points.** What the player types goes where the open tab points: map chat from General, party chat from Party (proposal). "/p" sends to the party from any tab, as today. Typing from Combat sends map chat (proposal).
- **Follow what I earn.** The Combat tab shows, as it happens:
  - EXP gained from a kill, and EXP lost on death;
  - each item taken from a pouch or box, with its quantity and stars, the name in its star colour;
  - currency collected, once F1 exists;
  - level-ups;
  - what a pouch or box still held when it was gone;
  - in a party, which member took what, for example "Ayla took Iron Sword ★★".

## Edge cases

- **New combat lines never switch the tab,** and never push what players say out of General or Party.
- **The lines are for the player alone:** nobody else sees them, and they aren't kept after logging out.
- **The General and Party tabs keep the most recent 100 lines, the Combat tab 200** (proposal).

## Not in this feature

- Filtering which lines show.
- Lines about other players outside the party.

## Rules

[Systems → Social](../systems/social.md)

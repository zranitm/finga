# B9. Teleport

- **Feature:** B9. Teleport
- **Group:** B. World and movement
- **Priority:** P1
- **Status:** Agreed

**Story:** As a player, I pick a found waypoint or a region's main town on the map and teleport there, so I can get to my grinding spot or my party without walking every map in between.

Changed by [B11. Sprint and waypoints](./b11-sprint-and-waypoints.md): a teleport goes to a waypoint the character has found, in any region, or to any region's main town, in place of any map. The channel is unchanged.

## Use cases

- **Start from the map.** A map's layout in the World tab (B8) has a Teleport here button.
- **Choose where to.** Only a waypoint the player has found, or a region's main town, found or not.
- **Channel.** Pressing the button closes the map window. The player channels for 3 seconds, with a bar that reads "Teleporting to <map>" and a glow around them.
- **Drink or talk meanwhile.** Drinking a potion or talking to an NPC doesn't cancel the channel.
- **Arrive.** The player arrives beside the chosen waypoint; the map's spawn is used only if it has none. The screen fades as through a portal.
- **Cost:** free.

## Edge cases

- **No button** while the player is dead, or for a waypoint not yet found unless it is a region's main town.
- **Moving, jumping, attacking, using a skill, or being hit cancels the channel,** with a short notice saying why. Dying cancels it too, and the death screen shows in place of a notice.
- **A MISS doesn't cancel it.**
- **No escape from a fight:** a teleport can't be used to escape one.
- **Fairness:** the server runs the channel and decides what cancels it. The bar on the player's screen follows it.

## Not in this feature

- A cost or teleport items.
- Teleporting to a party member, or taking others along.
- Others seeing the channel's glow: they see the player leave the map.

## Rules

[Systems → World](../systems/world.md); [Controls](../../journeys/controls.md)

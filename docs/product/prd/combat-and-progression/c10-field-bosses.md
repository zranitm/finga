# C10. Field bosses

- **Feature:** C10. Field bosses
- **Group:** C. Combat and progression
- **Priority:** P1
- **Status:** Draft

**Story:** As a player, I find each hunting map's field boss standing at its spot, take it on when I'm ready, alone or with whoever is there, for a share of its EXP and a treasure box of my own. Once it's beaten, it's back 5 minutes later.

## Use cases

- **Find the boss.** Each boss stands at its own spot on its map. It's up when the map opens.
- **Recognise it.** Each is a much bigger, stronger, and tougher version of its map's mob, with its own name and a look a glance tells from its mob's, such as the King Slime's crown.
- **Hear it appear.** Players on the map are told when it appears: "King Slime has appeared!"
- **Find its spot on the map window.** While it's down, the map window marks its spot with when it's back, such as "back in 3:12". In a region, this region crowns every area's boss at its spot: red while it's up, grey with its time back while it's down.
- **Start the fight.** It fights only once someone hits it, alone or with whoever is there.
- **Watch its HP.** A boss HP bar at the top right of the screen shows its name and HP to everyone on the map.
- **Fight it.** It fights like other mobs, with its family's attack, only much harder, and a slam all around it (C12).
- **Share its EXP.** EXP is split by the damage each player dealt. A party's damage adds up, and its share is split among its members as for any kill.
- **Open a treasure box of your own.** Each player whose damage, or whose party's, reached 1% of its HP gets their own box where it fell, holding their own roll on its drop list, with a gold box beside it. Only they see them, and they open them with T (D1).
- **Win outfit pieces.** A boss's drop list holds one or two rare pieces themed to it (D9).
- **Meet it again.** Once beaten, it comes back to its spot 5 minutes later.

## Edge cases

- **In a large region (B10)** there's one boss per hunting area, at its spot in the area, and its bar, notices and rewards go to the area's players. Wherever this page says map, read area for a region.
- **Towns have no boss.** There is one boss per hunting map.
- **It never leaves on its own.** It stays until it's beaten.
- **Nobody else is told** when it appears: only players on the map.
- **It waits.** It doesn't fight until someone hits it.
- **Dead or away.** A player who is dead, or off the map, when it falls gets nothing, even if they hit it.
- **Rewards go to players alive in its area, or within 16 metres of its spot,** when it falls.
- **Server-side only.** Every player on the map sees the same boss, and the server decides when it returns, every hit, and every reward.

## Not in this feature

- Special attacks for bosses (later).
- Bosses in party dungeons (C7).

## Rules

[Systems → Combat → Field bosses](../systems/combat.md)

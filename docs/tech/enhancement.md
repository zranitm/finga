# Weapon enhancement

> **Status: approved · 2026-12-04.** The design for [D10. Weapon enhancement](../product/features/items-and-inventory/d10-weapon-enhancement.md): a blacksmith in each main town raises a weapon from +1 to +15 for gold and materials, at a chance that falls as the level rises, and from +11 a failure can break it. The weapon glows more as it climbs. It adds to the item module ([Equipment and item details](./equipment-and-item-details.md)), the economy's sinks ([Gold, shops, trading and the marketplace](./economy.md)), and the weapon's look ([Outfits](./outfits.md) section 6, [Combat effects](./combat-effects.md)).

## 1. What was picked

- **The user's words** (2026-12-04): "next we'd add blacksmith and weapon enhancement with rate", "it needs gold and materials on enhancement, the affect around the weapon will change with the enhancement level", and "let the test accounts have max enhancement".
- **Offered for a failed try:** (a) only the gold and materials are lost, with a bonus to the next try; (b) from +11, a failure also drops a level; (c) from +11, a failure can break the weapon. **The user picked (c).**
- **Weapons only.** Armour can follow the same way later.

## 2. How it plays

- **The blacksmith:** a new NPC role, `blacksmith`, in each region's main town: Willowbrook, Palmwater and Emberhold. Talking to one opens the forge beside the dialog's lines.
- **The forge:**
  - Put in a weapon, worn or from the bags.
  - The window shows the next level, the chance of success, from +11 the chance of breaking, the cost with what the player has, and the attack before and after.
  - Enhance tries once. A short hammer strike plays in the window, then the result: the new level, "Failed", or "Broken".
- **Levels:** +1 to +15. Each adds to the weapon's attack (its physical or magic attack, as it rolled), by a share of the rolled value, rounded down:

  | Level | Adds each | Total at the band's top |
  | --- | --- | --- |
  | +1 to +5 | 3% | +15% |
  | +6 to +10 | 4% | +35% |
  | +11 to +15 | 6% | +65% |

- **Chances,** for the try to the level named:

  | Level | +1 | +2 | +3 | +4 | +5 | +6 | +7 | +8 | +9 | +10 | +11 | +12 | +13 | +14 | +15 |
  | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- | --- |
  | Success | 100% | 95% | 90% | 85% | 80% | 70% | 60% | 50% | 45% | 40% | 30% | 25% | 20% | 15% | 10% |
  | A failure breaks it | | | | | | | | | | | 5% | 10% | 15% | 20% | 25% |

- **A failure:**
  - Up to +10, a failure costs the gold and materials and nothing else. The weapon keeps its level.
  - From +11, a failure breaks the weapon at the chance in the table, and otherwise keeps its level. A broken weapon is gone for good.
  - The window shows the chance of breaking on the whole try: at +15, 22.5% (90% of tries fail, a quarter of those break).
- **A warning before every try that can break:** a confirm window, as the discard's (#518), names the weapon and the chance of breaking. A tick, "Don't ask again until I log out", skips it.
- **A worn weapon** can be enhanced. If it breaks, the weapon slot is empty, and the character fights unarmed until they equip another.
- **Every try costs:**
  - **Gold:** the weapon's level × 20 × the level tried for. A level-1 weapon's +1 costs 20; a level-30 weapon's +15 costs 9,000.
  - **Whetstones,** a new material in three grades, by the weapon's level:

    | Grade | For weapons of levels | Drops in |
    | --- | --- | --- |
    | Rough Whetstone | 1 to 13 | Willowmere and its places below |
    | Fine Whetstone | 14 to 21 | Sunreach and its places below |
    | Starsteel Whetstone | 22 to 30 | Hoarfell |

    One for +1 to +3, two for +4 to +6, three for +7 to +9, four for +10 to +12, five for +13 to +15.
  - **From +11, a Spirit Essence** each try.
- **Where materials come from:**
  - A whetstone is in about 1 normal kill in 10 and 1 elite kill in 4, of the region's grade, through the mobs' drop lists and pouches.
  - A field boss's box holds five of its region's whetstones, and a Spirit Essence half the time.
  - An elite drops a Spirit Essence about 1 kill in 100.
  - No shop sells them, so they come from hunting and the marketplace.
- **The level is part of the weapon:**
  - It shows as "+7 Iron Sword", on the item card, in the inventory, the character window, trades and the marketplace.
  - The marketplace's filters gain a least enhancement level.
  - It goes with the weapon in a trade or a sale.
- **PvP is unchanged:** matches give everyone equal stats (pvp.md), so enhancement adds no attack there, while the weapon's look still shows it.
- **No protection:** nothing stops a break in this step. A protection item, a gold sink of its own, could come later.

## 3. The look

- **The weapon's glow** steps up at five levels:

  | From | Glow | More |
  | --- | --- | --- |
  | +5 | a soft white glow along the weapon | |
  | +8 | blue | the swing trail turns blue |
  | +11 | purple | sparks drifting off it, and a purple trail |
  | +14 | orange | embers rising off it, and an orange trail |
  | +15 | gold, brighter | sparks and embers, and a gold trail |

- **How it's drawn:**
  - The glow is the toon material's lit band with a soft rim, as `glow` wings are drawn (outfits.md section 6), coloured by the tier, on the weapon's meshes.
  - Sparks and embers are a small particle stream from the weapon's length. They're drawn for figures within 25 m only, as far as cast effects are (#311), so a crowd's cost stays bounded.
  - The trail's colour is the tier's.
- **It follows the weapon shown:** a weapon look from the wardrobe takes the glow of the weapon worn under it.
- **Others see it:** the player's `Look` gains the worn weapon's enhancement level, so remote figures draw the same glow.
- **The tiers are tuned on preview stills** before the user's live test: each tier on two classes' weapons, close and far.

## 4. The item module

- **The level:** `items.enhancement smallint NOT NULL DEFAULT 0`, checked from 0 to 15, and above 0 only on weapons.
- **`Enhance(character, weapon, at, key)`,** one transaction:
  1. Check the weapon is the character's, in the inventory or worn, at level `at`, the one the window showed, so a double click never tries twice. Check the next level is at most 15, and the gold and materials are there.
  2. Debit the gold (`wallet_events`, cause `enhance`), and take the materials (`item_events`, kind `used`, cause `enhance`).
  3. Roll success, then for a failure from +11 the break, with the module's random source.
  4. Apply the result: the level rises, or nothing more, or the weapon is destroyed (kind `broken`, cause `enhance`).
  5. Answer with the result and the weapon's new state.
- **The key** is the try's, from the client, so a retried call replays its answer and never rolls again.
- **The rolls are kept:** each try's event records the chance and the roll, so a player's complaint can be checked.
- **Integrity:** a destroyed weapon's history ends with `broken`. Gold and materials go down only by a try's cost.

## 5. The world, the wire and stats

- **Stats:** `StatsOf` adds the enhancement's share to the weapon's attack stat, before the derived stats are worked out (stat-system.md). A match's kit stats ignore it.
- **A worn weapon enhanced or broken** re-derives the player's stats (`restat`), and a broken one leaves the weapon slot empty.
- **The look:** `Look.weapon_enhancement` in every view, as the look's other fields are.
- **The protocol, additive:**
  - an item view's `enhancement`;
  - `ForgeOpen` from the blacksmith's dialog;
  - `Enhance{item, at, key}` and its answer, with the result, the new state, and the roll's chance;
  - `Look.weapon_enhancement`.
  
  The protocol tests run, and the codec's sizes are updated.
- **Calls** take the item module's lane (`itemcalls`), as the shop's do.

## 6. Game data

- `enhance.yaml`:
  - the levels, 15;
  - each level's success chance, break chance and attack share;
  - the gold per try's rate, 20;
  - the stones per try by level;
  - the grade by weapon level;
  - the essence from +11.
- `items.yaml`: three whetstones and the Spirit Essence, tab `etc`, with `price` (Rough 40, Fine 150, Starsteel 400, Spirit Essence 2,000) and icons from game-icons.net (#520).
- `mobs.yaml`: each mob's drop list gains its region's whetstone, and elites the essence. The boss layer gives each box its stones and essence.
- `npcs.yaml`: `blacksmith: true` on three new NPCs, placed in the main towns by the region plans, within the loader's spacing.

## 7. Test accounts

- `make testers` (cmd/tools/testers, through the admin API on loopback) sets the weapons, worn and spare, of every tester but TestNew, which stays a new player's start, to +15.
- It also gives each one:
  - a spare weapon at +0, to try the forge;
  - 100,000 gold;
  - 50 of each whetstone;
  - 20 Spirit Essences.
- As every testers' grant, it's idempotent: a tester already at +15 changes nothing, and gold and materials are topped up to those amounts, never past them.
- The admin API gains the calls it needs, and they ship with cmd/tools/testers as their caller, as the waypoint grant's did.

## 8. Tests

- **The item module** (pgtest):
  - each result: a success, a failure that keeps the level, a break from +11, and none below +11;
  - the costs by level and grade, refused short of gold or stones;
  - `at` not matching is refused with nothing taken;
  - a retried key replays the answer with no second roll;
  - a worn weapon's break empties the slot;
  - the chances across 100,000 seeded tries land within their bounds;
  - the invariants after each.
- **Game data:** chances and shares in range, every weapon level has a grade, every grade drops somewhere, blacksmiths only in main towns.
- **The world:** `restat` after a worn weapon's change; a match ignores the level; `Look.weapon_enhancement` reaches others.
- **e2e:** a +1 try at 100% by acks.
- **The client:** the forge window's numbers from data, the warning's tick, the glow tier by level, and a remote figure's glow from its look.
- **Testers:** a second run of `make testers` changes nothing.

## 9. The build

1. **The rules:** the level, `Enhance`, the materials and drops, `enhance.yaml`, stats, the blacksmiths, the forge window and the warning.
2. **The look:** the glow tiers, the sparks, the trails, and `Look.weapon_enhancement`.
3. **Testers at +15,** with the materials and gold.

**Then:** preview stills of each glow tier, and a live test of the forge from +0 up to a break, both heavy runs approved by the user first. The chances, costs and drop rates are tuned from play.

## 10. Decisions

The user asked for enhancement and picked breaking (section 1). These calls were made in design and logged for the user to push back on:

- **+15 at most,** with the chances and break chances in section 2.
- **Three whetstone grades by region, and a Spirit Essence from +11,** from drops and the marketplace, never from shops.
- **A warning before every try that can break,** which a player can turn off until log-out.
- **No protection item** for now.
- **The glow's five tiers,** white, blue, purple, orange and gold, drawn near the camera only for sparks and embers.
- **Testers at +15,** with a spare weapon and materials to try the forge.

## 11. Alternatives considered

- **Only the costs lost on a failure,** with a bonus after each: the gentlest. The user picked breaking.
- **A failure dropping a level from +11:** tension without loss. The user picked breaking.
- **Existing mob materials as the cost:** each weapon would need its own list, and materials are quest items today. One whetstone per region is simpler to read and trade.
- **Selling whetstones in shops:** gold alone would buy enhancement, and drops would lose their worth.
- **Armour too:** the user asked for weapons. Armour can take the same rules later.

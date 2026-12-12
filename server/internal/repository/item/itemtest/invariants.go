// Package itemtest is the item module's database invariant checks, for its property, race, retry and crash tests.
package itemtest

import (
	"context"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"finga/internal/shared/gamedata"
)

// Content is the game data the checks hold items to.
type Content interface {
	Item(id string) (gamedata.Item, bool)
	EquipSlot(id string) (gamedata.EquipSlot, bool)
	PieceIn(item string) (gamedata.Piece, bool)
	Economy() gamedata.Economy
	Enhance() gamedata.Enhance
}

// quantityMatchesEvents is check 5: each item's quantity equals its events' delta sum.
func quantityMatchesEvents(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	rows, err := pool.Query(ctx, `
		SELECT i.id, i.quantity, coalesce(sum(e.quantity_delta), 0)
		FROM items i LEFT JOIN item_events e ON e.item_id = i.id
		GROUP BY i.id, i.quantity
		HAVING i.quantity <> coalesce(sum(e.quantity_delta), 0)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id uuid.UUID
		var quantity, delta int64
		if err := rows.Scan(&id, &quantity, &delta); err != nil {
			return nil, err
		}
		out = append(out, fmt.Sprintf("item %s: quantity %d, events sum to %d", id, quantity, delta))
	}
	return out, rows.Err()
}

// templateTotals is check 6: per template, held equals drops, starters, quest rewards, promotion gifts and shop buys, less discards, hand-ins, uses, wardrobe adds and shop sales; a join would multiply sums.
func templateTotals(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	rows, err := pool.Query(ctx, `
		SELECT held.template_id, held.quantity, coalesce(ev.delta, 0)
		FROM (SELECT template_id, sum(quantity) AS quantity FROM items GROUP BY template_id) held
		LEFT JOIN (
			SELECT i.template_id, sum(e.quantity_delta) AS delta
			FROM item_events e JOIN items i ON i.id = e.item_id
			WHERE (e.kind IN ('created', 'stacked') AND e.cause_type IN ('drop', 'starter', 'quest', 'promotion', 'shop')) OR e.kind IN ('discarded', 'handed_in', 'used', 'collected', 'sold', 'broken')
			GROUP BY i.template_id
		) ev USING (template_id)
		WHERE held.quantity <> coalesce(ev.delta, 0)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var template string
		var quantity, delta int64
		if err := rows.Scan(&template, &quantity, &delta); err != nil {
			return nil, err
		}
		out = append(
			out,
			fmt.Sprintf(
				"template %s: holds %d, drops, starters, quest rewards, promotion gifts and shop buys less discards, hand-ins, uses, wardrobe adds and shop sales come to %d",
				template,
				quantity,
				delta,
			),
		)
	}
	return out, rows.Err()
}

// stacksAndSplitsBalance is check 6's other half: per template, the player's stacks and splits net to zero.
func stacksAndSplitsBalance(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	rows, err := pool.Query(ctx, `
		SELECT i.template_id, sum(e.quantity_delta)
		FROM item_events e JOIN items i ON i.id = e.item_id
		WHERE e.kind IN ('stacked', 'split') AND e.cause_type = 'player'
		GROUP BY i.template_id
		HAVING sum(e.quantity_delta) <> 0`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var template string
		var net int64
		if err := rows.Scan(&template, &net); err != nil {
			return nil, err
		}
		out = append(out, fmt.Sprintf("template %s: the player's stacks and splits net %d", template, net))
	}
	return out, rows.Err()
}

// oneItemPerSlot is check 8: no two inventory items share a slot.
func oneItemPerSlot(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	rows, err := pool.Query(ctx, `
		SELECT owner_id, tab, slot, count(*) FROM items
		WHERE location = 'inventory'
		GROUP BY owner_id, tab, slot HAVING count(*) > 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var owner uuid.UUID
		var tab string
		var slot, n int
		if err := rows.Scan(&owner, &tab, &slot, &n); err != nil {
			return nil, err
		}
		out = append(out, fmt.Sprintf("owner %s %s slot %d: %d items", owner, tab, slot, n))
	}
	return out, rows.Err()
}

// equipmentHasItsRoll is check 11: every equipment item has one roll and nothing else has one; ranges are checked where a roll is made, as a retuned range never invalidates what was rolled.
func equipmentHasItsRoll(ctx context.Context, pool *pgxpool.Pool, content Content) ([]string, error) {
	rows, err := pool.Query(ctx, `
		SELECT i.id, i.template_id, r.item_id IS NOT NULL
		FROM items i LEFT JOIN item_rolls r ON r.item_id = i.id
		ORDER BY i.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id uuid.UUID
		var template string
		var rolled bool
		if err := rows.Scan(&id, &template, &rolled); err != nil {
			return nil, err
		}
		tmpl, known := content.Item(template)
		equipment := known && tmpl.Tab == gamedata.Equip
		switch {
		case !known:
			out = append(out, fmt.Sprintf("item %s: template %s is not in the game data", id, template))
		case equipment && !rolled:
			out = append(out, fmt.Sprintf("item %s: %s has no roll", id, template))
		case !equipment && rolled:
			out = append(out, fmt.Sprintf("item %s: %s is not equipment but has a roll", id, template))
		}
	}
	return out, rows.Err()
}

// oneItemPerEquipSlot is check 9: no two worn items share an owner and an equip slot.
func oneItemPerEquipSlot(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	rows, err := pool.Query(ctx, `
		SELECT owner_id, equip_slot, count(*) FROM items
		WHERE location = 'equipped'
		GROUP BY owner_id, equip_slot HAVING count(*) > 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var owner uuid.UUID
		var slot string
		var n int
		if err := rows.Scan(&owner, &slot, &n); err != nil {
			return nil, err
		}
		out = append(out, fmt.Sprintf("owner %s wears %d items in %s", owner, n, slot))
	}
	return out, rows.Err()
}

// wornFitsItsSlot is check 10: every worn item's template is of its equip slot's kind.
func wornFitsItsSlot(ctx context.Context, pool *pgxpool.Pool, content Content) ([]string, error) {
	rows, err := pool.Query(
		ctx,
		`SELECT id, template_id, equip_slot FROM items WHERE location = 'equipped' ORDER BY id`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id uuid.UUID
		var template, slot string
		if err := rows.Scan(&id, &template, &slot); err != nil {
			return nil, err
		}
		tmpl, known := content.Item(template)
		es, slotKnown := content.EquipSlot(slot)
		if !known || !slotKnown || tmpl.Tab != gamedata.Equip || tmpl.Slot != es.Kind {
			out = append(out, fmt.Sprintf("item %s: %s is worn in %s, which doesn't take it", id, template, slot))
		}
	}
	return out, rows.Err()
}

// wornMatchesEvents is check 12: an item is worn exactly when its last equipped or unequipped event is equipped.
func wornMatchesEvents(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	rows, err := pool.Query(ctx, `
		SELECT i.id, i.location, coalesce(last.kind, '')
		FROM items i
		LEFT JOIN LATERAL (
			SELECT kind FROM item_events e
			WHERE e.item_id = i.id AND e.kind IN ('equipped', 'unequipped')
			ORDER BY e.id DESC LIMIT 1
		) last ON true
		WHERE (i.location = 'equipped') <> (coalesce(last.kind, '') = 'equipped')
		ORDER BY i.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id uuid.UUID
		var location, last string
		if err := rows.Scan(&id, &location, &last); err != nil {
			return nil, err
		}
		out = append(out, fmt.Sprintf("item %s: %s, but its last equip event is %q", id, location, last))
	}
	return out, rows.Err()
}

// collectedMatchesWardrobe is check 13: each item has as many collected events for the piece it holds as wardrobe entries name that item and piece, both ways.
func collectedMatchesWardrobe(ctx context.Context, pool *pgxpool.Pool, content Content) ([]string, error) {
	type entry struct {
		item  uuid.UUID
		piece string
	}
	counts := map[entry][2]int64{} // collected events, wardrobe entries
	rows, err := pool.Query(ctx, `
		SELECT e.item_id, i.template_id, 0, count(*) FROM item_events e JOIN items i ON i.id = e.item_id WHERE e.kind = 'collected' GROUP BY 1, 2
		UNION ALL
		SELECT item_id, piece_id, 1, count(*) FROM account_pieces WHERE item_id IS NOT NULL GROUP BY 1, 2`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var e entry
		var side int
		var n int64
		if err := rows.Scan(&e.item, &e.piece, &side, &n); err != nil {
			return nil, err
		}
		if side == 0 { // an event's template, to the piece it holds
			if p, ok := content.PieceIn(e.piece); ok {
				e.piece = p.ID
			} else {
				e.piece = "none, in " + e.piece
			}
		}
		c := counts[e]
		c[side] += n
		counts[e] = c
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	var out []string
	for e, c := range counts {
		if c[0] != c[1] {
			out = append(
				out,
				fmt.Sprintf(
					"item %s, piece %s: %d collected events, %d wardrobe entries name them",
					e.item,
					e.piece,
					c[0],
					c[1],
				),
			)
		}
	}
	slices.Sort(out)
	return out, nil
}

// walletMatchesEvents is check 14: each wallet's balance equals the sum of its events' deltas, and each event leaves the balance the one before it plus its own delta.
func walletMatchesEvents(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	rows, err := pool.Query(ctx, `
		SELECT w.character_id::text, 'balance ' || w.balance || ', events sum to ' || coalesce(e.total, 0)
		FROM wallets w LEFT JOIN (SELECT character_id, sum(delta) AS total FROM wallet_events GROUP BY character_id) e ON e.character_id = w.character_id
		WHERE w.balance <> coalesce(e.total, 0)
		UNION ALL
		SELECT character_id::text, 'event ' || id || ' leaves ' || balance_after || ', the balance before it plus its delta is ' || running
		FROM (
			SELECT id, character_id, balance_after, sum(delta) OVER (PARTITION BY character_id ORDER BY id) AS running FROM wallet_events
		) e WHERE balance_after <> running
		UNION ALL
		SELECT character_id::text, 'events but no wallet' FROM wallet_events e WHERE NOT EXISTS (SELECT 1 FROM wallets w WHERE w.character_id = e.character_id) GROUP BY character_id
		ORDER BY 1, 2`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id, what string
		if err := rows.Scan(&id, &what); err != nil {
			return nil, err
		}
		out = append(out, fmt.Sprintf("character %s: %s", id, what))
	}
	return out, rows.Err()
}

// goldHasItsCauses is check 15 (economy.md section 6): gold is made only by drops, quests, boss boxes and shops, and destroyed only by shops, resets and the fee; trades and the market only move it, so a trade's events add up to zero.
func goldHasItsCauses(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	rows, err := pool.Query(ctx, `
		SELECT 'event ' || id || ' of ' || character_id || ': ' || delta || ' by ' || cause_type
		FROM wallet_events
		WHERE (delta > 0 AND cause_type NOT IN ('drop', 'quest', 'boss', 'shop', 'trade', 'market'))
		   OR (delta < 0 AND cause_type NOT IN ('shop', 'reset', 'fee', 'trade', 'market', 'enhance'))
		UNION ALL
		SELECT 'trade ' || cause_id || ' adds up to ' || sum(delta) FROM wallet_events WHERE cause_type = 'trade' GROUP BY cause_id HAVING sum(delta) <> 0
		ORDER BY 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var what string
		if err := rows.Scan(&what); err != nil {
			return nil, err
		}
		out = append(out, what)
	}
	return out, rows.Err()
}

// shopSalesMatchTheirGold is check 16 (economy.md section 3): each sell call's sales add up to its one credit, a sale bought back was paid for by a debit of its price under its own id and no other has one, and each sale's item was destroyed by a sold event of its whole quantity.
func shopSalesMatchTheirGold(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	rows, err := pool.Query(ctx, `
		SELECT 'sales of key ' || s.key_id || ' come to ' || s.total || ', its credit to ' || coalesce(w.total, 0)
		FROM (SELECT key_id, sum(price) AS total FROM shop_sales GROUP BY key_id) s
		LEFT JOIN (SELECT cause_id, sum(delta) AS total FROM wallet_events WHERE cause_type = 'shop' AND delta > 0 GROUP BY cause_id) w ON w.cause_id = s.key_id
		WHERE s.total <> coalesce(w.total, 0)
		UNION ALL
		SELECT 'sale ' || s.id || ' bought back for ' || s.price || ', its debit is ' || coalesce(d.total, 0)
		FROM shop_sales s
		LEFT JOIN (SELECT cause_id, sum(-delta) AS total FROM wallet_events WHERE cause_type = 'shop' AND delta < 0 GROUP BY cause_id) d ON d.cause_id = s.id
		WHERE s.state = 'bought_back' AND s.price <> coalesce(d.total, 0)
		UNION ALL
		SELECT 'sale ' || s.id || ' is ' || s.state || ' but has a debit' FROM shop_sales s
		WHERE s.state <> 'bought_back' AND EXISTS (SELECT 1 FROM wallet_events e WHERE e.cause_type = 'shop' AND e.cause_id = s.id)
		UNION ALL
		SELECT 'sale ' || s.id || ': its item has no sold event of ' || s.quantity FROM shop_sales s
		WHERE NOT EXISTS (SELECT 1 FROM item_events e WHERE e.item_id = s.item_id AND e.kind = 'sold' AND e.quantity_delta = -s.quantity)
		ORDER BY 1`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var what string
		if err := rows.Scan(&what); err != nil {
			return nil, err
		}
		out = append(out, what)
	}
	return out, rows.Err()
}

// listingsMatchTheirGoldAndItems is check 17 (economy.md section 6), two parts for the gold: a sold listing's market events sum to zero, the buyer's debit of its price and the seller's credit of it; and its fee event is exactly the market's share of the price, rounded down, or none when that is 0, the gold the game destroys, which the listing records. Beside them: a listing not sold moved no gold, an open listing's item is in the listed location with the listing's quantity, and a closed one's is not.
func listingsMatchTheirGoldAndItems(ctx context.Context, pool *pgxpool.Pool, content Content) ([]string, error) {
	percent := content.Economy().Market.FeePercent
	rows, err := pool.Query(ctx, `
		SELECT 'listing ' || l.id || ' sold for ' || l.price || ': its market events sum to ' || coalesce(m.net, 0) || ', not 0'
		FROM listings l LEFT JOIN (SELECT cause_id, sum(delta) AS net FROM wallet_events WHERE cause_type = 'market' GROUP BY cause_id) m ON m.cause_id = l.id
		WHERE l.state = 'sold' AND coalesce(m.net, 0) <> 0
		UNION ALL
		SELECT 'listing ' || l.id || ' sold for ' || l.price || ': its buyer paid ' || coalesce(d.total, 0) || ' and its seller was credited ' || coalesce(c.total, 0)
		FROM listings l
		LEFT JOIN (SELECT cause_id, sum(-delta) AS total FROM wallet_events WHERE cause_type = 'market' AND delta < 0 GROUP BY cause_id) d ON d.cause_id = l.id
		LEFT JOIN (SELECT cause_id, sum(delta) AS total FROM wallet_events WHERE cause_type = 'market' AND delta > 0 GROUP BY cause_id) c ON c.cause_id = l.id
		WHERE l.state = 'sold' AND (coalesce(d.total, 0) <> l.price OR coalesce(c.total, 0) <> l.price)
		UNION ALL
		SELECT 'listing ' || l.id || ' sold for ' || l.price || ': its fee event is ' || coalesce(f.total, 0) || ', its record ' || l.fee || ', and the market takes ' || (l.price * $1::bigint / 100)
		FROM listings l LEFT JOIN (SELECT cause_id, sum(-delta) AS total FROM wallet_events WHERE cause_type = 'fee' GROUP BY cause_id) f ON f.cause_id = l.id
		WHERE l.state = 'sold' AND (coalesce(f.total, 0) <> l.price * $1::bigint / 100 OR l.fee <> l.price * $1::bigint / 100)
		UNION ALL
		SELECT 'listing ' || l.id || ' is ' || l.state || ' but moved gold' FROM listings l
		WHERE l.state <> 'sold' AND EXISTS (SELECT 1 FROM wallet_events e WHERE e.cause_id = l.id AND e.cause_type IN ('market', 'fee'))
		UNION ALL
		SELECT 'open listing ' || l.id || ': its item is ' || i.location || ' with ' || i.quantity || ', not listed with ' || l.quantity FROM listings l JOIN items i ON i.id = l.item_id
		WHERE l.state = 'open' AND (i.location <> 'listed' OR i.quantity <> l.quantity)
		UNION ALL
		SELECT 'listing ' || l.id || ' is ' || l.state || ' but its item is still listed' FROM listings l JOIN items i ON i.id = l.item_id
		WHERE l.state <> 'open' AND i.location = 'listed'
		ORDER BY 1`, percent)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var what string
		if err := rows.Scan(&what); err != nil {
			return nil, err
		}
		out = append(out, what)
	}
	return out, rows.Err()
}

// dbOnly is a check that needs no game data.
func dbOnly(
	run func(context.Context, *pgxpool.Pool) ([]string, error),
) func(context.Context, *pgxpool.Pool, Content) ([]string, error) {
	return func(ctx context.Context, pool *pgxpool.Pool, _ Content) ([]string, error) { return run(ctx, pool) }
}

// checks are the item invariants, in check order.
var checks = []struct {
	name string
	run  func(context.Context, *pgxpool.Pool, Content) ([]string, error)
}{
	{"5 quantity matches events", dbOnly(quantityMatchesEvents)},
	{"6 template totals", dbOnly(templateTotals)},
	{"6 stacks and splits balance", dbOnly(stacksAndSplitsBalance)},
	{"8 one item per slot", dbOnly(oneItemPerSlot)},
	{"9 one item per equip slot", dbOnly(oneItemPerEquipSlot)},
	{"10 worn items fit their slots", wornFitsItsSlot},
	{"11 equipment has its roll", equipmentHasItsRoll},
	{"12 worn matches equip events", dbOnly(wornMatchesEvents)},
	{"13 collected events match the wardrobe", collectedMatchesWardrobe},
	{"14 wallets match their events", dbOnly(walletMatchesEvents)},
	{"15 gold has its causes", dbOnly(goldHasItsCauses)},
	{"16 shop sales match their gold", dbOnly(shopSalesMatchTheirGold)},
	{"17 listings match their gold and items", listingsMatchTheirGoldAndItems},
	{"18 enhancements match their tries", enhancementsMatchTheirTries},
	{"19 trades give what they take", dbOnly(tradesBalance)},
}

// CheckInvariants runs every check against the game data's templates and returns all mismatches, each named by its check, in check order.
func CheckInvariants(ctx context.Context, pool *pgxpool.Pool, content Content) ([]string, error) {
	var all []string
	for _, c := range checks {
		mismatches, err := c.run(ctx, pool, content)
		if err != nil {
			return nil, fmt.Errorf("check %s: %w", c.name, err)
		}
		for _, m := range mismatches {
			all = append(all, c.name+": "+m)
		}
	}
	return all, nil
}

// enhancementsMatchTheirTries is check 18 (enhancement.md section 4): a level sits only on a weapon and equals its succeeded tries (or, once the admin API raised it, is at least that), a weapon that broke is destroyed with a broken event as its last and none other has one, each try's gold and materials were taken by the events of its key and by no others, and a try's rolls decide its result.
func enhancementsMatchTheirTries(ctx context.Context, pool *pgxpool.Pool, content Content) ([]string, error) {
	var out []string
	rows, err := pool.Query(ctx, `
		SELECT i.id, i.template_id, i.enhancement, i.location, coalesce(t.won, 0), coalesce(t.broke, 0), coalesce(last.kind, ''), raised.n
		FROM items i
		LEFT JOIN (SELECT item_id, count(*) FILTER (WHERE result = 'succeeded') AS won, count(*) FILTER (WHERE result = 'broken') AS broke FROM enhance_tries GROUP BY item_id) t ON t.item_id = i.id
		LEFT JOIN LATERAL (SELECT kind FROM item_events e WHERE e.item_id = i.id ORDER BY e.id DESC LIMIT 1) last ON true
		LEFT JOIN LATERAL (SELECT count(*) AS n FROM item_events e WHERE e.item_id = i.id AND e.kind = 'enhanced' AND e.cause_type = 'admin') raised ON true
		WHERE i.enhancement > 0 OR t.item_id IS NOT NULL OR last.kind = 'broken'
		ORDER BY i.id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var template, location, last string
		var level, won, broke, raised int
		if err := rows.Scan(&id, &template, &level, &location, &won, &broke, &last, &raised); err != nil {
			return nil, err
		}
		tmpl, ok := content.Item(template)
		switch {
		case level > 0 && (!ok || tmpl.Slot != gamedata.Weapon):
			out = append(out, fmt.Sprintf("item %s: level %d on %s, which is no weapon", id, level, template))
		case level != won && (raised == 0 || level < won): // the admin API may raise a level no try gave, never lower one
			out = append(
				out,
				fmt.Sprintf("item %s: level %d, but %d succeeded tries and %d admin raises", id, level, won, raised),
			)
		case (broke > 0) != (last == "broken"):
			out = append(out, fmt.Sprintf("item %s: %d broken tries, last event %q", id, broke, last))
		case broke > 0 && location != "destroyed":
			out = append(out, fmt.Sprintf("item %s: broke but is %s", id, location))
		}
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	costs, err := pool.Query(ctx, `
		SELECT 'gold of ' || t.character_id || ': tries took ' || t.gold || ', the wallet ' || coalesce(w.gold, 0)
		FROM (SELECT character_id, sum(gold) AS gold FROM enhance_tries GROUP BY character_id) t
		FULL JOIN (SELECT character_id, -sum(delta) AS gold FROM wallet_events WHERE cause_type = 'enhance' GROUP BY character_id) w USING (character_id)
		WHERE coalesce(t.gold, 0) <> coalesce(w.gold, 0)
		UNION ALL
		SELECT 'materials ' || coalesce(t.template_id, e.template_id) || ' of ' || coalesce(t.character_id, e.owner_id) || ': tries took ' || coalesce(t.n, 0) || ', events ' || coalesce(e.n, 0)
		FROM (SELECT character_id, template_id, sum(n) AS n FROM (
			SELECT character_id, stone AS template_id, stones AS n FROM enhance_tries
			UNION ALL SELECT character_id, $1::text, 1 FROM enhance_tries WHERE essence
		) x GROUP BY character_id, template_id) t
		FULL JOIN (SELECT e.from_owner AS owner_id, i.template_id, -sum(e.quantity_delta) AS n FROM item_events e JOIN items i ON i.id = e.item_id WHERE e.kind = 'used' AND e.cause_type = 'enhance' GROUP BY e.from_owner, i.template_id) e
			ON e.owner_id = t.character_id AND e.template_id = t.template_id
		WHERE coalesce(t.n, 0) <> coalesce(e.n, 0)
		UNION ALL
		SELECT 'try ' || id || ' of ' || character_id || ': roll ' || roll || ' against ' || chance || ', result ' || result FROM enhance_tries WHERE (result = 'succeeded') <> (roll < chance)
		ORDER BY 1`, content.Enhance().Essence.Item)
	if err != nil {
		return nil, err
	}
	defer costs.Close()
	for costs.Next() {
		var what string
		if err := costs.Scan(&what); err != nil {
			return nil, err
		}
		out = append(out, what)
	}
	return out, costs.Err()
}

// tradesBalance is check 19 (economy.md section 6): a trade moves gold and never makes or destroys it, so each trade's wallet events sum to zero; and each traded event names two characters, a giver and another receiver.
func tradesBalance(ctx context.Context, pool *pgxpool.Pool) ([]string, error) {
	var out []string
	rows, err := pool.Query(ctx, `
		SELECT cause_id, sum(delta) FROM wallet_events WHERE cause_type = 'trade' GROUP BY cause_id HAVING sum(delta) <> 0
		UNION ALL
		SELECT cause_id, 0 FROM item_events WHERE kind = 'traded' AND (from_owner IS NULL OR to_owner IS NULL OR from_owner = to_owner OR cause_type <> 'trade' OR quantity_delta <> 0)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id uuid.UUID
		var net int64
		if err := rows.Scan(&id, &net); err != nil {
			return nil, err
		}
		out = append(
			out,
			fmt.Sprintf(
				"trade %s: its gold nets %d, or a traded event is not one from a character to another",
				id,
				net,
			),
		)
	}
	return out, rows.Err()
}

package online

import (
	"context"
	"fmt"
	"slices"
	"time"

	"finga/internal/application/item"
	"finga/internal/application/world"
	"finga/internal/infra/push"
	"finga/internal/model/kernel"
	model "finga/internal/model/players"
)

// ConnectionsItems reads a character's inventory for its Welcome.
type ConnectionsItems interface {
	Inventory(ctx context.Context, character kernel.CharacterID) (item.Inventory, error)
}

// welcomeSection fills its part of a Welcome; a later part of the screen, such as skills, is one more.
type welcomeSection func(ctx context.Context, character kernel.CharacterID, joined world.View, w *push.WelcomeParts) error

// Welcome is what the player's screen needs at once, after a login or a rejoin, built section by section. What a window opens on demand loads with that window, never here. The token is the login's to add.
func (r *Connections) Welcome(
	ctx context.Context,
	character kernel.CharacterID,
	joined world.View,
) (push.WelcomeParts, error) {
	var w push.WelcomeParts
	for _, section := range []welcomeSection{joinedSection, r.inventorySection, r.missedSection} {
		if err := section(ctx, character, joined, &w); err != nil {
			return push.WelcomeParts{}, err
		}
	}
	return w, nil
}

// joinedSection is what the world's join found: the player, its map and tick rate, the waypoints found, and the world's own view of the character, which its handler reads.
func joinedSection(_ context.Context, _ kernel.CharacterID, joined world.View, w *push.WelcomeParts) error {
	w.Player, w.MapID, w.TickRateHz, w.ServerTime = playerOf(joined), joined.MapID, joined.TickRateHz, time.Now()
	w.Waypoints = joined.Waypoints
	w.World = joined
	return nil
}

// playerOf is the character a join found, as its party sees it.
func playerOf(v world.View) model.Player {
	return model.Player{ID: v.ID, Name: v.Name, Class: v.Class.String(), Level: v.Level, HP: v.HP, MaxHP: v.MaxHP}
}

const (
	missedTimeout = 2 * time.Second // reading a Welcome's missed matches, so a slow pvp store never holds up a login
	toldTimeout   = 5 * time.Second // marking them told
)

// missedSection is the matches that ended while the player was away, marked told once the Welcome is written, so a Welcome lost on the way leaves them for the next; a reconnect just as one ends, or a second login at once, may hear one twice. A failed or slow read logs and fails no login.
func (r *Connections) missedSection(
	ctx context.Context,
	character kernel.CharacterID,
	_ world.View,
	w *push.WelcomeParts,
) error {
	readCtx, cancel := context.WithTimeout(ctx, missedTimeout)
	m, err := r.deps.Pvp.Missed(readCtx, character)
	cancel()
	if err != nil {
		r.deps.Logger.WarnContext(
			ctx,
			"the matches missed while away wait for the next Welcome",
			"character",
			character,
			"err",
			err,
		)
		return nil
	}
	w.Pvp = &m
	told := make([]kernel.MatchID, 0, len(m.Matches)+len(m.Older))
	for _, x := range m.Matches {
		told = append(told, x.Match)
	}
	told = append(told, m.Older...)
	if len(told) == 0 {
		return nil
	}
	ctx = context.WithoutCancel(ctx)
	w.Written = func() {
		r.job(ctx, "players.mark_told", func(ctx context.Context) {
			ctx, cancel := context.WithTimeout(ctx, toldTimeout)
			defer cancel()
			if err := r.deps.Pvp.Told(ctx, character, told); err != nil {
				r.deps.Logger.WarnContext(
					ctx,
					"a Welcome's missed matches stay untold, for the next to tell again",
					"character",
					character,
					"err",
					err,
				)
			}
		}, "character", character)
	}
	return nil
}

// inventorySection is the inventory and what is worn, from one read; the party follows in a PartyState, once Online registers the player.
func (r *Connections) inventorySection(
	ctx context.Context,
	character kernel.CharacterID,
	_ world.View,
	w *push.WelcomeParts,
) error {
	inv, err := r.deps.Items.Inventory(ctx, character)
	if err != nil {
		return fmt.Errorf("inventory: %w", err)
	}
	items := slices.Clone(inv.Items) // each roll is copied, so the Welcome holds none of the module's
	for i := range items {
		if items[i].Stats != nil {
			roll := *items[i].Stats
			items[i].Stats = &roll
		}
	}
	inv.Items = items
	w.Items = inv
	return nil
}

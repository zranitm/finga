package players

import (
	"context"

	"finga/internal/application/world"
	"finga/internal/model/kernel"
	model "finga/internal/model/players"
)

// WorldModule is the world module as the server calls it.
type WorldModule interface {
	Join(ctx context.Context, account kernel.AccountID, p world.Presence) (world.View, error)
	Leave(ctx context.Context, p world.Presence) error
	Drop(ctx context.Context, p world.Presence) error
}

// World is the application's World over the world module.
type World struct {
	w WorldModule
}

// NewWorld adapts the world module.
func NewWorld(w WorldModule) World { return World{w: w} }

// Join joins a character through one of its connections.
func (w World) Join(
	ctx context.Context,
	conn string,
	account kernel.AccountID,
	character kernel.CharacterID,
) (model.Joined, error) {
	v, err := w.w.Join(ctx, account, world.Presence{Character: character, Conn: conn})
	if err != nil {
		return model.Joined{}, wrap(err)
	}
	return model.Joined{
		Player: model.Player{
			ID:    v.ID,
			Name:  v.Name,
			Class: v.Class.String(),
			Level: v.Level,
			HP:    v.HP,
			MaxHP: v.MaxHP,
		},
		MapID:      v.MapID,
		TickRateHz: v.TickRateHz,
		JoinSeq:    v.JoinSeq,
		Waypoints:  v.Waypoints,
		View:       v,
	}, nil
}

// Leave removes the player if it joined through the presence's connection.
func (w World) Leave(ctx context.Context, p model.Presence) error {
	return wrap(w.w.Leave(ctx, presence(p)))
}

// Drop is the presence's connection lost: a match holds the player's place a while; elsewhere it's a Leave.
func (w World) Drop(ctx context.Context, p model.Presence) error {
	return wrap(w.w.Drop(ctx, presence(p)))
}

func presence(p model.Presence) world.Presence {
	return world.Presence{Character: p.Character, Conn: p.Connection}
}

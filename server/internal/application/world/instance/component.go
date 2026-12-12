package instance

import (
	"fmt"

	"finga/internal/shared/kernel"
	"finga/pkg/transient"
)

// component is a feature of the map with map-level state of its own, which does its work at its place in a tick.
// What a feature keeps of each player is a struct of its own on the player.
type component interface {
	// step is the feature's work in a tick.
	step(i *Instance)
}

// stepComponents runs the components in order: it is the order the work had when each was a call of its own.
func (i *Instance) stepComponents() {
	for _, c := range i.components {
		c.step(i)
	}
}

// playerOf is the player a message is for: the character id, on this map through conn.
// Any other is unavailable, for the asker to retry; ifDead is what a dead player gets, nil to leave their death to the caller.
// Sequencing a press after the input it came during is atSeq's, apart from this.
func (i *Instance) playerOf(id kernel.CharacterID, conn string, ifDead error) (*player, error) {
	p, ok := i.players[id]
	switch {
	case !ok || p.Connection != conn:
		return nil, fmt.Errorf("%w: the character is not on this map through that connection", transient.ErrUnavailable)
	case p.dead && ifDead != nil:
		return nil, ifDead
	}
	return p, nil
}

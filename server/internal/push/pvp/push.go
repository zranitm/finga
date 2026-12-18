// Package pvp turns what the pvp module tells a player into the client's messages.
package pvp

import (
	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/pvp"
	"finga/internal/model/kernel"
)

// Push is the pvp module's Push.
type Push struct{}

var _ pvp.Push = Push{}

// New is the pvp module's Push.
func New() Push { return Push{} }

// Queued is the player in a mode's queue, and who waits with them.
func (Push) Queued(p pvp.Queued) any { return queued(p) }

func queued(p pvp.Queued) *clientv1.PvpQueued {
	return &clientv1.PvpQueued{
		Mode:        p.Mode,
		SinceMs:     uint32(p.Since.Milliseconds()),
		Members:     ids(p.Members),
		WaitingRoom: p.WaitingRoom,
	} //nolint:gosec // a wait of minutes
}

func ids(cs []kernel.CharacterID) []string {
	out := make([]string, 0, len(cs))
	for _, c := range cs {
		out = append(out, c.String())
	}
	return out
}

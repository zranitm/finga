package push

import (
	"time"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/item"
	"finga/internal/application/pvp"
	"finga/internal/application/world"
	model "finga/internal/model/players"
)

// WelcomeParts are what a joined player's screen starts from, after a login or a rejoin the player didn't ask for: the account's own fields and each module's part as the module left it.
type WelcomeParts struct {
	Token      string // replaces the one Hello sent; empty after a rejoin, where the client keeps its own
	Player     model.Player
	MapID      string
	ServerTime time.Time
	TickRateHz int
	Waypoints  []string // the ids of those found
	World      world.View
	Items      item.Inventory
	Pvp        *pvp.Missed // the matches missed while away; nil for none
	Written    func()      // run once the Welcome is written to the socket, never if it isn't; nil for none
}

// Welcome is the client's Welcome for a join.
func Welcome(w WelcomeParts) *clientv1.Welcome {
	out := &clientv1.Welcome{
		Token:      w.Token,
		MapId:      w.MapID,
		ServerTime: w.ServerTime.UnixMilli(),
		TickRateHz: uint32(w.TickRateHz),
		Waypoints:  w.Waypoints,
	}
	welcomeWorld(w, w.World, out)
	welcomeInventory(w.Items, out)
	if w.Pvp != nil {
		welcomeMissed(*w.Pvp, out)
	}
	return out
}

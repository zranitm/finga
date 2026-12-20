package message

import (
	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/online"
)

// Welcome is the client's Welcome for a join.
func Welcome(w online.WelcomeParts) *clientv1.Welcome {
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

// Package account builds the account's part of the Welcome.
package account

import (
	clientv1 "finga/api/gen/client/v1"
	model "finga/internal/model/account"
	"finga/internal/wire"
)

// Welcome registers the account's part of the Welcome: the token, the clock and the waypoints a join answers with.
func Welcome(ws *wire.Welcomes) {
	ws.Fields(func(w model.Welcome, out *clientv1.Welcome) {
		out.Token, out.MapId, out.ServerTime, out.TickRateHz, out.Waypoints = w.Token, w.MapID, w.ServerTime.UnixMilli(), uint32(
			w.TickRateHz,
		), w.Waypoints
	})
}

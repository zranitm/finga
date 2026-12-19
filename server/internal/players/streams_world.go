package players

import (
	model "finga/internal/model/players"
	"finga/internal/push"
)

// worldDelivered routes a delivery to its session; rejoins run off this goroutine, as their Snapshots arrive on it.
func (g *Streams) worldDelivered(ev model.WorldEvent) {
	switch ev := ev.(type) {
	case model.WorldSubscribed:
		if broke, active := g.sessions.WorldSubscribed(); broke {
			for _, s := range active {
				g.sessions.Rejoin(s)
			}
		}
	case model.Detached:
		if s := g.sessions.ByConn(ev.Connection); s != nil {
			g.sessions.Rejoin(s)
		} else {
			g.sessions.LeaveGhost(model.Presence{Character: ev.Character, Connection: ev.Connection})
		}
	case model.WorldDelivery:
		if s := g.sessions.ByConn(ev.Connection); s != nil {
			if err := push.World(s.outbox, g.cache, ev.Delivery); err != nil {
				g.deps.Logger.Error("a world event is no message", "conn", s.connID, "err", err)
			}
		} else {
			g.sessions.LeaveGhost(model.Presence{Character: ev.Character, Connection: ev.Connection})
		}
	}
}

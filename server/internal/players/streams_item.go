package players

import (
	model "finga/internal/model/players"
	"finga/internal/push"
)

// itemDelivered hands an item push to its player, if they're on this server.
func (g *Streams) itemDelivered(ev model.ItemDelivery) {
	if s := g.sessions.ByCharacter(ev.Character); s != nil {
		g.tell(s, ev.Delivery, push.Item)
	}
}

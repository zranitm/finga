package push

import (
	"fmt"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/item"
	"finga/internal/application/pvp"
	"finga/internal/application/world"
	model "finga/internal/model/players"
	pushworld "finga/internal/push/world"
)

// Welcome is the client's Welcome for a join: the account's own fields, then the world's, the item module's and the pvp module's parts, each as its module left it in w. A missing part of the world or the items is an error, and the Welcome is not built; the pvp part is optional.
func Welcome(w model.Welcome) (*clientv1.Welcome, error) {
	view, ok := w.World.(world.View)
	if !ok {
		return nil, fmt.Errorf("push: the Welcome has no world part, but %T", w.World)
	}
	inv, ok := w.Items.(item.Inventory)
	if !ok {
		return nil, fmt.Errorf("push: the Welcome has no item part, but %T", w.Items)
	}
	out := &clientv1.Welcome{}
	out.Token, out.MapId, out.ServerTime, out.TickRateHz, out.Waypoints = w.Token, w.MapID, w.ServerTime.UnixMilli(), uint32(
		w.TickRateHz,
	), w.Waypoints
	pushworld.Welcome(w, view, out)
	welcomeInventory(inv, out)
	if w.Pvp != nil {
		missed, ok := w.Pvp.(pvp.Missed)
		if !ok {
			return nil, fmt.Errorf("push: the Welcome's pvp part is a %T", w.Pvp)
		}
		welcomeMissed(missed, out)
	}
	return out, nil
}

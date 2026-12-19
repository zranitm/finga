package players

import (
	"finga/internal/application/world"
	model "finga/internal/model/players"
)

// delivered turns one world delivery into its events: a Frame into one per recipient, each the frame and the recipient it is for.
func delivered(d world.Delivery, deliver func(model.WorldEvent)) {
	switch ev := d.Event.(type) {
	case world.Frame:
		frame := &ev
		for _, r := range ev.Recipients {
			deliver(
				model.WorldDelivery{
					Connection: r.Connection,
					Character:  r.Character,
					Delivery:   model.Delivery{Tick: d.Tick, Event: world.Framed{Frame: frame, To: r}},
				},
			)
		}
	case world.Detached:
		deliver(model.Detached{Connection: d.Conn, Character: d.Character})
	default:
		deliver(
			model.WorldDelivery{
				Connection: d.Conn,
				Character:  d.Character,
				Delivery:   model.Delivery{Tick: d.Tick, Event: d.Event, MapID: d.MapID, Starts: d.Starts},
			},
		)
	}
}

// Package push sends what the modules tell a player: the router finds the connection a module's Push names and each module's port hands it the client message that package message makes of the event, to the connection's outbox, which writes it to the socket. It holds no state of its own but the address book and the outboxes' hold, and starts no goroutine.
package push

import (
	"finga/internal/application/online"
	"finga/internal/infra/push/message"
	model "finga/internal/model/players"
)

// Item tells the player one of the item module's deliveries, as its client message; an event that is none of them is an error and tells nothing.
func Item(o online.Queue, event any) error {
	msg, err := message.Item(event)
	if err != nil {
		return err
	}
	o.Deliver(model.Delivery{Event: msg})
	return nil
}

// Pvp tells the player one of the pvp module's deliveries, as its client message; an event that is none of them is an error and tells nothing.
func Pvp(o online.Queue, event any) error {
	msg, err := message.Pvp(event)
	if err != nil {
		return err
	}
	o.Deliver(model.Delivery{Event: msg})
	return nil
}

// Social tells the player one of the social module's deliveries, as its client message; an event that is none of them is an error and tells nothing.
func Social(o online.Queue, event any) error {
	msg, err := message.Social(event)
	if err != nil {
		return err
	}
	o.Deliver(model.Delivery{Event: msg})
	return nil
}

// World tells the player a world delivery, its message made on the connection's writer, so the map's tick, which pushes it, never makes or encodes it: cache shares each frame part's encoding among the recipients. An event no map raises is logged by the writer and skipped. The event must not change after this call.
func World(o online.Queue, cache *message.Cache, d model.Delivery) {
	event := d.Event
	d.Event = later{make: func() (any, error) { return message.World(cache, event) }}
	o.DeliverWorld(d)
}

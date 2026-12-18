package instance

import model "finga/internal/model/world"

// Push turns what a map raises into the messages its players are sent, each an opaque message the stream carries to the connection as it is; the map never names the wire.
type Push interface {
	Damage(model.Damage) any
	AreaEntered(model.AreaEntered) any
}

// raised is a message raised for the tick's players, and whom it is for: a message heard where its source or its target stands, or anywhere.
type raised struct {
	msg      any
	src, tgt model.EntityRef
	near     bool
	fight    bool // the blow puts both its sides in combat
}

// payload is what a raised event sends: a raised one's message, and any other event as it is.
func payload(e any) any {
	if c, ok := e.(raised); ok {
		return c.msg
	}
	return e
}

// blow raises a Damage as those near its source and its target see it, and puts both sides in combat as it goes out.
func (i *Instance) blow(d model.Damage) {
	i.events = append(
		i.events,
		raised{msg: i.deps.Push.Damage(d), src: d.Source, tgt: d.Target, near: true, fight: true},
	)
}

// only raises msg for p alone, with the tick's broadcast.
func (i *Instance) only(p *player, msg any) { p.private = append(p.private, msg) }

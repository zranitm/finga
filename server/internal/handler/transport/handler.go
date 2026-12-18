package transport

import (
	"errors"

	"finga/internal/wire"
)

// Handler is one module's side of the transport: the encoders of the pushes it owns, the client messages it routes and
// its REST routes. Each is optional, as a module may have only some of the three.
type Handler struct {
	Encoders func(*Encoders) error
	WS       Routes
	REST     func(REST)
}

// Handlers are the modules' sides, mounted together.
type Handlers []Handler

// NewEncoders returns the push encoders every handler registers, over the Welcome's sections.
func (hs Handlers) NewEncoders(welcomes *wire.Welcomes) (*Encoders, error) {
	encoders := NewEncoders(welcomes)
	var errs []error
	for _, h := range hs {
		if h.Encoders != nil {
			errs = append(errs, h.Encoders(encoders))
		}
	}
	return encoders, errors.Join(errs...)
}

// Routes returns each handler's client messages, in order.
func (hs Handlers) Routes() []Routes {
	var out []Routes
	for _, h := range hs {
		if h.WS != nil {
			out = append(out, h.WS)
		}
	}
	return out
}

// REST returns each handler's REST routes, in order.
func (hs Handlers) REST() []func(REST) {
	var out []func(REST)
	for _, h := range hs {
		if h.REST != nil {
			out = append(out, h.REST)
		}
	}
	return out
}

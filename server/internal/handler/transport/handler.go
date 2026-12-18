package transport

// Handler is one module's side of the transport: the client messages it routes and its REST routes. Each is optional, as
// a module may have only one of the two.
type Handler struct {
	WS   Routes
	REST func(REST)
}

// Handlers are the modules' sides, mounted together.
type Handlers []Handler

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

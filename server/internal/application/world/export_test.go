package world

// Over is the module over an application a test built from fake ports, with the maps' tick rate and push, as New builds it over the real ones.
func Over(svc service, tickRateHz int, push Push) *Module {
	return &Module{svc: svc, push: push, tickRate: tickRateHz}
}

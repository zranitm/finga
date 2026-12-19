package world

import (
	"finga/pkg/hub"
)

// Over is the module over an application a test built from fake ports, with the maps' tick rate, as New builds it over the real ones.
func Over(svc service, tickRateHz int) *Module {
	return &Module{svc: svc, deliver: hub.New[Delivery](deliverQueue), tickRate: tickRateHz}
}

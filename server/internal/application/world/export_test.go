package world

import (
	"finga/internal/shared/facade"
	"finga/pkg/hub"
)

// Over is the module over an application a test built from fake ports, with its calls and the maps' tick rate, as New builds it over the real ones.
func Over(calls *facade.Calls, svc service, tickRateHz int) *Module {
	return &Module{calls: calls, svc: svc, deliver: hub.New[Delivery](deliverQueue), tickRate: tickRateHz}
}

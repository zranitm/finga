package item

import (
	"net/http"

	"finga/internal/handler/transport/rest"
	"finga/internal/model/kernel"
)

// StatusRows are the HTTP statuses the module's REST answers carry for its failures; the failures not listed answer 409.
var StatusRows = []rest.StatusRow{
	rest.Status(kernel.ErrItemNotFound, http.StatusNotFound),
	rest.Status(kernel.ErrBadQuantity, http.StatusBadRequest),
	rest.Status(kernel.ErrBadSlot, http.StatusBadRequest),
	rest.Status(kernel.ErrWrongTab, http.StatusBadRequest),
	rest.Status(kernel.ErrUnknownItem, http.StatusBadRequest),
	rest.Status(kernel.ErrWrongEquipSlot, http.StatusBadRequest),
	rest.Status(kernel.ErrNotEquipment, http.StatusBadRequest),
	rest.Status(kernel.ErrBadBatchSize, http.StatusBadRequest),
	rest.Status(kernel.ErrNotUsable, http.StatusBadRequest),
	rest.Status(kernel.ErrUnknownPiece, http.StatusBadRequest),
	rest.Status(kernel.ErrWrongLookSlot, http.StatusBadRequest),
	rest.Status(kernel.ErrNotAWeapon, http.StatusBadRequest),
}

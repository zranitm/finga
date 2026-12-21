package item

import (
	"net/http"

	"finga/internal/handler/transport"
	"finga/internal/model/kernel"
)

// StatusRows are the HTTP statuses the module's REST answers carry for its failures; the failures not listed answer 409.
var StatusRows = []transport.StatusRow{
	transport.Status(kernel.ErrItemNotFound, http.StatusNotFound),
	transport.Status(kernel.ErrBadQuantity, http.StatusBadRequest),
	transport.Status(kernel.ErrBadSlot, http.StatusBadRequest),
	transport.Status(kernel.ErrWrongTab, http.StatusBadRequest),
	transport.Status(kernel.ErrUnknownItem, http.StatusBadRequest),
	transport.Status(kernel.ErrWrongEquipSlot, http.StatusBadRequest),
	transport.Status(kernel.ErrNotEquipment, http.StatusBadRequest),
	transport.Status(kernel.ErrBadBatchSize, http.StatusBadRequest),
	transport.Status(kernel.ErrNotUsable, http.StatusBadRequest),
	transport.Status(kernel.ErrUnknownPiece, http.StatusBadRequest),
	transport.Status(kernel.ErrWrongLookSlot, http.StatusBadRequest),
	transport.Status(kernel.ErrNotAWeapon, http.StatusBadRequest),
}

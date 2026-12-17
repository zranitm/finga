package clientview

import (
	"strconv"

	"finga/internal/model/gamedata"
)

// GroundsOf is each ground's colour by name as 0xrrggbb, which the 3D ground and the map image paint with; the region bakes carry the same palette.
func GroundsOf(d *gamedata.Data) map[string]int {
	out := map[string]int{}
	for name, hex := range d.Grounds() {
		rgb, _ := strconv.ParseUint(hex[1:], 16, 32) // the kit's decode holds every one to #rrggbb
		out[name] = int(rgb)
	}
	return out
}

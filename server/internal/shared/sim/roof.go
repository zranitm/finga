package sim

import "math"

// roofAt is the height of the box's top over (x, z): Top for a flat box, and for a house, whose Eaves are over zero, the gable that rises from the eaves at its long sides to the ridge, Top, along its middle line. The point is taken inside the footprint.
func (b Box) roofAt(x, z float64) float64 {
	if b.Eaves <= 0 {
		return b.Top
	}
	dx, dz := x-b.X, z-b.Z
	u := float64(dx*b.UX) + float64(dz*b.UZ)
	v := float64(dz*b.UX) - float64(dx*b.UZ)
	across := math.Abs(v) / b.HalfD // the ridge runs along the width, the longer side
	if b.HalfW < b.HalfD {
		across = math.Abs(u) / b.HalfW
	}
	across = min(across, 1)
	return b.Eaves + float64((b.Top-b.Eaves)*(1-across))
}

// roofSlope is how steep the gable is: a rise per metre from the eaves to the ridge across the short half.
func (b Box) roofSlope() float64 {
	return (b.Top - b.Eaves) / min(b.HalfW, b.HalfD)
}

// holdsAbove reports whether the box is higher than y where a body at (x, z) meets it: its top over the nearest point of its footprint to (x, z), which is (x, z) itself inside it. A roof's low edge lets a body above the eaves over it.
func (b Box) holdsAbove(x, z, y float64) bool {
	if b.Eaves <= 0 {
		return b.Top > y
	}
	dx, dz := x-b.X, z-b.Z
	u := float64(dx*b.UX) + float64(dz*b.UZ)
	v := float64(dz*b.UX) - float64(dx*b.UZ)
	qu, qv := max(-b.HalfW, min(u, b.HalfW)), max(-b.HalfD, min(v, b.HalfD))
	return b.roofAt(b.X+float64(qu*b.UX)-float64(qv*b.UZ), b.Z+float64(qu*b.UZ)+float64(qv*b.UX)) > y
}

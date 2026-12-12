package sim

import "math"

// Climb is how a body out of combat grabs a climbable surface and climbs it (climbing.md section 5): pushing into one whose top is Above over the feet for Grab seconds grabs on, up, down and along go at Speed, and at the top the body pulls up over Mantle seconds. The zero Climb never climbs, as in combat.
type Climb struct {
	Grab   float64 `json:"grab"`   // s of pushing into it
	Speed  float64 `json:"speed"`  // m/s up, down and along
	Above  float64 `json:"above"`  // m: only a top this far over the feet is climbed
	Mantle float64 `json:"mantle"` // s to pull up onto a top
}

// Surface kinds a body climbs.
const (
	climbBox      = 1
	climbCylinder = 2
	climbFace     = 3 // a raised cliff's face, whose Cling holds the way downhill in NX, NZ
)

// Cling is a body's hold on a climb: Kind is the surface it climbs, 0 for none, with Index its solid; Push counts the sub-steps spent pushing into a climbable surface before the grab; Mantle is the sub-steps left of the pull up, whose way in is (NX, NZ), the surface's outward normal where it began.
type Cling struct {
	Kind   int     `json:"kind,omitzero"`
	Index  int     `json:"index,omitzero"`
	Push   int     `json:"push,omitzero"`
	Mantle int     `json:"mantle,omitzero"`
	NX     float64 `json:"nx,omitzero"`
	NZ     float64 `json:"nz,omitzero"`
}

const (
	pressesInto  = 0.5  // the share of the keys' push that counts as into a surface
	touches      = 1e-6 // how near the contact distance a body is taken to touch
	mantleInset  = 0.6  // m in from the edge a pull up ends
	pushOffSteps = 12   // sub-steps of a push off the wall, 0.2 s
)

// EndClimb is s letting go, as an attack or a skill pressed does: it falls as from a jump.
func EndClimb(s State) State {
	s.Climb = Cling{}
	return s
}

// climbSteps is how many sub-steps seconds take, at least one.
func climbSteps(seconds float64, p Params) int {
	return max(1, int(math.Round(seconds/p.Dt)))
}

// surface is where (x, z) lies against solid idx of kind: the nearest point of its footprint, the unit way out from it to (x, z), how far (x, z) is from it, how far in a pull up ends, and the solid's top. ok is false for a point inside the footprint or on its edge.
func surface(g Geometry, kind int, idx int, x, z float64) (qx, qz, nx, nz, gap, inset, top float64, ok bool) {
	switch kind {
	case climbCylinder:
		c := g.Cylinders[idx]
		inset, top = min(mantleInset, c.Radius), c.Top
		dx, dz := x-c.X, z-c.Z
		d := math.Sqrt(float64(dx*dx) + float64(dz*dz))
		if d <= c.Radius {
			return
		}
		nx, nz = dx/d, dz/d
		return c.X + float64(nx*c.Radius), c.Z + float64(nz*c.Radius), nx, nz, d - c.Radius, inset, top, true
	case climbBox:
		b := g.Boxes[idx]
		top = b.Top
		dx, dz := x-b.X, z-b.Z
		u, v := float64(dx*b.UX)+float64(dz*b.UZ), float64(dz*b.UX)-float64(dx*b.UZ)
		qu, qv := max(-b.HalfW, min(u, b.HalfW)), max(-b.HalfD, min(v, b.HalfD))
		gu, gv := u-qu, v-qv
		d := math.Sqrt(float64(gu*gu) + float64(gv*gv))
		if d == 0 {
			return
		}
		nu, nv := gu/d, gv/d
		nx, nz = float64(nu*b.UX)-float64(nv*b.UZ), float64(nu*b.UZ)+float64(nv*b.UX)
		qx, qz = b.X+float64(qu*b.UX)-float64(qv*b.UZ), b.Z+float64(qu*b.UZ)+float64(qv*b.UX)
		return qx, qz, nx, nz, d, boxInset(b, nx, nz), top, true
	}
	return
}

// clingTo finds the climbable solid s touches whose top is more than above over its feet, the nearest to its contact distance, and says which.
func clingTo(s State, g Geometry, p Params) (kind int, idx int, found bool) {
	r := p.Radius + touches
	x0, z0, x1, z1 := s.X-r, s.Z-r, s.X+r, s.Z+r
	best := math.Inf(1)
	try := func(k int, i int, top float64) {
		if top <= s.Y+p.Climb.Above {
			return
		}
		if _, _, _, _, gap, _, _, ok := surface(g, k, i, s.X, s.Z); ok {
			if off := math.Abs(gap - p.Radius); off <= touches && off < best {
				kind, idx, found, best = k, i, true, off
			}
		}
	}
	boxes := g.near(false, x0, z0, x1, z1)
	for i, ok := boxes.next(); ok; i, ok = boxes.next() {
		if b := g.Boxes[i]; b.Climb {
			try(climbBox, i, b.Top)
		}
	}
	cylinders := g.near(true, x0, z0, x1, z1)
	for i, ok := cylinders.next(); ok; i, ok = cylinders.next() {
		if c := g.Cylinders[i]; c.Climb {
			try(climbCylinder, i, c.Top)
		}
	}
	return
}

// grabbing counts a sub-step of pushing (x, z) into a climbable surface s touches, and grabs on at the count; any other sub-step ends the count.
func grabbing(s State, x, z float64, g Geometry, p Params) State {
	kind, idx, found := clingTo(s, g, p)
	if found {
		if qx, qz, nx, nz, _, _, _, ok := surface(
			g,
			kind,
			idx,
			s.X,
			s.Z,
		); ok &&
			-(float64(x*nx)+float64(z*nz)) > pressesInto {
			if s.Climb.Push++; s.Climb.Push >= climbSteps(p.Climb.Grab, p) {
				s.Climb = Cling{Kind: kind, Index: idx}
				s.X, s.Z = qx+float64(nx*p.Radius), qz+float64(nz*p.Radius)
				s = cling(s)
			}
			return s
		}
	} else if nx, nz, ok := facing(s, x, z, g, p); ok && -(float64(x*nx)+float64(z*nz)) > pressesInto {
		if s.Climb.Push++; s.Climb.Push >= climbSteps(p.Climb.Grab, p) {
			s.Climb = Cling{Kind: climbFace, NX: nx, NZ: nz}
			s = cling(s)
		}
		return s
	}
	s.Climb.Push = 0
	return s
}

// cling is s just grabbed on: still, and with its wings, sprint and jump's flight state gone, as landing clears them.
func cling(s State) State {
	s.VX, s.VY, s.VZ, s.Move, s.OnGround = 0, 0, 0, Move{}, false
	s.Sprint, s.Flying, s.Plunging, s.Jumped, s.Beats, s.Ceiling = 0, false, false, false, 0, 0
	return s
}

// climbing is one sub-step on the wall: the keys' part into the surface climbs up, out of it down, and along it moves along, round a rock or a corner, all at the climb's speed; feet reaching the top start the pull up, the ground ends the climb, a press of jump pushes off, and the pull up moves the body onto the top.
func climbing(s State, in Input, g Geometry, p Params) State {
	x, z := keys(in.Right, in.Left), keys(in.Up, in.Down)
	if x != 0 && z != 0 {
		x, z = float64(x*Diagonal), float64(z*Diagonal)
	}
	s.Sprint, s.Walk = 0, in.Walk
	s.VX, s.VY, s.VZ = 0, 0, 0
	press := in.Jump && !s.Pressed
	s.Pressed = in.Jump
	c := s.Climb
	if c.Kind == climbFace {
		return climbingFace(s, x, z, press, g, p)
	}
	if c.Kind == climbBox && g.Boxes[c.Index].Roof {
		return climbingRoof(s, x, z, press, g, p, g.Boxes[c.Index])
	}
	_, _, nx, nz, _, inset, top, ok := surface(g, c.Kind, c.Index, s.X, s.Z)
	if c.Mantle > 0 {
		step := float64(p.Radius+mantleIn(g, c)) / float64(climbSteps(p.Climb.Mantle, p))
		s.X, s.Z = s.X-float64(c.NX*step), s.Z-float64(c.NZ*step)
		if s.Climb.Mantle--; s.Climb.Mantle == 0 {
			s.Climb, s.Y, s.OnGround = Cling{}, topAt(g, c, s.X, s.Z), true
		}
		return s
	}
	if !ok {
		s.Climb = Cling{}
		return s
	}
	if press { // off the wall, away from it with a jump's rise
		s.Climb, s.VY, s.OnGround, s.Jumped, s.Beats = Cling{}, p.JumpVelocity, false, true, 0
		if p.Flight.Beats > 0 {
			s.Ceiling = s.Y + p.Flight.Ceiling
		}
		s.Move = Move{VX: float64(nx * p.WalkSpeed), VZ: float64(nz * p.WalkSpeed), Left: pushOffSteps}
		return s
	}
	s.HX, s.HZ = -nx, -nz
	step := float64(p.Climb.Speed * p.Dt)
	into, along := -(float64(x*nx) + float64(z*nz)), float64(x*-nz)+float64(z*nx)
	a := float64(along * step)
	if rx, rz, mx, mz, _, _, _, ok := surface(g, c.Kind, c.Index, s.X+float64(a*-nz), s.Z+float64(a*nx)); ok {
		if x, z := rx+float64(
			mx*p.Radius,
		), rz+float64(
			mz*p.Radius,
		); fits(
			s,
			x,
			z,
			c,
			g,
			p,
		) { // along only where a body may stand
			s.X, s.Z = x, z
		}
	}
	y := s.Y + float64(into*step)
	switch ground := Ground(s.X, s.Z, y, g); {
	case y >= top:
		s.Y = top
		if ex, ez := s.X-float64(
			nx*(p.Radius+inset),
		), s.Z-float64(
			nz*(p.Radius+inset),
		); fitsAt(
			ex,
			ez,
			top,
			c,
			g,
			p,
		) { // pulled up only onto a top with room
			s.Climb.Mantle, s.Climb.NX, s.Climb.NZ = climbSteps(p.Climb.Mantle, p), nx, nz
		}
	case y <= ground && into < 0: // going down, the foot ends it on the ground
		s.Climb, s.Y, s.OnGround = Cling{}, ground, true
	default:
		s.Y = y
	}
	return s
}

// fits is whether a body of s's feet may stand at (x, z) on the wall c: as a move of the walk would, clear of every other solid and mob, not into a wall cell, and not onto a cliff's face from outside one.
func fits(s State, x, z float64, c Cling, g Geometry, p Params) bool {
	if g.Terrain.Walled(x, z) && !g.Terrain.Walled(s.X, s.Z) || g.Terrain.Barred(x, z) && !g.Terrain.Barred(s.X, s.Z) {
		return false
	}
	return fitsAt(x, z, s.Y, c, g, p)
}

// fitsAt is whether a body with feet at y stands at (x, z) in no wall cell, overlapping no solid but the one c holds, whose top is over a step above y, and no mob.
func fitsAt(x, z, y float64, c Cling, g Geometry, p Params) bool {
	if g.Terrain.Walled(x, z) { // deep water, the ring and a cave's rock are walls at any height: no climb ends in one
		return false
	}
	r := p.Radius - touches
	x0, z0, x1, z1 := x-p.Radius, z-p.Radius, x+p.Radius, z+p.Radius
	boxes := g.near(false, x0, z0, x1, z1)
	for i, ok := boxes.next(); ok; i, ok = boxes.next() {
		if b := g.Boxes[i]; b.Top > y+p.Step && (c.Kind != climbBox || c.Index != i) {
			if _, _, _, _, gap, _, _, ok := surface(g, climbBox, i, x, z); !ok || gap < r {
				return false
			}
		}
	}
	cylinders := g.near(true, x0, z0, x1, z1)
	for i, ok := cylinders.next(); ok; i, ok = cylinders.next() {
		if cy := g.Cylinders[i]; cy.Top > y+p.Step && (c.Kind != climbCylinder || c.Index != i) {
			if _, _, _, _, gap, _, _, ok := surface(g, climbCylinder, i, x, z); !ok || gap < r {
				return false
			}
		}
	}
	blockers := g.nearBlockers(x0, z0, x1, z1)
	for i, ok := blockers.next(); ok; i, ok = blockers.next() {
		if b := g.Blockers[i]; y < b.Top && y+p.Height > b.Bottom {
			dx, dz := x-b.X, z-b.Z
			if reach := b.Radius + r; float64(dx*dx)+float64(dz*dz) < float64(reach*reach) {
				return false
			}
		}
	}
	return true
}

// boxInset is how far in a pull up onto box b comes out from its edge where the way out is (nx, nz): onto a house's ridge, across the short half from a long side, else 0.6 m, or the middle of a small top.
func boxInset(b Box, nx, nz float64) float64 {
	if !b.Roof {
		return min(mantleInset, b.HalfW, b.HalfD)
	}
	ax, az := b.UX, b.UZ // the ridge's way, along the longer side
	across := b.HalfD
	if b.HalfW < b.HalfD {
		ax, az, across = -b.UZ, b.UX, b.HalfW
	}
	if math.Abs(float64(nx*ax)+float64(nz*az)) < pressesInto { // from a long side
		return across
	}
	return min(mantleInset, b.HalfW, b.HalfD)
}

// mantleIn is how far in the pull up c is making goes, from the surface's way out held in c.
func mantleIn(g Geometry, c Cling) float64 {
	switch c.Kind {
	case climbCylinder:
		return min(mantleInset, g.Cylinders[c.Index].Radius)
	case climbBox:
		return boxInset(g.Boxes[c.Index], c.NX, c.NZ)
	}
	return 0
}

// topAt is the height of the surface c holds where (x, z) is: a house's roof there, else the solid's top.
func topAt(g Geometry, c Cling, x, z float64) float64 {
	switch c.Kind {
	case climbCylinder:
		return g.Cylinders[c.Index].Top
	case climbBox:
		return g.Boxes[c.Index].RoofAt(x, z)
	}
	return 0
}

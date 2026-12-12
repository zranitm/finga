package sim

import "math"

const (
	faceProbe = 0.15 // m past a body's centre that a face's cell is looked for: more than a sub-step's walk
	faceReach = 0.25 // m between the steps that look for where a pull up comes out
	faceSteps = 36   // the most steps, 9 m: a face thicker than that isn't climbed
	faceMore  = 12   // the most steps, 3 m, a pull up's end moves farther in to leave the body's footprint clear of the face's cells
	slopeStep = 0.05 // m between the steps that follow a face's slope
)

const diagonal = 0.7071067811865476 // the share of a radius a diagonal point lies along each axis

// faceNormal is the way downhill where the ground first rises on the way from (x, z) toward (ux, uz), a unit vector, from the rise a half cell either side; ok is false when it doesn't rise within faceSteps.
func faceNormal(g Geometry, x, z, ux, uz float64) (nx, nz float64, ok bool) {
	h := float64(g.Terrain.Cell * 0.5)
	for i := range faceSteps {
		d := float64(float64(i) * faceReach)
		px, pz := x+float64(ux*d), z+float64(uz*d)
		gx, gz := g.Terrain.Height(
			px+h,
			pz,
		)-g.Terrain.Height(
			px-h,
			pz,
		), g.Terrain.Height(
			px,
			pz+h,
		)-g.Terrain.Height(
			px,
			pz-h,
		)
		if m := math.Sqrt(float64(gx*gx) + float64(gz*gz)); m >= 1e-9 {
			return -gx / m, -gz / m, true
		}
	}
	return 0, 0, false
}

// climbable is whether (x, z) is in a face's cell and no wall's.
func climbable(g Geometry, x, z float64) bool {
	return g.Terrain.Faced(x, z) && !g.Terrain.Walled(x, z)
}

// faceTop is where a pull up from (x, z) up the face with way downhill (nx, nz) comes out: the way to go, the ground where it ends 0.6 m in from the face's edge, found when the face ends within faceSteps, and room when the body's footprint there is clear of every barred cell; the end moves in, up to faceMore steps, until it is.
func faceTop(g Geometry, x, z, nx, nz, r float64) (dx, dz, top float64, found, room bool) {
	for i := 1; i <= faceSteps; i++ {
		d := float64(float64(i) * faceReach)
		if ex, ez := x-float64(nx*d), z-float64(nz*d); g.Terrain.Barred(ex, ez) {
			continue
		}
		for j := 0; j <= faceMore; j++ {
			e := d + mantleInset + float64(float64(j)*faceReach)
			dx, dz = -float64(nx*e), -float64(nz*e)
			if clearFootprint(g, x+dx, z+dz, r) {
				return dx, dz, g.Terrain.Height(x+dx, z+dz), true, true
			}
		}
		dx, dz = -float64(nx*(d+mantleInset)), -float64(nz*(d+mantleInset))
		return dx, dz, g.Terrain.Height(x+dx, z+dz), true, false
	}
	return 0, 0, 0, false, false
}

// clearFootprint is whether no barred cell lies under a body of radius r at (x, z): its middle and eight points round its edge.
func clearFootprint(g Geometry, x, z, r float64) bool {
	d := float64(r * diagonal)
	for _, o := range [...][2]float64{{0, 0}, {r, 0}, {-r, 0}, {0, r}, {0, -r}, {d, d}, {d, -d}, {-d, d}, {-d, -d}} {
		if g.Terrain.Barred(x+o[0], z+o[1]) {
			return false
		}
	}
	return true
}

// facing is the way downhill of the face a body at s pushing (x, z) walks into: its cell lies just ahead, the body outside every barred cell, and its top is more than above over the feet.
func facing(s State, x, z float64, g Geometry, p Params) (nx, nz float64, ok bool) {
	if x == 0 && z == 0 || g.Terrain.Barred(s.X, s.Z) {
		return 0, 0, false
	}
	qx, qz := s.X+float64(x*faceProbe), s.Z+float64(z*faceProbe)
	if !climbable(g, qx, qz) {
		return 0, 0, false
	}
	nx, nz, ok = faceNormal(g, qx, qz, x, z)
	if !ok {
		return 0, 0, false
	}
	if _, _, top, found, _ := faceTop(g, s.X, s.Z, nx, nz, p.Radius); !found || top <= s.Y+p.Climb.Above {
		return 0, 0, false
	}
	return nx, nz, true
}

// climbingFace is one sub-step on a cliff's face, as climbing is on a solid: the keys' part uphill climbs, downhill descends, across moves along the contour where the face goes on, feet reaching the ground over the edge start the pull up, the ground below ends the climb, and a press pushes off downhill.
func climbingFace(s State, x, z float64, press bool, g Geometry, p Params) State {
	c := s.Climb
	if c.Mantle > 0 {
		m := float64(climbSteps(p.Climb.Mantle, p))
		s.X, s.Z = s.X+c.NX/m, s.Z+c.NZ/m
		if s.Climb.Mantle--; s.Climb.Mantle == 0 {
			s.Climb, s.Y, s.OnGround = Cling{}, g.Terrain.Height(s.X, s.Z), true
		}
		return s
	}
	ax, az := s.X-float64(c.NX*faceProbe), s.Z-float64(c.NZ*faceProbe)
	if !climbable(g, ax, az) {
		ax, az = s.X, s.Z // at the face's lip the probe is past its cells while the body is still over them: it goes on up to the top, never let go onto the face
	}
	if !climbable(g, ax, az) {
		return letGo(s, c, g, p)
	}
	nx, nz, ok := faceNormal(g, ax, az, -c.NX, -c.NZ)
	if !ok {
		return letGo(s, c, g, p)
	}
	if press { // off the face, downhill with a jump's rise
		s.Climb, s.VY, s.OnGround, s.Jumped, s.Beats = Cling{}, p.JumpVelocity, false, true, 0
		if p.Flight.Beats > 0 {
			s.Ceiling = s.Y + p.Flight.Ceiling
		}
		s.Move = Move{VX: float64(nx * p.WalkSpeed), VZ: float64(nz * p.WalkSpeed), Left: pushOffSteps}
		return s
	}
	s.Climb.NX, s.Climb.NZ = nx, nz
	s.HX, s.HZ = -nx, -nz
	step := float64(p.Climb.Speed * p.Dt)
	into, along := -(float64(x*nx) + float64(z*nz)), float64(x*-nz)+float64(z*nx)
	a := float64(along * step)
	if px, pz := s.X+float64(
		a*-nz,
	), s.Z+float64(
		a*nx,
	); climbable(g, px-float64(nx*faceProbe), pz-float64(nz*faceProbe)) &&
		fitsFace(s, px, pz, c, g, p) {
		s.X, s.Z = px, pz // along only where the face goes on: its cells are the rock the climber hangs over, a wall's are not
	}
	y := s.Y + float64(into*step)
	if px, pz := slopePoint(
		g,
		s.X,
		s.Z,
		nx,
		nz,
		y,
		float64(2*step),
	); (px != s.X || pz != s.Z) &&
		fitsFace(s, px, pz, c, g, p) {
		s.X, s.Z = px, pz // against the face, where the ground reaches its feet, if a body may stand there
	}
	dx, dz, top, found, room := faceTop(g, s.X, s.Z, nx, nz, p.Radius)
	switch floor := Ground(s.X, s.Z, y, g); {
	case found && y >= top:
		s.Y = top
		if room &&
			fitsAt(s.X+dx, s.Z+dz, top, c, g, p) { // pulled up only onto ground with room, clear of the face's cells
			s.Climb.Mantle, s.Climb.NX, s.Climb.NZ = climbSteps(p.Climb.Mantle, p), dx, dz
		}
	case !found: // the face runs on past what a climb reaches
		s.Climb = Cling{}
	case y <= floor && into < 0:
		s.Climb, s.Y, s.OnGround = Cling{}, floor, true
	default:
		s.Y = y
	}
	return s
}

// arrived is how near under the top a climber's feet may be and count as there: a sub-step's rise at the fastest pace stays inside it.
const arrived = 0.05

// letGo ends a climb the body's cell no longer holds. A body whose feet have reached the ground the face comes out on, carried past the face's last cell by a long sub-step, is pulled up first, so a climb that reaches the top always ends in the pull up, on ground with room, whatever the pace; one that hasn't reached it lets go.
func letGo(s State, c Cling, g Geometry, p Params) State {
	if dx, dz, top, found, room := faceTop(
		g,
		s.X,
		s.Z,
		c.NX,
		c.NZ,
		p.Radius,
	); found && room && math.Abs(top-s.Y) <= arrived &&
		fitsAt(s.X+dx, s.Z+dz, top, c, g, p) {
		s.Y = top
		s.Climb.Mantle, s.Climb.NX, s.Climb.NZ = climbSteps(p.Climb.Mantle, p), dx, dz
		return s
	}
	s.Climb = Cling{}
	return s
}

// slopePoint is where the ground along the way uphill from (x, z) reaches height y, no more than most away: the body follows a sloped face, so it stays against the rock, at the pace the climb allows; (x, z) itself if it already stands there.
func slopePoint(g Geometry, x, z, nx, nz, y, most float64) (float64, float64) {
	h := g.Terrain.Height(x, z)
	dir := 1.0 // uphill, along -n
	if h > y {
		dir = -1 // downhill
	}
	prev := h
	for t := slopeStep; ; t = float64(t + slopeStep) {
		at := min(t, most)
		px, pz := x-float64(nx*dir*at), z-float64(nz*dir*at)
		cur := g.Terrain.Height(px, pz)
		if dir > 0 && cur >= y || dir < 0 && cur <= y {
			if cur == prev {
				return px, pz
			}
			back := float64(at) - slopeStep + float64(slopeStep*((y-prev)/(cur-prev)))
			back = max(0, min(back, most))
			return x - float64(nx*dir*back), z - float64(nz*dir*back)
		}
		if at == most {
			return px, pz
		}
		prev = cur
	}
}

// fitsFace is whether a climber on a face may hang at (x, z): not in a wall's cell, and clear of every solid and mob. The face's own cells are the rock it hangs over.
func fitsFace(s State, x, z float64, c Cling, g Geometry, p Params) bool {
	return !g.Terrain.Walled(x, z) && fitsAt(x, z, s.Y, c, g, p)
}

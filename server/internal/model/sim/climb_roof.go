package sim

import "math"

// roofFrame is a house's local axes: its length u along (UX, UZ), its width v along (-UZ, UX); the ridge runs along the longer.
type roofFrame struct {
	b            Box
	ridgeIsU     bool
	halfU, halfV float64
}

func frameOf(b Box) roofFrame {
	return roofFrame{b: b, ridgeIsU: b.HalfW >= b.HalfD, halfU: b.HalfW, halfV: b.HalfD}
}

// local is (x, z) in the box's frame.
func (f roofFrame) local(x, z float64) (u, v float64) {
	dx, dz := x-f.b.X, z-f.b.Z
	return float64(dx*f.b.UX) + float64(dz*f.b.UZ), float64(dz*f.b.UX) - float64(dx*f.b.UZ)
}

// world is the point at (u, v) in the box's frame.
func (f roofFrame) world(u, v float64) (x, z float64) {
	return f.b.X + float64(u*f.b.UX) - float64(v*f.b.UZ), f.b.Z + float64(u*f.b.UZ) + float64(v*f.b.UX)
}

// wall is the wall a climber at (x, z) faces, as the stored way out (nx, nz) says: its axis (u or v), its side's sign, and the unit way out in the world.
func (f roofFrame) wall(nx, nz float64) (alongU bool, sign, wx, wz float64) {
	nu, nv := float64(nx*f.b.UX)+float64(nz*f.b.UZ), float64(nz*f.b.UX)-float64(nx*f.b.UZ)
	if math.Abs(nu) >= math.Abs(nv) {
		sign = 1
		if nu < 0 {
			sign = -1
		}
		return true, sign, float64(sign * f.b.UX), float64(sign * f.b.UZ)
	}
	sign = 1
	if nv < 0 {
		sign = -1
	}
	return false, sign, float64(-sign * f.b.UZ), float64(sign * f.b.UX)
}

// climbingRoof is one sub-step on a house: its walls climb as any box's do, but above the eaves the climber follows the gable in toward the ridge, so its feet stay on the roof, and at the ridge the pull up is short. Up a long side the body moves in across the roof as it rises; up a gable end it climbs to the gable's edge there and follows that edge in toward the ridge. Along runs parallel to the ridge and stops at the ends.
func climbingRoof(s State, x, z float64, press bool, g Geometry, p Params, b Box) State {
	c := s.Climb
	f := frameOf(b)
	if c.Mantle > 0 {
		m := float64(climbSteps(p.Climb.Mantle, p))
		s.X, s.Z = s.X+c.NX/m, s.Z+c.NZ/m
		if s.Climb.Mantle--; s.Climb.Mantle == 0 {
			s.Climb, s.Y, s.OnGround = Cling{}, b.RoofAt(s.X, s.Z), true
		}
		return s
	}
	if c.NX == 0 && c.NZ == 0 { // grabbed: the wall it is against
		_, _, nx, nz, _, _, _, ok := surface(g, c.Kind, c.Index, s.X, s.Z)
		if !ok {
			s.Climb = Cling{}
			return s
		}
		_, _, wx, wz := f.wall(nx, nz)
		s.Climb.NX, s.Climb.NZ = wx, wz
		c = s.Climb
	}
	alongU, sign, nx, nz := f.wall(c.NX, c.NZ)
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
	u, v := f.local(s.X, s.Z)
	halfN, halfA := f.halfV, f.halfU // the wall's axis and the other
	coordN, coordA := v, u
	if alongU {
		halfN, halfA, coordN, coordA = f.halfU, f.halfV, u, v
	}
	// along the wall, parallel to its edge, stopping at the ends
	tx, tz := -nz, nx
	au := float64(tx*b.UX) + float64(tz*b.UZ) // how the tangent lies on the local axes
	av := float64(tz*b.UX) - float64(tx*b.UZ)
	da := float64(along * step)
	if alongU {
		coordA = max(-halfA, min(coordA+float64(da*av), halfA))
	} else {
		coordA = max(-halfA, min(coordA+float64(da*au), halfA))
	}
	_ = coordN
	y := s.Y + float64(into*step)
	ridgeFacing := alongU == f.ridgeIsU // the wall is a gable end
	across := halfN
	if ridgeFacing {
		across = halfA
	}
	rise := (b.Top - b.Eaves)
	depth, target := p.Radius, coordA // how far out of the wall's plane, and the place along it
	if ridgeFacing {
		edge := b.Eaves + float64(rise*(1-math.Abs(coordA)/across))
		if y > edge {
			a := float64(across * (1 - (y-b.Eaves)/rise))
			target = math.Copysign(max(a, 0), coordA)
		}
	} else if y > b.Eaves {
		depth = -min(float64(across*((y-b.Eaves)/rise)), across)
	}
	if ridgeFacing {
		coordA = stepToward(coordA, target, float64(2*step))
	}
	// from where the body is now toward where the roof puts it
	curDepth := float64(sign*coordN) - halfN
	curDepth = stepToward(curDepth, depth, float64(2*step))
	coordNew := float64(sign * (halfN + curDepth))
	var wxu, wzv float64
	if alongU {
		wxu, wzv = coordNew, coordA
	} else {
		wxu, wzv = coordA, coordNew
	}
	nxp, nzp := f.world(wxu, wzv)
	if fitsAt(nxp, nzp, y, c, g, p) {
		s.X, s.Z = nxp, nzp
	}
	atRidge := !ridgeFacing && y > b.Eaves && depth <= -across+1e-9 && math.Abs(curDepth-depth) < 1e-9
	switch floor := g.Terrain.Height(s.X, s.Z); {
	case y >= b.Top:
		s.Y = b.Top
		if ridgeFacing {
			if d := p.Radius + mantleInset; fitsAt(s.X-float64(nx*d), s.Z-float64(nz*d), b.Top, c, g, p) {
				s.Climb.Mantle, s.Climb.NX, s.Climb.NZ = climbSteps(p.Climb.Mantle, p), -float64(nx*d), -float64(nz*d)
			}
		} else if atRidge {
			s.Climb, s.OnGround = Cling{}, true // on the ridge line already
		}
	case y <= floor && into < 0:
		s.Climb, s.Y, s.OnGround = Cling{}, floor, true
	default:
		s.Y = y
	}
	return s
}

// stepToward is v moved toward goal by at most most.
func stepToward(v, goal, most float64) float64 {
	switch d := goal - v; {
	case d > most:
		return v + most
	case d < -most:
		return v - most
	}
	return goal
}

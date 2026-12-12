package regiongen

import (
	"fmt"
	"maps"
	"math"
	"slices"

	"finga/internal/shared/sim"
)

// Region is a plan built: the geometry the sim moves through, and the colours, props and water the client draws.
type Region struct {
	Plan     Plan
	Geometry sim.Geometry // indexed; every number in it a float32's, as the bake stores it
	Colours  []uint8      // per terrain sample, an index into Palette
	Palette  []string     // the kit's grounds, by name
	RGB      []uint32     // each palette colour, 0xrrggbb
	Models   []string     // the kit's models, by name; a prop's Model indexes them
	Props    []Prop       // set pieces, then scattered
	Rivers   []RiverWater
	Lakes    []LakeWater
	Flames   []Flame    // a cave's torches' lights, in the props' order
	Wet      []bool     // per terrain sample: under a river or a lake
	Heights  [2]float64 // the lowest and highest sample
}

// Prop is a model drawn at a spot, turned Yaw degrees from north toward east.
type Prop struct {
	Model int
	X, Z  float64
	Yaw   float64
}

// RiverWater is a river's surface: Width across along its smoothed Path, at Levels by its points, falling downstream.
type RiverWater struct {
	Path   [][2]float64
	Width  float64
	Levels []float64
}

// LakeWater is a lake's surface: flat at Level over Area.
type LakeWater struct {
	Area  [][2]float64
	Level float64
}

const (
	chunkM       = 64   // a bake chunk's side
	overviewM    = 8    // the overview's spacing
	smoothing    = 3    // Chaikin passes on a river's or a road's path
	freeboard    = 0.5  // a river's or a lake's water below its lowest bank
	fordDepth    = 0.3  // a ford's water
	fordRamp     = 0.5  // how far the ground round a ford rises a metre, under max_slope's 0.7, so a body walks out of it every way
	wadeDepth    = 0.6  // water deeper than this is a wall to every body: twice a ford's
	roadMean     = 15   // a road's height is the ground's mean this far along it each way
	roadSlope    = 0.75 // of max_slope: the steepest a road's middle rises, so the ground between its samples stays walkable
	townBlend    = 12   // a town's flat ground eases into the land around over this
	cliffCells   = 2    // a cliff edge falls over this many samples
	rampEndSlack = 0.5  // how far a road's start or end may be raised to lay its ramp back: a step
)

// The kit grounds roads and wet ground take.
const (
	roadColour  = "dirt"
	bedColour   = "sand"
	waterColour = "water" // on the map, over a bed
)

// builder is a region on its way: the heights and every mark the later steps read.
type builder struct {
	p          Plan
	k          Kit
	g          grid
	maxSlope   float64
	radius     float64 // a body's
	h          []float64
	area       []int16   // per sample, the plan's area holding it, or -1
	onRoad     []bool    // per sample: under a road
	water      []float64 // per sample: the highest water surface over it, -Inf where none
	f          *field
	roads      []Road          // smoothed
	rivers     []River         // smoothed
	fords      []fordCone      // every river's fords so far, whose ramps a later road keeps
	townLevels map[int]float64 // each town's flat height, once a road needed it
	roadTown   []int16         // per sample on a road laid to a town: the town's index + 1
	err        error           // the first thing the plan couldn't be built from, which Generate returns
	floor      []float64       // a cave's ground under its rock, which its halls and tunnels are carved down to
	rocky      []bool          // a cave's, per sample: rock or a wall, not carved floor
	cliffs     []bool          // per sample: on a cliff plateau's face, a face where it stays steep
	ring       []bool          // per sample: in the ring of mountains, a wall at any height
	past       []float64       // a cave's, per sample: the least distance past a carved space's wandering line, negative inside one
	flat       []float64       // per feature: a flat hall's level, NaN for any other
	tunnels    []carved        // a cave's tunnels carved so far
	wander     *noise          // a cave's: how its carved walls' lines wander
	r          Region
}

// Generate builds p with kit k for the sim's body, its slope and radius, the same bits on every CPU.
func Generate(p Plan, k Kit, body sim.Params) (*Region, error) {
	if err := p.check(k, body.Radius); err != nil {
		return nil, err
	}
	maxSlope := body.MaxSlope
	nx, nz := samples(p.Size[0], p.Cell), samples(p.Size[1], p.Cell)
	g := grid{nx: nx, nz: nz, cell: p.Cell}
	b := &builder{
		p:        p,
		k:        k,
		g:        g,
		maxSlope: maxSlope,
		radius:   body.Radius,
		h:        make([]float64, nx*nz),
		onRoad:   make([]bool, nx*nz),
		water:    make([]float64, nx*nz),
		f:        newField(nx * nz),
	}
	for i := range b.water {
		b.water[i] = math.Inf(-1)
	}
	b.r = Region{Plan: p, Wet: make([]bool, nx*nz), Palette: k.palette(), Models: slices.Sorted(maps.Keys(k.Models))}
	for _, name := range b.r.Palette {
		b.r.RGB = append(b.r.RGB, k.rgbOf(name))
	}
	b.roadTown = make([]int16, nx*nz)
	b.areas()
	b.ground()
	b.rock()
	for i, f := range p.Features {
		switch {
		case f.Ridge != nil:
			b.ridge(*f.Ridge)
		case f.Plateau != nil:
			b.plateau(*f.Plateau)
		case f.River != nil:
			b.river(*f.River)
		case f.Lake != nil:
			b.lake(*f.Lake)
		case f.Hall != nil:
			b.hall(i, *f.Hall)
		case f.Tunnel != nil:
			b.tunnel(*f.Tunnel)
		default:
			b.road(*f.Road)
		}
	}
	if b.err != nil {
		return nil, b.err
	}
	b.towns()
	b.edge()
	lo, hi := math.Inf(1), math.Inf(-1)
	for i, v := range b.h {
		b.h[i] = f32(v)
		lo, hi = min(lo, b.h[i]), max(hi, b.h[i])
	}
	b.r.Heights = [2]float64{lo, hi}
	t := sim.NewTerrain(p.Cell, nx, nz, b.h, maxSlope)
	t.Barrier, t.Face = make([]bool, nx*nz), make([]bool, nx*nz)
	for s, wet := range b.r.Wet { // judged on the final ground, which roads, towns and the edge reshape after the water
		t.Barrier[s] = wet && b.water[s]-b.h[s] > wadeDepth || b.walled(s) || b.ring != nil && b.ring[s]
		t.Face[s] = !t.Barrier[s] && b.cliff(t, s)
	}
	steep := b.colours(t)
	var placed solidsNear
	b.r.Geometry = sim.Geometry{
		SizeX:     p.Size[0],
		SizeZ:     p.Size[1],
		Terrain:   t,
		Boxes:     []sim.Box{},
		Cylinders: []sim.Cylinder{},
	}
	b.pieces(&placed)
	b.torches(&placed)
	b.scatter(steep, &placed)
	b.flames()
	b.r.Geometry = sim.Indexed(b.r.Geometry)
	return &b.r, nil
}

// areas marks each sample with the first of the plan's areas holding it.
func (b *builder) areas() {
	b.area = make([]int16, len(b.h))
	for i := range b.area {
		b.area[i] = -1
	}
	for i, a := range b.p.Areas {
		b.g.fill(a.Area, func(s int) {
			if b.area[s] < 0 {
				b.area[s] = int16(i) //nolint:gosec // a plan has far fewer than 2¹⁵ areas
			}
		})
	}
}

// ground is the plan's noise: octaves, each half the last's size and weight, scaled to about ±amplitude.
func (b *builder) ground() {
	n := b.p.Ground.Noise
	octaves := make([]*noise, n.Octaves)
	total, w := 0.0, 1.0
	for k := range octaves {
		octaves[k] = newNoise(int64(b.p.Seed) + int64(k))
		total, w = total+w, w/2
	}
	for iz := range b.g.nz {
		for ix := range b.g.nx {
			x, z := b.g.x(ix), b.g.x(iz)
			sum, weight, scale := 0.0, 1.0, n.Scale
			for _, o := range octaves {
				sum += float64(weight * o.at(x/scale, z/scale))
				weight, scale = weight/2, scale/2
			}
			b.h[b.g.index(ix, iz)] = float64(n.Amplitude * (sum / total))
		}
	}
}

// edgeCliff is how far the ring of mountains' inner face rises over the highest ground inside it: past a jump from a tree's top with a leap at its peak, so nobody gets onto the ring.
const edgeCliff = 10

// edge raises the ring of mountains last, so no feature or town opens it: a cliff edgeCliff over the highest ground inside it at its inner face, rising by between its heights to the sides, noise choosing where along them.
func (b *builder) edge() {
	e := b.p.Edge
	side := func(s int) float64 {
		x, z := b.g.x(s%b.g.nx), b.g.x(s/b.g.nx)
		return min(x, z, b.p.Size[0]-x, b.p.Size[1]-z)
	}
	top := math.Inf(-1)
	for s, h := range b.h {
		if side(s) >= e.Width {
			top = max(top, h)
		}
	}
	n := newNoise(int64(b.p.Seed) + 100)
	b.ring = make([]bool, len(b.h))
	for s := range b.h {
		d := side(s)
		if d >= e.Width {
			continue
		}
		b.ring[s] = true
		x, z := b.g.x(s%b.g.nx), b.g.x(s/b.g.nx)
		pick := min(max((n.at(x/e.Width, z/e.Width)/0.87+1)/2, 0), 1)
		b.h[s] = top + edgeCliff + float64(smoothstep(1-d/e.Width)*lerp(e.Height[0], e.Height[1], pick))
		b.r.Wet[s] = false
	}
}

// ridge raises Height along its path, (1 − d²/r²)² of it at d from the path, r half its width.
func (b *builder) ridge(r Ridge) {
	half := float64(r.Width / 2)
	b.f.near(b.g, r.Path, false, half)
	r2 := float64(half * half)
	for _, s := range b.f.touched {
		w := 1 - b.f.d2[s]/r2
		b.h[s] += float64(r.Height * float64(w*w))
	}
}

// cliff is whether sample s is on a raised cliff's face with every cell round it still steep on the final ground t: a face, shut to a body on the ground at any height, as a body walks up a steep face slantwise, while a cell a road or a ford's ramp eased stays open.
func (b *builder) cliff(t sim.Terrain, s int) bool {
	if b.cliffs == nil || !b.cliffs[s] {
		return false
	}
	ix, iz := s%b.g.nx, s/b.g.nx
	for cz := max(iz-1, 0); cz <= min(iz, b.g.nz-2); cz++ {
		for cx := max(ix-1, 0); cx <= min(ix, b.g.nx-2); cx++ {
			x, z := float64(float64(cx)+0.5)*b.g.cell, float64(float64(cz)+0.5)*b.g.cell
			if !t.Steep(x, z, false) && !t.Steep(x, z, true) {
				return false
			}
		}
	}
	return true
}

// plateau raises Height over its area, falling straight to nothing outside it: over two samples for a cliff, at half the walkable slope for a ramp.
func (b *builder) plateau(p Plateau) {
	edge := float64(cliffCells * b.g.cell)
	if p.Edge == Ramp {
		edge = math.Abs(p.Height) / (b.maxSlope / 2)
	}
	b.f.near(b.g, p.Area, true, edge)
	inside := b.inside(p.Area)
	raised := p.Edge == Cliff && p.Height > 0 // a pit's cliff marks nothing: none ships, as nothing climbs out
	if raised && b.cliffs == nil {
		b.cliffs = make([]bool, len(b.h))
	}
	for _, s := range b.f.touched {
		if !inside[s] {
			b.h[s] += float64(p.Height * (1 - math.Sqrt(b.f.d2[s])/edge))
			if raised {
				b.cliffs[s] = true
			}
		}
	}
	for s, in := range inside {
		if in {
			b.h[s] += p.Height
		}
	}
}

// inside marks the samples within poly.
func (b *builder) inside(poly [][2]float64) []bool {
	in := make([]bool, len(b.h))
	b.g.fill(poly, func(s int) { in[s] = true })
	return in
}

// bank is how wide a river's or a lake's banks are: steep to its full depth, gentle to a ford's.
func bank(width float64) float64 { return min(width/4, 2) }

// river carves its bed along its smoothed path: Depth below water that sits freeboard under the lowest bank yet, between banks that fall to it; shallow at fords, the ground round each sloping down to it no steeper than fordRamp.
func (b *builder) river(r River) {
	path := smooth(r.Path)
	levels := make([]float64, len(path))
	for i, p := range path {
		levels[i] = b.g.height(b.h, p[0], p[1]) - freeboard
		if i > 0 {
			levels[i] = min(levels[i], levels[i-1])
		}
		levels[i] = f32(levels[i])
	}
	r.Path = path
	b.rivers = append(b.rivers, r)
	b.r.Rivers = append(b.r.Rivers, RiverWater{Path: f32Path(path), Width: f32(r.Width), Levels: levels})
	half, bk := float64(r.Width/2), bank(r.Width)
	b.f.near(b.g, path, false, half)
	fordR := half + bk
	fordBeds := make([]float64, len(r.Fords))
	for i := range fordBeds {
		fordBeds[i] = math.Inf(1)
	}
	for _, s := range b.f.touched {
		level := lerp(levels[b.f.seg[s]], levels[b.f.seg[s]+1], b.f.t[s])
		depth := r.Depth
		x, z := b.g.x(int(s)%b.g.nx), b.g.x(int(s)/b.g.nx)
		for i, at := range r.Fords {
			if dx, dz := x-at[0], z-at[1]; float64(dx*dx)+float64(dz*dz) < float64(fordR*fordR) {
				depth = fordDepth
				fordBeds[i] = min(fordBeds[i], level-fordDepth)
			}
		}
		b.carve(int(s), level-depth, (math.Sqrt(b.f.d2[s])-(half-bk))/bk)
		b.r.Wet[s], b.water[s] = true, max(b.water[s], level)
	}
	if r.Banks == GentleBanks {
		b.f.near(b.g, path, false, b.gentleReach(slices.Min(levels), half))
		for _, s := range b.f.touched {
			level := lerp(levels[b.f.seg[s]], levels[b.f.seg[s]+1], b.f.t[s])
			b.hold(int(s), level, max(math.Sqrt(b.f.d2[s])-half, 0))
		}
	}
	for i, at := range r.Fords {
		c := fordCone{at: at, bed: fordBeds[i], floor: half - bk, reach: fordR}
		b.fords = append(b.fords, c)
		for s := range b.h {
			b.h[s] = min(b.h[s], c.under(b.g, s))
		}
	}
}

// gentleReach is how far from the water's edge, edge in from the path or the area's sides, the ground can stand over the cone of banks from level: out to the region's highest ground.
func (b *builder) gentleReach(level, edge float64) float64 {
	return edge + (slices.Max(b.h)-level)/fordRamp
}

// hold keeps sample s under the cone rising fordRamp a metre from level at d past the water's edge.
func (b *builder) hold(s int, level, d float64) {
	b.h[s] = min(b.h[s], level+float64(fordRamp*d))
}

// fordCone is the ground a ford's ramp holds under: flat at bed within floor of it, then rising fordRamp a metre, so the river's banks there fall no steeper and a body walks into the ford and out of it every way; reach is the ford's own disc, where the river runs shallow.
type fordCone struct {
	at                [2]float64
	bed, floor, reach float64
}

// holds is whether sample s lies in the ford's disc.
func (c fordCone) holds(g grid, s int) bool {
	dx, dz := g.x(s%g.nx)-c.at[0], g.x(s/g.nx)-c.at[1]
	return float64(dx*dx)+float64(dz*dz) <= float64(c.reach*c.reach)
}

// under is the highest sample s may stand round the ford.
func (c fordCone) under(g grid, s int) float64 {
	dx, dz := g.x(s%g.nx)-c.at[0], g.x(s/g.nx)-c.at[1]
	d := math.Sqrt(float64(dx*dx) + float64(dz*dz))
	return c.bed + float64(fordRamp*max(d-c.floor, 0))
}

// carve lowers sample s to bed, or up a bank toward the ground at share up of its way.
func (b *builder) carve(s int, bed, up float64) {
	b.h[s] = min(b.h[s], lerp(bed, b.h[s], min(max(up, 0), 1)))
}

// lake carves its area to Depth below water freeboard under the lowest ground along its edge, banks falling to it inside the edge.
func (b *builder) lake(l Lake) {
	level := math.Inf(1)
	for i, a := range l.Area {
		c := l.Area[(i+1)%len(l.Area)]
		for _, t := range [...]float64{0, 0.25, 0.5, 0.75} {
			p := lerp2(a, c, t)
			level = min(level, b.g.height(b.h, p[0], p[1]))
		}
	}
	level = f32(level - freeboard)
	b.r.Lakes = append(b.r.Lakes, LakeWater{Area: f32Path(l.Area), Level: level})
	bk := bank(l.Depth * 4)
	b.f.near(b.g, l.Area, true, bk)
	for s, in := range b.inside(l.Area) {
		if !in {
			continue
		}
		up := 0.0
		if b.f.has(s) {
			up = 1 - math.Sqrt(b.f.d2[s])/bk
		}
		b.carve(s, level-l.Depth, up)
		b.r.Wet[s], b.water[s] = true, max(b.water[s], level)
	}
	if l.Banks == GentleBanks {
		b.f.near(b.g, l.Area, true, b.gentleReach(level, 0))
		inside := b.inside(l.Area)
		for _, s := range b.f.touched {
			d := 0.0
			if !inside[s] {
				d = math.Sqrt(b.f.d2[s])
			}
			b.hold(int(s), level, d)
		}
	}
}

// road flattens its smoothed path to the ground's mean along it, roadMean each way, easing back to the land over a shoulder as wide as the road; across water it's a causeway, but through a ford its path crosses it wades it, held under the ford's ramp.
func (b *builder) road(r Road) {
	path := b.splitAtTowns(smooth(r.Path))
	s := along(path)
	ground := make([]float64, len(path))
	for i, p := range path {
		ground[i] = b.g.height(b.h, p[0], p[1])
	}
	levels := make([]float64, len(path))
	for i := range path {
		sum, n := 0.0, 0
		for j := range path {
			if math.Abs(s[j]-s[i]) <= roadMean {
				sum, n = sum+ground[j], n+1
			}
		}
		levels[i] = sum / float64(n)
	}
	pinned, town := b.townsOn(path, levels)
	if err := b.laidBack(r, path, s, levels, pinned); err != nil {
		b.err = err
		return
	}
	r.Path = path
	b.roads = append(b.roads, r)
	var through []fordCone // the fords the road crosses; one it only passes leaves it as it was
	for _, c := range b.fords {
		if onPath(path, c.at, c.reach) {
			through = append(through, c)
		}
	}
	half := float64(r.Width / 2)
	b.f.near(b.g, path, false, half+r.Width)
	for _, t := range b.f.touched {
		level := lerp(levels[b.f.seg[t]], levels[b.f.seg[t]+1], b.f.t[t])
		d := math.Sqrt(b.f.d2[t])
		h, ford := lerp(level, b.h[t], smoothstep((d-half)/r.Width)), false
		for _, c := range through {
			h, ford = min(h, c.under(b.g, int(t))), ford || c.holds(b.g, int(t))
		}
		b.h[t] = h
		if d <= half {
			b.onRoad[t] = true
			if town >= 0 {
				b.roadTown[t] = int16(town + 1) //nolint:gosec // a plan has far fewer than 2¹⁵ areas
			}
			b.r.Wet[t] = b.r.Wet[t] && ford &&
				h < b.water[t] // over water a causeway, dry; in a ford it crosses, wet where under the water
		}
	}
}

// towns flattens each town to its mean height, easing into the land around over townBlend.
func (b *builder) towns() {
	for k, a := range b.p.Areas {
		if a.Kind != Town {
			continue
		}
		in := b.inside(a.Area)
		sum, n := 0.0, 0
		for s, ok := range in {
			if ok {
				sum, n = sum+b.h[s], n+1
			}
		}
		if n == 0 {
			continue
		}
		mean := sum / float64(n)
		b.f.near(b.g, a.Area, true, townBlend)
		predicted := b.townLevels[k] // the height roads were laid to reach, before later features and the roads themselves moved the town's mean
		for _, s := range b.f.touched {
			d := math.Sqrt(b.f.d2[s])
			switch {
			case in[s]:
			case b.roadTown[s] == int16(k+1): //nolint:gosec // a plan has far fewer than 2¹⁵ areas // a road's surface keeps the level it was laid at, which already climbs to the town's: it takes only the difference between that and the town's now, easing out
				b.h[s] += float64((mean - predicted) * (1 - smoothstep(d/townBlend)))
			default: // the land round the town, a road that never entered it included
				b.h[s] = lerp(mean, b.h[s], smoothstep(d/townBlend))
			}
		}
		for s, ok := range in {
			if ok {
				b.h[s] = mean
			}
		}
	}
}

func f32Path(path [][2]float64) [][2]float64 {
	out := make([][2]float64, len(path))
	for i, p := range path {
		out[i] = [2]float64{f32(p[0]), f32(p[1])}
	}
	return out
}

// townsOn sets the levels of the path's points inside a town to the town's, and says which they are and which town (the last; -1 for none): a road runs on at the height the town's flat ground will be, not at the mean of the land it crossed.
func (b *builder) townsOn(path [][2]float64, levels []float64) (pinned []bool, town int) {
	pinned, town = make([]bool, len(path)), -1
	for i, p := range path {
		for k, a := range b.p.Areas {
			if a.Kind == Town && contains(a.Area, p) {
				levels[i], pinned[i], town = b.townLevel(k), true, k
			}
		}
	}
	return pinned, town
}

// townLevel is the height town area k's flat ground will have: the mean of its samples now.
func (b *builder) townLevel(k int) float64 {
	if l, ok := b.townLevels[k]; ok {
		return l
	}
	sum, n := 0.0, 0
	for s, ok := range b.inside(b.p.Areas[k].Area) {
		if ok {
			sum, n = sum+b.h[s], n+1
		}
	}
	l := 0.0
	if n > 0 {
		l = sum / float64(n)
	}
	if b.townLevels == nil {
		b.townLevels = map[int]float64{}
	}
	b.townLevels[k] = l
	return l
}

// laidBack lays levels back along the road's path from any rise it makes: no level is lower than a farther one less roadSlope × max_slope for each metre between, nor higher than a town's by more than that, so a terrace's ramp or a town's takes the run it needs, across bends if it must, below the line it climbs to. A road whose start or end would have to be raised for it is an error: the ramp has no room, and it would bake a wall.
func (b *builder) laidBack(r Road, path [][2]float64, s, levels []float64, pinned []bool) error {
	k := float64(roadSlope * b.maxSlope)
	laid := slices.Clone(levels)
	for i := 1; i < len(laid); i++ {
		laid[i] = max(laid[i], laid[i-1]-float64(k*(s[i]-s[i-1])))
	}
	for i := len(laid) - 2; i >= 0; i-- {
		laid[i] = max(laid[i], laid[i+1]-float64(k*(s[i+1]-s[i])))
	}
	for j := range laid { // and none so far above a town's level that the road comes down to it too steeply
		if pinned[j] {
			for i := range laid {
				laid[i] = min(laid[i], levels[j]+float64(k*math.Abs(s[i]-s[j])))
			}
		}
	}
	last := len(laid) - 1
	for _, i := range []int{0, last} {
		if laid[i]-levels[i] > rampEndSlack {
			at := path[i]
			return fmt.Errorf(
				"road from %v to %v: its ramp up to a terrace has no room before the road's end at (%.0f, %.0f), %.1f m short",
				r.Path[0],
				r.Path[len(r.Path)-1],
				at[0],
				at[1],
				laid[i]-levels[i],
			)
		}
	}
	copy(levels, laid)
	return nil
}

// splitAtTowns is path with a point added where it crosses into or out of a town, at the line: the road's level reaches the town's there, not at the next point of the path, which may be metres on.
func (b *builder) splitAtTowns(path [][2]float64) [][2]float64 {
	in := func(p [2]float64) int {
		for k, a := range b.p.Areas {
			if a.Kind == Town && contains(a.Area, p) {
				return k
			}
		}
		return -1
	}
	out := [][2]float64{path[0]}
	for i := 1; i < len(path); i++ {
		a, c := path[i-1], path[i]
		if ka, kc := in(a), in(c); ka != kc {
			lo, hi := a, c // a point on the line, to within a millimetre, taken from inside the town
			if ka < 0 {
				lo, hi = c, a
			}
			for range 24 {
				mid := lerp2(lo, hi, 0.5)
				if in(mid) >= 0 {
					lo = mid
				} else {
					hi = mid
				}
			}
			out = append(out, lo)
		}
		out = append(out, c)
	}
	return out
}

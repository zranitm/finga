package world

import (
	"slices"

	"finga/internal/application/world/instance"
	"finga/internal/model/kernel"
	model "finga/internal/model/world"
)

// Delivery is what a map tells a connection: an event for one player, or a frame for it; Starts and MapID say where a join's Snapshot or a change of map is.
type Delivery struct {
	Character kernel.CharacterID // zero for a Frame
	Conn      string
	Tick      uint64 // the map's tick when it happened; 0 for Detached
	MapID     string // set by a map change: the map the player is on from now
	Starts    bool   // the player's Snapshot: the first of a join's world deliveries, which may start the ticks again
	Event     any    // one of the model's events, which this package names as its own
}

// Framed is a frame and the one of its recipients it is cut for: what the adapter hands the push package, which shares the parts' encodings among the recipients of the same frame.
type Framed struct {
	Frame *Frame
	To    Recipient
}

// Frame is what changed on a map in one tick, in parts its players share through the server; read-only.
type Frame struct {
	Parts      []Part
	Recipients []Recipient
}

// Part is what changed in one of a map's cells in a tick, or, for the map's own part, its field boss as it changed.
type Part struct {
	Players     []PlayerView
	Steps       []PlayerStep
	Mobs        []MobView
	MobSteps    []MobStep
	Removed     []kernel.CharacterID
	RemovedMobs []uint64
	Boss        *MobView // the map's part: the field boss as it changed, for every player's bar
}

// The phases: before the first round or the battle, counting into a round, fighting, between rounds, and the outcome. A battle has no count or rounds.
const (
	PhasePrep      = model.PhasePrep
	PhaseCountdown = model.PhaseCountdown
	PhaseFight     = model.PhaseFight
	PhaseBetween   = model.PhaseBetween
	PhaseResult    = model.PhaseResult
)

// The causes.
const (
	PieceFromQuest = model.PieceFromQuest
	PieceFromFeat  = model.PieceFromFeat
)

// The causes: a movement or jump key, an attack or skill starting, a mob's landed hit, and death.
const (
	TeleportMoved = model.TeleportMoved
	TeleportActed = model.TeleportActed
	TeleportHit   = model.TeleportHit
	TeleportDied  = model.TeleportDied
)

// The kinds of loot.
const (
	LootTaken = model.LootTaken // in the taker's inventory
	LootLeft  = model.LootLeft  // still in the pouch when its life ended
)

// The quest changes.
const (
	QuestProgressed = model.QuestProgressed
	QuestAccepted   = model.QuestAccepted
	QuestHandedIn   = model.QuestHandedIn
	QuestAbandoned  = model.QuestAbandoned
)

// PlayerStep is a player's change when only where it is and how it moves changed: whole centimetres from its last place and the fields that differ (model.PlayerStep).
type PlayerStep struct {
	Slot               uint32
	DX, DY, DZ         int32
	VX, VY, VZ, HX, HZ *int32
	OnGround           *bool
	HP, Sprint         *int32
	Aim                *float32
	Flying             *bool
	Climbing           *bool
}

// MobStep is a mob's change when only where it is, its yaw, its HP or its pose changed (model.MobStep).
type MobStep struct {
	ID         uint64
	DX, DY, DZ int32
	Yaw        *int32
	HP         *int32
	Pose       *MobPose
}

// The poses: standing, stopped a moment, knocked down, and up again in super armor.
const (
	Standing  = model.Standing
	Flinching = model.Flinching
	Down      = model.Down
	Rising    = model.Rising
)

// The pouch kinds.
const (
	PouchSmall = model.PouchSmall // a kill's
	PouchBox   = model.PouchBox   // a boss's, one per eligible player
)

// The offer states.
const (
	OfferAvailable = model.OfferAvailable
	OfferActive    = model.OfferActive
	OfferFinished  = model.OfferFinished // a one-time quest done
	OfferUnmet     = model.OfferUnmet    // its conditions aren't met yet
)

// The condition kinds.
const (
	ConditionLevel = model.ConditionLevel
	ConditionStat  = model.ConditionStat  // own stat points, without gear
	ConditionSkill = model.ConditionSkill // points invested in the skill
	ConditionQuest = model.ConditionQuest // finished: need 1, and have 1 once it is
)

// Push tells a connection a delivery; it never blocks, and says whether the server held the connection: a map drops a player it did not.
type Push interface {
	Push(to kernel.Address, d Delivery) bool
}

// sink is how a map tells one player, through the connection it joined by, what happens.
type sink struct {
	push      Push
	character kernel.CharacterID
	conn      string
}

var _ instance.Sink = sink{}

// Stream is where every player's frames go.
func (s sink) Stream() instance.Stream { return stream{push: s.push} }

// Send pushes one event for the player; false drops the player.
func (s sink) Send(tick uint64, e any) bool {
	d := Delivery{Character: s.character, Conn: s.conn, Tick: tick, Event: e}
	switch m := e.(type) {
	case instance.Entering:
		d.MapID, d.Event = m.MapID, m.Msg
	case instance.Starting:
		d.Starts, d.Event = true, m.Msg
	}
	return s.push.Push(kernel.ToConnection(s.conn), d)
}

// stream is the players' frames' way out.
type stream struct{ push Push }

// SendFrame pushes the frame, copied once, to each recipient's connection; it returns the characters whose connection the server did not hold, whom the map drops.
func (g stream) SendFrame(f *model.Frame, to []model.Recipient) (refused []kernel.CharacterID) {
	frame := frameOf(f, to)
	for _, r := range frame.Recipients {
		if !g.push.Push(kernel.ToConnection(r.Connection), Delivery{Tick: f.Tick, Event: Framed{Frame: frame, To: r}}) {
			refused = append(refused, r.Character)
		}
	}
	return refused
}

// frameOf is the map's frame as the facade's own: its lists are copies, small and mostly empty, so no module shares the map's buffers.
func frameOf(f *model.Frame, to []model.Recipient) *Frame {
	out := &Frame{Parts: make([]Part, len(f.Parts)), Recipients: make([]Recipient, len(to))}
	for i, p := range f.Parts {
		out.Parts[i] = Part{
			Players: playerViews(
				p.Players,
			),
			Steps:       playerSteps(p.Steps),
			Mobs:        mobViews(p.Mobs),
			MobSteps:    mobSteps(p.MobSteps),
			Removed:     slices.Clone(p.Removed),
			RemovedMobs: slices.Clone(p.RemovedMobs),
			Boss:        mobView(p.Boss),
		}
	}
	n := 0
	for _, r := range to {
		n += len(r.Parts)
	}
	parts := make([]int, 0, n) // every recipient's, copied at once
	for i, r := range to {
		start := len(parts)
		parts = append(parts, r.Parts...)
		out.Recipients[i] = Recipient{
			Character:  r.Character,
			Connection: r.Connection,
			Parts:      parts[start:len(parts):len(parts)],
			AckSeq:     r.AckSeq,
			Energy:     r.Energy,
			Pouches:    Pouches{Changed: pouchViews(r.Pouches.Changed), Gone: slices.Clone(r.Pouches.Gone)},
		}
		if r.Own != nil {
			own := playerViews([]model.PlayerView{*r.Own})
			out.Recipients[i].Own = &own[0]
			out.Recipients[i].OwnInParts = r.OwnInParts
		}
		if u := r.Unseen; u != nil {
			out.Recipients[i].Unseen = &Unseen{Players: slices.Clone(u.Players), Mobs: slices.Clone(u.Mobs)}
		}
	}
	return out
}

func playerSteps(ss []model.PlayerStep) []PlayerStep {
	if len(ss) == 0 {
		return nil
	}
	out := make([]PlayerStep, len(ss))
	for i, s := range ss {
		out[i] = PlayerStep{
			Slot:     s.Slot,
			DX:       s.DX,
			DY:       s.DY,
			DZ:       s.DZ,
			VX:       s.VX,
			VY:       s.VY,
			VZ:       s.VZ,
			HX:       s.HX,
			HZ:       s.HZ,
			OnGround: s.OnGround,
			HP:       s.HP,
			Sprint:   s.Sprint,
			Aim:      s.Aim,
			Flying:   s.Flying,
			Climbing: s.Climbing,
		}
	}
	return out
}

func mobSteps(ss []model.MobStep) []MobStep {
	if len(ss) == 0 {
		return nil
	}
	out := make([]MobStep, len(ss))
	for i, s := range ss {
		out[i] = MobStep{ID: s.ID, DX: s.DX, DY: s.DY, DZ: s.DZ, Yaw: s.Yaw, HP: s.HP}
		if s.Pose != nil {
			pose := *s.Pose
			out[i].Pose = &pose
		}
	}
	return out
}

// The views of a frame are copies of the map's, the lists of statuses and items within them too, so no module shares the map's buffers.
func playerViews(ps []model.PlayerView) []PlayerView {
	if len(ps) == 0 {
		return nil
	}
	out := slices.Clone(ps)
	for i := range out {
		out[i].Statuses = slices.Clone(out[i].Statuses)
	}
	return out
}

func mobViews(ms []model.MobView) []MobView {
	if len(ms) == 0 {
		return nil
	}
	out := slices.Clone(ms)
	for i := range out {
		out[i].Statuses = slices.Clone(out[i].Statuses)
	}
	return out
}

// mobView is the boss a frame's map part carries, nil for none.
func mobView(m *model.MobView) *MobView {
	if m == nil {
		return nil
	}
	v := mobViews([]model.MobView{*m})[0]
	return &v
}

func pouchViews(ps []model.PouchView) []PouchView {
	if len(ps) == 0 {
		return nil
	}
	out := slices.Clone(ps)
	for i := range out {
		out[i].Items = slices.Clone(out[i].Items)
	}
	return out
}

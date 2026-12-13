package clientview

import "finga/internal/shared/gamedata"

// Loot is how near a pouch opens and how long each kind lives.
type Loot struct {
	Reach       float64 `json:"reach"`
	PouchLifeMs int64   `json:"pouch_life_ms"`
	BoxLifeMs   int64   `json:"box_life_ms"`
}

// LootOf is the loot's view.
func LootOf(d *gamedata.Data) Loot {
	l := d.Loot()
	return Loot{Reach: l.Reach, PouchLifeMs: l.PouchLife.Milliseconds(), BoxLifeMs: l.BoxLife.Milliseconds()}
}

// Movement is the sim's parameters, every key, as the client's own sim reads them.
type Movement struct {
	Dt           float64        `json:"dt"`
	WalkSpeed    float64        `json:"walk_speed"`
	JumpVelocity float64        `json:"jump_velocity"`
	Gravity      float64        `json:"gravity"`
	MaxFallSpeed float64        `json:"max_fall_speed"`
	Radius       float64        `json:"radius"`
	Height       float64        `json:"height"`
	EnemyHeight  float64        `json:"enemy_height"`
	Step         float64        `json:"step"`
	MaxSlope     float64        `json:"max_slope"`
	Snap         float64        `json:"snap"`
	Sprint       MovementSprint `json:"sprint"`
	Flight       MovementFlight `json:"flight"`
	Climb        MovementClimb  `json:"climb"`
}

// MovementSprint is how walking breaks into a sprint.
type MovementSprint struct {
	After float64 `json:"after"`
	Speed float64 `json:"speed"`
}

// MovementFlight is how a jump pressed in the air beats wings.
type MovementFlight struct {
	Beats   int     `json:"beats"`
	Beat    float64 `json:"beat"`
	Ceiling float64 `json:"ceiling"`
	Sink    float64 `json:"sink"`
	Open    float64 `json:"open"`
	Plunge  float64 `json:"plunge"`
}

// MovementClimb is how a body grabs, climbs and mantles a surface.
type MovementClimb struct {
	Grab   float64 `json:"grab"`
	Speed  float64 `json:"speed"`
	Above  float64 `json:"above"`
	Mantle float64 `json:"mantle"`
}

// MovementOf is the movement's view.
func MovementOf(d *gamedata.Data) Movement {
	p := d.Movement()
	return Movement{
		Dt:           p.Dt,
		WalkSpeed:    p.WalkSpeed,
		JumpVelocity: p.JumpVelocity,
		Gravity:      p.Gravity,
		MaxFallSpeed: p.MaxFallSpeed,
		Radius:       p.Radius,
		Height:       p.Height,
		EnemyHeight:  p.EnemyHeight,
		Step:         p.Step,
		MaxSlope:     p.MaxSlope,
		Snap:         p.Snap,
		Sprint:       MovementSprint{After: p.Sprint.After, Speed: p.Sprint.Speed},
		Flight: MovementFlight{
			Beats:   p.Flight.Beats,
			Beat:    p.Flight.Beat,
			Ceiling: p.Flight.Ceiling,
			Sink:    p.Flight.Sink,
			Open:    p.Flight.Open,
			Plunge:  p.Flight.Plunge,
		},
		Climb: MovementClimb{Grab: p.Climb.Grab, Speed: p.Climb.Speed, Above: p.Climb.Above, Mantle: p.Climb.Mantle},
	}
}

// Npcs are the NPCs and how close a character must be to talk to one.
type Npcs struct {
	TalkReach float64 `json:"talk_reach"`
	Npcs      []Npc   `json:"npcs"`
}

// Npc is a character placed on a map: what it sells or promotes, the quests it gives and takes and what it says. A service it doesn't offer is left out.
type Npc struct {
	Trainer    *string  `json:"trainer" tstype:"string | null"`
	Gives      []string `json:"gives"`
	Takes      []string `json:"takes"`
	Lines      []string `json:"lines"`
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Look       string   `json:"look"`
	Shop       *NpcShop `json:"shop,omitempty"`
	Broker     bool     `json:"broker,omitempty"`
	Blacksmith bool     `json:"blacksmith,omitempty"`
	Map        string   `json:"map"`
	X          float64  `json:"x"`
	Z          float64  `json:"z"`
	Yaw        float64  `json:"yaw"`
}

// NpcShop is a shopkeeper's stock: potions and gear, by item.
type NpcShop struct {
	Potions []string `json:"potions"`
	Gear    []string `json:"gear"`
}

// NpcsOf is the NPCs' view, in file order.
func NpcsOf(d *gamedata.Data) Npcs {
	out := Npcs{TalkReach: d.TalkReach(), Npcs: make([]Npc, 0, len(d.NPCs()))}
	for _, n := range d.NPCs() {
		npc := Npc{
			Gives:      nonNil(n.Gives),
			Takes:      nonNil(n.Takes),
			Lines:      nonNil(n.Lines),
			ID:         n.ID,
			Name:       n.Name,
			Look:       n.Look,
			Broker:     n.Broker,
			Blacksmith: n.Blacksmith,
			Map:        n.MapID,
			X:          n.At.X,
			Z:          n.At.Z,
			Yaw:        n.Yaw,
		}
		if n.Trainer != "" {
			trainer := string(n.Trainer)
			npc.Trainer = &trainer
		}
		if n.Shop != nil {
			npc.Shop = &NpcShop{Potions: nonNil(n.Shop.Potions), Gear: nonNil(n.Shop.Gear)}
		}
		out.Npcs = append(out.Npcs, npc)
	}
	return out
}

// nonNil is s, or an empty list for none, so the JSON says [] and never null.
func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

// Quest is a task an NPC gives and another takes back; every field is present, each objective as a kind, a target and a count.
type Quest struct {
	ID         string           `json:"id"`
	Name       string           `json:"name"`
	Giver      string           `json:"giver"`
	TurnIn     string           `json:"turn_in"`
	Level      int              `json:"level"`
	Objectives []QuestObjective `json:"objectives"`
	Rewards    QuestRewards     `json:"rewards"`
	Class      *string          `json:"class" tstype:"string | null"`
	Quests     []string         `json:"quests"`
	Repeatable bool             `json:"repeatable"`
}

// QuestObjective is a task of a quest: a level has no target.
type QuestObjective struct {
	Kind   string  `json:"kind"`
	Target *string `json:"target" tstype:"string | null"`
	Count  int     `json:"count"`
}

// QuestRewards are what handing a quest in gives.
type QuestRewards struct {
	Exp   int64        `json:"exp"`
	Items []QuestGrant `json:"items"`
}

// QuestGrant is an item a quest hands over.
type QuestGrant struct {
	Item     string `json:"item"`
	Quantity int    `json:"quantity"`
}

// QuestsOf is the quests' view, in file order.
func QuestsOf(d *gamedata.Data) []Quest {
	out := make([]Quest, 0, len(d.Quests()))
	for _, q := range d.Quests() {
		quest := Quest{
			ID:         q.ID,
			Name:       q.Name,
			Giver:      q.Giver,
			TurnIn:     q.TurnIn,
			Level:      q.Level,
			Objectives: make([]QuestObjective, 0, len(q.Objectives)),
			Rewards:    QuestRewards{Exp: q.Rewards.Exp, Items: make([]QuestGrant, 0, len(q.Rewards.Items))},
			Quests:     nonNil(q.Requires),
			Repeatable: q.Repeatable,
		}
		if q.Class != "" {
			class := string(q.Class)
			quest.Class = &class
		}
		for _, o := range q.Objectives {
			obj := QuestObjective{Kind: string(o.Kind), Count: o.Count}
			if o.Target != "" {
				target := o.Target
				obj.Target = &target
			}
			quest.Objectives = append(quest.Objectives, obj)
		}
		for _, g := range q.Rewards.Items {
			quest.Rewards.Items = append(quest.Rewards.Items, QuestGrant{Item: g.Item, Quantity: g.Quantity})
		}
		out = append(out, quest)
	}
	return out
}

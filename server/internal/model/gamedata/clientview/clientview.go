// Package clientview is the game data as the client reads it: one view per domain, built from what the loader made, so
// the client parses no YAML and resolves nothing. Each type is both the JSON the gamedatajson tool writes and, through
// tygo, the TypeScript interface the client's modules are checked against.
package clientview

import "finga/internal/model/gamedata"

// Domain is one file of the client's game data: Name is its file's stem, Value what its JSON holds.
type Domain struct {
	Name  string
	Value any
}

// Domains are the views the tool writes, in the order of the client's modules.
func Domains(d *gamedata.Data) []Domain {
	return []Domain{
		{"exp-curve", ExpCurveOf(d)},
		{"items", ItemsOf(d)},
		{"equip-slots", EquipSlotsOf(d)},
		{"outfits", OutfitsOf(d)},
		{"pvp", PvpOf(d)},
		{"classes", ClassesOf(d)},
		{"skills", SkillsOf(d)},
		{"statuses", StatusesOf(d)},
		{"mobs", MobsOf(d)},
		{"loot", LootOf(d)},
		{"movement", MovementOf(d)},
		{"npcs", NpcsOf(d)},
		{"quests", QuestsOf(d)},
		{"economy", EconomyOf(d)},
		{"enhance", EnhanceOf(d)},
		{"actions", ActionsOf(d)},
		{"limits", LimitsOf(d)},
		{"interest", InterestOf(d)},
		{"maps", MapsOf(d)},
		{"map-links", MapLinksOf(d)},
		{"stats", StatsOf(d)},
		{"grounds", GroundsOf(d)},
	}
}

// ExpCurve is the level cap and the EXP each level needs for the next.
type ExpCurve struct {
	LevelCap  int          `json:"level_cap"`
	ExpToNext []ExpToLevel `json:"exp_to_next"`
}

// ExpToLevel is the EXP from a level to the next.
type ExpToLevel struct {
	Level int   `json:"level"`
	Exp   int64 `json:"exp"`
}

// ExpCurveOf is the curve from level 1 up to the cap.
func ExpCurveOf(d *gamedata.Data) ExpCurve {
	out := ExpCurve{LevelCap: d.LevelCap()}
	for level := 1; level < out.LevelCap; level++ {
		exp, _ := d.ExpToNext(level)
		out.ExpToNext = append(out.ExpToNext, ExpToLevel{Level: level, Exp: exp})
	}
	return out
}

// Economy is what the client shows of the economy: a shop's divisor, a trade's slots and invite, an outfit piece's price by stars and the cost of a stat reset.
type Economy struct {
	ShopBuyDivisor int64   `json:"shop_buy_divisor"`
	TradeSlots     int     `json:"trade_slots"`
	TradeInviteMs  int64   `json:"trade_invite_ms"`
	StarPrices     []int64 `json:"star_prices"`
	ResetRate      float64 `json:"reset_rate"`
}

// EconomyOf is the economy's view.
func EconomyOf(d *gamedata.Data) Economy {
	e := d.Economy()
	return Economy{
		ShopBuyDivisor: e.ShopBuyDivisor,
		TradeSlots:     e.Trade.Slots,
		TradeInviteMs:  e.Trade.Invite.Milliseconds(),
		StarPrices:     e.StarPrices,
		ResetRate:      e.Gold.Reset,
	}
}

// Enhance is weapon enhancement's tables: the gold rate, each level's try, the whetstone grades and the essence.
type Enhance struct {
	GoldRate int64          `json:"gold_rate"`
	Levels   []EnhanceLevel `json:"levels"`
	Grades   []EnhanceGrade `json:"grades"`
	Essence  EnhanceEssence `json:"essence"`
}

// EnhanceLevel is the try for one level.
type EnhanceLevel struct {
	Success int `json:"success"`
	Break   int `json:"break"`
	Share   int `json:"share"`
	Stones  int `json:"stones"`
}

// EnhanceGrade is the whetstone item the weapons of levels From to To take.
type EnhanceGrade struct {
	Item string `json:"item"`
	From int    `json:"from"`
	To   int    `json:"to"`
}

// EnhanceEssence is the item the tries from level From take.
type EnhanceEssence struct {
	Item string `json:"item"`
	From int    `json:"from"`
}

// EnhanceOf is enhancement's view.
func EnhanceOf(d *gamedata.Data) Enhance {
	e := d.Enhance()
	out := Enhance{GoldRate: e.GoldRate, Essence: EnhanceEssence{Item: e.Essence.Item, From: e.Essence.From}}
	for _, l := range e.Levels {
		out.Levels = append(out.Levels, EnhanceLevel{
			Success: l.Success,
			Break:   l.Break,
			Share:   l.Share,
			Stones:  l.Stones,
		})
	}
	for _, g := range e.Grades {
		out.Grades = append(out.Grades, EnhanceGrade{Item: g.Item, From: g.From, To: g.To})
	}
	return out
}

// Actions is how actions follow each other: the cancel and ready points, the energy, a block's arc and how long a fight keeps a player in combat.
type Actions struct {
	Cancel   float64       `json:"cancel"`
	Ready    float64       `json:"ready"`
	Energy   ActionsEnergy `json:"energy"`
	Block    ActionsBlock  `json:"block"`
	CombatMs int64         `json:"combat_ms"`
}

// ActionsEnergy is the most a player holds and what a basic attack and a block give.
type ActionsEnergy struct {
	Max       int `json:"max"`
	PerAttack int `json:"per_attack"`
	PerBlock  int `json:"per_block"`
}

// ActionsBlock is what a block covers, in degrees.
type ActionsBlock struct {
	Arc float64 `json:"arc"`
}

// ActionsOf is the actions' view.
func ActionsOf(d *gamedata.Data) Actions {
	s, e := d.Shares(), d.Energy()
	return Actions{
		Cancel:   s.Cancel,
		Ready:    s.Ready,
		Energy:   ActionsEnergy{Max: e.Max, PerAttack: e.PerAttack, PerBlock: e.PerBlock},
		Block:    ActionsBlock{Arc: d.Block().Arc},
		CombatMs: d.Combat().Milliseconds(),
	}
}

// Limits are the limits the services enforce and the client shows.
type Limits struct {
	MaxActiveQuests   int   `json:"max_active_quests"`
	ChatLineMax       int   `json:"chat_line_max"`
	TeleportChannelMs int64 `json:"teleport_channel_ms"`
}

// LimitsOf is the limits' view.
func LimitsOf(d *gamedata.Data) Limits {
	return Limits{
		MaxActiveQuests:   d.MaxActiveQuests(),
		ChatLineMax:       d.ChatLineMax(),
		TeleportChannelMs: d.TeleportChannel().Milliseconds(),
	}
}

// Interest is the cell and the block of cells round a player the server always sends.
type Interest struct {
	Cell   float64 `json:"cell"`
	Behind int     `json:"behind"`
	Ahead  int     `json:"ahead"`
	Side   int     `json:"side"`
}

// InterestOf is the interest's view.
func InterestOf(d *gamedata.Data) Interest {
	in := d.Interest()
	return Interest{Cell: in.Cell, Behind: in.Behind, Ahead: in.Ahead, Side: in.Side}
}

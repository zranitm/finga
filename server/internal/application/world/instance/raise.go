package instance

import model "finga/internal/model/world"

// Push turns what a map raises into the messages its players are sent, each an opaque message the stream carries to the connection as it is; the map never names the wire.
type Push interface {
	Damage(model.Damage) any
	AreaEntered(model.AreaEntered) any
	AttackUsed(model.AttackUsed) any
	SkillUsed(model.SkillUsed) any
	MobAttacked(model.MobAttacked) any
	Died(model.Died) any
	Respawned(model.Respawned) any
	ExpGained(model.ExpGained) any
	LevelUp(model.LevelUp) any
	StatsChanged(model.StatsChanged) any
	Promoted(model.Promoted) any
	QuestChanged(model.QuestChanged) any
	Chat(model.Chat) any
	Explored(model.Explored) any
	WaypointFound(model.WaypointFound) any
	TeleportCancelled(model.TeleportCancelled) any
	Teleport(model.Teleport) any
	FieldBoss(model.FieldBoss) any
	FieldBossGone(model.FieldBossGone) any
	MatchState(model.MatchState) any
	ArenaBar(model.ArenaBar) any
	PartySpots(model.PartySpots) any
	Snapshot(model.Snapshot) any
	InventoryChanged(model.InventoryChanged) any
	WalletChanged(model.WalletChanged) any
	Enhanced(model.Enhanced) any
	MarketSold(model.MarketSold) any
	Loot(model.Loot) any
	PiecesAdded(model.PiecesAdded) any
	NpcDialog(model.NpcDialog) any
	TradeInvited(model.TradeInvited) any
	TradeState(model.TradeState) any
	TradeEnded(model.TradeEnded) any
}

// raised is a message raised for the tick's players, and whom it is for: those near where its source and its target stand, or anyone on the map.
type raised struct {
	msg      any
	heard    heardAt
	src, tgt model.EntityRef // the cells of the ends it is heard at
	to       [2]float64      // the point a mob's attack lands, for toward
	fight    bool            // the blow puts both its sides in combat
}

// heardAt is where a raised message is heard.
type heardAt int

// The places: anywhere on the map, at its source's and its target's cells, at its source's alone, or at its source's and a point's.
const (
	heardAnywhere heardAt = iota
	heardAtEnds
	heardAtSource
	heardAtSourceAndPoint
)

// payload is what a raised event sends: a raised one's message, and any other event as it is.
func payload(e any) any {
	if c, ok := e.(raised); ok {
		return c.msg
	}
	return e
}

// blow raises a Damage as those near its source and its target see it, and puts both sides in combat as it goes out.
func (i *Instance) blow(d model.Damage) {
	i.events = append(
		i.events,
		raised{msg: i.deps.Push.Damage(d), heard: heardAtEnds, src: d.Source, tgt: d.Target, fight: true},
	)
}

// atEnds raises msg for those near src's cell and tgt's, so a shot into a block shows its hit and one out of it its shooter's swing.
func (i *Instance) atEnds(src, tgt model.EntityRef, msg any) {
	i.events = append(i.events, raised{msg: msg, heard: heardAtEnds, src: src, tgt: tgt})
}

// atSource raises msg for those near src's cell.
func (i *Instance) atSource(src model.EntityRef, msg any) {
	i.events = append(i.events, raised{msg: msg, heard: heardAtSource, src: src})
}

// atSourceAndPoint raises msg for those near src's cell and the cell of the point (x, z).
func (i *Instance) atSourceAndPoint(src model.EntityRef, x, z float64, msg any) {
	i.events = append(i.events, raised{msg: msg, heard: heardAtSourceAndPoint, src: src, to: [2]float64{x, z}})
}

// everyone raises msg for every player on the map.
func (i *Instance) everyone(msg any) { i.events = append(i.events, raised{msg: msg}) }

// only raises msg for p alone, with the tick's broadcast.
func (i *Instance) only(p *player, msg any) { p.private = append(p.private, msg) }

// Entering is a message that puts its player on a map: the connection holds them there from it, as a map change.
type Entering struct {
	MapID string
	Msg   any
}

// Starting is a message that opens a join's world deliveries: the connection may start its ticks again from it.
type Starting struct{ Msg any }

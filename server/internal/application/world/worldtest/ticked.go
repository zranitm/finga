package worldtest

import model "finga/internal/model/world"

// The events a test reads with the tick the map sent them at: each embeds the event, so its fields read as they do on the event.

// TickedDamage is a Damage with the tick it was sent at.
type TickedDamage struct {
	model.Damage
	Tick uint64
}

// TicksDamage is every Damage s recorded, with its tick.
func TicksDamage(s *Sink) []TickedDamage {
	var out []TickedDamage
	each(s, func(e model.Damage, tick uint64) { out = append(out, TickedDamage{e, tick}) })
	return out
}

// TickedDied is a Died with the tick it was sent at.
type TickedDied struct {
	model.Died
	Tick uint64
}

// TicksDied is every Died s recorded, with its tick.
func TicksDied(s *Sink) []TickedDied {
	var out []TickedDied
	each(s, func(e model.Died, tick uint64) { out = append(out, TickedDied{e, tick}) })
	return out
}

// TickedSkillUsed is a SkillUsed with the tick it was sent at.
type TickedSkillUsed struct {
	model.SkillUsed
	Tick uint64
}

// TicksSkillUsed is every SkillUsed s recorded, with its tick.
func TicksSkillUsed(s *Sink) []TickedSkillUsed {
	var out []TickedSkillUsed
	each(s, func(e model.SkillUsed, tick uint64) { out = append(out, TickedSkillUsed{e, tick}) })
	return out
}

// TickedAttackUsed is a AttackUsed with the tick it was sent at.
type TickedAttackUsed struct {
	model.AttackUsed
	Tick uint64
}

// TicksAttackUsed is every AttackUsed s recorded, with its tick.
func TicksAttackUsed(s *Sink) []TickedAttackUsed {
	var out []TickedAttackUsed
	each(s, func(e model.AttackUsed, tick uint64) { out = append(out, TickedAttackUsed{e, tick}) })
	return out
}

// TickedMatchState is a MatchState with the tick it was sent at.
type TickedMatchState struct {
	model.MatchState
	Tick uint64
}

// TicksMatchState is every MatchState s recorded, with its tick.
func TicksMatchState(s *Sink) []TickedMatchState {
	var out []TickedMatchState
	each(s, func(e model.MatchState, tick uint64) { out = append(out, TickedMatchState{e, tick}) })
	return out
}

// TickedFieldBossGone is a FieldBossGone with the tick it was sent at.
type TickedFieldBossGone struct {
	model.FieldBossGone
	Tick uint64
}

// TicksFieldBossGone is every FieldBossGone s recorded, with its tick.
func TicksFieldBossGone(s *Sink) []TickedFieldBossGone {
	var out []TickedFieldBossGone
	each(s, func(e model.FieldBossGone, tick uint64) { out = append(out, TickedFieldBossGone{e, tick}) })
	return out
}

// TickedFieldBoss is a FieldBoss with the tick it was sent at.
type TickedFieldBoss struct {
	model.FieldBoss
	Tick uint64
}

// TicksFieldBoss is every FieldBoss s recorded, with its tick.
func TicksFieldBoss(s *Sink) []TickedFieldBoss {
	var out []TickedFieldBoss
	each(s, func(e model.FieldBoss, tick uint64) { out = append(out, TickedFieldBoss{e, tick}) })
	return out
}

// TickedTeleport is a Teleport with the tick it was sent at.
type TickedTeleport struct {
	model.Teleport
	Tick uint64
}

// TicksTeleport is every Teleport s recorded, with its tick.
func TicksTeleport(s *Sink) []TickedTeleport {
	var out []TickedTeleport
	each(s, func(e model.Teleport, tick uint64) { out = append(out, TickedTeleport{e, tick}) })
	return out
}

// TickedTeleportCancelled is a TeleportCancelled with the tick it was sent at.
type TickedTeleportCancelled struct {
	model.TeleportCancelled
	Tick uint64
}

// TicksTeleportCancelled is every TeleportCancelled s recorded, with its tick.
func TicksTeleportCancelled(s *Sink) []TickedTeleportCancelled {
	var out []TickedTeleportCancelled
	each(s, func(e model.TeleportCancelled, tick uint64) { out = append(out, TickedTeleportCancelled{e, tick}) })
	return out
}

// TickedRespawned is a Respawned with the tick it was sent at.
type TickedRespawned struct {
	model.Respawned
	Tick uint64
}

// TicksRespawned is every Respawned s recorded, with its tick.
func TicksRespawned(s *Sink) []TickedRespawned {
	var out []TickedRespawned
	each(s, func(e model.Respawned, tick uint64) { out = append(out, TickedRespawned{e, tick}) })
	return out
}

// TickedArenaBar is a ArenaBar with the tick it was sent at.
type TickedArenaBar struct {
	model.ArenaBar
	Tick uint64
}

// TicksArenaBar is every ArenaBar s recorded, with its tick.
func TicksArenaBar(s *Sink) []TickedArenaBar {
	var out []TickedArenaBar
	each(s, func(e model.ArenaBar, tick uint64) { out = append(out, TickedArenaBar{e, tick}) })
	return out
}

// TickedAreaEntered is a AreaEntered with the tick it was sent at.
type TickedAreaEntered struct {
	model.AreaEntered
	Tick uint64
}

// TicksAreaEntered is every AreaEntered s recorded, with its tick.
func TicksAreaEntered(s *Sink) []TickedAreaEntered {
	var out []TickedAreaEntered
	each(s, func(e model.AreaEntered, tick uint64) { out = append(out, TickedAreaEntered{e, tick}) })
	return out
}

// TickedTradeEnded is a TradeEnded with the tick it was sent at.
type TickedTradeEnded struct {
	model.TradeEnded
	Tick uint64
}

// TicksTradeEnded is every TradeEnded s recorded, with its tick.
func TicksTradeEnded(s *Sink) []TickedTradeEnded {
	var out []TickedTradeEnded
	each(s, func(e model.TradeEnded, tick uint64) { out = append(out, TickedTradeEnded{e, tick}) })
	return out
}

// TickedMobAttacked is a MobAttacked with the tick it was sent at.
type TickedMobAttacked struct {
	model.MobAttacked
	Tick uint64
}

// TicksMobAttacked is every MobAttacked s recorded, with its tick.
func TicksMobAttacked(s *Sink) []TickedMobAttacked {
	var out []TickedMobAttacked
	each(s, func(e model.MobAttacked, tick uint64) { out = append(out, TickedMobAttacked{e, tick}) })
	return out
}

// TickedSnapshot is a Snapshot with the tick it was sent at.
type TickedSnapshot struct {
	model.Snapshot
	Tick uint64
}

// TicksSnapshot is every Snapshot s recorded, with its tick.
func TicksSnapshot(s *Sink) []TickedSnapshot {
	var out []TickedSnapshot
	each(s, func(e model.Snapshot, tick uint64) { out = append(out, TickedSnapshot{e, tick}) })
	return out
}

// TickedNpcDialog is a NpcDialog with the tick it was sent at.
type TickedNpcDialog struct {
	model.NpcDialog
	Tick uint64
}

// TicksNpcDialog is every NpcDialog s recorded, with its tick.
func TicksNpcDialog(s *Sink) []TickedNpcDialog {
	var out []TickedNpcDialog
	each(s, func(e model.NpcDialog, tick uint64) { out = append(out, TickedNpcDialog{e, tick}) })
	return out
}

// TickedStatsChanged is a StatsChanged with the tick it was sent at.
type TickedStatsChanged struct {
	model.StatsChanged
	Tick uint64
}

// TicksStatsChanged is every StatsChanged s recorded, with its tick.
func TicksStatsChanged(s *Sink) []TickedStatsChanged {
	var out []TickedStatsChanged
	each(s, func(e model.StatsChanged, tick uint64) { out = append(out, TickedStatsChanged{e, tick}) })
	return out
}

// TickedQuestChanged is a QuestChanged with the tick it was sent at.
type TickedQuestChanged struct {
	model.QuestChanged
	Tick uint64
}

// TicksQuestChanged is every QuestChanged s recorded, with its tick.
func TicksQuestChanged(s *Sink) []TickedQuestChanged {
	var out []TickedQuestChanged
	each(s, func(e model.QuestChanged, tick uint64) { out = append(out, TickedQuestChanged{e, tick}) })
	return out
}

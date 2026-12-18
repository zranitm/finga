package instance

import model "finga/internal/model/world"

// echo is the Push of a test map built by hand: each event goes out as itself.
type echo struct{}

func (echo) Damage(d model.Damage) any                       { return d }
func (echo) AreaEntered(e model.AreaEntered) any             { return e }
func (echo) AttackUsed(e model.AttackUsed) any               { return e }
func (echo) SkillUsed(e model.SkillUsed) any                 { return e }
func (echo) MobAttacked(e model.MobAttacked) any             { return e }
func (echo) Died(e model.Died) any                           { return e }
func (echo) Respawned(e model.Respawned) any                 { return e }
func (echo) ExpGained(e model.ExpGained) any                 { return e }
func (echo) InventoryChanged(e model.InventoryChanged) any   { return e }
func (echo) WalletChanged(e model.WalletChanged) any         { return e }
func (echo) Enhanced(e model.Enhanced) any                   { return e }
func (echo) MarketSold(e model.MarketSold) any               { return e }
func (echo) Loot(e model.Loot) any                           { return e }
func (echo) PiecesAdded(e model.PiecesAdded) any             { return e }
func (echo) NpcDialog(e model.NpcDialog) any                 { return e }
func (echo) TradeInvited(e model.TradeInvited) any           { return e }
func (echo) TradeState(e model.TradeState) any               { return e }
func (echo) TradeEnded(e model.TradeEnded) any               { return e }
func (echo) LevelUp(e model.LevelUp) any                     { return e }
func (echo) StatsChanged(e model.StatsChanged) any           { return e }
func (echo) Promoted(e model.Promoted) any                   { return e }
func (echo) QuestChanged(e model.QuestChanged) any           { return e }
func (echo) Chat(e model.Chat) any                           { return e }
func (echo) Explored(e model.Explored) any                   { return e }
func (echo) WaypointFound(e model.WaypointFound) any         { return e }
func (echo) TeleportCancelled(e model.TeleportCancelled) any { return e }
func (echo) Teleport(e model.Teleport) any                   { return e }
func (echo) FieldBoss(e model.FieldBoss) any                 { return e }
func (echo) FieldBossGone(e model.FieldBossGone) any         { return e }
func (echo) MatchState(e model.MatchState) any               { return e }
func (echo) ArenaBar(e model.ArenaBar) any                   { return e }
func (echo) PartySpots(e model.PartySpots) any               { return e }
func (echo) Snapshot(e model.Snapshot) any                   { return e }

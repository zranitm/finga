package worldtest

import (
	"finga/internal/application/world/instance"
	model "finga/internal/model/world"
)

// Echo is the Push a test map is built with: each event goes out as itself, so a Sink holds the model's events and a test reads them by their type.
type Echo struct{}

var _ instance.Push = Echo{}

// Damage is the event itself.
func (Echo) Damage(d model.Damage) any { return d }

// AreaEntered is the event itself.
func (Echo) AreaEntered(e model.AreaEntered) any { return e }

// AttackUsed is the event itself.
func (Echo) AttackUsed(e model.AttackUsed) any { return e }

// SkillUsed is the event itself.
func (Echo) SkillUsed(e model.SkillUsed) any { return e }

// MobAttacked is the event itself.
func (Echo) MobAttacked(e model.MobAttacked) any { return e }

// Died is the event itself.
func (Echo) Died(e model.Died) any { return e }

// Respawned is the event itself.
func (Echo) Respawned(e model.Respawned) any { return e }

// ExpGained is the event itself.
func (Echo) ExpGained(e model.ExpGained) any { return e }

// InventoryChanged is the event itself.
func (Echo) InventoryChanged(e model.InventoryChanged) any { return e }

// WalletChanged is the event itself.
func (Echo) WalletChanged(e model.WalletChanged) any { return e }

// Enhanced is the event itself.
func (Echo) Enhanced(e model.Enhanced) any { return e }

// MarketSold is the event itself.
func (Echo) MarketSold(e model.MarketSold) any { return e }

// Loot is the event itself.
func (Echo) Loot(e model.Loot) any { return e }

// PiecesAdded is the event itself.
func (Echo) PiecesAdded(e model.PiecesAdded) any { return e }

// NpcDialog is the event itself.
func (Echo) NpcDialog(e model.NpcDialog) any { return e }

// TradeInvited is the event itself.
func (Echo) TradeInvited(e model.TradeInvited) any { return e }

// TradeState is the event itself.
func (Echo) TradeState(e model.TradeState) any { return e }

// TradeEnded is the event itself.
func (Echo) TradeEnded(e model.TradeEnded) any { return e }

// LevelUp is the event itself.
func (Echo) LevelUp(e model.LevelUp) any { return e }

// StatsChanged is the event itself.
func (Echo) StatsChanged(e model.StatsChanged) any { return e }

// Promoted is the event itself.
func (Echo) Promoted(e model.Promoted) any { return e }

// QuestChanged is the event itself.
func (Echo) QuestChanged(e model.QuestChanged) any { return e }

// Chat is the event itself.
func (Echo) Chat(e model.Chat) any { return e }

// Explored is the event itself.
func (Echo) Explored(e model.Explored) any { return e }

// WaypointFound is the event itself.
func (Echo) WaypointFound(e model.WaypointFound) any { return e }

// TeleportCancelled is the event itself.
func (Echo) TeleportCancelled(e model.TeleportCancelled) any { return e }

// Teleport is the event itself.
func (Echo) Teleport(e model.Teleport) any { return e }

// FieldBoss is the event itself.
func (Echo) FieldBoss(e model.FieldBoss) any { return e }

// FieldBossGone is the event itself.
func (Echo) FieldBossGone(e model.FieldBossGone) any { return e }

// MatchState is the event itself.
func (Echo) MatchState(e model.MatchState) any { return e }

// ArenaBar is the event itself.
func (Echo) ArenaBar(e model.ArenaBar) any { return e }

// PartySpots is the event itself.
func (Echo) PartySpots(e model.PartySpots) any { return e }

// Snapshot is the event itself.
func (Echo) Snapshot(e model.Snapshot) any { return e }

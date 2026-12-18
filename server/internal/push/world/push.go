// Package world turns what a map raises into the client's messages: one method of the world's Push for each, its body the message as the client reads it.
package world

import (
	"strconv"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/world"
)

// Push is the world's Push.
type Push struct{}

var _ world.Push = Push{}

// New is the world's Push.
func New() Push { return Push{} }

// Damage is a blow, a miss, a dodge or a block, as the client reads it.
func (Push) Damage(p world.Damage) any { return damage(p) }

// AreaEntered is the area a player stepped into, and its field boss.
func (Push) AreaEntered(p world.AreaEntered) any { return areaEntered(p) }

// AttackUsed is a basic attack starting, as those near it see it.
func (Push) AttackUsed(p world.AttackUsed) any { return attackUsed(p) }

// SkillUsed is a skill starting, with its stage and the lock it aims at.
func (Push) SkillUsed(p world.SkillUsed) any { return skillUsed(p) }

// MobAttacked is a mob's attack starting, where it will land.
func (Push) MobAttacked(p world.MobAttacked) any { return mobAttacked(p) }

// Died is a player falling.
func (Push) Died(p world.Died) any { return died(p) }

// Respawned is a player standing up again, where they stand.
func (Push) Respawned(p world.Respawned) any { return respawned(p) }

// ExpGained is the experience a player gained or lost, and the total.
func (Push) ExpGained(p world.ExpGained) any { return expGained(p) }

// InventoryChanged is the slots that changed, and what is worn.
func (Push) InventoryChanged(p world.InventoryChanged) any { return inventoryChanged(p) }

// WalletChanged is the gold a player holds after a change.
func (Push) WalletChanged(p world.WalletChanged) any { return walletChanged(p) }

// Enhanced is how a forge try ended.
func (Push) Enhanced(p world.Enhanced) any { return enhanced(p) }

// MarketSold is a sale of the player's listing.
func (Push) MarketSold(p world.MarketSold) any { return marketSold(p) }

// Loot is a pouch's items taken or left.
func (Push) Loot(p world.Loot) any { return loot(p) }

// PiecesAdded is the wardrobe pieces a quest or a feat gave.
func (Push) PiecesAdded(p world.PiecesAdded) any { return piecesAdded(p) }

// NpcDialog is what an NPC offers.
func (Push) NpcDialog(p world.NpcDialog) any { return npcDialog(p) }

// TradeInvited is an invite to trade.
func (Push) TradeInvited(p world.TradeInvited) any { return tradeInvited(p) }

// TradeState is the trade as it stands.
func (Push) TradeState(p world.TradeState) any { return tradeState(p) }

// TradeEnded is a trade over, and why.
func (Push) TradeEnded(p world.TradeEnded) any { return tradeEnded(p) }

// LevelUp is the player's new level with their character as it stands.
func (Push) LevelUp(p world.LevelUp) any { return levelUp(p) }

// StatsChanged is the player's HP, and the sheet or the timers when they changed.
func (Push) StatsChanged(p world.StatsChanged) any { return statsChanged(p) }

// Promoted is the player's new class with their character as it stands.
func (Push) Promoted(p world.Promoted) any { return promoted(p) }

// QuestChanged is a quest of the player's log that changed, as it stands.
func (Push) QuestChanged(p world.QuestChanged) any { return questChanged(p) }

func areaEntered(p world.AreaEntered) *clientv1.AreaEntered {
	up, down := bossState(p.FieldBoss, p.FieldBossGone)
	return &clientv1.AreaEntered{Area: p.Area, FieldBoss: up, FieldBossGone: down}
}

func damage(p world.Damage) *clientv1.Damage {
	return &clientv1.Damage{
		Source:   entityRef(p.Source),
		Target:   entityRef(p.Target),
		Amount:   int32(p.Amount),
		Crit:     p.Crit,
		Miss:     p.Miss,
		Dodge:    p.Dodge,
		Block:    p.Block,
		Evade:    p.Evade,
		StatusId: p.Status,
		Shielded: int32(p.Shielded),
	} //nolint:gosec // damage fits
}

func entityRef(r world.EntityRef) string {
	if r.IsMob() {
		return "m:" + strconv.FormatUint(r.Mob, 10)
	}
	return "p:" + r.Player.String()
}

// bossState is a field boss up or beaten on the wire; nil for neither.
func bossState(up *world.FieldBoss, down *world.FieldBossGone) (*clientv1.FieldBoss, *clientv1.FieldBossGone) {
	var u *clientv1.FieldBoss
	var d *clientv1.FieldBossGone
	if up != nil {
		u = &clientv1.FieldBoss{MobId: uint32(up.Mob), Type: up.Type} //nolint:gosec // mob IDs are small
	}
	if down != nil {
		d = &clientv1.FieldBossGone{
			MobId:    uint32(down.Mob),
			Type:     down.Type,
			BackInMs: down.BackIn.Milliseconds(),
		} //nolint:gosec // mob IDs are small
	}
	return u, d
}

func attackUsed(p world.AttackUsed) *clientv1.AttackUsed {
	return &clientv1.AttackUsed{
		Attacker:    p.Attacker.String(),
		LengthTicks: uint32(p.Length),
		Aim:         p.Aim,
	} //nolint:gosec // lengths are small
}

func died(p world.Died) *clientv1.Died {
	return &clientv1.Died{CharacterId: p.ID.String(), X: p.X, Y: p.Y, Z: p.Z}
}

func expGained(p world.ExpGained) *clientv1.ExpGained {
	return &clientv1.ExpGained{Amount: p.Amount, Exp: p.Exp}
}

func mobAttacked(p world.MobAttacked) *clientv1.MobAttacked {
	return &clientv1.MobAttacked{
		Mob:    uint32(p.Mob),
		Attack: uint32(p.Attack),
		ToX:    p.ToX,
		Yaw:    p.Yaw,
		ToY:    p.ToY,
		ToZ:    p.ToZ,
	} //nolint:gosec // small: mob IDs and attack indexes
}

func respawned(p world.Respawned) *clientv1.Respawned {
	return &clientv1.Respawned{
		CharacterId: p.ID.String(),
		MapId:       p.MapID,
		X:           p.X,
		Y:           p.Y,
		Hp:          int32(p.HP),
		Z:           p.Z,
		Yaw:         p.Yaw,
	}
}

func skillUsed(p world.SkillUsed) *clientv1.SkillUsed {
	return &clientv1.SkillUsed{
		Caster: p.Caster.String(),
		Skill:  p.Skill,
		Stage:  int32(p.Stage),
		Trait:  p.Trait,
		Aim:    p.Aim,
		Target: lockRef(p.Target),
	} //nolint:gosec // a stage is small
}

// lockRef is a lock as the client names it, empty for none.
func lockRef(r world.EntityRef) string {
	if r == (world.EntityRef{}) {
		return ""
	}
	return entityRef(r)
}

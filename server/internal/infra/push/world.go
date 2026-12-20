package push

import (
	"fmt"
	"strconv"

	"finga/internal/application/online"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/world"
	model "finga/internal/model/players"
	"finga/pkg/wsconn"
)

// World tells the player a world delivery as the client's message, made on the connection's writer: a frame is cut for the recipient it names, sharing each part's encoding with the others it went to, an event raised to an audience shares its message with the rest of it, and any other event is the message of its own. An event no map raises is logged by the writer and skipped. The event must not change after this call.
func World(o online.Queue, cache *Cache, d model.Delivery) {
	event := d.Event
	d.Event = later{make: func() (any, error) { return worldMessage(cache, event) }}
	o.DeliverWorld(d)
}

// worldMessage is the client's message of a map's event.
func worldMessage(cache *Cache, event any) (any, error) {
	switch e := event.(type) {
	case world.Framed:
		return wsconn.Spliced{Shared: cache.shared(e.Frame, e.To.Parts), Own: recipientDelta(e.To)}, nil
	case world.Snapshot:
		return snapshot(e), nil
	case world.Damage:
		return shared(cache, e, damage), nil
	case world.AreaEntered:
		return areaEntered(e), nil
	case world.AttackUsed:
		return shared(cache, e, attackUsed), nil
	case world.SkillUsed:
		return shared(cache, e, skillUsed), nil
	case world.MobAttacked:
		return shared(cache, e, mobAttacked), nil
	case world.Died:
		return shared(cache, e, died), nil
	case world.Respawned:
		return shared(cache, e, respawned), nil
	case world.ExpGained:
		return expGained(e), nil
	case world.InventoryChanged:
		return inventoryChanged(e), nil
	case world.WalletChanged:
		return walletChanged(e), nil
	case world.Enhanced:
		return enhanced(e), nil
	case world.MarketSold:
		return marketSold(e), nil
	case world.Loot:
		return loot(e), nil
	case world.PiecesAdded:
		return piecesAdded(e), nil
	case world.NpcDialog:
		return npcDialog(e), nil
	case world.TradeInvited:
		return tradeInvited(e), nil
	case world.TradeState:
		return tradeState(e), nil
	case world.TradeEnded:
		return tradeEnded(e), nil
	case world.LevelUp:
		return levelUp(e), nil
	case world.StatsChanged:
		return statsChanged(e), nil
	case world.Promoted:
		return promoted(e), nil
	case world.QuestChanged:
		return questChanged(e), nil
	case world.Chat:
		return shared(cache, e, chat), nil
	case world.Explored:
		return explored(e), nil
	case world.WaypointFound:
		return waypointFound(e), nil
	case world.TeleportCancelled:
		return teleportCancelled(e), nil
	case world.Teleport:
		return teleport(e), nil
	case world.FieldBoss:
		return fieldBoss(e), nil
	case world.FieldBossGone:
		return bossGone(e), nil
	case world.MatchState:
		return matchState(e), nil
	case world.ArenaBar:
		return arenaBar(e), nil
	case world.PartySpots:
		return partySpots(e), nil
	default:
		return nil, fmt.Errorf("push: %T is no map event", event)
	}
}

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
		u = fieldBoss(*up)
	}
	if down != nil {
		d = bossGone(*down)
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

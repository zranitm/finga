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

package world

import (
	"maps"
	"slices"
	"time"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/world"
	"finga/internal/model/gamedata"
	model "finga/internal/model/players"
	"finga/internal/model/progression"
	"finga/internal/wire"
)

// Welcome registers the world's part of the Welcome: the character, its skill timers and its quests.
func Welcome(ws *wire.Welcomes) {
	ws.Section(func(w model.Welcome, v world.View, out *clientv1.Welcome) {
		out.Character, out.SkillTimers, out.Quests = characterView(
			v,
		), timersLeft(
			v.Timers,
			w.ServerTime,
		), questLog(
			v.Quests,
		)
	})
}

var questChanges = map[world.QuestChange]clientv1.QuestChange{
	world.QuestProgressed: clientv1.QuestChange_QUEST_CHANGE_PROGRESSED,
	world.QuestAccepted:   clientv1.QuestChange_QUEST_CHANGE_ACCEPTED,
	world.QuestHandedIn:   clientv1.QuestChange_QUEST_CHANGE_HANDED_IN,
	world.QuestAbandoned:  clientv1.QuestChange_QUEST_CHANGE_ABANDONED,
}

var questStatuses = map[world.QuestStatus]clientv1.QuestStatus{
	world.QuestActive:   clientv1.QuestStatus_QUEST_STATUS_ACTIVE,
	world.QuestFinished: clientv1.QuestStatus_QUEST_STATUS_FINISHED,
}

func buffViews(bs []world.BuffView) []*clientv1.BuffView {
	out := make([]*clientv1.BuffView, 0, len(bs))
	for _, b := range bs {
		v := &clientv1.BuffView{
			Skill:  b.Skill,
			LeftMs: b.Left.Milliseconds(),
			Points: int32(b.Points),
		} //nolint:gosec // points are small
		if !b.From.IsZero() {
			v.From = b.From.String()
		}
		out = append(out, v)
	}
	return out
}

// characterView is the player's own character as it joins; its energy comes now, each frame carrying it after.
func characterView(v world.View) *clientv1.CharacterView {
	return &clientv1.CharacterView{
		Id:    v.ID.String(),
		Name:  v.Name,
		Class: v.Class.String(),
		Level: int32(v.Level),
		Exp:   v.Exp,
		Stats: stats(v.Stats), //nolint:gosec // a level is small
		Hp: int32(
			v.HP,
		),
		MaxHp:  int32(v.MaxHP),
		Energy: uint32(v.Energy),
		Sheet:  sheet(v.Sheet), //nolint:gosec // HP fits, and energy is 0 to the data's max
	}
}

func derived(d progression.Derived) *clientv1.DerivedStats {
	return &clientv1.DerivedStats{
		PhysicalAttack:  d.PhysicalAttack,
		MagicAttack:     d.MagicAttack,
		PhysicalDefense: d.PhysicalDefense,
		MagicDefense:    d.MagicDefense,
		Accuracy:        d.Accuracy,
		Evasion:         d.Evasion,
		CritRate:        d.CritRate,
		CritDamage:      d.CritDamage,
		Penetration:     d.Penetration,
		HpRegen:         d.HPRegen,
		CooldownSpeed:   d.CooldownSpeed,
		MoveSpeed:       d.MoveSpeed,
		MaxHp:           int32(d.MaxHP), //nolint:gosec // HP fits
	}
}

func levelUp(p world.LevelUp) *clientv1.LevelUp { return &clientv1.LevelUp{Character: leveledView(p)} }

// leveledView is the player's character as a level-up or a promotion leaves it; its energy comes with the frames.
func leveledView(ev world.LevelUp) *clientv1.CharacterView {
	return &clientv1.CharacterView{
		Id:    ev.ID.String(),
		Name:  ev.Name,
		Class: ev.Class.String(),
		Level: int32(ev.Level),
		Exp:   ev.Exp,
		Stats: stats(ev.Stats), //nolint:gosec // a level is small
		Hp:    int32(ev.HP),
		MaxHp: int32(ev.MaxHP),
		Sheet: sheet(ev.Sheet), //nolint:gosec // HP fits
	}
}

func progress(counts []int) []int32 {
	var out []int32
	for _, n := range counts {
		out = append(out, int32(n)) //nolint:gosec // a count is at most an objective's
	}
	return out
}

func promoted(p world.Promoted) *clientv1.Promoted {
	return &clientv1.Promoted{Character: leveledView(world.LevelUp(p))}
}

func questChanged(p world.QuestChanged) *clientv1.QuestChanged {
	return &clientv1.QuestChanged{Change: questChanges[p.Change], Quest: questProto(p.ID, p.Quest)}
}

// questLog is the log by quest ID, nil when empty.
func questLog(log map[string]world.Quest) []*clientv1.QuestState {
	if len(log) == 0 {
		return nil
	}
	out := make([]*clientv1.QuestState, 0, len(log))
	for _, id := range slices.Sorted(maps.Keys(log)) {
		out = append(out, questProto(id, log[id]))
	}
	return out
}

// questProto is one quest of the log after a change; a quest that left it has no status.
func questProto(id string, q world.Quest) *clientv1.QuestState {
	return &clientv1.QuestState{
		QuestId:       id,
		Status:        questStatuses[q.Status],
		Progress:      progress(q.Progress),
		TimesFinished: int32(q.TimesFinished),
	} //nolint:gosec // it came in as int32
}

func sheet(s world.Sheet) *clientv1.StatSheet {
	return &clientv1.StatSheet{
		Primary: stats(
			s.Primary,
		),
		PrimaryWorn:   stats(s.PrimaryWorn),
		Derived:       derived(s.Derived),
		DerivedWorn:   derived(s.DerivedWorn),
		PrimarySkills: stats(s.PrimarySkills),
		DerivedSkills: derived(s.DerivedSkills),
		Skills:        skillPoints(s.Skills),
		Points: &clientv1.Points{
			Unspent:       int32(s.Points.Unspent),
			Spent:         stats(s.Points.Spent),
			FreeResetLeft: !s.Points.FreeResetUsed,
		}, //nolint:gosec // points are small
		AttackLengthTicks: uint32(
			s.AttackLengthTicks,
		), //nolint:gosec // an attack is a few ticks
		Buffs: buffViews(s.Buffs),
	}
}

func skillPoints(s world.Skills) *clientv1.SkillPoints {
	out := &clientv1.SkillPoints{
		Unspent:  int32(s.Unspent),
		Invested: make(map[string]int32, len(s.Points)),
		Traits:   maps.Clone(s.Traits),
	} //nolint:gosec // points are small
	for skill, n := range s.Points {
		out.Invested[skill] = int32(n) //nolint:gosec // points are small
	}
	return out
}

func stats(s gamedata.Stats) *clientv1.Stats {
	return &clientv1.Stats{
		Str: int32(s.STR),
		Dex: int32(s.DEX),
		Int: int32(s.INT),
		Agi: int32(s.AGI),
		Vit: int32(s.VIT),
	} //nolint:gosec // stats are small
}

// statsChanged is the player's HP, and the sheet or the timers when they changed; the time left on each timer is as of now.
func statsChanged(sc world.StatsChanged) *clientv1.StatsChanged {
	out := &clientv1.StatsChanged{Hp: int32(sc.HP), MaxHp: int32(sc.MaxHP)} //nolint:gosec // HP fits
	if sc.Sheet != nil {
		out.Sheet = sheet(*sc.Sheet)
	}
	if sc.Timers != nil {
		out.Timers = &clientv1.SkillTimers{Timers: timersLeft(*sc.Timers, time.Now())}
	}
	return out
}

// timersLeft is the time left at now, to the millisecond, on each running cooldown, then each buff, by skill.
func timersLeft(t world.SkillTimers, now time.Time) []*clientv1.SkillTimer {
	out := make([]*clientv1.SkillTimer, 0, len(t.Cooldowns)+len(t.Buffs))
	for _, s := range slices.Sorted(maps.Keys(t.Cooldowns)) {
		if left := t.Cooldowns[s].Sub(now); left > 0 {
			out = append(
				out,
				&clientv1.SkillTimer{
					Skill:  s,
					Kind:   clientv1.SkillTimerKind_SKILL_TIMER_KIND_COOLDOWN,
					LeftMs: left.Truncate(time.Millisecond).Milliseconds(),
				},
			)
		}
	}
	for _, s := range slices.Sorted(maps.Keys(t.Buffs)) {
		if b := t.Buffs[s]; b.Until.After(now) {
			out = append(
				out,
				&clientv1.SkillTimer{
					Skill:  s,
					Kind:   clientv1.SkillTimerKind_SKILL_TIMER_KIND_BUFF,
					LeftMs: b.Until.Sub(now).Truncate(time.Millisecond).Milliseconds(),
					Points: int32(b.Points),
					Trait:  b.Trait,
				},
			) //nolint:gosec // points are small
		}
	}
	return out
}

package instance

import (
	"cmp"
	"maps"
	"slices"

	model "finga/internal/model/world"
	"finga/internal/shared/kernel"
	"finga/internal/shared/nav"
	"finga/internal/shared/sim"
)

// setBuild answers a buildMsg.
func (i *Instance) setBuild(m buildMsg) {
	if f := i.match.fighters[m.id]; f != nil && (!f.sent || m.build.Revision > f.revision) {
		f.next, f.sent, f.revision = &m.build, true, m.build.Revision
	}
	m.done <- nil
}

// wearBuilds puts on each player the build they were sent since the last countdown, or before a battle's fight.
func (i *Instance) wearBuilds() {
	for id, f := range i.match.fighters {
		i.wearBuild(id, f)
	}
}

// wearBuild puts on the player the build they were sent since they last put one on, its bar and its traits, and tells them both.
func (i *Instance) wearBuild(id kernel.CharacterID, f *fighter) {
	if f.next == nil {
		return
	}
	if p, ok := i.players[id]; ok {
		p.arenaBar, p.Skills.Traits = f.next.Bar, maps.Clone(f.next.Traits)
		p.private = append(p.private, model.ArenaBar{Bar: f.next.Bar})
		i.restat(p)
	}
	f.next = nil
}

// onArenaBar refuses a skill pressed on a key p's arena bar doesn't hold: the key of a chain's root, or the skill's own. Only a match's player wearing a build has one.
func onArenaBar(p *player, in model.SkillUse) error {
	if p.arenaBar != nil && !slices.Contains(p.arenaBar, cmp.Or(in.Root, in.Skill)) {
		return kernel.ErrNotOnArenaBar
	}
	return nil
}

// walkGrid is the walk grid a fighter of side paths on: in a battle, the map's with the other side's base standing, as their geometry has it.
func (i *Instance) walkGrid(side int) *nav.Grid {
	if i.match.battle != nil {
		return i.m.KeptGrid(side)
	}
	return i.m.Grid()
}

// geometry is what p's body moves through: the map's solids, with the prep wall while it stands, and in a battle's fight the other side's base.
func (i *Instance) geometry(p *player) sim.Geometry { return i.mode().geometry(i, p) }

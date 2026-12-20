package jobs

import (
	"finga/internal/application/pvp"
	"finga/internal/process"
)

// addPvp adds the pvp module's jobs: its matcher, and its follows of social's parties and of the world's outcomes.
func addPvp(p *process.Process, m *pvp.Module) {
	const module = "pvp"
	p.Task(module, "matcher", m.Run, process.Restartable)
	p.Task(module, "party follow", m.FollowParties, process.Restartable)
	p.Task(module, "match results", m.FollowResults, process.Restartable)
}

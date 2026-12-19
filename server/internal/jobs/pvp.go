package jobs

import (
	"finga/internal/application/pvp"
	"finga/internal/process"
)

// addPvp adds the pvp module's jobs: its matcher, and its follows of social's parties and of the world's outcomes.
func addPvp(p *process.Process, m *pvp.Module) error {
	const module = "pvp"
	rec, err := p.Recorder(module)
	if err != nil {
		return err
	}
	p.Task(module, rec, "matcher", m.Run, process.Restartable)
	p.Task(module, rec, "parties", m.FollowParties, process.Restartable)
	p.Task(module, rec, "outcomes", m.FollowResults, process.Restartable)
	return nil
}

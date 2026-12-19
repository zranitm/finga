package jobs

import (
	"finga/internal/application/pvp"
	"finga/internal/process"
	"finga/pkg/runner"
)

// addPvp adds the pvp module's jobs: its matcher, and its follows of social's parties and of the world's outcomes.
func addPvp(p *process.Process, m *pvp.Module) error {
	const module = "pvp"
	rec, err := p.Recorder(module)
	if err != nil {
		return err
	}
	p.Task(module, rec, "matcher", m.Run, runner.Restartable)
	p.Task(module, rec, "parties", m.FollowParties, runner.Restartable)
	p.Task(module, rec, "outcomes", m.FollowResults, runner.Restartable)
	return nil
}

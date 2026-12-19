package jobs

import (
	"finga/internal/application/world"
	"finga/internal/process"
	"finga/pkg/runner"
)

// addWorld adds the world module's jobs: the copy of the parties, the maps' ticks, their saves and the item calls they submit; the last three are vital, as a world that stops ticking, saving or calling is no world.
func addWorld(p *process.Process, m *world.Module) error {
	const module = "world"
	rec, err := p.Recorder(module)
	if err != nil {
		return err
	}
	p.Task(module, rec, "parties", m.RunParties, runner.Restartable)
	p.Task(module, rec, "world", m.Run, runner.Vital)
	p.Task(module, rec, "saves", m.Save, runner.Vital)
	p.Task(module, rec, "item calls", m.RunItemCalls, runner.Vital)
	return nil
}

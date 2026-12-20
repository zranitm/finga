package jobs

import (
	"finga/internal/application/world"
	"finga/internal/startup/process"
)

// addWorld adds the world module's jobs: the copy of the parties, the maps' ticks, their saves and the item calls they submit; the last three are vital, as a world that stops ticking, saving or calling is no world.
func addWorld(p *process.Process, m *world.Module) {
	const module = "world"
	p.Task(module, "party copy", m.RunParties, process.Restartable)
	p.Task(module, "tick", m.Run, process.Vital)
	p.Task(module, "saves", m.Save, process.Vital)
	p.Task(module, "item calls", m.RunItemCalls, process.Vital)
}

package jobs

import (
	"finga/internal/players"
	"finga/internal/process"
	"finga/pkg/runner"
)

// addTransport adds the players' streams, which follow every module's deliveries to the connections, and their drain.
func addTransport(p *process.Process, s *players.Streams) error {
	const module = "transport"
	rec, err := p.Recorder(module)
	if err != nil {
		return err
	}
	p.Task(module, rec, "streams", s.Run, runner.Restartable)
	p.OnDrain(s.Drain)
	return nil
}

package jobs

import (
	"finga/internal/players"
	"finga/internal/process"
)

// addTransport adds the players' streams, which follow every module's deliveries to the connections, and their drain.
func addTransport(p *process.Process, s *players.Streams) error {
	const module = "transport"
	rec, err := p.Recorder(module)
	if err != nil {
		return err
	}
	p.Task(module, rec, "streams", s.Run, process.Restartable)
	p.OnDrain(s.Drain)
	return nil
}

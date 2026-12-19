package jobs

import (
	"finga/internal/players"
	"finga/internal/process"
)

// addTransport adds the players' streams, which follow every module's deliveries to the connections, and their drain.
func addTransport(p *process.Process, s *players.Streams) {
	const module = "transport"
	p.Task(module, "streams", s.Run, process.Restartable)
	p.OnDrain(s.Drain)
}

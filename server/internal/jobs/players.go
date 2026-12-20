package jobs

import (
	"finga/internal/players"
	"finga/internal/process"
)

// addPlayers adds the players' streams, which follow every module's deliveries to the connections, and their drain.
func addPlayers(p *process.Process, s *players.Streams) {
	const module = "players"
	p.Task(module, "delivery streams", s.Run, process.Restartable)
	p.OnDrain(s.Drain)
}

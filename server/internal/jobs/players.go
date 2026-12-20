package jobs

import (
	"finga/internal/players"
	"finga/internal/process"
)

// addPlayers adds the players' keeper, which checks their sessions every interval, and their drain.
func addPlayers(p *process.Process, s *players.Keeper) {
	const module = "players"
	p.Task(module, "session check", s.Run, process.Restartable)
	p.OnDrain(s.Drain)
}

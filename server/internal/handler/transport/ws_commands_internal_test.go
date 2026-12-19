package transport

import "time"

// idleCommands hears every command and keeps none.
type idleCommands struct{}

func (idleCommands) Command(string, string, time.Duration) {}

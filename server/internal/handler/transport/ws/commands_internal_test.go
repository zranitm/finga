package ws

import "time"

// idleCommands hears every command and keeps none; the rest of the observer is never called.
type idleCommands struct{ Observer }

func (idleCommands) Command(string, string, time.Duration) {}

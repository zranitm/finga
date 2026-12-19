package transport

import "time"

// idleCommands hears every command and keeps none; the rest of the observer is never called.
type idleCommands struct{ WSObserver }

func (idleCommands) Command(string, string, time.Duration) {}

package instance

// component is a feature of the map with map-level state of its own, which does its work at its place in a tick.
// What a feature keeps of each player is a struct of its own on the player.
type component interface {
	// step is the feature's work in a tick.
	step(i *Instance)
}

// stepComponents runs the components in order: it is the order the work had when each was a call of its own.
func (i *Instance) stepComponents() {
	for _, c := range i.components {
		c.step(i)
	}
}

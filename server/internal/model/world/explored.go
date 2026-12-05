package world

// ExploredRecord is what a character has uncovered of a place below, as it is stored: the cells as explore.Encode writes them, and how many reachable ones they hold.
type ExploredRecord struct {
	Place string
	Cells []byte
	Count int
}

// Explored tells a player what they have uncovered of the place they entered, once, at the join: nothing more is sent as they walk, since the client runs the same reveal rule.
type Explored struct {
	Tick      uint64
	Place     string
	Cells     []byte // as explore.Encode writes them
	Explored  int    // the reachable cells uncovered
	Reachable int    // the reachable cells there are: what the percentage is of
}

func (Explored) event() {}

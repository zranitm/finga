package world

// NpcRole is what an NPC is asked to be: a shopkeeper keeps a shop, a broker the marketplace.
type NpcRole int

// The roles a command at an NPC names.
const (
	Shopkeeper NpcRole = iota + 1
	Broker
)

package gamedata

import "finga/internal/shared/kernel"

// NPC is a character placed on one map that offers services: quests to give and take back, and a promotion for a trainer.
type NPC struct {
	ID         string
	Name       string
	Look       string       // the client's art key
	Trainer    kernel.Class // the class it promotes to; empty for none
	Gives      []string     // quest IDs
	Takes      []string     // quest IDs handed in to it
	Shop       *Shop        // what it sells; nil for an NPC that keeps no shop
	Broker     bool         // opens the marketplace, which every region and channel shares
	Blacksmith bool         // opens the forge, which raises weapons
	Lines      []string     // what the client shows it saying
	MapID      string
	At         Point   // where it stands
	Yaw        float64 // the way it faces, radians from north toward east
}

// Shop is a shopkeeper's stock, which never runs out: potions, and plain gear (economy.md section 3).
type Shop struct {
	Potions []string // item IDs
	Gear    []string // item IDs of weapons and armour
}

// TalkReach is how close, in metres, a character's middle must be to an NPC's point to talk to it.
func (d *Data) TalkReach() float64 { return d.p.TalkReach }

// NPCs lists every NPC in file order.
func (d *Data) NPCs() []NPC { return d.p.NPCs }

// NPC finds an NPC.
func (d *Data) NPC(id string) (NPC, bool) { return find(d.p.NPCs, d.npcIdx, id) }

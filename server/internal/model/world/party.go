package world

import "finga/internal/model/kernel"

// PartyEvent is what the social module's party stream tells the world, in order.
//
//sumtype:decl
type PartyEvent interface{ partyEvent() }

// PartiesSubscribed starts a subscription: the parties that follow are the whole table.
type PartiesSubscribed struct{}

// PartiesLost is a subscription that broke; another follows.
type PartiesLost struct{ Err error }

// PartyChanged is a party as it is now; each of its members is in it.
type PartyChanged struct{ Party Party }

// PartyLeft is a character who is in no party now.
type PartyLeft struct{ Character kernel.CharacterID }

// Party is a party as the world knows it: its members in join order, under an ID that stays as they come and go.
type Party struct {
	ID      string
	Members []kernel.CharacterID
}

func (PartiesSubscribed) partyEvent() {}
func (PartiesLost) partyEvent()       {}
func (PartyChanged) partyEvent()      {}
func (PartyLeft) partyEvent()         {}

// PartySpots is where the player's party members on the map stand that the player doesn't see, once a second to a player in a party on a map cut by cells, empty when none are out of sight.
type PartySpots struct {
	Spots []PartySpot
}

// PartySpot is a party member where they stand.
type PartySpot struct {
	ID   kernel.CharacterID
	X, Z float64
}

func (PartySpots) event() {}

// AreaEntered tells the player they stepped into another of the region's areas, by its id, and of its field boss.
type AreaEntered struct {
	Area          string
	FieldBoss     *FieldBoss     // while the area's is up
	FieldBossGone *FieldBossGone // while the area's is beaten
}

func (AreaEntered) event() {}

// MemberUpdate is what a map saw of a party member, for the social module.
type MemberUpdate struct {
	ID      kernel.CharacterID
	MapID   string
	Channel int // the region's channel, from 1; 0 off regions, and while a hand-off is under way
	Class   kernel.Class
	Level   int
	HP      int
	MaxHP   int
}

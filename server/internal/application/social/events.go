package social

import (
	"finga/internal/model/kernel"
	model "finga/internal/model/social"
	"finga/pkg/hub"
)

// membershipsQueue bounds the membership changes queued for a slow world before its subscription is closed.
const membershipsQueue = 4096

// Delivery is what the module tells a player: a PartyState, an Invited or a ChatLine, which the push package turns into the message the player's connection sends.
//
//sumtype:decl
type Delivery interface{ delivery() }

// PartyState is a player's party as it is now; Party is nil for none.
type PartyState struct {
	To    kernel.CharacterID
	Party *Party
}

// Party is a party as its members see it: the leader and the members in join order.
type Party struct {
	Leader  kernel.CharacterID
	Members []PartyMember
}

// PartyMember is a member as the party sees them, online or not.
type PartyMember struct {
	Member
	Online bool
}

// Invited is an invite for a player.
type Invited struct {
	To       kernel.CharacterID
	Invite   InviteID
	From     kernel.CharacterID
	FromName string
}

// ChatLine is a party line for one of its members.
type ChatLine struct {
	To         kernel.CharacterID
	Sender     kernel.CharacterID
	SenderName string
	Text       string
}

func (PartyState) delivery() {}
func (Invited) delivery()    {}
func (ChatLine) delivery()   {}

// MembershipEvent is what a world hears: a Membership.
//
//sumtype:decl
type MembershipEvent interface{ membershipEvent() }

// Membership sets each of Characters' party to Members under Party; no members and the zero Party for none. Each sets parties outright, so an overlap is harmless.
type Membership struct {
	Characters []kernel.CharacterID
	Members    []kernel.CharacterID
	Party      PartyID
}

func (Membership) membershipEvent() {}

// SubscribeMemberships opens a world's membership changes from now on, to follow a snapshot from Memberships taken after it.
func (m *Module) SubscribeMemberships(world string) *hub.Sub[MembershipEvent] {
	return m.memberships.Subscribe(world)
}

// tellParty tells each member the party's state, and every world its membership; it runs under the party lock.
func (m *Module) tellParty(members []kernel.CharacterID, p *model.Party) {
	party := partyOf(p)
	for _, id := range members {
		m.send(id, PartyState{To: id, Party: party})
	}
	change := Membership{Characters: members}
	if p != nil {
		for _, member := range p.Members {
			change.Members = append(change.Members, member.ID)
		}
		change.Party = p.ID
	}
	m.memberships.Broadcast(change)
}

// tellAlone tells the member they are in no party; the worlds already hold them in none.
func (m *Module) tellAlone(id kernel.CharacterID) { m.send(id, PartyState{To: id}) }

// tellInvited tells the invitee.
func (m *Module) tellInvited(to kernel.CharacterID, inv model.Invite) {
	m.send(to, Invited{To: to, Invite: inv.ID, From: inv.From, FromName: inv.FromName})
}

// send tells the character d, if they are connected; it never blocks.
func (m *Module) send(to kernel.CharacterID, d Delivery) {
	m.push.Push(kernel.ToCharacter(to), d)
}

func partyOf(p *model.Party) *Party {
	if p == nil {
		return nil
	}
	out := &Party{Leader: p.Leader, Members: make([]PartyMember, 0, len(p.Members))}
	for _, m := range p.Members {
		s := m.Shown() // a frame shows only what Shown holds, so an unchanged Shown sends none
		out.Members = append(
			out.Members,
			PartyMember{
				ID:      s.ID,
				Name:    s.Name,
				Class:   s.Class,
				Level:   s.Level,
				HP:      s.HP,
				MaxHP:   s.MaxHP,
				MapID:   s.MapID,
				Channel: s.Channel,
				Online:  s.Online,
			},
		)
	}
	return out
}

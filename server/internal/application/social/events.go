package social

import (
	"sync"

	"finga/internal/model/kernel"
	model "finga/internal/model/social"
	"finga/pkg/hub"
)

// Queue sizes for a slow node or world before its subscription is closed.
const (
	deliveriesQueue  = 4096
	membershipsQueue = 4096
)

// Delivery is what the module tells a player: a PartyState, an Invited or a ChatLine, which the Push turns into the message the player's connection sends.
//
//sumtype:decl
type Delivery interface{ delivery() }

// Push turns what the module tells a player into the message the player's connection sends, which the module carries as it is.
type Push interface {
	PartyState(PartyState) any
	Invited(Invited) any
	ChatLine(ChatLine) any
}

// Told is what a node hears: the message the Push made, for one of its players.
type Told struct {
	To       kernel.CharacterID
	Delivery any
}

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

// Subscribe opens a node's deliveries from now on; a newer one under the same ID closes it, as a full queue does.
func (m *Module) Subscribe(node string) *hub.Sub[Told] {
	return m.notes.deliveries.Subscribe(node)
}

// SubscribeMemberships opens a world's membership changes from now on, to follow a snapshot from Memberships taken after it.
func (m *Module) SubscribeMemberships(world string) *hub.Sub[MembershipEvent] {
	return m.notes.memberships.Subscribe(world)
}

// notifier hands the party module's notes to the subscribed nodes and worlds, each player's to the server they are online through; it never blocks.
type notifier struct {
	deliveries  *hub.Hub[Told]
	push        Push
	memberships *hub.Hub[MembershipEvent]

	mu       sync.Mutex
	presence map[kernel.CharacterID]presence
}

// presence is where a character is online: the server and the connection.
type presence struct{ node, conn string }

var _ Notifier = (*notifier)(nil)

func newNotifier(push Push) *notifier {
	return &notifier{
		push:        push,
		deliveries:  hub.New[Told](deliveriesQueue),
		memberships: hub.New[MembershipEvent](membershipsQueue),
		presence:    map[kernel.CharacterID]presence{},
	}
}

// PartyChanged tells each member the party's state, and every world its membership; it runs under the party lock.
func (n *notifier) PartyChanged(members []kernel.CharacterID, p *model.Party) {
	party := partyOf(p)
	for _, id := range members {
		n.send(id, n.push.PartyState(PartyState{To: id, Party: party}))
	}
	change := Membership{Characters: members}
	if p != nil {
		for _, m := range p.Members {
			change.Members = append(change.Members, m.ID)
		}
		change.Party = p.ID
	}
	n.memberships.Broadcast(change)
}

// Alone tells the member they are in no party; the worlds already hold them in none.
func (n *notifier) Alone(id kernel.CharacterID) { n.send(id, n.push.PartyState(PartyState{To: id})) }

// Invited tells the invitee.
func (n *notifier) Invited(to kernel.CharacterID, inv model.Invite) {
	n.send(to, n.push.Invited(Invited{To: to, Invite: inv.ID, From: inv.From, FromName: inv.FromName}))
}

// Reachable routes the character's deliveries to the server; it runs under the party lock, which decided the member is online there.
func (n *notifier) Reachable(id kernel.CharacterID, node, conn string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	n.presence[id] = presence{node, conn}
}

// Unreachable forgets where the character is, if still through conn.
func (n *notifier) Unreachable(id kernel.CharacterID, conn string) {
	n.mu.Lock()
	defer n.mu.Unlock()
	if n.presence[id].conn == conn {
		delete(n.presence, id)
	}
}

// through is each character online through the server, with its connection.
func (n *notifier) through(node string) map[kernel.CharacterID]string {
	n.mu.Lock()
	defer n.mu.Unlock()
	out := map[kernel.CharacterID]string{}
	for id, p := range n.presence {
		if p.node == node {
			out[id] = p.conn
		}
	}
	return out
}

// subscribed is whether the server has a subscription open.
func (n *notifier) subscribed(node string) bool {
	_, ok := n.deliveries.Get(node)
	return ok
}

// send delivers d to the character's node, if they are online there and it has a subscription.
func (n *notifier) send(to kernel.CharacterID, msg any) {
	n.mu.Lock()
	p, ok := n.presence[to]
	n.mu.Unlock()
	if !ok {
		return
	}
	if sub, ok := n.deliveries.Get(p.node); ok {
		sub.Send(Told{To: to, Delivery: msg})
	}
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

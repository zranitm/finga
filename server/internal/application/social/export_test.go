package social

import (
	"context"

	"finga/internal/model/kernel"
	model "finga/internal/model/social"
	"finga/pkg/hub"
	"finga/pkg/ratelimit"
)

// memory is the party store the internal tests run on, set by main_test.go from the repository, which imports this package.
var memory func() PartyStore

// SetMemory gives the internal tests the repository's party store.
func SetMemory(f func() PartyStore) { memory = f }

// NewModuleOver is a module over store, pushing to push, whose chat lines hold lineMax characters.
func NewModuleOver(store PartyStore, push Push, lineMax int) *Module {
	return &Module{
		store:       store,
		push:        push,
		memberships: hub.New[MembershipEvent](membershipsQueue),
		lineMax:     lineMax,
		limiter:     ratelimit.NewBuckets(model.LineRatePerSecond, model.LineBurst),
	}
}

// Of, Members and InviteOf are what the module keeps to itself: a party as the store holds it, its members' IDs, and an invite as it was made.
func (m *Module) Of(ctx context.Context, id kernel.CharacterID) (model.Party, bool, error) {
	return m.of(ctx, id)
}

func (m *Module) Members(ctx context.Context, id kernel.CharacterID) ([]kernel.CharacterID, error) {
	return m.members(ctx, id)
}

func (m *Module) InviteOf(ctx context.Context, from, to kernel.CharacterID) (model.Invite, error) {
	return m.invite(ctx, from, to)
}

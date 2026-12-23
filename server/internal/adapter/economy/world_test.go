package economy_test

import (
	"context"
	"errors"
	"testing"

	adapter "finga/internal/adapter/economy"
	"finga/internal/application/economy"
	"finga/internal/application/world"
	"finga/internal/model/kernel"
)

// worldFake is the world module, recording the NPC checks it was asked.
type worldFake struct {
	presence world.Presence
	npc      string
	role     world.NpcRole
	err      error
}

func (f *worldFake) Near(_ context.Context, p world.Presence, npc string, role world.NpcRole) error {
	f.presence, f.npc, f.role = p, npc, role
	return f.err
}

func (*worldFake) Held(kernel.CharacterID, ...kernel.ItemID) bool { return false }

// A check at a counter asks the world for the character on their connection, the NPC, and the sort the counter is.
func TestACheckAtACounterAsksTheWorldForTheConnectionsCharacter(t *testing.T) {
	for role, want := range map[economy.Role]world.NpcRole{economy.Shopkeeper: world.Shopkeeper, economy.Broker: world.Broker} {
		f := &worldFake{err: kernel.ErrNpcOutOfReach}
		err := adapter.NewWorld(f).Near(t.Context(), who, "keeper", role)
		asked := world.Presence{Character: who.Character, Conn: "c1"}
		if !errors.Is(err, kernel.ErrNpcOutOfReach) || f.presence != asked || f.npc != "keeper" || f.role != want {
			t.Fatalf("role %d: %v, asked %+v %s as %d", role, err, f.presence, f.npc, f.role)
		}
	}
}

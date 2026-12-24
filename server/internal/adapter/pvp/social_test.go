package pvp_test

import (
	"context"
	"reflect"
	"testing"
	"testing/synctest"

	adapter "finga/internal/adapter/pvp"
	"finga/internal/application/social"
	"finga/internal/model/kernel"
	"finga/pkg/hub"
)

// socialModule hands the adapter a real hub to subscribe to.
type socialModule struct {
	adapter.SocialModule
	hub *hub.Hub[social.MembershipEvent]
}

func (s socialModule) SubscribeMemberships(world string) *hub.Sub[social.MembershipEvent] {
	return s.hub.Subscribe(world)
}

// A changed party and a character who left each reach pvp as their own call.
func TestEachMembershipEventReachesItsOwnCall(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ann, bo := kernel.NewCharacterID(), kernel.NewCharacterID()
		h := hub.New[social.MembershipEvent](4)
		ctx, cancel := context.WithCancel(t.Context())
		var changed [][]kernel.CharacterID
		var left []kernel.CharacterID
		go adapter.NewSocial(socialModule{hub: h}, nil).FollowParties(
			ctx,
			func(members []kernel.CharacterID) { changed = append(changed, members) },
			func(id kernel.CharacterID) { left = append(left, id) },
			func(context.Context) {},
		)
		synctest.Wait()
		h.Broadcast(social.PartyChanged{Members: []kernel.CharacterID{ann, bo}})
		h.Broadcast(social.PartyLeft{Character: bo})
		synctest.Wait()
		cancel()
		synctest.Wait()

		if !reflect.DeepEqual(changed, [][]kernel.CharacterID{{ann, bo}}) ||
			!reflect.DeepEqual(left, []kernel.CharacterID{bo}) {
			t.Fatalf("changed %v, left %v", changed, left)
		}
	})
}

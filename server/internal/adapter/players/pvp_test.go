package players

import (
	"reflect"
	"testing"

	"finga/internal/application/pvp"
	"finga/internal/model/kernel"
)

// Each pvp push reaches its player as the module sent it, and a match that ended while the player was away is the one marked told once it is handed on.
func TestEachPvpDeliveryIsHandedOnAsTheModuleSentIt(t *testing.T) {
	ann, match := kernel.NewCharacterID(), kernel.NewMatchID()
	for _, in := range []pvp.Delivery{
		pvp.Queued{Mode: "duel"},
		pvp.Offered{Offer: "of-1", Mode: "team", Bots: 2},
		pvp.Unqueued{Reason: pvp.UnqueueLapsed, By: []kernel.CharacterID{ann}},
		pvp.Ended{Mode: "team", Match: match},
	} {
		got := pvpDelivery(pvp.Told{To: ann, Delivery: in})
		if got.Character != ann || got.Untold != (kernel.MatchID{}) || got.Delivery.Tick != 0 || got.Delivery.Starts ||
			got.Delivery.MapID != "" {
			t.Errorf("%T became %+v", in, got)
			continue
		}
		if !reflect.DeepEqual(got.Delivery.Event, in) {
			t.Errorf("%T became %+v", in, got.Delivery.Event)
		}
	}
	if got := pvpDelivery(pvp.Told{To: ann, Delivery: pvp.Ended{Mode: "team"}, Untold: match}); got.Untold != match {
		t.Errorf("an away player's match %v went out untold as %v", match, got.Untold)
	}
	if got := pvpDelivery(pvp.Told{To: ann, Delivery: pvp.Ended{Mode: "team"}}); got.Untold != (kernel.MatchID{}) {
		t.Errorf("a match the player was in is marked told too: %v", got.Untold)
	}
}

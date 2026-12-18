package account

import (
	"reflect"
	"testing"

	"finga/internal/application/pvp"
	"finga/internal/model/kernel"
)

// Each pvp push reaches its player as the module sent it, and a match that ended while the player was away is the one marked told once it is handed on.
func TestEachPvpDeliveryIsHandedOnAsTheModuleSentIt(t *testing.T) {
	ann, match := kernel.NewCharacterID(), kernel.NewMatchID()
	for _, in := range []any{
		"a queue message",
		[]string{"an offer", ann.String()},
		struct{ N int }{N: 7},
		9,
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
	if got := pvpDelivery(pvp.Told{To: ann, Delivery: "an end", Untold: match}); got.Untold != match {
		t.Errorf("an away player's match %v went out untold as %v", match, got.Untold)
	}
	if got := pvpDelivery(pvp.Told{To: ann, Delivery: "an end"}); got.Untold != (kernel.MatchID{}) {
		t.Errorf("a match the player was in is marked told too: %v", got.Untold)
	}
}

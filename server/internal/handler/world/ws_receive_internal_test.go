package world

import (
	"errors"
	"math"
	"testing"

	"finga/internal/handler/transport"
	"finga/internal/model/kernel"
	"finga/internal/model/world"
)

// An attack's or a skill's aim passes when finite, and is a malformed body when NaN or infinite.
func TestAnAimMustBeFinite(t *testing.T) {
	for _, tt := range []struct {
		name string
		yaw  float32
		err  error
	}{
		{"finite", -2.5, nil},
		{"zero", 0, nil},
		{"NaN", float32(math.NaN()), kernel.ErrBadAim},
		{"+Inf", float32(math.Inf(1)), kernel.ErrBadAim},
		{"-Inf", float32(math.Inf(-1)), kernel.ErrBadAim},
	} {
		t.Run(tt.name, func(t *testing.T) {
			aim, err := aimOf(tt.yaw)
			if !errors.Is(err, tt.err) || (err == nil && aim != tt.yaw) {
				t.Fatalf("aimOf(%v) = %v, %v; want %v", tt.yaw, aim, err, tt.err)
			}
		})
	}
}

// errorTable is the world's rows, which say what each failure reads as.
func errorTable(t *testing.T) *transport.ErrorTable {
	t.Helper()
	errs, err := transport.NewErrorTable(ErrorRows)
	if err != nil {
		t.Fatal(err)
	}
	return errs
}

// A class the game data lacks is the world's own fault, so a world command fails internal, though character's Create refuses with the same rule; every other world rule keeps its own failure.
func TestAWorldCommandMissingAClassIsInternal(t *testing.T) {
	errs := errorTable(t)
	if got := errs.PublicOf(worldErr(kernel.ErrClassUnavailable)); got != transport.Internal {
		t.Fatalf("the world's class_unavailable is %s", got.Name)
	}
	if got := errs.PublicOf(worldErr(kernel.ErrNotEnoughEnergy)); got != errs.PublicOf(kernel.ErrNotEnoughEnergy) ||
		got == transport.Internal {
		t.Fatalf("another world rule is %s", got.Name)
	}
}

// A trade id that isn't a UUID is the caller's malformed id, not an internal failure that logs on every message.
func TestABadTradeIDIsABadID(t *testing.T) {
	_, err := (&ws{}).trade(nil, world.TradeAct{}, "not-a-trade")
	if got := errorTable(t).PublicOf(err); got != transport.BadID {
		t.Fatalf("a bad trade id is %s", got.Name)
	}
}

package account

import (
	"errors"
	"finga/internal/model/kernel/failure"
	"testing"

	"finga/internal/model/kernel"
)

// The kinds of module failure the use cases act on.
const (
	none          = ""
	unavailable   = "unavailable"    // failure.ErrUnavailable: worth waiting for
	notSubscribed = "not subscribed" // failure.ErrNotSubscribed: the world doesn't hold the stream yet
)

// A kernel error reaches a client by the name its rule declares, with the kind the use cases act on.
func TestAKernelErrorReachesTheClientByNameWithItsKind(t *testing.T) {
	for _, tt := range []struct {
		err  error
		name string
		kind string
	}{
		{kernel.ErrInternal, "INTERNAL", none},
		{kernel.ErrBadID, "BAD_ID", none},
		{kernel.ErrUnauthenticated, "UNAUTHENTICATED", none},
		{kernel.ErrTradeBusy, "TRADE_BUSY", none},
		{kernel.ErrBadSkill, "INTERNAL", none}, // a rule the client never meets
		{kernel.ErrBusy, "RATE_LIMITED", unavailable},
		{kernel.ErrMapBusy, "UNAVAILABLE", unavailable},
		{kernel.ErrWorldStopped, "UNAVAILABLE", unavailable},
		{kernel.ErrNotSubscribed, "INTERNAL", notSubscribed},
	} {
		t.Run(tt.err.Error(), func(t *testing.T) {
			err := wrap(tt.err)
			if got := failure.PublicOf(err).Name; got != tt.name {
				t.Errorf("reaches the client as %s, want %s", got, tt.name)
			}
			kind := none
			switch {
			case errors.Is(err, failure.ErrNotSubscribed):
				kind = notSubscribed
			case errors.Is(err, failure.ErrUnavailable):
				kind = unavailable
			}
			if kind != tt.kind {
				t.Errorf("the use cases act on %q, want %q", kind, tt.kind)
			}
		})
	}
}

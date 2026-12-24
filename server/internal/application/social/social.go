// Package social is the social module: parties and chat; its types and kernel errors are the module's contract.
package social

import (
	"sync"

	"finga/internal/model/gamedata"
	model "finga/internal/model/social"
	"finga/pkg/hub"
	"finga/pkg/ratelimit"
)

// Module is the social module; every call to it goes through these methods.
type Module struct {
	store PartyStore
	push  Push
	// memberships carries each party change to the worlds that follow them.
	memberships *hub.Hub[MembershipEvent]
	lineMax     int                // characters a chat line holds, after cleaning
	limiter     *ratelimit.Buckets // chat lines by sender

	// mu orders each party change with its notifications, so members never hear an older state last; Memberships holds it too, so the list it reads sits between two changes.
	mu sync.Mutex
}

// New builds the module; parties live in memory, so a restart forgets them.
func New(data *gamedata.Data, store PartyStore, push Push) *Module {
	return &Module{
		store:       store,
		push:        push,
		memberships: hub.New[MembershipEvent](membershipsQueue),
		lineMax:     data.ChatLineMax(),
		limiter:     ratelimit.NewBuckets(model.LineRatePerSecond, model.LineBurst),
	}
}

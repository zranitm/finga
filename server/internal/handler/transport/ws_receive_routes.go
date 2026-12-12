package transport

import (
	"fmt"
	"math"
	"strings"

	"golang.org/x/time/rate"

	"finga/pkg/wsrouter"
)

// Step is one step of a message's chain: a middleware, or its end.
type Step = wsrouter.HandlerFunc[*Inbox]

// Context is a message on its way through its chain.
type Context = wsrouter.Context[*Inbox]

// Limit names the token bucket each connection keeps per group: the messages of a group share it. How fast it fills is
// configuration, ws.limits, by the group's name.
type Limit struct {
	group    string
	answered bool // a refusal is answered even to a message with no request ID, as RespondOnError answers a failure
}

// The limit groups, per connection; ws.limits in config.yaml holds each one's numbers and says why.
var (
	LimitInput     = Limit{group: "input"}
	LimitAttack    = Limit{group: "attack"}
	LimitSkill     = Limit{group: "skill"}
	LimitPortal    = Limit{group: "portal"}
	LimitTeleport  = Limit{group: "teleport"}
	LimitChannels  = Limit{group: "channels"}
	LimitBosses    = Limit{group: "bosses"}
	LimitPing      = Limit{group: "ping"}
	LimitChat      = Limit{group: "chat", answered: true}
	LimitInventory = Limit{group: "inventory"}
	LimitPotion    = Limit{group: "potion"}
	LimitParty     = Limit{group: "party"}
	LimitPoints    = Limit{group: "points"}
	LimitDialog    = Limit{group: "dialog"}
	LimitPvp       = Limit{group: "pvp"}
	LimitLoot      = Limit{group: "loot"}
)

// Rates is how fast a group's messages may come: PerSecond refilling up to Burst, or PerTick, the world's tick rate
// times it, for the group that follows the world's clock.
type Rates struct {
	PerSecond float64
	Burst     int
	PerTick   float64
}

// valid says whether the rates can make a bucket.
func (r Rates) valid() bool {
	if r.PerTick > 0 {
		return r.PerSecond == 0 && r.Burst == 0
	}
	return r.PerSecond > 0 && r.Burst >= 1
}

// assumedTickRate sizes a per-tick limit until a join reports the world's rate.
const assumedTickRate = 20

// at is the rate and burst of the bucket when the world ticks hz times a second.
func (r Rates) at(hz int) (rate.Limit, int) {
	if r.PerTick == 0 {
		return rate.Limit(r.PerSecond), r.Burst
	}
	if hz <= 0 {
		hz = assumedTickRate
	}
	n := r.PerTick * float64(hz)
	return rate.Limit(n), int(math.Ceil(n))
}

// spanPrefix starts the name of a command's span: ws.Hello.
const spanPrefix = "ws."

// sampled are the commands whose traces are kept: each answers after calls across modules; the rest only queue work.
var sampled = map[string]bool{
	"Hello":                true,
	"InventoryMove":        true,
	"InventoryDiscard":     true,
	"InventoryDiscardMany": true,
	"Equip":                true,
	"Enhance":              true,
	"Unequip":              true,
	"AddToWardrobe":        true,
	"SetLook":              true,
	"TakeLoot":             true,
	"UseItem":              true,
	"SpendPoints":          true,
	"ResetPoints":          true,
	"SpendSkillPoints":     true,
	"ChooseTrait":          true,
	"UseSkill":             true,
	"Teleport":             true,
	"SwitchChannel":        true,
	"Channels":             true,
	"Bosses":               true,
	"Promote":              true,
	"ChatSend":             true,
	"PartyInvite":          true,
	"PartyRespond":         true,
	"PartyLeave":           true,
	"PartyKick":            true,
	"PartyPromote":         true,
	"TradeInvite":          true,
	"TradeRespond":         true,
	"TradeOffer":           true,
	"TradeLock":            true,
	"TradeConfirm":         true,
	"TradeCancel":          true,
	"ShopOpen":             true,
	"ShopBuy":              true,
	"ShopSell":             true,
	"ShopBuyBack":          true,
	"MarketSearch":         true,
	"MarketMine":           true,
	"MarketList":           true,
	"MarketUnlist":         true,
	"MarketBuy":            true,
	"MarketCollect":        true,
	"Talk":                 true,
	"AcceptQuest":          true,
	"AbandonQuest":         true,
	"HandInQuest":          true,
	"PvpQueue":             true,
	"PvpLeaveQueue":        true,
	"PvpAnswer":            true,
	"PvpForfeit":           true,
}

// WSEntryPoint reports whether a root span of this name starts a trace that is kept.
func WSEntryPoint(span string) bool {
	command, ok := strings.CutPrefix(span, spanPrefix)
	return ok && sampled[command]
}

// Routes registers a module's client messages on a Receiver, each by Handle; a module's handler returns its own.
type Routes func(*Receiver)

// Handle routes the message type msgType to fn through chain; a second route for a type is recorded as an error, which NewReceiver returns.
func Handle[T any](h *Receiver, msgType string, fn func(*Context, T) (any, error), chain ...Step) {
	if h.names[msgType] {
		h.errs = append(h.errs, fmt.Errorf("transport: a second route for the message %s", msgType))
		return
	}
	h.names[msgType] = true
	wsrouter.Handle(h.router, msgType, fn, chain...)
}

// build makes the router: Hello first, then Ping, which the transport answers itself, then each module's routes.
func (h *Receiver) build(routes []Routes) {
	r := wsrouter.New(h.helloFirst)
	r.Recover(h.panicked)
	// Unrouted messages are refused in order, behind the commands queued before them.
	r.NoRoute(h.Queued, h.Joined, h.notImplemented)
	h.router = r
	Handle(h, "Ping", h.ping, h.limited(LimitPing))
	for _, add := range routes {
		add(h)
	}
}

// Command is a rate-limited command's chain; the limit runs on the read loop so a flood never fills the queue.
func (h *Receiver) Command(l Limit, rest ...Step) []Step {
	return append([]Step{h.limited(l), h.Queued, h.Traced, h.Joined, h.Within}, rest...)
}

// Action is a rate-limited action's chain: a command's, on the action goroutine.
func (h *Receiver) Action(l Limit, rest ...Step) []Step {
	return append([]Step{h.limited(l), h.acted, h.Traced, h.Joined, h.Within}, rest...)
}

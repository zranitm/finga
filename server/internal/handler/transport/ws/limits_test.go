package ws_test

import (
	"fmt"
	"maps"
	"testing"
	"testing/synctest"
	"time"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/handler/transport"
	"finga/internal/handler/transport/ws"
	"finga/pkg/wsconn"
)

// Input allows its burst of 30 at one instant, and 30 more a second later, at the 20 Hz the world ticks at. Under a fake clock nothing refills between the sends.
func TestALimitedCommandAllowsItsBurstThenRefills(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		fw := newFakeWorld()
		fw.tickRate = 20
		h := newHarnessOn(t, fw)
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		c.expect("Snapshot")
		inputs := func() {
			for seq := range uint32(40) {
				c.send(wsconn.Message{Seq: seq + 1, Data: &clientv1.Input{Right: true}})
			}
		}
		attacked := 0
		barrier := func() { // commands reach the world in order: once the Attack is in, every input before it was handled
			c.send(wsconn.Message{Data: &clientv1.Attack{}})
			attacked++
			waitFor(t, "the attack", h.world.attackList, attacked)
		}
		inputs()
		barrier()
		if got := h.world.inputCount(); got != 30 {
			t.Fatalf("%d of 40 inputs at one instant passed, want the burst of 30", got)
		}
		time.Sleep(time.Second)
		inputs()
		barrier()
		if got := h.world.inputCount(); got != 60 {
			t.Fatalf("%d passed after a second, want 30 more", got)
		}
	})
}

// A limit is a budget a group of messages shares, per connection: party commands 5, inventory and equipment 5, potions 5 of their own, skills 8, one a bar key, a portal 2, a teleport 2 of its own. A message over its budget with a request ID is answered rate_limited, at once, on the read loop.
func TestGroupedCommandsShareOneBudget(t *testing.T) {
	repeat := func(m wsconn.Message, n int) []wsconn.Message {
		out := make([]wsconn.Message, n)
		for i := range out {
			out[i] = m
		}
		return out
	}
	tests := []struct {
		name string
		msgs []wsconn.Message
		want int
	}{
		{"four party invites and four leaves at one instant", append(
			repeat(wsconn.Message{Type: "PartyInvite", Data: &clientv1.PartyInvite{}}, 4),
			repeat(wsconn.Message{Type: "PartyLeave", Data: &clientv1.PartyLeave{}}, 4)...,
		), 5},
		{"five moves and five discards at one instant", append(
			repeat(wsconn.Message{Type: "InventoryMove", Data: &clientv1.InventoryMove{}}, 5),
			repeat(wsconn.Message{Type: "InventoryDiscard", Data: &clientv1.InventoryDiscard{}}, 5)...,
		), 5},
		{"three equips, three unequips and a move at one instant", append(append(
			repeat(wsconn.Message{Type: "Equip", Data: &clientv1.Equip{}}, 3),
			repeat(wsconn.Message{Type: "Unequip", Data: &clientv1.Unequip{}}, 3)...),
			wsconn.Message{Type: "InventoryMove", Data: &clientv1.InventoryMove{}},
		), 5},
		{"eight potions and a move at one instant", append(
			repeat(wsconn.Message{Type: "UseItem", Data: &clientv1.UseItem{}}, 8),
			wsconn.Message{Type: "InventoryMove", Data: &clientv1.InventoryMove{}},
		), 6},
		{
			"ten skills at one instant: one for each of the bar's eight keys",
			repeat(wsconn.Message{Type: "UseSkill", Data: &clientv1.UseSkill{}}, 10),
			8,
		},
		{
			"five portals at one instant",
			repeat(wsconn.Message{Type: "EnterPortal", Data: &clientv1.EnterPortal{}}, 5),
			2,
		},
		{"five teleports and five portals at one instant", append(
			repeat(wsconn.Message{Type: "Teleport", Data: &clientv1.Teleport{}}, 5),
			repeat(wsconn.Message{Type: "EnterPortal", Data: &clientv1.EnterPortal{}}, 5)...,
		), 4},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				fw := newFakeWorld()
				fw.tickRate = 20
				h := newHarnessOn(t, fw)
				c := h.dial(t)
				c.hello(tokenAlice, aylaID)
				c.expect("Snapshot")
				for i, m := range tt.msgs {
					m.ReqID = fmt.Sprintf("r-%d", i)
					c.send(m)
				}
				c.send(
					wsconn.Message{ReqID: "ping", Data: &clientv1.Ping{}},
				) // the read loop answers a Ping after every refusal before it
				refused := 0
				for {
					m, _ := c.read()
					if m.Type == "Pong" {
						break
					}
					if r, ok := m.Data.(*clientv1.Response); ok && r.Code == int32(transport.RateLimited.Code) {
						refused++
					}
				}
				if got := len(tt.msgs) - refused; got != tt.want {
					t.Fatalf("%d of %d passed, want %d", got, len(tt.msgs), tt.want)
				}
			})
		})
	}
}

// A Ping has a small budget too: three at one instant, a second's refill after; the rest are answered rate_limited.
func TestAPingFloodIsRefusedBeyondItsBurst(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarnessOn(t, newFakeWorld())
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		c.expect("Snapshot")
		for i := range 6 {
			c.send(wsconn.Message{ReqID: fmt.Sprintf("p-%d", i), Data: &clientv1.Ping{}})
		}
		pongs, refused := 0, 0
		for pongs+refused < 6 {
			m, _ := c.read()
			if m.Type == "Pong" {
				pongs++
			}
			if r, ok := m.Data.(*clientv1.Response); ok && r.Code == int32(transport.RateLimited.Code) {
				refused++
			}
		}
		if pongs != 3 || refused != 3 {
			t.Fatalf("%d pongs and %d refusals of 6 pings at one instant, want 3 and 3", pongs, refused)
		}
	})
}

// A chat flood is refused at the transport past its burst of 6, answered by the request ID each line carries, before it is queued, traced or read by the social module; in normal use the module's own bucket answers first.
func TestAChatFloodIsRefusedBeforeTheModule(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		h := newHarnessOn(t, newFakeWorld())
		c := h.dial(t)
		c.hello(tokenAlice, aylaID)
		c.expect("Snapshot")
		const sent = 20
		for i := range sent {
			c.send(
				wsconn.Message{
					ReqID: fmt.Sprintf("chat-%d", i),
					Data:  &clientv1.ChatSend{Channel: clientv1.ChatChannel_CHAT_CHANNEL_MAP, Text: "flood"},
				},
			)
		}
		c.send(
			wsconn.Message{ReqID: "ping", Data: &clientv1.Ping{}},
		) // the read loop answers a Ping after every refusal before it
		refused := 0
		for {
			m, _ := c.read()
			if m.Type == "Pong" {
				break
			}
			if r, ok := m.Data.(*clientv1.Response); ok && r.Code == int32(transport.RateLimited.Code) {
				refused++
			}
		}
		if refused != sent-6 {
			t.Fatalf("%d of %d chat lines refused at the transport, want %d", refused, sent, sent-6)
		}
		if says := waitFor(t, "the lines that passed", h.world.sayList, 6); len(says) != 6 {
			t.Fatalf("%d lines reached the world, want 6", len(says))
		}
	})
}

// The numbers a limit group runs with are the configured ones: party commands with a burst of 2 pass two of five at one
// instant, and with a burst of 50 all five, where the shipped five would pass five.
func TestTheConfiguredRatesAreTheOnesApplied(t *testing.T) {
	for _, tt := range []struct {
		burst int
		want  int
	}{{2, 2}, {50, 5}} {
		t.Run(fmt.Sprintf("a burst of %d", tt.burst), func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				h := newHarnessOn(t, newFakeWorld(), func(d *deps) {
					limits := maps.Clone(d.Limits)
					limits["party"] = ws.Rates{PerSecond: 1, Burst: tt.burst}
					d.Limits = limits
				})
				c := h.dial(t)
				c.hello(tokenAlice, aylaID)
				c.expect("Snapshot")
				for i := range 5 {
					c.send(
						wsconn.Message{ReqID: fmt.Sprintf("r-%d", i), Type: "PartyLeave", Data: &clientv1.PartyLeave{}},
					)
				}
				c.send(wsconn.Message{ReqID: "ping", Data: &clientv1.Ping{}})
				refused := 0
				for {
					m, _ := c.read()
					if m.Type == "Pong" {
						break
					}
					if r, ok := m.Data.(*clientv1.Response); ok && r.Code == int32(transport.RateLimited.Code) {
						refused++
					}
				}
				if got := 5 - refused; got != tt.want {
					t.Fatalf("%d of 5 passed, want %d", got, tt.want)
				}
			})
		})
	}
}

package hub_test

import (
	"sync"
	"testing"

	"finga/pkg/hub"
)

func TestSendReachesOnlyItsSubscriber(t *testing.T) {
	h := hub.New[string](4)
	a, b := h.Subscribe("a"), h.Subscribe("b")
	if !a.Send("for a") {
		t.Fatal("send refused")
	}
	if got := <-a.C(); got != "for a" {
		t.Fatalf("a got %q", got)
	}
	select {
	case got := <-b.C():
		t.Fatalf("b got %q", got)
	default:
	}
}

func TestAClosedSubscriptionLeavesTheHub(t *testing.T) {
	h := hub.New[int](4)
	if h.Len() != 0 {
		t.Fatal("a subscription nobody made")
	}
	a := h.Subscribe("a")
	if h.Len() != 1 {
		t.Fatal("the hub does not hold the subscription")
	}
	a.Close()
	if h.Len() != 0 {
		t.Fatal("a closed subscription is still held")
	}
}

func TestBroadcastReachesEveryone(t *testing.T) {
	h := hub.New[int](4)
	subs := []*hub.Sub[int]{h.Subscribe("a"), h.Subscribe("b"), h.Subscribe("c")}
	h.Broadcast(7)
	for i, s := range subs {
		if got := <-s.C(); got != 7 {
			t.Fatalf("subscriber %d got %d", i, got)
		}
	}
}

func TestAFullQueueClosesThatSubscription(t *testing.T) {
	h := hub.New[int](2)
	slow, fast := h.Subscribe("slow"), h.Subscribe("fast")
	for i := range 2 {
		if !slow.Send(i) {
			t.Fatalf("send %d refused", i)
		}
	}
	if slow.Send(2) {
		t.Fatal("a third send fitted a queue of two")
	}
	select {
	case <-slow.Done():
	default:
		t.Fatal("the overflowing subscription is still open")
	}
	if slow.Send(3) {
		t.Fatal("a closed subscription accepted a send")
	}
	if h.Len() != 1 {
		t.Fatalf("the hub holds %d subscriptions, want only the open one", h.Len())
	}
	h.Broadcast(9) // the closed one is skipped, the open one still served
	if got := <-fast.C(); got != 9 {
		t.Fatalf("fast got %d", got)
	}
}

func TestBroadcastClosesAFullSubscription(t *testing.T) {
	h := hub.New[int](1)
	s := h.Subscribe("a")
	h.Broadcast(1)
	h.Broadcast(2)
	select {
	case <-s.Done():
	default:
		t.Fatal("still open after overflowing")
	}
}

func TestSubscribingAgainReplacesTheOld(t *testing.T) {
	h := hub.New[int](4)
	old := h.Subscribe("gw")
	fresh := h.Subscribe("gw")
	select {
	case <-old.Done():
	default:
		t.Fatal("the old subscription is still open")
	}
	if old.Send(1) {
		t.Fatal("the old subscription accepted a send")
	}
	if h.Len() != 1 {
		t.Fatalf("the hub holds %d subscriptions, want the new one alone", h.Len())
	}
	old.Close() // closing the replaced one leaves the new one alone
	if h.Len() != 1 {
		t.Fatal("closing the old subscription removed the new one")
	}
	h.Broadcast(2)
	if got := <-fresh.C(); got != 2 {
		t.Fatalf("the new subscription got %d after the old one closed", got)
	}
}

func TestCloseIsIdempotentAndSafeUnderSends(t *testing.T) {
	h := hub.New[int](8)
	s := h.Subscribe("a")
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for i := range 100 {
				s.Send(i)
				h.Broadcast(i)
			}
		})
	}
	s.Close()
	s.Close()
	wg.Wait()
	select {
	case <-s.Done():
	default:
		t.Fatal("not closed")
	}
}

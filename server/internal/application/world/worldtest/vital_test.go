package worldtest

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func waits(ctx context.Context) error { <-ctx.Done(); return nil }

// A vital loop that ends before the context does, even with nil, is an error that stops the others.
func TestAVitalLoopThatEndsEarlyStopsTheRest(t *testing.T) {
	stopped := make(chan struct{})
	err := runVital(
		t.Context(),
		loop{"holder", func(ctx context.Context) error { <-ctx.Done(); close(stopped); return nil }},
		loop{"quitter", func(context.Context) error { return nil }},
	)
	if err == nil || !strings.Contains(err.Error(), "quitter: stopped before shutdown") {
		t.Fatalf("got %v, want the quitter's early end", err)
	}
	<-stopped
}

// A panic in a vital loop is caught and returned.
func TestAVitalLoopsPanicIsReturned(t *testing.T) {
	err := runVital(t.Context(), loop{"holder", waits}, loop{"bad", func(context.Context) error { panic("bad state") }})
	if err == nil || !strings.Contains(err.Error(), "bad state") {
		t.Fatalf("got %v, want the panic", err)
	}
}

// Loops that run until the context ends stop clean with it, and an error they return then is theirs.
func TestVitalLoopsStopCleanWithTheContext(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan error, 1)
	go func() { done <- runVital(ctx, loop{"a", waits}, loop{"b", waits}) }()
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("got %v", err)
	}
	boom := errors.New("boom")
	ctx, cancel = context.WithCancel(t.Context())
	cancel()
	if err := runVital(ctx, loop{"c", func(context.Context) error { return boom }}); !errors.Is(err, boom) {
		t.Fatalf("got %v, want boom", err)
	}
}

package online_test

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
	"slices"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"go.opentelemetry.io/otel/trace/noop"

	"finga/internal/application/online"
	"finga/internal/application/pvp"
	appworld "finga/internal/application/world"
	"finga/internal/model/kernel"
	"finga/pkg/panics"
)

// missing is the pvp module answering a Welcome's missed matches with missed, or failing with err, or hanging till its ctx ends, and keeping what it's told.
type missing struct {
	noPvp
	missed pvp.Missed
	err    error
	hang   bool
	mu     sync.Mutex
	told   [][]kernel.MatchID
}

func (m *missing) Missed(ctx context.Context, _ kernel.CharacterID) (pvp.Missed, error) {
	if m.hang {
		<-ctx.Done()
		return pvp.Missed{}, ctx.Err()
	}
	return m.missed, m.err
}

func (m *missing) Told(_ context.Context, _ kernel.CharacterID, matches []kernel.MatchID) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.told = append(m.told, matches)
	return nil
}

func (m *missing) heard() [][]kernel.MatchID {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.told)
}

// A Welcome tells the matches that ended while the player was away, and marks them told only once it's written, every one it lists or counts, so a Welcome that never goes out leaves them for the next; with none, or a pvp module that can't say or hangs, it marks nothing, and the login goes on within 2 s.
func TestAWelcomeTellsTheMatchesMissedWhileAwayOnceWritten(t *testing.T) {
	shown, older1, older2 := kernel.NewMatchID(), kernel.NewMatchID(), kernel.NewMatchID()
	missed := pvp.Missed{Matches: []pvp.MissedMatch{{Match: shown}}, Older: []kernel.MatchID{older1, older2}}
	for _, tt := range []struct {
		name string
		pvp  *missing
		want *pvp.Missed
		told []kernel.MatchID
	}{
		{"missed", &missing{missed: missed}, &missed, []kernel.MatchID{shown, older1, older2}},
		{"none", &missing{}, &pvp.Missed{}, nil},
		{"unreadable", &missing{missed: missed, err: errors.New("the store is down")}, nil, nil},
		{"hung", &missing{missed: missed, hang: true}, nil, nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				log := slog.New(slog.DiscardHandler)
				r := online.NewConnections(
					filled(
						online.ConnectionsDeps{
							World:  world{},
							Pvp:    tt.pvp,
							Logger: log,
							Panics: panics.NewRecorder(log, nil),
							Traces: noop.NewTracerProvider(),
						},
					),
					online.ConnectionsOptions{JoinTimeout: time.Second},
				)
				start := time.Now()
				w, err := r.Welcome(t.Context(), kernel.NewCharacterID(), appworld.View{MapID: "town"})
				if err != nil {
					t.Fatalf("Welcome failed: %v", err)
				}
				if took := time.Since(start); took > 2*time.Second {
					t.Fatalf("Welcome took %v; want 2 s at most", took)
				}
				if w.MapID != "town" || !reflect.DeepEqual(w.Pvp, tt.want) {
					t.Fatalf("Welcome on %q missed %+v; want %+v", w.MapID, w.Pvp, tt.want)
				}
				synctest.Wait()
				if got := tt.pvp.heard(); len(got) != 0 {
					t.Fatalf("told %v before the Welcome was written; want nothing", got)
				}
				if tt.told == nil {
					if w.Written != nil {
						t.Fatal("a Welcome with nothing to mark has a Written")
					}
					return
				}
				w.Written()
				synctest.Wait()
				if got := tt.pvp.heard(); len(got) != 1 || !slices.Equal(got[0], tt.told) {
					t.Fatalf("told %v once written; want %v", got, tt.told)
				}
			})
		})
	}
}

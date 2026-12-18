package pvp

import (
	"reflect"
	"testing"
	"time"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/item"
	"finga/internal/application/pvp"
	"finga/internal/model/kernel"
	"finga/pkg/copytest"

	"google.golang.org/protobuf/proto"
)

// A queue's push reaches the client with every field the wire has for it, as the client's own message.
func TestQueuedKeepsItsFields(t *testing.T) {
	if got := (copytest.Match{Renames: map[string]string{"Since": "SinceMs"}}).Diff[pvp.Queued, *clientv1.PvpQueued](
		queued,
	); len(got) > 0 {
		t.Errorf("Queued: %v", got)
	}
	if _, ok := New().Queued(pvp.Queued{}).(*clientv1.PvpQueued); !ok {
		t.Errorf("Queued sent %T", New().Queued(pvp.Queued{}))
	}
}

// A queue's push is the client's message, the wait in milliseconds and the members by their IDs.
func TestQueuedIsTheMessageTheClientReads(t *testing.T) {
	p1, p2 := kernel.NewCharacterID(), kernel.NewCharacterID()
	for _, c := range []struct {
		in   pvp.Queued
		want *clientv1.PvpQueued
	}{
		{
			pvp.Queued{Mode: "team", Since: 2 * time.Second, Members: []kernel.CharacterID{p1, p2}},
			&clientv1.PvpQueued{Mode: "team", SinceMs: 2000, Members: []string{p1.String(), p2.String()}},
		},
		{
			pvp.Queued{Mode: "duel", Since: 20 * time.Second, Members: []kernel.CharacterID{p1}, WaitingRoom: true},
			&clientv1.PvpQueued{Mode: "duel", SinceMs: 20000, Members: []string{p1.String()}, WaitingRoom: true},
		},
	} {
		if m, ok := New().Queued(c.in).(proto.Message); !ok || !proto.Equal(m, c.want) {
			t.Errorf("%+v sent %v, want %v", c.in, m, c.want)
		}
	}
}

// A queue's push, an offer, its falling through and an unqueue reach the client with every field the wire has for them.
func TestEachQueuePushKeepsItsFields(t *testing.T) {
	const reason = "the enum's own map: TestEachPvpEnumKeepsItsName"
	reasoned := copytest.Match{Skip: map[string]string{"Reason": reason}, Computed: map[string]string{"Reason": reason}}
	if got := reasoned.Diff[pvp.Unqueued, *clientv1.PvpUnqueued](
		unqueued,
	); len(
		got,
	) > 0 {
		t.Errorf("Unqueued: %v", got)
	}
	if got := (copytest.Match{Renames: map[string]string{"Until": "UntilMs"}}).Diff[pvp.Offered, *clientv1.PvpOffer](
		offered,
	); len(
		got,
	) > 0 {
		t.Errorf("Offered: %v", got)
	}
	if got := reasoned.Diff[pvp.OfferGone, *clientv1.PvpOfferGone](
		offerGone,
	); len(
		got,
	) > 0 {
		t.Errorf("OfferGone: %v", got)
	}
}

// A match's end reaches the client with the fields it has: a battle's score or a round match's wins, and a rated mode's rating.
func TestAMatchEndKeepsItsFields(t *testing.T) {
	const kind = "a battle's score, or a round match's wins: TestAMatchEndNamesAScoreOrWinsByItsKind"
	m := copytest.Match{
		Skip: map[string]string{
			"Outcome": "the enum's own map: TestEachPvpEnumKeepsItsName",
			"Battle":  kind,
			"Score":   kind,
			"Wins":    kind,
			"Match":   "the match is the delivery's, to mark told",
			"Away":    "the delivery's, to mark told",
		},
		Computed: map[string]string{"Result": "the outcome's own map", "Score": kind, "Wins": kind},
		Renames:  map[string]string{"Outcome": "Result"},
	}
	if got := m.Diff[pvp.Ended, *clientv1.MatchEnded](matchEnded); len(got) > 0 {
		t.Error(got)
	}
}

// A battle counts a score, any other match its rounds' wins.
func TestAMatchEndNamesAScoreOrWinsByItsKind(t *testing.T) {
	e := pvp.Ended{Wins: [2]int{2, 1}, Score: [2]int{30, 28}}
	if got := matchEnded(e); len(got.Wins) != 2 || got.Wins[0] != 2 || got.Score != nil {
		t.Fatalf("a round match went out as %+v", got)
	}
	e.Battle = true
	if got := matchEnded(e); len(got.Score) != 2 || got.Score[0] != 30 || got.Wins != nil {
		t.Fatalf("a battle went out as %+v", got)
	}
}

// A queue's reasons, an offer's, and a match's outcomes reach the client as their own; one the wire doesn't know reads as unspecified.
func TestEachPvpEnumKeepsItsName(t *testing.T) {
	for reason := range unqueueReasons {
		if got := unqueued(pvp.Unqueued{Reason: reason}).Reason; got == 0 && reason != pvp.UnqueueLeft {
			t.Errorf("unqueue reason %d went out unspecified", reason)
		}
	}
	if got := unqueued(pvp.Unqueued{Reason: pvp.UnqueueReason(9)}).Reason; got != 0 {
		t.Errorf("an unknown reason went out as %v", got)
	}
	if offerGone(
		pvp.OfferGone{Reason: pvp.GoneLapsed},
	).Reason == offerGone(
		pvp.OfferGone{Reason: pvp.GoneDeclined},
	).Reason {
		t.Error("an offer's two reasons went out alike")
	}
	if matchEnded(pvp.Ended{Outcome: pvp.Win}).Result == matchEnded(pvp.Ended{Outcome: pvp.Loss}).Result {
		t.Error("a win and a loss went out alike")
	}
}

// The pieces a match gives are told by rank or feat, the item module's names for what gave a piece, which this handler may not import: the test holds them to its.
func TestThePieceCausesAreTheItemModulesNames(t *testing.T) {
	got := piecesAdded(
		pvp.PiecesAdded{
			Pieces: []pvp.RankPiece{{Piece: "helm_silver"}},
			Feats:  []pvp.FeatPiece{{Piece: "victors_horns"}},
		},
	)
	if len(got.Pieces) != 2 || got.Pieces[0].Cause != item.PieceFromRank || got.Pieces[1].Cause != item.PieceFromFeat ||
		got.Pieces[0].Id != "helm_silver" ||
		got.Pieces[1].Id != "victors_horns" {
		t.Fatalf("pieces %+v, the item module's causes %q and %q", got.Pieces, item.PieceFromRank, item.PieceFromFeat)
	}
}

// The missed matches of a Welcome keep their mode, result, whether the player left, and when they ended.
func TestAMissedMatchKeepsItsFields(t *testing.T) {
	m := copytest.Match{
		Skip: map[string]string{
			"Match":   "the match is marked told, not shown",
			"Outcome": "the outcome's own map: TestEachPvpEnumKeepsItsName",
			"Ended":   "a time, in milliseconds: below",
		},
		Computed: map[string]string{
			"Result":  "the outcome's own map: TestEachPvpEnumKeepsItsName",
			"EndedAt": "a time, in milliseconds: below",
		},
	}
	at := time.UnixMilli(1_764_000_000_000)
	if got := missedMatches([]pvp.MissedMatch{{Ended: at}})[0].EndedAt; got != at.UnixMilli() {
		t.Errorf("a match ended at %v went out at %d", at, got)
	}
	if got := m.Diff(missedMatches); len(got) > 0 {
		t.Error(got)
	}
}

// Every method of the Push makes a message a connection can send: the client's own, which a push the outbox could not send would never be. A zero input is enough to find one that returns anything else.
func TestEveryMethodOfThePushMakesAMessage(t *testing.T) {
	push := New()
	value := reflect.ValueOf(push)
	seen := 0
	for m := range reflect.TypeOf(push).Methods() {
		seen++
		args := make([]reflect.Value, 0, m.Type.NumIn()-1)
		for k := 1; k < m.Type.NumIn(); k++ {
			args = append(args, reflect.New(m.Type.In(k)).Elem())
		}

		got := func() (out any) {
			defer func() {
				if r := recover(); r != nil {
					t.Errorf("%s panicked on a zero input: %v", m.Name, r)
				}
			}()
			return value.MethodByName(m.Name).Call(args)[0].Interface()
		}()
		if _, ok := got.(proto.Message); !ok {

			t.Errorf("%s made a %T, which no connection can send", m.Name, got)
		}
	}
	if seen == 0 {
		t.Fatal("found no method of the Push: is the walk broken?")
	}
}

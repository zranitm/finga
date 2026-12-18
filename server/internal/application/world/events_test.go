package world

import (
	"context"
	"errors"
	"log/slog"
	"reflect"
	"testing"

	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/otel/trace/noop"

	"finga/internal/application/world/instance"
	"finga/internal/model/kernel"
	model "finga/internal/model/world"
	"finga/pkg/copytest"
	"finga/pkg/facade"
	"finga/pkg/hub"
	"finga/pkg/panics"
)

// A frame reaches the server's stream as the facade's own, with every field the wire reads.
func TestAFrameKeepsItsFields(t *testing.T) {
	type sent struct {
		Frame model.Frame
		To    []model.Recipient
	}
	m := copytest.Match{Renames: map[string]string{"Frame": "", "To": "Recipients"}, Skip: map[string]string{
		"Frame.Tick":             "SendFrame puts it on the delivery",
		"Frame.Parts.Steps.ID":   "the map's own, to find the baseline a step is against; the wire names it by slot",
		"Frame.Parts.Steps.X":    "the map's own, as ID",
		"Frame.Parts.Steps.Z":    "the map's own, as ID",
		"Frame.Parts.MobSteps.X": "the map's own, as ID",
		"Frame.Parts.MobSteps.Z": "the map's own, as ID",
	}}
	for _, problem := range m.Diff(func(s sent) Frame { return frameOf(&s.Frame, s.To) }) {
		t.Error(problem)
	}
}

// A join answers with the character's every field as the map joined it, and the maps' tick rate.
func TestAJoinsViewKeepsItsFields(t *testing.T) {
	m := copytest.Match{
		Computed: map[string]string{"TickRateHz": "the module's tick rate, which every join in module_test checks"},
		Renames:  map[string]string{"Waypoints.key": "Waypoints"},
		Skip:     map[string]string{"Waypoints.value": "the client needs which waypoints were found, not when"},
	}
	for _, problem := range m.Diff(viewOf) {
		t.Error(problem)
	}
}

// A frame waits on the stream while the map's tick goes on, so it shares none of the lists the map may go on changing.
func TestAFrameSharesNothingTheMapChanges(t *testing.T) {
	removed := &model.Frame{
		Parts: []model.Part{{Removed: []kernel.CharacterID{kernel.NewCharacterID()}, RemovedMobs: []uint64{1}}},
	}
	pouch := model.PouchView{ID: 4, Items: []model.PouchItem{{ID: 1, Template: "slime_gel", Quantity: 2}}}
	unseen := &model.Unseen{Players: []kernel.CharacterID{kernel.NewCharacterID()}, Mobs: []uint64{4}}
	to := []model.Recipient{
		{Parts: []int{0}, Unseen: unseen, Pouches: model.Pouches{Changed: []model.PouchView{pouch}, Gone: []uint64{2}}},
	}
	frame := frameOf(removed, to)
	part := removed.Parts[0]
	part.Removed[0], part.RemovedMobs[0] = kernel.CharacterID{}, 9
	to[0].Parts[0], unseen.Players[0], unseen.Mobs[0] = 9, kernel.CharacterID{}, 9
	to[0].Pouches.Gone[0], pouch.Items[0].Quantity = 9, 9
	got, r := frame.Parts[0], frame.Recipients[0]
	if got.Removed[0].IsZero() || got.RemovedMobs[0] != 1 {
		t.Fatalf("the frame changed with the map: %+v", frame)
	}
	if r.Parts[0] != 0 || r.Unseen.Players[0].IsZero() || r.Unseen.Mobs[0] != 4 || r.Pouches.Gone[0] != 2 ||
		r.Pouches.Changed[0].Items[0].Quantity != 2 {
		t.Fatalf("the recipient changed with the map: %+v", r)
	}
}

// Every player joined through a node shares its stream, and a frame goes on it once, with each recipient's own ack and no player of its own.
func TestAFrameGoesToItsNodeOnce(t *testing.T) {
	sub := hub.New[Delivery](8).Subscribe("gw")
	a, b := sink{
		sub:       sub,
		character: kernel.NewCharacterID(),
		conn:      "c-a",
	}, sink{
		sub:       sub,
		character: kernel.NewCharacterID(),
		conn:      "c-b",
	}
	if a.Stream() != b.Stream() {
		t.Fatal("two players on one node have two streams")
	}
	if other := (sink{sub: hub.New[Delivery](8).Subscribe("gw-2")}); other.Stream() == a.Stream() {
		t.Fatal("two nodes share a stream")
	}
	energy := 6
	to := []model.Recipient{
		{Character: a.character, Connection: "c-a", Parts: []int{0}, AckSeq: 8, Energy: &energy},
		{Character: b.character, Connection: "c-b", Parts: []int{0}},
	}
	if !a.Stream().SendFrame(&model.Frame{Tick: 3, Parts: []model.Part{{RemovedMobs: []uint64{6}}}}, to) {
		t.Fatal("the stream refused the frame")
	}
	if n := len(sub.C()); n != 1 {
		t.Fatalf("%d deliveries on the stream, want 1", n)
	}
	d := <-sub.C()
	want := Delivery{
		Tick: 3,
		Event: Frame{
			Parts: []Part{{RemovedMobs: []uint64{6}}},
			Recipients: []Recipient{
				{Character: a.character, Connection: "c-a", Parts: []int{0}, AckSeq: 8, Energy: &energy},
				{Character: b.character, Connection: "c-b", Parts: []int{0}},
			},
		},
	}
	if !reflect.DeepEqual(d, want) {
		t.Fatalf("got %+v, want %+v", d, want)
	}
}

// A player's event names the player and the connection it joined by.
func TestAPlayersEventNamesItsConnection(t *testing.T) {
	sub := hub.New[Delivery](1).Subscribe("gw")
	s := sink{sub: sub, character: kernel.NewCharacterID(), conn: "c-a"}
	if !s.Send(4, model.Chat{Sender: s.character, SenderName: "Ayla", Text: "hi"}) {
		t.Fatal("the stream refused the line")
	}
	want := Delivery{
		Character: s.character,
		Conn:      "c-a",
		Tick:      4,
		Event:     model.Chat{Sender: s.character, SenderName: "Ayla", Text: "hi"},
	}
	if got := <-sub.C(); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

// A message that takes the player to a map goes out as itself, with the map the delivery names.
func TestAMapChangeNamesItsMap(t *testing.T) {
	sub := hub.New[Delivery](1).Subscribe("gw")
	s := sink{sub: sub, character: kernel.NewCharacterID(), conn: "c-a"}
	if !s.Send(4, instance.Entering{MapID: "forest", Msg: "the message"}) {
		t.Fatal("the stream refused the change")
	}
	want := Delivery{Character: s.character, Conn: "c-a", Tick: 4, MapID: "forest", Event: "the message"}
	if got := <-sub.C(); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

// A message that opens a join goes out as itself, marked as the one that starts the ticks.
func TestAJoinsFirstMessageStartsTheTicks(t *testing.T) {
	sub := hub.New[Delivery](1).Subscribe("gw")
	s := sink{sub: sub, character: kernel.NewCharacterID(), conn: "c-a"}
	if !s.Send(4, instance.Starting{Msg: "the message"}) {
		t.Fatal("the stream refused the snapshot")
	}
	want := Delivery{Character: s.character, Conn: "c-a", Tick: 4, Starts: true, Event: "the message"}
	if got := <-sub.C(); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

// A node whose stream is full refuses the frame, which drops its players.
func TestAFullStreamRefusesTheFrame(t *testing.T) {
	s := sink{sub: hub.New[Delivery](1).Subscribe("gw")}
	if !s.Send(0, model.Detached{}) {
		t.Fatal("the first delivery was refused")
	}
	if s.Stream().SendFrame(&model.Frame{}, []model.Recipient{{Character: kernel.NewCharacterID()}}) {
		t.Fatal("a full stream took the frame")
	}
}

// joins records the sink each join hands the maps.
type joins struct {
	service
	sink instance.Sink
}

func (j *joins) Join(
	_ context.Context,
	_ kernel.AccountID,
	id kernel.CharacterID,
	_ string,
	s instance.Sink,
) (model.View, error) {
	j.sink = s
	return model.View{ID: id, Quests: model.Quests{"a": {Status: model.QuestActive, Progress: []int{1}}}}, nil
}

// A join goes through its node's stream, which must be open: its events then go on that stream, for its connection.
func TestAJoinNeedsItsNodesStream(t *testing.T) {
	calls, err := facade.New(
		facade.Options{
			Rules:    facade.Rules{Internal: kernel.ErrInternal},
			Module:   "world",
			Traces:   noop.NewTracerProvider(),
			Registry: prometheus.NewRegistry(),
			Panics:   panics.NewRecorder(slog.New(slog.DiscardHandler), nil),
		},
	)
	if err != nil {
		t.Fatal(err)
	}
	j := &joins{}
	m := Over(calls, j, 20)
	p := Presence{Character: kernel.NewCharacterID(), Conn: "c-a"}
	if _, err := m.Join(
		t.Context(),
		"gw",
		kernel.NewAccountID(),
		p,
	); !errors.Is(err, kernel.ErrNotSubscribed) ||
		j.sink != nil {
		t.Fatalf("a join with no stream: %v, the maps reached: %v", err, j.sink != nil)
	}
	sub := m.Subscribe("gw")
	v, err := m.Join(t.Context(), "gw", kernel.NewAccountID(), p)
	if err != nil {
		t.Fatal(err)
	}
	if got := j.sink.(sink); got.sub != sub || got.character != p.Character || got.conn != p.Conn {
		t.Fatalf("the maps got sink %+v", got)
	}
	if v.ID != p.Character || v.Quests["a"].Status != QuestActive || v.Quests["a"].Progress[0] != 1 {
		t.Fatalf("view %+v", v)
	}
}

// A mob's pose goes out with it on each frame, so a player sees a downed mob.
func TestAMobViewCarriesItsPose(t *testing.T) {
	for pose, want := range map[model.MobPose]MobPose{model.Standing: Standing, model.Flinching: Flinching, model.Down: Down, model.Rising: Rising} {
		mobs := []model.MobView{{ID: 4, Pose: pose}}
		if got := frameOf(&model.Frame{Parts: []model.Part{{Mobs: mobs}}}, nil).Parts[0].Mobs; len(got) != 1 ||
			got[0].Pose != want {
			t.Errorf("pose %d went out on a frame as %+v, want %d", pose, got, want)
		}
	}
}

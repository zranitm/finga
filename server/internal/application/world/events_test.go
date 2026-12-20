package world

import (
	"context"
	"reflect"
	"testing"

	"finga/internal/application/world/instance"
	"finga/internal/model/kernel"
	model "finga/internal/model/world"
	"finga/pkg/copytest"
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
	for _, problem := range m.Diff(func(s sent) Frame { return *frameOf(&s.Frame, s.To) }) {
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

// told is a push the module made, and where.
type told struct {
	To kernel.Address
	D  Delivery
}

// heardPush is the module's push port: it keeps every push in order, and refuses those to the connections it was told the server does not hold.
type heardPush struct {
	got     []told
	notHeld map[string]bool
}

func (h *heardPush) Push(to kernel.Address, d Delivery) bool {
	h.got = append(h.got, told{to, d})
	conn, _ := to.Connection()
	return !h.notHeld[conn]
}

// A frame is pushed to each recipient's connection, the one copy of it shared by all, with the recipient's own ack and no player of its own; the characters whose connection the server does not hold are the ones refused.
func TestAFrameIsPushedToEachRecipientsConnection(t *testing.T) {
	h := &heardPush{notHeld: map[string]bool{"c-b": true}}
	a, b := sink{push: h, character: kernel.NewCharacterID(), conn: "c-a"},
		sink{push: h, character: kernel.NewCharacterID(), conn: "c-b"}
	if a.Stream() != b.Stream() {
		t.Fatal("two players have two streams")
	}
	energy := 6
	to := []model.Recipient{
		{Character: a.character, Connection: "c-a", Parts: []int{0}, AckSeq: 8, Energy: &energy},
		{Character: b.character, Connection: "c-b", Parts: []int{0}},
	}
	refused := a.Stream().SendFrame(&model.Frame{Tick: 3, Parts: []model.Part{{RemovedMobs: []uint64{6}}}}, to)
	if !reflect.DeepEqual(refused, []kernel.CharacterID{b.character}) {
		t.Fatalf("refused %v, want Bruno, whose connection the server does not hold", refused)
	}
	if len(h.got) != 2 || h.got[0].To != kernel.ToConnection("c-a") || h.got[1].To != kernel.ToConnection("c-b") {
		t.Fatalf("pushed %+v, want one push to each recipient's connection", h.got)
	}
	f0, f1 := h.got[0].D.Event.(Framed), h.got[1].D.Event.(Framed)
	if f0.Frame != f1.Frame || h.got[0].D.Tick != 3 {
		t.Fatalf("the recipients' frames are not one copy at tick 3: %+v", h.got)
	}
	wantA := Recipient{Character: a.character, Connection: "c-a", Parts: []int{0}, AckSeq: 8, Energy: &energy}
	if !reflect.DeepEqual(f0.To, wantA) || !reflect.DeepEqual(f0.Frame.Parts, []Part{{RemovedMobs: []uint64{6}}}) ||
		len(f0.Frame.Recipients) != 2 {
		t.Fatalf("Ayla's push is %+v, want her own recipient of the frame", f0)
	}
}

// A player's event names the player and the connection it joined by, and goes to that connection.
func TestAPlayersEventNamesItsConnection(t *testing.T) {
	h := &heardPush{}
	s := sink{push: h, character: kernel.NewCharacterID(), conn: "c-a"}
	if !s.Send(4, model.Chat{Sender: s.character, SenderName: "Ayla", Text: "hi"}) {
		t.Fatal("the push was refused")
	}
	want := []told{{kernel.ToConnection("c-a"), Delivery{
		Character: s.character,
		Conn:      "c-a",
		Tick:      4,
		Event:     model.Chat{Sender: s.character, SenderName: "Ayla", Text: "hi"},
	}}}
	if !reflect.DeepEqual(h.got, want) {
		t.Fatalf("got %+v, want %+v", h.got, want)
	}
}

// A message that takes the player to a map goes out as itself, with the map the delivery names.
func TestAMapChangeNamesItsMap(t *testing.T) {
	h := &heardPush{}
	s := sink{push: h, character: kernel.NewCharacterID(), conn: "c-a"}
	if !s.Send(4, instance.Entering{MapID: "forest", Msg: "the message"}) {
		t.Fatal("the push was refused")
	}
	want := Delivery{Character: s.character, Conn: "c-a", Tick: 4, MapID: "forest", Event: "the message"}
	if len(h.got) != 1 || !reflect.DeepEqual(h.got[0].D, want) {
		t.Fatalf("got %+v, want %+v", h.got, want)
	}
}

// A message that opens a join goes out as itself, marked as the one that starts the ticks.
func TestAJoinsFirstMessageStartsTheTicks(t *testing.T) {
	h := &heardPush{}
	s := sink{push: h, character: kernel.NewCharacterID(), conn: "c-a"}
	if !s.Send(4, instance.Starting{Msg: "the message"}) {
		t.Fatal("the push was refused")
	}
	want := Delivery{Character: s.character, Conn: "c-a", Tick: 4, Starts: true, Event: "the message"}
	if len(h.got) != 1 || !reflect.DeepEqual(h.got[0].D, want) {
		t.Fatalf("got %+v, want %+v", h.got, want)
	}
}

// A push to a connection the server does not hold is refused, which drops the player.
func TestAPushToAConnectionTheServerLacksDropsThePlayer(t *testing.T) {
	h := &heardPush{notHeld: map[string]bool{"c-a": true}}
	s := sink{push: h, character: kernel.NewCharacterID(), conn: "c-a"}
	if s.Send(0, model.Chat{}) {
		t.Fatal("a push to a connection the server lacks was taken")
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

// A join hands the maps a sink for its connection, over the module's push, and answers with the character's view and the module's tick rate.
func TestAJoinHandsTheMapsASinkForItsConnection(t *testing.T) {
	j := &joins{}
	h := &heardPush{}
	m := Over(j, 20, h)
	p := Presence{Character: kernel.NewCharacterID(), Conn: "c-a"}
	v, err := m.Join(t.Context(), kernel.NewAccountID(), p)
	if err != nil {
		t.Fatal(err)
	}
	if got := j.sink.(sink); got.push != Push(h) || got.character != p.Character || got.conn != p.Conn {
		t.Fatalf("the maps got sink %+v", got)
	}
	if v.ID != p.Character || v.Quests["a"].Status != QuestActive || v.Quests["a"].Progress[0] != 1 ||
		v.TickRateHz != 20 {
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

package push

import (
	"fmt"
	"testing"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/world"
	"finga/internal/model/kernel"
	"finga/internal/model/sim"
	"finga/pkg/wsconn"
)

// encode is what a connection's writer does with a message it was sent.
func encode(b *testing.B, codec *wsconn.ProtoCodec, tick uint64, msg any) {
	b.Helper()
	if _, err := codec.Encode(wsconn.Message{Type: "Delta", Tick: tick, Data: msg}); err != nil {
		b.Fatal(err)
	}
}

func serverCodec() *wsconn.ProtoCodec {
	return wsconn.NewProtoCodec(&clientv1.ClientMessage{}, &clientv1.ServerMessage{}, wsconn.Binary)
}

// busyFrame is a tick on a map where every one of n players moved and ten mobs walked, all in one cell.
func busyFrame(n int) *world.Frame {
	f := &world.Part{}
	for i := range n {
		f.Players = append(f.Players, world.PlayerView{
			ID:    kernel.NewCharacterID(),
			Name:  fmt.Sprintf("Player%03d", i),
			Class: "warrior",
			Level: 12,
			HP:    180,
			MaxHP: 204,
			State: sim.State{X: 3 + float64(i)/8, Z: 20, VX: 5, HZ: 1, OnGround: true},
		})
	}
	for i := range 10 {
		f.Mobs = append(
			f.Mobs,
			world.MobView{ID: uint64(i), Type: "green_slime", X: float64(i), Z: 25, Yaw: 1.5, HP: 30, MaxHP: 30},
		)
	}
	return &world.Frame{Parts: []world.Part{*f}}
}

// One tick's frame cut for its n players, and each message encoded as its connection's writer does: the cut is made on the stream's goroutine.
func BenchmarkAMapsFrameToThePlayers(b *testing.B) {
	for _, n := range []int{10, 50, 200} {
		b.Run(fmt.Sprintf("players=%d", n), func(b *testing.B) {
			frames, codec := NewCache(), serverCodec()
			b.ReportAllocs()
			for b.Loop() {
				frame, parts := busyFrame(n), []int{0} // one list for all, as the server's adapter shares one
				for i := range n {
					encode(
						b,
						codec,
						9,
						cut(frames, frame, world.Recipient{Parts: parts, AckSeq: uint32(i)}),
					) //nolint:gosec // a benchmark's index
				}
			}
		})
	}
}

// Two maps' frames cut at once through one server, their players' messages interleaved as the maps' streams are: each frame's parts are still encoded once.
func BenchmarkTwoMapsFramesToTheirPlayers(b *testing.B) {
	for _, n := range []int{10, 50} {
		b.Run(fmt.Sprintf("players=%d", n), func(b *testing.B) {
			frames, codec := NewCache(), serverCodec()
			b.ReportAllocs()
			for b.Loop() {
				maps, parts := []*world.Frame{busyFrame(n), busyFrame(n)}, []int{0}
				for i := range 2 * n {
					encode(
						b,
						codec,
						9,
						cut(frames, maps[i%2], world.Recipient{Parts: parts, AckSeq: uint32(i)}),
					) //nolint:gosec // a benchmark's index
				}
			}
		})
	}
}

// One tick's frame cut for its n players, with nothing encoded: what the stream's goroutine does for the tick, the writers encoding after.
func BenchmarkOneTicksCut(b *testing.B) {
	for _, n := range []int{50, 200} {
		b.Run(fmt.Sprintf("players=%d", n), func(b *testing.B) {
			frames := NewCache()
			b.ReportAllocs()
			for b.Loop() {
				frame, parts := busyFrame(n), []int{0}
				for i := range n {
					_ = cut(
						frames,
						frame,
						world.Recipient{Parts: parts, AckSeq: uint32(i)},
					) //nolint:gosec // a benchmark's index
				}
			}
		})
	}
}

// cut is the message a frame is for one of its recipients.
func cut(frames *Cache, frame *world.Frame, r world.Recipient) any {
	m, err := worldMessage(frames, world.Framed{Frame: frame, To: r})
	if err != nil {
		panic(err)
	}
	return m
}

package world

import (
	"fmt"
	"testing"

	"finga/internal/model/kernel"
	"finga/internal/model/sim"
	model "finga/internal/model/world"
)

// busyFrame is a tick on a map where every one of n players moved and ten mobs walked, all in one cell.
func busyFrame(n int) *model.Frame {
	f := &model.Part{}
	for i := range n {
		f.Players = append(f.Players, model.PlayerView{
			ID:    kernel.NewCharacterID(),
			Name:  fmt.Sprintf("Player%03d", i),
			Class: kernel.Class("warrior"),
			Level: 12,
			HP:    180,
			MaxHP: 204,
			State: sim.State{X: 3 + float64(i)/8, Z: 20, VX: 5, OnGround: true, HZ: 1},
		})
	}
	for i := range 10 {
		f.Mobs = append(
			f.Mobs,
			model.MobView{ID: uint64(i), Type: "green_slime", X: float64(i), Z: 25, Yaw: 1.5, HP: 30, MaxHP: 30},
		)
	}
	return &model.Frame{Tick: 9, Parts: []model.Part{*f}}
}

// One tick's frame for n players, built by the map and handed to the server's stream as the facade's own types.
// The handler's BenchmarkAFrameOnTheWorldStream is the half after it.
func BenchmarkAMapsFrameIntoTheFacade(b *testing.B) {
	for _, n := range []int{10, 50, 200} {
		b.Run(fmt.Sprintf("players=%d", n), func(b *testing.B) {
			to := make([]model.Recipient, n)
			for i := range to {
				to[i] = model.Recipient{
					Character:  kernel.NewCharacterID(),
					Connection: fmt.Sprintf("c-%d", i),
					Parts:      []int{0},
					AckSeq:     uint32(i),
				} //nolint:gosec // a benchmark's index
			}
			s := stream{push: quiet{}}
			b.ReportAllocs()
			for b.Loop() {
				if len(s.SendFrame(busyFrame(n), to)) != 0 {
					b.Fatal("refused")
				}
			}
		})
	}
}

// quiet takes every push and keeps none.
type quiet struct{}

func (quiet) Push(kernel.Address, Delivery) bool { return true }

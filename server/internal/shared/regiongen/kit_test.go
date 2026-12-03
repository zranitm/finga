package regiongen

import (
	"os"
	"testing"
)

const kitHead = "grounds: {grass: '#8cc265'}\nmodels:\n"

// A solid is climbable unless the kit says not; the climb mark goes only with a solid.
func TestAKitSolidIsClimbableUnlessItSaysNot(t *testing.T) {
	k, err := DecodeKit([]byte(kitHead + "  rock: {cylinder: {radius: 1, height: 3}}\n  trunk: {cylinder: {radius: 0.3, height: 6}, climb: false}\n  wall: {box: {width: 2, depth: 1, height: 3}, climb: true}\n  bush: {}\n"))
	if err != nil {
		t.Fatal(err)
	}
	for model, want := range map[string]bool{"rock": true, "trunk": false, "wall": true} {
		if got := k.Models[model].climbs(); got != want {
			t.Errorf("%s climbs %v; want %v", model, got, want)
		}
	}
	if _, err := DecodeKit([]byte(kitHead + "  bush: {climb: true}\n")); err == nil {
		t.Error("a looks-only model with a climb mark loaded; want it refused")
	}
}

// The shipped kit marks trunks and the torch's pole as solids a player doesn't climb, and rocks, pillars, walls and houses as ones they do.
func TestTheShippedKitMarksWhatIsClimbed(t *testing.T) {
	raw, err := os.ReadFile("../../../data/kit.yaml")
	if err != nil {
		t.Fatal(err)
	}
	k, err := DecodeKit(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []string{"tree_oak", "tree_pine", "torch_lit"} {
		if k.Models[m].climbs() {
			t.Errorf("%s is climbable; want not", m)
		}
	}
	for _, m := range []string{"boulder", "rock_large", "pillar", "rock_wall", "sandstone_wall", "giant_mushroom", "ring_mushroom", "shop", "house_small", "house_large", "stump", "well"} {
		if !k.Models[m].climbs() {
			t.Errorf("%s isn't climbable; want it", m)
		}
	}
}

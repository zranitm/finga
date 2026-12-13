package regiongen

import (
	"os"
	"testing"
)

const kitHead = "grounds: {grass: '#8cc265'}\nmodels:\n"

// A solid is climbable unless the kit says not; the climb mark goes only with a solid.
func TestAKitSolidIsClimbableUnlessItSaysNot(t *testing.T) {
	k, err := DecodeKit(
		[]byte(
			kitHead + "  rock: {cylinder: {radius: 1, height: 3}}\n  trunk: {cylinder: {radius: 0.3, height: 6}, climb: false}\n  wall: {box: {width: 2, depth: 1, height: 3}, climb: true}\n  bush: {}\n",
		),
	)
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

// A box's eaves are a share of its height, which a house's solid takes: a roof rises from the walls' height to the ridge; a flat box has none.
func TestAKitBoxHasEavesOnlyAsAShareOfItsHeight(t *testing.T) {
	k, err := DecodeKit(
		[]byte(
			kitHead + "  house: {box: {width: 6, depth: 8, height: 10, eaves: 0.6}}\n  crate: {box: {width: 1, depth: 1, height: 1}}\n",
		),
	)
	if err != nil {
		t.Fatal(err)
	}
	if got := k.Models["house"].eaves(10); got != 6 {
		t.Errorf("a house of 10 m with eaves 0.6 has walls to %v m; want 6", got)
	}
	if got := k.Models["crate"].eaves(1); got != 0 {
		t.Errorf("a crate has eaves at %v m; want none", got)
	}
	for _, bad := range []string{"1", "-0.1", "1.5"} {
		if _, err := DecodeKit(
			[]byte(kitHead + "  house: {box: {width: 6, depth: 8, height: 10, eaves: " + bad + "}}\n"),
		); err == nil {
			t.Errorf("eaves %s loaded; want it refused", bad)
		}
	}
}

// The shipped houses have roofs, their ridge as their height, the walls ending under it.
func TestTheShippedHousesHaveRoofs(t *testing.T) {
	raw, err := os.ReadFile("../../../data/kit.yaml")
	if err != nil {
		t.Fatal(err)
	}
	k, err := DecodeKit(raw)
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range []string{"house_small", "house_large"} {
		if e := k.Models[m].Box.Eaves; !(e > 0 && e < 1) {
			t.Errorf("%s has eaves %v; want a share between 0 and 1", m, e)
		}
	}
}

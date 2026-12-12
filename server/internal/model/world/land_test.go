package world_test

import (
	"testing"

	model "finga/internal/model/world"
)

// body is a Struck with a freeze factor, a shield pool and HP.
type body struct {
	factor float64
	shield int
	hp     int
	broke  int // times a hit broke its freeze
}

func (b *body) Shatter() float64 { b.broke++; return b.factor }

func (b *body) Absorb(damage int) int {
	took := min(b.shield, damage)
	b.shield -= took
	return damage - took
}

func (b *body) Hurt(damage int) bool { b.hp -= damage; return b.hp <= 0 }

// landed is what a hit did: its damage, the share the shields took, the HP left, and whether the body is out of HP.
type landed struct {
	amount, shielded, hp int
	dead                 bool
}

// A hit lands as its damage with the freeze's factor taken, rounded once, before the shield takes its share.
func TestLandShattersThenShieldsThenHurts(t *testing.T) {
	for name, tt := range map[string]struct {
		damage int
		body   body
		scale  float64
		want   landed
	}{
		"no freeze, no shield": {40, body{factor: 1, hp: 100}, 1, landed{40, 0, 60, false}},
		"a freeze doubles it":  {40, body{factor: 2, hp: 100}, 1, landed{80, 0, 20, false}},
		"a freeze rounds":      {7, body{factor: 1.5, hp: 100}, 1, landed{11, 0, 89, false}},
		"the shield's share":   {40, body{factor: 1, shield: 25, hp: 100}, 1, landed{40, 25, 85, false}},
		"a shield past it":     {40, body{factor: 1, shield: 90, hp: 100}, 1, landed{40, 40, 100, false}},
		"the freeze is shield": {10, body{factor: 3, shield: 20, hp: 100}, 1, landed{30, 20, 90, false}},
		"a match's scale":      {10, body{factor: 1.5, hp: 100}, 1.2, landed{18, 0, 82, false}},
		"the last of its HP":   {40, body{factor: 1, hp: 40}, 1, landed{40, 0, 0, true}},
		"a shield saves it":    {40, body{factor: 1, shield: 40, hp: 1}, 1, landed{40, 40, 1, false}},
		"more than its HP":     {40, body{factor: 1, hp: 10}, 1, landed{40, 0, -30, true}},
	} {
		t.Run(name, func(t *testing.T) {
			got, dead := model.Land(model.Damage{Amount: tt.damage, Crit: true}, &tt.body, tt.scale)
			have := landed{got.Amount, got.Shielded, tt.body.hp, dead}
			if have != tt.want || !got.Crit || tt.body.broke != 1 {
				t.Fatalf(
					"got %+v, crit %v, freeze checked %d times; want %+v, crit, once",
					have,
					got.Crit,
					tt.body.broke,
					tt.want,
				)
			}
		})
	}
}

// A damage over time never asks the freeze, and its shield and HP go as a hit's do.
func TestWearNeverShattersAndShieldsThenHurts(t *testing.T) {
	b := body{factor: 5, shield: 3, hp: 10}
	got, dead := model.Wear(model.Damage{Amount: 8, Status: "poison"}, &b)
	if got.Amount != 8 || got.Shielded != 3 || b.hp != 5 || dead || b.broke != 0 || got.Status != "poison" {
		t.Fatalf("got %+v, HP %d, dead %v, freeze checked %d; want 8, 3 shielded, HP 5, alive, no freeze",
			got, b.hp, dead, b.broke)
	}
	if _, dead := model.Wear(model.Damage{Amount: 8}, &b); !dead {
		t.Fatal("a second tick that empties the HP didn't report it")
	}
}

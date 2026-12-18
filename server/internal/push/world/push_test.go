package world

import (
	"go/token"
	"maps"
	"reflect"
	"strings"
	"testing"
	"time"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/world"
	"finga/internal/model/kernel"
	"finga/pkg/copytest"

	"google.golang.org/protobuf/proto"
)

// enums take a valid value of their own, as an unknown one reads as the zero one; no event here holds one.
var enums = map[reflect.Type]any{}

// named adds to m the renames of every field of in the wire message out names by another case (HP, Hp), at any depth, so a row names only the real differences.
func named[In, Out any](m copytest.Match) copytest.Match {
	var walk func(in, out reflect.Type, inPath, outPath string)
	walk = func(in, out reflect.Type, inPath, outPath string) {
		for in.Kind() == reflect.Pointer || in.Kind() == reflect.Slice {
			in = in.Elem()
		}
		for out.Kind() == reflect.Pointer || out.Kind() == reflect.Slice {
			out = out.Elem()
		}
		if in.Kind() != reflect.Struct || out.Kind() != reflect.Struct {
			return
		}
		for f := range in.Fields() {
			if !f.IsExported() {
				continue
			}
			ip := join(inPath, f.Name)
			if _, skipped := m.Skip[ip]; skipped {
				continue
			}
			if f.Anonymous && f.Type.Kind() == reflect.Struct { // an embedded struct's fields lie in its parent
				walk(f.Type, out, inPath, outPath)
				continue
			}
			g, ok := out.FieldByNameFunc(
				func(n string) bool { return token.IsExported(n) && strings.EqualFold(n, f.Name) },
			)
			if !ok {
				continue
			}
			op := join(outPath, g.Name)
			if r, set := m.Renames[ip]; set {
				op = r
			}
			if _, set := m.Renames[ip]; !set && ip != op {
				m.Renames[ip] = op
			}
			walk(f.Type, g.Type, ip, op)
		}
	}
	walk(reflect.TypeFor[In](), reflect.TypeFor[Out](), "", "")
	return m
}

func join(prefix, name string) string {
	if prefix == "" {
		return name
	}
	return prefix + "." + name
}

// match is a Match with its maps made, so a row adds to them.
func match() copytest.Match {
	return copytest.Match{
		Renames:  map[string]string{},
		Skip:     map[string]string{},
		Computed: map[string]string{},
		Enums:    enums,
	}
}

// with adds renames, skips or computed paths to a map of a Match.
func with(m map[string]string, add map[string]string) map[string]string {
	maps.Copy(m, add)
	return m
}

// Each event reaches the client as its message, with every value the world sent where the wire's own name for it says.
func TestEveryPushedEventKeepsItsValues(t *testing.T) {
	const ref = "a ref names a player or a mob, and the wire one string for either: TestADamageRefNamesItsMob"
	for name, diff := range map[string]func() []string{
		"AreaEntered": func() []string {
			m := match()
			with(m.Renames, map[string]string{"FieldBoss.Mob": "FieldBoss.MobId", "FieldBossGone.Mob": "FieldBossGone.MobId", "FieldBossGone.BackIn": "FieldBossGone.BackInMs"})
			return named[world.AreaEntered, clientv1.AreaEntered](m).Diff(areaEntered)
		},
		"Damage": func() []string {
			m := match()
			with(m.Skip, map[string]string{"Source.Player": ref, "Source.Mob": ref, "Target.Player": ref, "Target.Mob": ref})
			with(m.Computed, map[string]string{"Source": ref, "Target": ref})
			m.Renames["Status"], m.Renames["Shielded"] = "StatusId", "Shielded"
			return named[world.Damage, clientv1.Damage](m).Diff(damage)
		},
	} {
		if got := diff(); len(got) > 0 {
			t.Errorf("%s: %v", name, got)
		}
	}
}

// A ref names a mob when it names no player.
func TestADamageRefNamesItsMob(t *testing.T) {
	player := kernel.NewCharacterID()
	if d := damage(
		world.Damage{Source: world.EntityRef{Player: player}, Target: world.EntityRef{Mob: 7}, Amount: 3},
	); d.Source != "p:"+player.String() ||
		d.Target != "m:7" {
		t.Fatalf("damage %+v", d)
	}
	if d := damage(
		world.Damage{Source: world.EntityRef{Mob: 9}, Target: world.EntityRef{Player: player}, Amount: 5},
	); d.Source != "m:9" ||
		d.Target != "p:"+player.String() {
		t.Fatalf("a mob's hit %+v", d)
	}
}

// The Push sends each message as the client's own, which a connection writes as it is.
func TestThePushSendsTheClientsMessages(t *testing.T) {
	var p world.Push = New()
	if _, ok := p.Damage(world.Damage{}).(*clientv1.Damage); !ok {
		t.Errorf("Damage sent %T", p.Damage(world.Damage{}))
	}
	if _, ok := p.AreaEntered(world.AreaEntered{}).(*clientv1.AreaEntered); !ok {
		t.Errorf("AreaEntered sent %T", p.AreaEntered(world.AreaEntered{}))
	}
}

// Each event is the client's message with the values the wire names by their own, which a field's copy alone wouldn't show.
func TestEachEventIsTheMessageTheClientReads(t *testing.T) {
	p1 := kernel.NewCharacterID()
	for name, c := range map[string]struct {
		got  any
		want proto.Message
	}{
		"an area with a boss up": {
			New().AreaEntered(world.AreaEntered{Area: "oasis", FieldBoss: &world.FieldBoss{Mob: 9, Type: "king_slime"}}),
			&clientv1.AreaEntered{Area: "oasis", FieldBoss: &clientv1.FieldBoss{MobId: 9, Type: "king_slime"}},
		},
		"an area with a boss beaten": {
			New().AreaEntered(world.AreaEntered{
				Area:          "oasis",
				FieldBossGone: &world.FieldBossGone{Mob: 9, Type: "king_slime", BackIn: 120 * time.Second},
			}),
			&clientv1.AreaEntered{
				Area:          "oasis",
				FieldBossGone: &clientv1.FieldBossGone{MobId: 9, Type: "king_slime", BackInMs: 120000},
			},
		},
		"a blow of a player": {
			New().Damage(world.Damage{
				Source: world.EntityRef{Player: p1},
				Target: world.EntityRef{Mob: 7},
				Amount: 21,
				Crit:   true,
				Miss:   true,
			}),
			&clientv1.Damage{Source: "p:" + p1.String(), Target: "m:7", Amount: 21, Crit: true, Miss: true},
		},
		"a blow of a mob with a status": {
			New().Damage(world.Damage{
				Source:   world.EntityRef{Mob: 7},
				Target:   world.EntityRef{Player: p1},
				Amount:   4,
				Status:   "poison",
				Shielded: 3,
			}),
			&clientv1.Damage{Source: "m:7", Target: "p:" + p1.String(), Amount: 4, StatusId: "poison", Shielded: 3},
		},
	} {
		if m, ok := c.got.(proto.Message); !ok || !proto.Equal(m, c.want) {
			t.Errorf("%s: sent %v, want %v", name, c.got, c.want)
		}
	}
}

// busyHit is a blow in a crowded camp.
var busyHit = world.Damage{
	Source: world.EntityRef{Mob: 7},
	Target: world.EntityRef{Player: kernel.NewCharacterID()},
	Amount: 21,
	Crit:   true,
}

// A blow is made once, on the map's tick, as it goes out.
func BenchmarkADamageMadeOnTheTick(b *testing.B) {
	p := New()
	for b.Loop() {
		_ = p.Damage(busyHit)
	}
}

// A blow made for each of fifty watchers, as a connection did before the map made it.
func BenchmarkADamageMadeForFiftyWatchers(b *testing.B) {
	p := New()
	for b.Loop() {
		for range 50 {
			_ = p.Damage(busyHit)
		}
	}
}

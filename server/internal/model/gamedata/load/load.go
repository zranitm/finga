// Package load reads the content in data/, checks it, and builds the read-only gamedata.Data.
package load

import (
	"bytes"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"time"

	"gopkg.in/yaml.v3"

	"finga/internal/model/gamedata"
	"finga/internal/model/kernel"
	"finga/internal/model/mapfile"
	"finga/internal/model/sim"
)

// Dir reads and validates every file under dir.
func Dir(dir string) (*gamedata.Data, error) {
	l := &loader{}
	steps := []func(string) error{
		l.loadMovement,
		l.loadEconomy,
		l.loadLoot,
		l.loadActions,
		l.loadStatuses,
		l.loadClasses,
		l.loadSkills,
		l.loadStats,
		l.loadExpCurve,
		l.checkSkillLevels,
		l.checkChains,
		l.loadItems,
		l.validateStarters,
		l.loadMobs,
		l.loadNPCs,
		l.checkLootReach,
		l.loadMaps,
		l.loadQuests,
		l.checkPromotions,
		l.loadChat,
		l.loadWorld,
		l.loadPvp,
		l.loadOutfits,
		l.loadEnhance,
	}
	for _, step := range steps {
		if err := step(dir); err != nil {
			return nil, fmt.Errorf("gamedata: %w", err)
		}
	}
	maps := make([]*gamedata.Map, len(l.maps.list))
	for i, m := range l.maps.list {
		maps[i] = mapOf(m, l.regions[m.ID])
		if p, ok := l.places[m.ID]; ok {
			maps[i].Place = &gamedata.Point{X: p[0], Z: p[1]}
		}
	}
	return gamedata.New(gamedata.Parts{
		Grounds:         l.grounds,
		Movement:        l.movement,
		Loot:            l.loot,
		Shares:          l.shares,
		Energy:          l.energy,
		Block:           l.block,
		Plunge:          l.plunge,
		Combat:          l.combat,
		Classes:         l.classes.list,
		Skills:          l.skills.list,
		Statuses:        l.statuses.list,
		StatusRules:     l.statusRules,
		StatRules:       l.stats,
		LevelCap:        l.levelCap,
		ExpToNext:       l.expToNext,
		Items:           l.items.list,
		EquipSlots:      l.slots,
		Mobs:            l.mobs.list,
		MobRules:        l.mobRules,
		FieldBoss:       l.fieldBoss,
		Maps:            maps,
		StartTown:       maps[l.maps.idx[l.start]],
		NPCs:            l.npcs.list,
		TalkReach:       l.talkReach,
		Quests:          l.quests.list,
		MaxActiveQuests: l.maxActive,
		ChatLineMax:     l.chatLineMax,
		TeleportChannel: l.teleportChannel,
		Pvp:             l.pvp,
		Interest:        l.interest,
		Pieces:          l.pieces.list,
		Feats:           l.feats.list,
		Economy:         l.economy,
		Enhance:         l.enhance,
	}), nil
}

// loader holds what the files read so far give, so each later file is checked against it.
type loader struct {
	movement        sim.Params
	loot            gamedata.Loot
	shares          gamedata.Timing // actions.yaml's cancel and ready points, for actions that don't name their own
	energy          gamedata.Energy
	block           gamedata.Block
	plunge          gamedata.Plunge
	combat          time.Duration // actions.yaml's: how long a fight event keeps a player in combat
	mobRules        gamedata.MobRules
	fieldBoss       gamedata.FieldBossRules
	classes         byID[kernel.Class, gamedata.Class]
	skills          byID[string, gamedata.Skill]
	statuses        byID[string, gamedata.Status]
	statusRules     gamedata.StatusRules
	stats           gamedata.StatRules
	places          map[string][2]float64 // world.yaml's: each charted map's place
	grounds         map[string]string     // kit.yaml's ground colours
	levelCap        int
	expToNext       []int64 // index level-1, for levels 1..cap-1
	items           byID[string, gamedata.Item]
	slots           []gamedata.EquipSlot
	mobs            byID[string, gamedata.Mob]
	maps            byID[string, *mapfile.Map] // the regions too, after the maps
	regions         map[string]regionParts     // what each region adds to its map
	start           string
	npcs            byID[string, gamedata.NPC]
	talkReach       float64
	quests          byID[string, gamedata.Quest]
	maxActive       int
	chatLineMax     int
	teleportChannel time.Duration
	pvp             gamedata.PvpRules
	interest        gamedata.Interest
	pieces          byID[string, gamedata.Piece]
	feats           byID[string, gamedata.Feat]
	economy         gamedata.Economy
	enhance         gamedata.Enhance
}

// byID keeps one file's entries in file order, indexed by ID.
type byID[K comparable, T any] struct {
	list []T
	idx  map[K]int
}

func (b *byID[K, T]) add(id K, v T) {
	if b.idx == nil {
		b.idx = map[K]int{}
	}
	b.idx[id] = len(b.list)
	b.list = append(b.list, v)
}

func (b *byID[K, T]) has(id K) bool {
	_, ok := b.idx[id]
	return ok
}

func (b *byID[K, T]) get(id K) (T, bool) {
	i, ok := b.idx[id]
	if !ok {
		var zero T
		return zero, false
	}
	return b.list[i], true
}

// readYAML decodes one file strictly: an unknown key is an error.
func readYAML(dir, name string, into any) error {
	raw, err := os.ReadFile(filepath.Join(dir, name)) // whole, as the decoder reads a file in small pieces, a call each
	if err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	dec := yaml.NewDecoder(bytes.NewReader(raw))
	dec.KnownFields(true)
	if err := dec.Decode(into); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	return nil
}

// YAML can spell NaN and infinity (.nan, .inf), which pass a check like x <= 0; these checks refuse them.

// positive is whether x is a finite number above 0.
func positive(x float64) bool { return x > 0 && !math.IsInf(x, 1) }

// nonNegative is whether x is a finite number not below 0.
func nonNegative(x float64) bool { return x >= 0 && !math.IsInf(x, 1) }

// finite is whether x is a number and not infinite.
func finite(x float64) bool { return !math.IsNaN(x) && !math.IsInf(x, 0) }

// parseDamage reads a damage type: physical or magic.
func parseDamage(raw string) (gamedata.DamageType, error) {
	switch d := gamedata.DamageType(raw); d {
	case gamedata.Physical, gamedata.Magic:
		return d, nil
	}
	return "", fmt.Errorf("damage must be physical or magic, got %q", raw)
}

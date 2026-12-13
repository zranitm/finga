package load

import (
	"errors"
	"fmt"
	"slices"

	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
)

const npcsFile = "npcs.yaml"

type npcsYAML struct {
	TalkReach float64   `yaml:"talk_reach"`
	NPCs      []npcYAML `yaml:"npcs"`
}

type shopYAML struct {
	Potions []string `yaml:"potions"`
	Gear    []string `yaml:"gear"`
}

// A shop's gear is weapons and armour, never jewellery, and nothing over this many stars, so the best comes from play and other players.
const shopMaxStars = 4

type npcYAML struct {
	ID         string    `yaml:"id"`
	Name       string    `yaml:"name"`
	Look       string    `yaml:"look"`
	Trainer    string    `yaml:"trainer"`
	Gives      []string  `yaml:"gives"`
	Takes      []string  `yaml:"takes"`
	Shop       *shopYAML `yaml:"shop"`
	Broker     bool      `yaml:"broker"`
	Blacksmith bool      `yaml:"blacksmith"`
	Lines      []string  `yaml:"lines"` // what the client shows it saying; the server checks each is there once, as the client keys them by text
}

// loadNPCs reads npcs.yaml; the maps place each NPC, exactly once.
func (l *loader) loadNPCs(dir string) error {
	var f npcsYAML
	if err := readYAML(dir, npcsFile, &f); err != nil {
		return err
	}
	if !positive(f.TalkReach) {
		return fmt.Errorf("%s: talk_reach must be positive", npcsFile)
	}
	l.talkReach = f.TalkReach
	for _, n := range f.NPCs {
		if n.ID == "" || n.Name == "" || n.Look == "" {
			return fmt.Errorf("%s: npc %q: id, name and look are required", npcsFile, n.ID)
		}
		if l.npcs.has(n.ID) {
			return fmt.Errorf("%s: duplicate npc %q", npcsFile, n.ID)
		}
		if slices.Contains(n.Lines, "") {
			return fmt.Errorf("%s: npc %q: a line is empty", npcsFile, n.ID)
		}
		if len(slices.Compact(slices.Sorted(slices.Values(n.Lines)))) != len(n.Lines) {
			return fmt.Errorf("%s: npc %q: a line is said twice", npcsFile, n.ID)
		}
		npc := gamedata.NPC{
			ID:         n.ID,
			Name:       n.Name,
			Look:       n.Look,
			Gives:      n.Gives,
			Takes:      n.Takes,
			Broker:     n.Broker,
			Blacksmith: n.Blacksmith,
			Lines:      n.Lines,
		}
		// A trainer teaches a class a character is promoted to, so never the root.
		if n.Trainer != "" {
			c, ok := l.classes.get(kernel.Class(n.Trainer))
			if !ok || c.Parent == "" {
				return fmt.Errorf(
					"%s: npc %s: trainer %q is not a class a character is promoted to",
					npcsFile,
					n.ID,
					n.Trainer,
				)
			}
			npc.Trainer = c.ID
		}
		if n.Broker && n.Shop != nil {
			return fmt.Errorf("%s: npc %s: a broker keeps no shop", npcsFile, n.ID)
		}
		if n.Blacksmith && (n.Shop != nil || n.Broker) {
			return fmt.Errorf("%s: npc %s: a blacksmith keeps no shop or marketplace", npcsFile, n.ID)
		}
		if n.Shop != nil {
			shop, err := l.shopOf(n.Shop)
			if err != nil {
				return fmt.Errorf("%s: npc %s: %w", npcsFile, n.ID, err)
			}
			npc.Shop = shop
		}
		l.npcs.add(n.ID, npc)
	}
	return nil
}

// shopOf checks a shop's stock against the items: potions are usable, gear is a weapon or armour of at most shopMaxStars, each once.
func (l *loader) shopOf(raw *shopYAML) (*gamedata.Shop, error) {
	if len(raw.Potions)+len(raw.Gear) == 0 {
		return nil, errors.New("a shop sells something")
	}
	seen := map[string]bool{}
	for _, id := range raw.Potions {
		it, ok := l.items.get(id)
		switch {
		case !ok:
			return nil, fmt.Errorf("shop potion %q is not an item", id)
		case !it.Usable():
			return nil, fmt.Errorf("shop potion %s is not a potion", id)
		case seen[id]:
			return nil, fmt.Errorf("shop sells %s twice", id)
		}
		seen[id] = true
	}
	for _, id := range raw.Gear {
		it, ok := l.items.get(id)
		switch {
		case !ok:
			return nil, fmt.Errorf("shop gear %q is not an item", id)
		case it.Tab != gamedata.Equip || !slices.Contains(shopSlots, it.Slot):
			return nil, fmt.Errorf("shop gear %s is not a weapon or armour; a shop sells no jewellery", id)
		case it.Stars > shopMaxStars:
			return nil, fmt.Errorf(
				"shop gear %s has %d stars; a shop sells no more than %d",
				id,
				it.Stars,
				shopMaxStars,
			)
		case seen[id]:
			return nil, fmt.Errorf("shop sells %s twice", id)
		}
		seen[id] = true
	}
	return &gamedata.Shop{Potions: raw.Potions, Gear: raw.Gear}, nil
}

// shopSlots are the kinds of gear a shop sells: weapons and armour.
var shopSlots = []gamedata.SlotKind{gamedata.Weapon, "hat", "top", "bottom", "gloves", "shoes"}

package gamedata

import (
	"fmt"
	"slices"
	"time"

	"finga/internal/shared/kernel"
)

// BotMemory is how far back a match's bots see the fighters: a tier's reaction is under it.
const BotMemory = time.Second

// BarKeys is how many keys a skill bar has, the world's and a match's alike.
const BarKeys = 8

// PvpRules are data/pvp.yaml: the match modes, the queue, the rules of rounds, the kit everyone fights with, ratings and ranks, and the bots (docs/tech/pvp.md section 3).
type PvpRules struct {
	Modes  []PvpMode // by team size
	Queue  PvpQueue
	Rounds PvpRounds
	Battle PvpBattle
	Result time.Duration // how long the outcome shows before everyone goes back
	Kits   map[kernel.Class]Kit
	Scale  PvpScale
	Rating RatingRules
	Ranks  []Rank // rising from 0
	Bots   BotRules
}

// PvpMode is one way to fight: Team a side, a party ticket up to Party, on Map.
type PvpMode struct {
	ID         string
	Name       string // what players see, as 1v1
	Team       int
	Party      int
	Map        string
	Rated      bool
	RatingFrom string        // an unrated mode's ticket reads this mode's rating
	Rounds     ModeRounds    // a round mode's
	Reconnect  time.Duration // how long a fighter whose connection dropped keeps their place; 0 leaves at once
}

// Battle reports whether the mode is fought for points, as PvpBattle rules, rather than in rounds.
func (m PvpMode) Battle() bool { return m.Rounds.BestOf == 0 }

// ClassCap is the most of one class a side holds once bots fill it, its players counted: ⌈team/4⌉ + 1, so 2 in 3v3 and 5 in 15v15.
func (m PvpMode) ClassCap() int { return (m.Team+3)/4 + 1 }

// PvpBattle is a battle's rules: Prep with the gates shut, then up to Length of fighting. A side scores PerPoint a second for each point it holds and PerDown for each enemy it downs, and the first to Goal wins. The downed get up after Respawn in their base, which heals BaseHeal of max HP a second.
type PvpBattle struct {
	Prep, Length, Respawn   time.Duration
	Goal, PerPoint, PerDown int
	BaseHeal                float64
	Capture                 Capture
}

// Capture is how fast a point turns: Time for one fighter alone, each more of their side adding PerExtra of that pace, up to Fastest times it.
type Capture struct {
	Time              time.Duration
	PerExtra, Fastest float64
}

// ModeRounds is a round mode's: the first to win more than half of BestOf takes the match, and Most rounds end it a draw; each round lasts Length.
type ModeRounds struct {
	BestOf, Most int
	Length       time.Duration
}

// PvpQueue is how the matcher waits: bots fill a ticket's places after BotsAfter, an offer lapses after Offer, and a ticket's window in mu widens from Start by PerSecond to Most.
type PvpQueue struct {
	BotsAfter, Offer time.Duration
	Window           QueueWindow
}

// QueueWindow is a ticket's reach in mu: Start + PerSecond × seconds waited, at most Most.
type QueueWindow struct {
	Start, PerSecond, Most float64
}

// PvpRounds are a round mode's phases: Prep before the first round, Countdown into each, Between after each.
type PvpRounds struct {
	Prep, Countdown, Between time.Duration
}

// Kit is what a class fights with in a match: its own stats at Level, spent by its auto-assign split, and the best item it can wear in each equip slot; and its own factors on its max HP and the hits it deals, beside the PvpScale, which the balance harness tunes.
type Kit struct {
	Level      int
	Own        Stats
	Worn       []KitItem // one per equip slot, in slot order
	HP, Damage float64
}

// KitItem is the item a kit wears in an equip slot, its stats at the middle of their rolls.
type KitItem struct {
	Slot string
	Item string
}

// PvpScale multiplies a kit's max HP and every hit between players, as the balance harness tunes them.
type PvpScale struct {
	HP, Damage float64
}

// RatingRules are Weng-Lin's: a new rating's Mu and Sigma, the skill gap Beta, and Tau added to sigma before each update; the shown rating is Base + PerPoint × (mu − 3 sigma), past Placement matches.
type RatingRules struct {
	Mu, Sigma, Beta, Tau float64
	Shown                ShownRating
	Placement            int
}

// ShownRating is how mu and sigma read as one number.
type ShownRating struct {
	Base, PerPoint float64
}

// Rank is a shown rating's band, from From up.
type Rank struct {
	ID   string
	From int
}

// BotRules are the bots: at most Most on a node at once, their tiers by strength, their names, and each class's builds.
type BotRules struct {
	Most   int
	Tiers  []BotTier // mu rising
	Names  []string
	Builds map[kernel.Class][]BotBuild
}

// BotTier is how well a bot plays: its rating Mu, how late it sees, how often it defends and chains, how soon it breaks free, and how far off it aims, in radians.
type BotTier struct {
	ID        string
	Mu        float64
	Reaction  time.Duration
	Defend    float64
	Chain     float64
	BreakFree time.Duration
	Aim       float64
}

// BotBuild is a pvp build and the order a bot uses its skills in.
type BotBuild struct {
	Bar    []string // eight keys, "" for an empty one
	Traits map[string]string
	Order  []string
}

// PvpBuildFault is what's wrong with a pvp build for c, nil for none: BarKeys keys, each empty or one of c's active skills and none twice, and each trait one of its own skill's, for one of c's active skills, on the bar or not, as a follow-up rides on its root's key.
func PvpBuildFault(c Class, skill func(string) (Skill, bool), bar []string, traits map[string]string) error {
	if len(bar) != BarKeys {
		return fmt.Errorf("%d keys, not %d", len(bar), BarKeys)
	}
	for i, id := range bar {
		if id == "" {
			continue
		}
		s, ok := skill(id)
		switch {
		case !ok || s.Kind != Active || !c.Learnable(s):
			return fmt.Errorf("key %d: %q is no active skill of %s", i+1, id, c.ID)
		case slices.Contains(bar[:i], id):
			return fmt.Errorf("key %d: %s is on another key too", i+1, id)
		case !c.Keyable(id):
			return fmt.Errorf("key %d: %s is a follow-up, which rides on its root's key", i+1, id)
		}
	}
	for id, trait := range traits {
		s, _ := skill(id) // an unknown skill is no class's, and a passive has no trait
		if !c.Learnable(s) {
			return fmt.Errorf("a trait for %q, no skill of %s", id, c.ID)
		}
		if _, ok := s.Trait(trait); !ok {
			return fmt.Errorf("%s has no trait %q", id, trait)
		}
	}
	return nil
}

// PvpCopy is the pvp build a character of c has before they save one: their world bar and traits, with a block not c's own swapped for c's block, moved there if it stood on another key as a promotion does, and keys c can't use or repeats left empty; the traits kept are those of c's active skills, a follow-up's off the bar included.
func PvpCopy(
	c Class,
	skill func(string) (Skill, bool),
	bar []string,
	traits map[string]string,
) ([]string, map[string]string) {
	out := make([]string, BarKeys)
	copy(out, bar)
	isBlock := func(id string) bool { s, ok := skill(id); return ok && s.Effect == BlockEffect }
	if own := slices.IndexFunc(c.Skills, isBlock); own >= 0 {
		block := c.Skills[own]
		if k := slices.IndexFunc(out, func(id string) bool { return isBlock(id) && id != block }); k >= 0 {
			if j := slices.Index(out, block); j >= 0 {
				out[j] = ""
			}
			out[k] = block
		}
	}
	for k, id := range out {
		if s, ok := skill(
			id,
		); id != "" &&
			(!ok || s.Kind != Active || !c.Learnable(s) || slices.Contains(out[:k], id)) {
			out[k] = ""
		}
	}
	kept := map[string]string{}
	for id, t := range traits {
		if s, _ := skill(id); c.Learnable(s) {
			kept[id] = t
		}
	}
	return out, kept
}

// Pvp is the match rules.
func (d *Data) Pvp() PvpRules { return d.p.Pvp }

// PvpMode finds a mode by its ID.
func (d *Data) PvpMode(id string) (PvpMode, bool) {
	for _, m := range d.p.Pvp.Modes {
		if m.ID == id {
			return m, true
		}
	}
	return PvpMode{}, false
}

// Kit is the class's kit; a Beginner has none, since only promoted characters fight.
func (d *Data) Kit(class kernel.Class) (Kit, bool) {
	k, ok := d.p.Pvp.Kits[class]
	return k, ok
}

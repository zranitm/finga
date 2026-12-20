package character

import (
	"time"

	model "finga/internal/model/character"
	"finga/internal/model/gamedata"
	"finga/internal/model/kernel"
)

// Character is a character as its callers see it, with its own stats and maximums.
type Character struct {
	ID                 kernel.CharacterID
	AccountID          kernel.AccountID
	Name               string
	Class              kernel.Class
	Level              int
	Exp                int64          // within the current level
	Points             gamedata.Stats // spent in each stat
	UnspentPoints      int
	FreeResetUsed      bool
	PaidResets         int            // the resets after the free one it has paid for
	OwnStats           gamedata.Stats // the starting stats plus the points, without equipment
	UnspentSkillPoints int
	HP, MaxHP          int
	Energy             int
	MapID              string
	X, Y, Z            float64 // feet centre in metres: x east, y up, z north
	Yaw                float32 // the way it faces, radians from north toward east
	UpdatedAt          time.Time
	SkillBar           []string // the skill on each key, "" for none
}

// Loaded is a character as the world joins it: with its quests, skills, running skill timers and found waypoints.
type Loaded struct {
	Character Character
	Quests    []Quest
	Skills    []SkillPoints
	Timers    []SkillTimer
	Waypoints []Waypoint
}

// Waypoint is a waypoint the character found, by its id across every region, and when.
type Waypoint = model.Waypoint

// SkillPoints are the points invested in one skill, and its chosen trait, "" for its default.
type SkillPoints = model.SkillPoints

// QuestStatus is where a character stands with a quest.
type QuestStatus = model.QuestStatus

// The quest statuses; any other is refused.
const (
	QuestActive   = model.QuestActive
	QuestFinished = model.QuestFinished
)

// Quest is a character's state of one quest: active with a count per objective, or finished; TimesFinished counts every completion.
type Quest = model.Quest

// TimerKind is what a skill timer times.
type TimerKind = model.TimerKind

// The kinds of skill timer; any other is refused.
const (
	CooldownTimer = model.CooldownTimer
	BuffTimer     = model.BuffTimer
)

// SkillTimer is when one of a skill's cooldown or buff ends; a buff keeps the points and the trait it was used with.
type SkillTimer = model.SkillTimer

// Checkpoint is the non-economic state saved periodically, on map change and on logout.
type Checkpoint = model.Checkpoint

// Explored is what a character has uncovered of a place below: the cells as explore.Encode writes them, and how many reachable ones they hold.
type Explored = model.Explored

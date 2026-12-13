package clientview

import "finga/internal/shared/gamedata"

// Status is a status as the world runs it: its factors 1 when it names none, and a damage over time's tick in milliseconds, 0 for the others.
type Status struct {
	ID              string   `json:"id"`
	Group           string   `json:"group"`
	Blocks          []string `json:"blocks"`
	MoveSpeed       float64  `json:"move_speed"`
	Accuracy        float64  `json:"accuracy"`
	Attack          float64  `json:"attack"`
	PhysicalDefense float64  `json:"physical_defense"`
	MagicDefense    float64  `json:"magic_defense"`
	Shatter         float64  `json:"shatter"`
	Wakes           bool     `json:"wakes"`
	EveryMs         int64    `json:"every_ms"`
	Moving          float64  `json:"moving"`
}

// StatusesOf is the statuses' view, in file order.
func StatusesOf(d *gamedata.Data) []Status {
	statuses := d.Statuses()
	out := make([]Status, 0, len(statuses))
	for _, s := range statuses {
		blocks := []string{}
		for _, b := range []struct {
			block gamedata.Blocks
			name  string
		}{{gamedata.BlocksMove, "move"}, {gamedata.BlocksAct, "act"}, {gamedata.BlocksSkills, "skills"}} {
			if s.Blocks.Has(b.block) {
				blocks = append(blocks, b.name)
			}
		}
		out = append(out, Status{
			ID:              s.ID,
			Group:           string(s.Group),
			Blocks:          blocks,
			MoveSpeed:       s.MoveSpeed,
			Accuracy:        s.Accuracy,
			Attack:          s.Attack,
			PhysicalDefense: s.PhysicalDefense,
			MagicDefense:    s.MagicDefense,
			Shatter:         s.Shatter,
			Wakes:           s.Wakes,
			EveryMs:         s.Every.Milliseconds(),
			Moving:          s.Moving,
		})
	}
	return out
}

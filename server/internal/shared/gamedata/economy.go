package gamedata

// Economy is what gold is worth in the game (economy.md section 2).
type Economy struct {
	Gold Gold
}

// Gold is what kills, boss boxes, quests and stat resets pay or cost, each as a multiple of a level.
type Gold struct {
	KillNormal float64 // a normal mob's kill, times its level
	KillElite  float64 // an elite's
	KillSpread float64 // a kill's gold is rolled this share either side of its middle
	Box        float64 // a field boss's box, for each eligible player, times the boss's level
	Quest      float64 // a quest's gold, times its least level
	Reset      float64 // a stat reset after the free one, times the character's level
}

// Economy is what gold is worth.
func (d *Data) Economy() Economy { return d.p.Economy }

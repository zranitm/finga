package load

import (
	"fmt"

	"finga/internal/shared/gamedata"
)

const economyFile = "economy.yaml"

type economyYAML struct {
	Gold struct {
		Kill struct {
			Normal float64 `yaml:"normal"`
			Elite  float64 `yaml:"elite"`
			Spread float64 `yaml:"spread"`
		} `yaml:"kill"`
		Box   float64 `yaml:"box"`
		Quest float64 `yaml:"quest"`
		Reset float64 `yaml:"reset"`
	} `yaml:"gold"`
}

func (l *loader) loadEconomy(dir string) error {
	var y economyYAML
	if err := readYAML(dir, economyFile, &y); err != nil {
		return err
	}
	g := y.Gold
	for _, c := range []struct {
		name  string
		value float64
	}{{"gold.kill.normal", g.Kill.Normal}, {"gold.kill.elite", g.Kill.Elite}, {"gold.box", g.Box}, {"gold.quest", g.Quest}, {"gold.reset", g.Reset}} {
		if !(c.value > 0) {
			return fmt.Errorf("%s: %s must be positive", economyFile, c.name)
		}
	}
	if !(g.Kill.Spread >= 0 && g.Kill.Spread < 1) {
		return fmt.Errorf("%s: gold.kill.spread must be in [0, 1)", economyFile)
	}
	l.economy = gamedata.Economy{Gold: gamedata.Gold{KillNormal: g.Kill.Normal, KillElite: g.Kill.Elite, KillSpread: g.Kill.Spread, Box: g.Box, Quest: g.Quest, Reset: g.Reset}}
	return nil
}

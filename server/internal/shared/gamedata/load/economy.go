package load

import (
	"fmt"

	"finga/internal/shared/gamedata"
)

const economyFile = "economy.yaml"

type economyYAML struct {
	Shop struct {
		BuyDivisor int64 `yaml:"buy_divisor"`
		Buyback    int   `yaml:"buyback"`
	} `yaml:"shop"`
	StarPrices []int64 `yaml:"star_prices"`
	Gold       struct {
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

// loadEconomy reads economy.yaml: how a shop pays and what an outfit piece costs by its stars.
func (l *loader) loadEconomy(dir string) error {
	var f economyYAML
	if err := readYAML(dir, economyFile, &f); err != nil {
		return err
	}
	if f.Shop.BuyDivisor < 2 {
		return fmt.Errorf("%s: shop buy_divisor must be at least 2, so a shop pays less than it asks", economyFile)
	}
	if f.Shop.Buyback < 1 {
		return fmt.Errorf("%s: shop buyback must be positive", economyFile)
	}
	if len(f.StarPrices) != maxStars {
		return fmt.Errorf("%s: star_prices needs %d prices, one a star, got %d", economyFile, maxStars, len(f.StarPrices))
	}
	for i, p := range f.StarPrices {
		if p < 1 || (i > 0 && p <= f.StarPrices[i-1]) {
			return fmt.Errorf("%s: star_prices must be positive and rise with the stars, got %d after %d", economyFile, p, f.StarPrices[max(i-1, 0)])
		}
	}
	g := f.Gold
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
	l.economy = gamedata.Economy{ShopBuyDivisor: f.Shop.BuyDivisor, Buyback: f.Shop.Buyback, StarPrices: f.StarPrices,
		Gold: gamedata.Gold{KillNormal: g.Kill.Normal, KillElite: g.Kill.Elite, KillSpread: g.Kill.Spread, Box: g.Box, Quest: g.Quest, Reset: g.Reset}}
	return nil
}

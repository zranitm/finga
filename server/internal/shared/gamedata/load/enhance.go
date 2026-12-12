package load

import (
	"fmt"

	"finga/internal/shared/gamedata"
)

const enhanceFile = "enhance.yaml"

type enhanceYAML struct {
	GoldRate int64 `yaml:"gold_rate"`
	Levels   []struct {
		Success int `yaml:"success"`
		Break   int `yaml:"break"`
		Share   int `yaml:"share"`
		Stones  int `yaml:"stones"`
	} `yaml:"levels"`
	Grades []struct {
		Item string `yaml:"item"`
		From int    `yaml:"from"`
		To   int    `yaml:"to"`
	} `yaml:"grades"`
	Essence struct {
		Item string `yaml:"item"`
		From int    `yaml:"from"`
	} `yaml:"essence"`
}

// loadEnhance reads enhance.yaml: each level's chances, share and stones, the whetstone grades by weapon level, and the essence; the items it names are items of etc, and every weapon level has a grade.
func (l *loader) loadEnhance(dir string) error {
	var f enhanceYAML
	if err := readYAML(dir, enhanceFile, &f); err != nil {
		return err
	}
	if f.GoldRate < 1 {
		return fmt.Errorf("%s: gold_rate must be positive", enhanceFile)
	}
	if len(f.Levels) != gamedata.MaxEnhancement {
		return fmt.Errorf(
			"%s: levels needs %d tries, one a level, got %d",
			enhanceFile,
			gamedata.MaxEnhancement,
			len(f.Levels),
		)
	}
	var e gamedata.Enhance
	e.GoldRate = f.GoldRate
	for i, lv := range f.Levels {
		n := i + 1
		switch {
		case lv.Success < 1 || lv.Success > 100:
			return fmt.Errorf("%s: level %d: success must be 1 to 100 percent", enhanceFile, n)
		case lv.Break < 0 || lv.Break > 100:
			return fmt.Errorf("%s: level %d: break must be 0 to 100 percent", enhanceFile, n)
		case lv.Break > 0 && lv.Success == 100:
			return fmt.Errorf("%s: level %d: a try that always succeeds can't break the weapon", enhanceFile, n)
		case lv.Share < 0 || lv.Share > 20:
			return fmt.Errorf("%s: level %d: share must be 0 to 20 percent", enhanceFile, n)
		case lv.Stones < 1:
			return fmt.Errorf("%s: level %d: stones must be positive", enhanceFile, n)
		case i > 0 && lv.Success > f.Levels[i-1].Success:
			return fmt.Errorf("%s: level %d: the chance of success must not rise with the level", enhanceFile, n)
		}
		e.Levels[i] = gamedata.EnhanceLevel{Success: lv.Success, Break: lv.Break, Share: lv.Share, Stones: lv.Stones}
	}
	if len(f.Grades) == 0 {
		return fmt.Errorf("%s: grades needs a whetstone for each weapon level", enhanceFile)
	}
	next := 1
	for _, g := range f.Grades {
		it, ok := l.items.get(g.Item)
		switch {
		case !ok || it.Tab != gamedata.Etc:
			return fmt.Errorf("%s: grade %q: a whetstone is an etc item in %s", enhanceFile, g.Item, itemsFile)
		case g.From != next || g.To < g.From:
			return fmt.Errorf(
				"%s: grade %q: grades must run on from level 1 with no gap or overlap, this one is %d to %d after %d",
				enhanceFile,
				g.Item,
				g.From,
				g.To,
				next-1,
			)
		}
		next = g.To + 1
		e.Grades = append(e.Grades, gamedata.WhetstoneGrade{Item: g.Item, From: g.From, To: g.To})
	}
	top := 0
	for _, it := range l.items.list {
		if it.Tab == gamedata.Equip && it.Slot == gamedata.Weapon {
			top = max(top, it.MinLevel)
		}
	}
	if next-1 < top {
		return fmt.Errorf("%s: grades stop at level %d, short of the weapons of level %d", enhanceFile, next-1, top)
	}
	if it, ok := l.items.get(f.Essence.Item); !ok || it.Tab != gamedata.Etc {
		return fmt.Errorf("%s: essence %q is not an etc item in %s", enhanceFile, f.Essence.Item, itemsFile)
	}
	if f.Essence.From < 1 || f.Essence.From > gamedata.MaxEnhancement {
		return fmt.Errorf("%s: essence from must be a level, 1 to %d", enhanceFile, gamedata.MaxEnhancement)
	}
	e.Essence = gamedata.Essence{Item: f.Essence.Item, From: f.Essence.From}
	l.enhance = e
	return nil
}

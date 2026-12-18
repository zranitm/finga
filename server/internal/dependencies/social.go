package dependencies

import (
	"finga/config"
	"finga/internal/application/social"
	"finga/internal/model/gamedata"
	pushsocial "finga/internal/push/social"
	repository "finga/internal/repository/social"
	"finga/pkg/facade"
	"finga/pkg/host"
)

// buildSocial adds the social module to h; its parties live in memory.
func buildSocial(h *host.Host, rules facade.Rules, cfg config.Config, data *gamedata.Data) (*social.Module, error) {
	m, err := h.Module("social")
	if err != nil {
		return nil, err
	}
	calls, err := m.Calls(rules)
	if err != nil {
		return nil, err
	}
	return social.New(
		social.Deps{
			Calls:    calls,
			Logger:   m.Logger,
			Panics:   m.Panics,
			Registry: m.Registry(),
			Tasks:    m,
			Config:   cfg.Social,
			Data:     data,
			Store:    repository.New(),
			Push:     pushsocial.New(),
		},
	)
}

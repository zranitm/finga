package dependencies

import (
	"context"

	"finga/config"
	"finga/internal/application/social"
	"finga/internal/model/gamedata"
	pushsocial "finga/internal/push/social"
	repository "finga/internal/repository/social"
	"finga/pkg/facade"
	"finga/pkg/host"
)

// buildSocial adds the social module to h.
func buildSocial(h *host.Host, rules facade.Rules, cfg config.Config, data *gamedata.Data) (*social.Module, error) {
	return build(context.Background(), h, rules, "social", noDatabase, func(p parts) (*social.Module, error) {
		return social.New(
			social.Deps{
				Calls:    p.Calls,
				Logger:   p.Logger,
				Panics:   p.Panics,
				Registry: p.Registry(),
				Tasks:    p.Module,
				Config:   cfg.Social,
				Data:     data,
				Store:    repository.NewMemory(),
				Push:     pushsocial.New(),
			},
		)
	})
}

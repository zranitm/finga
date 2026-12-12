package dependencies

import (
	"context"

	"finga/config"
	"finga/internal/application/social"
	repository "finga/internal/repository/social"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/host"
)

// buildSocial adds the social module to h.
func buildSocial(h *host.Host, cfg config.Config, data *gamedata.Data) (*social.Module, error) {
	return build(context.Background(), h, "social", noDatabase, func(p parts) (*social.Module, error) {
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
			},
		)
	})
}

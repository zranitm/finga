package dependencies

import (
	"finga/config"
	"finga/internal/application/social"
	"finga/internal/model/gamedata"
	pushsocial "finga/internal/push/social"
	repository "finga/internal/repository/social"
)

// buildSocial adds the social module to h; its parties live in memory.
func buildSocial(h *process, cfg config.Config, data *gamedata.Data) (*social.Module, error) {
	m, err := h.module("social")
	if err != nil {
		return nil, err
	}
	return social.New(m, cfg.Social, data, repository.New(), pushsocial.New())
}

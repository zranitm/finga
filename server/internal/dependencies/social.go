package dependencies

import (
	"finga/config"
	"finga/internal/application/social"
	"finga/internal/model/gamedata"
	"finga/internal/process"
	pushsocial "finga/internal/push/social"
	repository "finga/internal/repository/social"
)

// buildSocial adds the social module to h; its parties live in memory.
func buildSocial(h *process.Process, cfg config.Config, data *gamedata.Data) (*social.Module, error) {
	return social.New(h, cfg.Social, data, repository.New(), pushsocial.New())
}

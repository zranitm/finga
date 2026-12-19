package dependencies

import (
	"finga/config"
	"finga/internal/application/social"
	"finga/internal/model/gamedata"
	"finga/internal/process"
	pushsocial "finga/internal/push/social"
	repository "finga/internal/repository/social"
)

// buildSocial adds the social module to p; its parties live in memory.
func buildSocial(p *process.Process, cfg config.Config, data *gamedata.Data) (*social.Module, error) {
	return social.New(p, cfg.Social, data, repository.New(), pushsocial.New())
}

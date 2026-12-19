package dependencies

import (
	"finga/internal/application/social"
	"finga/internal/model/gamedata"
	"finga/internal/process"
	repository "finga/internal/repository/social"
)

// buildSocial builds the social module; its parties live in memory.
func buildSocial(p *process.Process, data *gamedata.Data) *social.Module {
	return social.New(p.Recorder("social"), data, repository.New())
}

package dependencies

import (
	"finga/internal/application/social"
	"finga/internal/model/gamedata"
	"finga/internal/process"
	repository "finga/internal/repository/social"
)

// buildSocial builds the social module; its parties live in memory.
func buildSocial(p *process.Process, data *gamedata.Data) (*social.Module, error) {
	rec, err := p.Recorder("social")
	if err != nil {
		return nil, err
	}
	return social.New(rec, data, repository.New()), nil
}

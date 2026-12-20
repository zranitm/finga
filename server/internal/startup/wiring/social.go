package wiring

import (
	"finga/internal/application/social"
	repository "finga/internal/infra/repository/social"
	"finga/internal/model/gamedata"
)

// buildSocial builds the social module; its parties live in memory.
func buildSocial(data *gamedata.Data, push social.Push) *social.Module {
	return social.New(data, repository.New(), push)
}

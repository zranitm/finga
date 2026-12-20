package dependencies

import (
	"finga/internal/application/social"
	"finga/internal/model/gamedata"
	repository "finga/internal/repository/social"
)

// buildSocial builds the social module; its parties live in memory.
func buildSocial(data *gamedata.Data, push social.Push) *social.Module {
	return social.New(data, repository.New(), push)
}

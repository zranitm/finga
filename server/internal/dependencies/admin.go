package dependencies

import (
	"context"

	"finga/internal/process"

	"finga/config"
	"finga/internal/application/account"
	"finga/internal/application/character"
	"finga/internal/application/item"
	"finga/internal/application/world"
	handlercharacter "finga/internal/handler/character"
	"finga/internal/handler/transport"
	handlerworld "finga/internal/handler/world"
	"finga/internal/model/gamedata"
	"finga/internal/model/kernel"
)

// buildAdmin serves the admin API on h, over the modules, if cfg enables it: each module's handler adds its routes.
func buildAdmin(
	h *process.Process,
	cfg config.Config,
	errs *transport.ErrorTable,
	data *gamedata.Data,
	accounts *account.Module,
	characters *character.Module,
	items *item.Module,
	maps *world.Module,
) error {
	if !cfg.Admin.Enabled {
		return nil
	}
	admin := transport.NewAdmin(transport.AdminOptions{
		Validate: func(ctx context.Context, token string) (kernel.AccountID, error) {
			p, err := accounts.Validate(ctx, token)
			return p.AccountID, err
		},
		Log:    h.Logger("admin"),
		Errors: errs,
	},
		handlercharacter.AdminRoutes(handlercharacter.AdminDeps{Characters: characters, Items: items}),
		handlerworld.AdminRoutes(handlerworld.AdminDeps{Data: data, Characters: characters, World: maps, Items: items}),
	)
	h.AddListener("admin", cfg.Admin.Addr, admin)
	return nil
}

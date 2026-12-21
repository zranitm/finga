package wiring

import (
	"context"

	"finga/config"
	"finga/internal/application/account"
	"finga/internal/application/character"
	"finga/internal/application/item"
	"finga/internal/application/world"
	handlercharacter "finga/internal/handler/character"
	"finga/internal/handler/transport"
	"finga/internal/handler/transport/rest"
	handlerworld "finga/internal/handler/world"
	"finga/internal/model/gamedata"
	"finga/internal/model/kernel"
	"finga/internal/startup/process"
)

// buildAdmin serves the admin API on p, over the modules, if cfg enables it: each module's handler adds its routes.
func buildAdmin(
	p *process.Process,
	cfg config.Config,
	errs *transport.ErrorTable,
	data *gamedata.Data,
	accounts *account.Module,
	characters *character.Module,
	items *item.Module,
	maps *world.Module,
) {
	if !cfg.Admin.Enabled {
		return
	}
	admin := rest.NewAdmin(rest.AdminOptions{
		Validate: func(ctx context.Context, token string) (kernel.AccountID, error) {
			principal, err := accounts.Validate(ctx, token)
			return principal.AccountID, err
		},
		Log:    p.Logger("admin"),
		Errors: errs,
	},
		handlercharacter.AdminRoutes(handlercharacter.AdminDeps{Characters: characters, Items: items}),
		handlerworld.AdminRoutes(handlerworld.AdminDeps{Data: data, Characters: characters, World: maps, Items: items}),
	)
	p.AddListener("admin", cfg.Admin.Addr, admin)
}

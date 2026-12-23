package wiring

import (
	"context"
	"fmt"

	"finga/config"
	handleraccount "finga/internal/handler/account"
	handlercharacter "finga/internal/handler/character"
	handlereconomy "finga/internal/handler/economy"
	handleritem "finga/internal/handler/item"
	handlerpvp "finga/internal/handler/pvp"
	handlersocial "finga/internal/handler/social"
	"finga/internal/handler/transport"
	"finga/internal/handler/transport/rest"
	"finga/internal/handler/transport/ws"
	handlerworld "finga/internal/handler/world"
	metricstransport "finga/internal/infra/metrics/transport"
	"finga/internal/startup/process"
	"finga/pkg/ratelimit"
)

// The players' listener's name, as the logs show it.
const httpListener = "http"

// transportModules are the modules the transport serves, in the same process.
type transportModules struct {
	Account interface {
		handleraccount.Accounts
		rest.Sessions
	}
	Character handlercharacter.Characters
	Item      handleritem.Wardrobes
	Economy   handlereconomy.Economy
	World     interface {
		handlerworld.World
		handlersocial.Says
	}
	Social interface {
		handlersocial.Social
		handlersocial.Chat
	}
	Pvp interface {
		handlerpvp.Queue
		handlerpvp.Arena
	}
}

// buildTransport adds the players' side to p, the REST routes and the WebSocket at public, over mods and the players online.
func buildTransport(
	ctx context.Context,
	p *process.Process,
	cfg config.Config,
	errs *transport.ErrorTable,
	on onlineModule,
	mods transportModules,
) error {
	public := cfg.HTTP
	rec := p.Recorder("transport")
	p.TraceRoots(ws.EntryPoint)
	p.TraceRoots(rest.EntryPoint)
	log := p.Logger("transport")
	traffic, err := metricstransport.New(p.Registry())
	if err != nil {
		return fmt.Errorf("metrics: %w", err)
	}
	wsServer, err := ws.NewServer(on.Connections, ws.ServerOptions{
		HelloTimeout: cfg.WS.HelloTimeout,
		CommandQueue: cfg.WS.CommandQueue,
		Limits:       wsLimits(cfg.WS.Limits),
		Logger:       log,
		Panics:       rec,
		Traces:       p.Traces(),
		Errors:       errs,
		Observer:     traffic,
	},
		handleraccount.WSRoutes(on.Logins),
		handlereconomy.WSRoutes(mods.Economy),
		handlerpvp.WSRoutes(mods.Pvp),
		handlersocial.WSRoutes(mods.Social, mods.Social, mods.World),
		handlerworld.WSRoutes(mods.World, errs),
	)
	if err != nil {
		return fmt.Errorf("websocket routes: %w", err)
	}
	statuses, err := StatusTable(errs)
	if err != nil {
		return fmt.Errorf("status table: %w", err)
	}
	engine := rest.NewEngine()
	rest.Mount(engine, rest.Options{
		Logger:   log,
		Panics:   rec,
		Traces:   p.Traces(),
		Errors:   errs,
		Statuses: statuses,
		Observer: traffic,
		Sessions: mods.Account,
		Limit:    ratelimit.NewBuckets(cfg.HTTP.AccountLimit.PerSecond, cfg.HTTP.AccountLimit.Burst),
	},
		wsServer,
		handleraccount.RESTRoutes(mods.Account),
		handlercharacter.RESTRoutes(mods.Character),
		handleritem.RESTRoutes(mods.Item),
		handlerpvp.RESTRoutes(mods.Pvp),
	)
	p.AddListener(httpListener, public.Addr, engine)
	log.InfoContext(ctx, "built")
	return nil
}

// wsLimits are the configured limit groups' rates, as the transport reads them.
func wsLimits(limits map[string]config.WSLimit) map[string]ws.Rates {
	out := make(map[string]ws.Rates, len(limits))
	for group, l := range limits {
		out[group] = ws.Rates{PerSecond: l.PerSecond, Burst: l.Burst, PerTick: l.PerTick}
	}
	return out
}

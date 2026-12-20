package dependencies

import (
	"context"
	"fmt"

	"finga/config"
	handleraccount "finga/internal/handler/account"
	handlercharacter "finga/internal/handler/character"
	handleritem "finga/internal/handler/item"
	handlerpvp "finga/internal/handler/pvp"
	handlersocial "finga/internal/handler/social"
	"finga/internal/handler/transport"
	handlerworld "finga/internal/handler/world"
	metricsplayers "finga/internal/metrics/players"
	metricstransport "finga/internal/metrics/transport"
	"finga/internal/players"
	"finga/internal/process"
	"finga/internal/push"
	"finga/pkg/ratelimit"
)

// The players' listener's name, as the logs show it.
const httpListener = "http"

// transportModules are the modules the transport serves, in the same process.
type transportModules struct {
	Account interface {
		players.CommandsSessions
		players.KeeperSessions
		handleraccount.Accounts
		transport.Sessions
	}
	Character handlercharacter.Characters
	Item      interface {
		players.ConnectionsItems
		players.CommandsItems
		handleritem.Items
		handleritem.Wardrobes
	}
	World interface {
		players.ConnectionsWorld
		handlerworld.World
		handlersocial.Says
	}
	Social interface {
		players.ConnectionsSocial
		handlersocial.Social
		handlersocial.Chat
	}
	Pvp interface {
		players.ConnectionsPvp
		handlerpvp.Queue
		handlerpvp.Arena
	}
}

// buildTransport adds the players' side to p, the REST routes and the WebSocket at public, and the account's connection flows behind them, over mods; it returns the keeper, which the jobs run.
func buildTransport(
	ctx context.Context,
	p *process.Process,
	cfg config.Config,
	errs *transport.ErrorTable,
	router *push.Router,
	mods transportModules,
) (*players.Keeper, error) {
	public := cfg.HTTP
	rec := p.Recorder("transport")
	p.TraceRoots(transport.EntryPoint)
	log := p.Logger("transport")
	playersRec, playersLog := p.Recorder("players"), p.Logger("players")
	online, err := metricsplayers.New(p.Registry())
	if err != nil {
		return nil, fmt.Errorf("metrics: %w", err)
	}
	traffic, err := metricstransport.New(p.Registry())
	if err != nil {
		return nil, fmt.Errorf("metrics: %w", err)
	}
	sessions := players.NewConnections(
		players.ConnectionsDeps{
			World:    mods.World,
			Social:   mods.Social,
			Pvp:      mods.Pvp,
			Items:    mods.Item,
			Logger:   playersLog,
			Panics:   playersRec,
			Traces:   p.Traces(),
			Observer: online,
			Router:   router,
		},
		players.ConnectionsOptions{JoinTimeout: cfg.Players.Connections.JoinTimeout},
	)
	sendFlow := players.NewCommands(players.CommandsDeps{
		Sessions: mods.Account,
		Registry: sessions,
		Items:    mods.Item,
		Logger:   playersLog,
		Observer: online,
	}, players.CommandsOptions{JoinTimeout: cfg.Players.Connections.JoinTimeout})
	keeper := players.NewKeeper(players.KeeperDeps{
		Sessions: mods.Account,
		Registry: sessions,
		Logger:   playersLog,
		Panics:   playersRec,
	}, players.KeeperOptions{SessionCheckInterval: cfg.Players.Connections.CheckInterval})
	ws, err := transport.NewServer(sendFlow, transport.ServerOptions{
		HelloTimeout: cfg.WS.HelloTimeout,
		CommandQueue: cfg.WS.CommandQueue,
		Limits:       wsLimits(cfg.WS.Limits),
		Logger:       log,
		Panics:       rec,
		Traces:       p.Traces(),
		Errors:       errs,
		Observer:     traffic,
		Origins:      public.CORSOrigins,
	},
		handleraccount.WSRoutes(sendFlow),
		handleritem.WSRoutes(mods.Item, mods.World),
		handlerpvp.WSRoutes(mods.Pvp),
		handlersocial.WSRoutes(mods.Social, mods.Social, mods.World),
		handlerworld.WSRoutes(mods.World, errs),
	)
	if err != nil {
		return nil, fmt.Errorf("websocket routes: %w", err)
	}
	engine := transport.NewEngine()
	transport.Mount(engine, transport.RESTOptions{
		Origins:  public.CORSOrigins,
		Logger:   log,
		Panics:   rec,
		Traces:   p.Traces(),
		Errors:   errs,
		Observer: traffic,
		Sessions: mods.Account,
		Limit:    ratelimit.NewBuckets(cfg.HTTP.AccountLimit.PerSecond, cfg.HTTP.AccountLimit.Burst),
	},
		ws,
		handleraccount.RESTRoutes(mods.Account),
		handlercharacter.RESTRoutes(mods.Character),
		handleritem.RESTRoutes(mods.Item),
		handlerpvp.RESTRoutes(mods.Pvp),
	)
	p.AddListener(httpListener, public.Addr, engine)
	log.InfoContext(ctx, "built")
	return keeper, nil
}

// wsLimits are the configured limit groups' rates, as the transport reads them.
func wsLimits(limits map[string]config.WSLimit) map[string]transport.Rates {
	out := make(map[string]transport.Rates, len(limits))
	for group, l := range limits {
		out[group] = transport.Rates{PerSecond: l.PerSecond, Burst: l.Burst, PerTick: l.PerTick}
	}
	return out
}

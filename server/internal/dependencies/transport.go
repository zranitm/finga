package dependencies

import (
	"context"
	"fmt"

	"finga/internal/process"

	"finga/config"
	adapter "finga/internal/adapter/account"
	application "finga/internal/application/account"
	handleraccount "finga/internal/handler/account"
	handlercharacter "finga/internal/handler/character"
	handleritem "finga/internal/handler/item"
	handlerpvp "finga/internal/handler/pvp"
	handlersocial "finga/internal/handler/social"
	"finga/internal/handler/transport"
	handlerworld "finga/internal/handler/world"
	metricsaccount "finga/internal/metrics/account"
	metricstransport "finga/internal/metrics/transport"
	pushaccount "finga/internal/push/account"
	pushitem "finga/internal/push/item"
	pushpvp "finga/internal/push/pvp"
	pushworld "finga/internal/push/world"
	"finga/internal/wire"
	"finga/pkg/ratelimit"
	"finga/pkg/runner"
	"finga/pkg/uuidv7"
)

// The players' listener's name, as the logs show it.
const httpListener = "http"

// transportModules are the modules the transport serves, in the same process.
type transportModules struct {
	Account interface {
		adapter.OwnModule
		handleraccount.Accounts
		transport.Sessions
	}
	Character handlercharacter.Characters
	Item      interface {
		adapter.ItemModule
		handleritem.Items
		handleritem.Wardrobes
	}
	World interface {
		adapter.WorldModule
		handlerworld.World
	}
	Social interface {
		adapter.SocialModule
		handlersocial.Social
	}
	Pvp interface {
		adapter.PvpModule
		handlerpvp.Queue
		handlerpvp.Arena
	}
}

// buildTransport adds the players' side to h, the REST routes and the WebSocket at public, and the account's connection flows behind them, over mods; push cuts each frame for its players.
func buildTransport(
	ctx context.Context,
	h *process.Process,
	cfg config.Config,
	errs *transport.ErrorTable,
	mods transportModules,
	push pushworld.Push,
) error {
	public := cfg.HTTP
	rec, err := h.Recorder("transport")
	if err != nil {
		return err
	}
	entries := transport.NewEntries()
	h.TraceRoots(func(span string) bool { return transport.HTTPEntryPoint(span) || entries.Point(span) })
	log := h.Logger("transport")
	online, err := metricsaccount.New(h.Registry())
	if err != nil {
		return fmt.Errorf("metrics: %w", err)
	}
	socket, err := metricstransport.New(h.Registry())
	if err != nil {
		return fmt.Errorf("metrics: %w", err)
	}
	guard, world, social, items := adapter.NewGuard(
		mods.Account,
	), adapter.NewWorld(
		mods.World,
		log,
		rec,
		push,
	), adapter.NewSocial(
		mods.Social,
		log,
		rec,
	), adapter.NewItems(
		mods.Item,
	)
	matches := adapter.NewPvp(mods.Pvp, log, rec)
	sessions := application.NewConnections(
		application.ConnectionsDeps{
			World:    world,
			Social:   social,
			Pvp:      matches,
			Items:    items,
			Logger:   log,
			Panics:   rec,
			Traces:   h.Traces(),
			Observer: online,
		},
		application.ConnectionsOptions{Node: uuidv7.NewString(), JoinTimeout: cfg.Account.Connections.JoinTimeout},
	)
	sendFlow := application.NewCommands(application.CommandsDeps{
		Sessions: guard,
		Registry: sessions,
		World:    world,
		Social:   social,
		Items:    items,
		Logger:   log,
		Observer: online,
	}, application.CommandsOptions{JoinTimeout: cfg.Account.Connections.JoinTimeout})
	pushFlow := application.NewStreams(application.StreamsDeps{
		Sessions: guard,
		Registry: sessions,
		World:    world,
		Social:   social,
		Pvp:      matches,
		Account:  adapter.NewSessionEnds(mods.Account, log, rec),
		Logger:   log,
		Panics:   rec,
		Traces:   h.Traces(),
	}, application.StreamsOptions{SessionCheckInterval: cfg.Account.Connections.CheckInterval})
	handlers := transport.Handlers{
		handleraccount.Handler(mods.Account, sendFlow),
		handlercharacter.Handler(mods.Character),
		handleritem.Handler(mods.Item, mods.Item, mods.World),
		handlerpvp.Handler(mods.Pvp, mods.Pvp),
		handlersocial.Handler(mods.Social, sendFlow),
		handlerworld.Handler(mods.World, errs),
	}
	welcomes := wire.NewWelcomes()
	pushaccount.Welcome(welcomes)
	pushitem.Welcome(welcomes)
	pushpvp.Welcome(welcomes)
	pushworld.Welcome(welcomes)
	ws, err := transport.NewServer(sendFlow, transport.ServerOptions{
		Origins:      public.CORSOrigins,
		HelloTimeout: cfg.WS.HelloTimeout,
		CommandQueue: cfg.WS.CommandQueue,
		Limits:       wsLimits(cfg.WS.Limits),
		Observer:     socket,
		Logger:       log,
		Panics:       rec,
		Traces:       h.Traces(),
		Entries:      entries,
		Errors:       errs,
	}, welcomes, handlers.Routes()...)
	if err != nil {
		return fmt.Errorf("websocket routes: %w", err)
	}
	h.AddListener(httpListener, public.Addr, transport.NewRouter(transport.HTTPRoutes{
		API: transport.MountREST(transport.RESTOptions{
			Sessions:    mods.Account,
			Logger:      log,
			CORSOrigins: public.CORSOrigins,
			Panics:      rec,
			Traces:      h.Traces(),
			Requests:    socket,
			Limit:       ratelimit.NewBuckets(cfg.HTTP.AccountLimit.PerSecond, cfg.HTTP.AccountLimit.Burst),
			Errors:      errs,
		}, handlers.REST()...),
		WS: ws,
	}))
	h.Task("transport", rec, "streams", pushFlow.Run, runner.Restartable)
	h.OnDrain(pushFlow.Drain)
	log.InfoContext(ctx, "built")
	return nil
}

// wsLimits are the configured limit groups' rates, as the transport reads them.
func wsLimits(limits map[string]config.WSLimit) map[string]transport.Rates {
	out := make(map[string]transport.Rates, len(limits))
	for group, l := range limits {
		out[group] = transport.Rates{PerSecond: l.PerSecond, Burst: l.Burst, PerTick: l.PerTick}
	}
	return out
}

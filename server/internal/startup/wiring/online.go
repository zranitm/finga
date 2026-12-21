package wiring

import (
	"fmt"

	"finga/config"
	"finga/internal/application/online"
	metricsplayers "finga/internal/infra/metrics/players"
	"finga/internal/infra/push"
	"finga/internal/startup/process"
)

// onlineModules are the modules the players' connections run over.
type onlineModules struct {
	Account interface {
		online.LoginsSessions
		online.KeeperSessions
	}
	Item interface {
		online.ConnectionsItems
		online.LoginsItems
	}
	World  online.ConnectionsWorld
	Social online.ConnectionsSocial
	Pvp    online.ConnectionsPvp
}

// onlineModule is the players online: their connections, the Hello that opens them, and the keeper the jobs run.
type onlineModule struct {
	Connections *online.Connections
	Logins      *online.Logins
	Keeper      *online.Keeper
}

// buildOnline builds the players' connections over mods, found by pushes through router.
func buildOnline(p *process.Process, cfg config.Config, router *push.Router, mods onlineModules) (onlineModule, error) {
	rec, log := p.Recorder("online"), p.Logger("online")
	obs, err := metricsplayers.New(p.Registry())
	if err != nil {
		return onlineModule{}, fmt.Errorf("metrics: %w", err)
	}
	sessions := online.NewConnections(
		online.ConnectionsDeps{
			World:    mods.World,
			Social:   mods.Social,
			Pvp:      mods.Pvp,
			Items:    mods.Item,
			Logger:   log,
			Panics:   rec,
			Traces:   p.Traces(),
			Observer: obs,
			Book:     router,
		},
		online.ConnectionsOptions{JoinTimeout: cfg.Players.Connections.JoinTimeout},
	)
	return onlineModule{
		Connections: sessions,
		Logins: online.NewLogins(online.LoginsDeps{
			Sessions: mods.Account,
			Registry: sessions,
			Items:    mods.Item,
			Logger:   log,
		}, online.LoginsOptions{JoinTimeout: cfg.Players.Connections.JoinTimeout}),
		Keeper: online.NewKeeper(online.KeeperDeps{
			Sessions: mods.Account,
			Registry: sessions,
			Logger:   log,
			Panics:   rec,
		}),
	}, nil
}

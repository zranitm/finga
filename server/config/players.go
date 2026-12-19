package config

import "time"

// Players is the players' section of config/config.yaml; FINGA_PLAYERS_<PATH> overrides a key.
type Players struct {
	Connections PlayersConnections `mapstructure:"connections"`
}

// PlayersConnections is how the server keeps its players' live connections.
type PlayersConnections struct {
	JoinTimeout   time.Duration `mapstructure:"join_timeout" validate:"gt=0"`   // a Hello's or a rejoin's whole join, retries included
	CheckInterval time.Duration `mapstructure:"check_interval" validate:"gt=0"` // how often every session is checked with the account module
}

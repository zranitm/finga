package config

import "time"

// WS is how each WebSocket connection runs; FINGA_WS_<PATH> overrides a key.
type WS struct {
	HelloTimeout time.Duration `mapstructure:"hello_timeout" validate:"gt=0"`
	CommandQueue int           `mapstructure:"command_queue" validate:"min=1"`
	// Limits is each group of messages' token bucket, per connection, by the group's name (see handler/transport).
	Limits map[string]WSLimit `mapstructure:"limits" validate:"required,dive"`
}

// WSLimit is how fast one group of a connection's messages may come: PerSecond refilling up to Burst, or PerTick, the
// world's tick rate times it, for the group that follows the world's clock.
type WSLimit struct {
	PerSecond float64 `mapstructure:"per_second" validate:"required_without=PerTick,gte=0"`
	Burst     int     `mapstructure:"burst"      validate:"required_with=PerSecond,gte=0"`
	PerTick   float64 `mapstructure:"per_tick"   validate:"required_without=PerSecond,gte=0"`
}

// HTTP is where the server serves players, and how hard each account may call the REST API there; FINGA_HTTP_<PATH> overrides a key.
type HTTP struct {
	Addr         string       `mapstructure:"addr" validate:"required"`
	CORSOrigins  []string     `mapstructure:"cors_origins" validate:"dive,url"`
	AccountLimit AccountLimit `mapstructure:"account_limit"`
}

// AccountLimit is how fast each account may call the REST API once logged in: a token bucket refilling PerSecond, up to Burst.
type AccountLimit struct {
	PerSecond float64 `mapstructure:"per_second" validate:"gt=0"`
	Burst     int     `mapstructure:"burst" validate:"min=1"`
}

package account

import (
	"context"
	"fmt"

	"finga/internal/model/kernel/failure"

	model "finga/internal/model/account"
	"finga/internal/model/kernel"
)

// Open starts the session of the connection named connID, which the handler passes to every use case.
func (g *Commands) Open(connID string, o Outbox) *Connection {
	return g.sessions.Open(connID, o)
}

// Hello joins the connection's character and sends Welcome; failure.ErrHelloRejected means a bad token or character.
func (g *Commands) Hello(ctx context.Context, s *Connection, token string, charID kernel.CharacterID) error {
	ctx, cancel := context.WithTimeout(ctx, g.opts.JoinTimeout)
	defer cancel()
	p, err := g.deps.Sessions.Validate(ctx, token)
	if err != nil {
		if failure.PublicOf(err) == kernel.ErrUnauthenticated.Public() {
			return fmt.Errorf("%w: %w", kernel.ErrHelloRejected, err)
		}
		g.deps.Logger.WarnContext(ctx, "token check failed", "err", err)
		return fmt.Errorf("validate: %w", err) // the account module is down: the client keeps its token and retries
	}

	join, err := g.sessions.Join(ctx, s, p.AccountID, p.SessionID, charID)
	if err != nil {
		if failure.PublicOf(err) == kernel.ErrCharacterNotFound.Public() {
			return fmt.Errorf("%w: %w", kernel.ErrHelloRejected, err)
		}
		g.deps.Logger.ErrorContext(ctx, "join failed", "character_id", charID, "err", err)
		return fmt.Errorf("join: %w", err)
	}
	defer join.Release() // a failure or a panic before Finish gives the join up
	welcome, err := g.sessions.Welcome(ctx, charID, join.Joined)
	if err != nil {
		g.deps.Logger.ErrorContext(ctx, "welcome failed", "character_id", charID, "err", err)
		return fmt.Errorf("welcome: %w", err)
	}
	if err := g.deps.Items.ClearBuyBack(
		ctx,
		charID,
	); err != nil { // what it sold stays out of reach until the next login, which tries again; a rejoin keeps it
		g.deps.Logger.WarnContext(
			ctx,
			"a login left its buy-back list for the next to clear",
			"character_id",
			charID,
			"err",
			err,
		)
	}
	// Last, so a Hello that fails before here leaves the client's token as it was.
	welcome.Token, err = g.rotate(ctx, p.SessionID)
	if err != nil {
		if failure.PublicOf(err) == kernel.ErrUnauthenticated.Public() {
			return fmt.Errorf("%w: %w", kernel.ErrHelloRejected, err)
		}
		g.deps.Logger.ErrorContext(ctx, "token rotation failed", "session_id", p.SessionID, "err", err)
		return fmt.Errorf("rotate: %w", err)
	}

	// The newest connection wins.
	for _, older := range join.Finish(welcome.Player, welcome) {
		older.End(model.EndLoggedInElsewhere)
	}
	g.sessions.Register(s)
	g.deps.Observer.OnlineChanged(1)
	g.deps.Logger.InfoContext(ctx, "ws joined", "conn", s.ConnID(), "character_id", charID, "map_id", join.Joined.MapID)
	return nil
}

// rotate has its own budget: a join that retried may have spent the Hello's.
func (g *Commands) rotate(ctx context.Context, sessionID kernel.SessionID) (string, error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), rotateTimeout)
	defer cancel()
	return g.deps.Sessions.Rotate(ctx, sessionID)
}

// Closed ends a session once its connection closed and none of its commands still runs.
func (g *Commands) Closed(s *Connection) {
	if g.sessions.Close(s) {
		g.deps.Observer.OnlineChanged(-1)
	}
}

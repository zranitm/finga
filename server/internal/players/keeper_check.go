package players

import (
	"context"
	"errors"
	"time"

	"golang.org/x/sync/errgroup"

	"finga/internal/model/kernel"
	model "finga/internal/model/players"
	"finga/pkg/panics"
)

// The session check's limits: a slow account module delays the round, never stops it.
const (
	checkTimeout = 5 * time.Second
	checksAtOnce = 16
)

// CheckSessions ends the player sessions whose login session has ended, which the account module says of each; a failed check ends none.
func (g *Keeper) CheckSessions(ctx context.Context) {
	var round errgroup.Group
	round.SetLimit(checksAtOnce)
	for _, s := range g.sessions.LoggedIn() {
		round.Go(func() error {
			g.deps.Panics.Do(ctx, panics.FlowJob, func() {
				ctx, cancel := context.WithTimeout(ctx, checkTimeout)
				defer cancel()
				err := g.deps.Sessions.Check(ctx, s.LoginSession())
				switch {
				case err == nil:
				case errors.Is(err, kernel.ErrUnauthenticated):
					s.End(model.EndSessionExpired)
				default:
					g.deps.Logger.WarnContext(ctx, "session check failed", "session_id", s.LoginSession(), "err", err)
				}
			}, "job", "session_check")
			return nil
		})
	}
	_ = round.Wait()
}

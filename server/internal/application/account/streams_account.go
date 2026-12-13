package account

import (
	"context"
	"time"

	"finga/internal/model/kernel"
	"finga/internal/model/kernel/failure"

	"golang.org/x/sync/errgroup"

	model "finga/internal/model/account"
	"finga/pkg/panics"
)

// sessionEnded ends the player session of a login session or account that ended.
func (g *Streams) sessionEnded(ev model.SessionEnd) {
	switch ev := ev.(type) {
	case model.SessionRevoked:
		if s := g.sessions.BySession(ev.Session); s != nil {
			s.End(model.EndSessionExpired)
		}
	case model.SessionsRevoked:
		s := g.sessions.ByAccount(ev.Account)
		if s == nil {
			return
		}
		why := model.EndSessionExpired
		if ev.NewLogin {
			why = model.EndLoggedInElsewhere
		}
		s.End(why)
	}
}

func (g *Streams) checkSessionsEvery(ctx context.Context) {
	ticker := time.NewTicker(g.opts.SessionCheckInterval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			g.checkSessions(ctx)
		}
	}
}

// The session check's limits: a slow account module delays the round, never stops it.
const (
	checkTimeout = 5 * time.Second
	checksAtOnce = 16
)

// checkSessions ends player sessions whose login session ended while the stream was broken; a failed check ends none.
func (g *Streams) checkSessions(ctx context.Context) {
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
				case failure.PublicOf(err) == kernel.ErrUnauthenticated.Public():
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

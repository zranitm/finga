package world

import (
	"context"
	"errors"
	"fmt"

	"finga/internal/application/world/instance"
	model "finga/internal/model/world"
	"finga/internal/shared/kernel"
	"finga/pkg/transient"
)

// Leave takes the character off its map, even mid-transfer, if conn holds it, under the character's lock; it returns once its checkpoint is queued.
func (w *World) Leave(ctx context.Context, id kernel.CharacterID, conn string) error {
	unlock, err := w.locks.Lock(ctx, id)
	if err != nil {
		return err
	}
	defer unlock()
	_, _, err = w.takeOff(ctx, id, func(p presence) bool { return p.conn == conn })
	return err
}

// Drop is conn's drop, its tab closed or its network gone, which the server can't tell apart: a match fighter's place is held for the mode's reconnect (pvp.md section 4), and anywhere else, or past what a match holds, it's a Leave.
func (w *World) Drop(ctx context.Context, id kernel.CharacterID, conn string) error {
	unlock, err := w.locks.Lock(ctx, id)
	if err != nil {
		return err
	}
	defer unlock()
	if w.hold(ctx, id, conn) {
		return nil
	}
	_, _, err = w.takeOff(ctx, id, func(p presence) bool { return p.conn == conn })
	return err
}

// hold has the character's match hold their place through conn's drop; false off a match, or where the match holds none. The caller holds the character's lock.
func (w *World) hold(ctx context.Context, id kernel.CharacterID, conn string) bool {
	p, ok := w.presences.at(id, conn)
	if _, fighting := w.fighting.of(id); !ok || !fighting { // most drops are off a match, and skip asking a map
		return false
	}
	answerCtx, cancel := answerOf(ctx)
	defer cancel()
	var held bool
	err := whileBusy(answerCtx, func() (err error) {
		held, err = p.inst.Hold(answerCtx, id, conn)
		return err
	})
	return err == nil && held
}

// Wait runs a command whose caller waits for its outcome, so one it can't take is unavailable, for the caller to retry.
func (w *World) Wait(id kernel.CharacterID, conn string, run func(*instance.Instance) error) error {
	at, ok := w.presences.at(id, conn)
	if !ok {
		return fmt.Errorf("%w: the connection doesn't hold the character", transient.ErrUnavailable)
	}
	err := run(at.inst)
	if errors.Is(err, kernel.ErrMapBusy) {
		return fmt.Errorf("%w: the map's inbox is full", transient.ErrUnavailable)
	}
	return err
}

// Post posts to the character's map; one from a connection not holding the character is ignored, not an error.
func (w *World) Post(id kernel.CharacterID, conn string, post func(*instance.Instance) error) error {
	at, ok := w.presences.at(id, conn)
	if !ok {
		return nil
	}
	return post(at.inst)
}

// Sold tells the seller of a sale of their listing, if they are on a map; a player who is not hears of it from the Sold list and the wallet at the next login. It never waits.
func (w *World) Sold(n model.SoldNotice) {
	at, ok := w.presences.get(n.Seller)
	if !ok {
		return
	}
	if err := at.inst.TellSold(n); err != nil {
		w.deps.Logger.Warn(
			"a seller was not told of a sale: their map couldn't take it",
			"character_id",
			n.Seller,
			"err",
			err,
		)
	}
}

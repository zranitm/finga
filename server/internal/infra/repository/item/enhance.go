package item

import (
	"context"

	"github.com/google/uuid"

	"finga/internal/infra/repository/item/internal/db"
	model "finga/internal/model/item"
	"finga/pkg/dbx"
)

type tries struct {
	q   *db.Queries
	now dbx.Stamp
}

// RecordEnhanceTry keeps a forge try, with its chances and rolls.
func (t tries) RecordEnhanceTry(ctx context.Context, x model.EnhanceTry) error {
	var breakRoll *int16
	if x.BreakRoll != nil {
		r := int16(*x.BreakRoll) //nolint:gosec // a roll is 0 to 99
		breakRoll = &r
	}
	return t.q.InsertEnhanceTry(ctx, db.InsertEnhanceTryParams{
		KeyID:       x.Key,
		CharacterID: uuid.UUID(x.Character),
		ItemID:      uuid.UUID(x.Item),
		TemplateID:  x.Template,
		FromLevel: int16(
			x.From,
		),
		Result:      string(x.Result),
		Chance:      int16(x.Chance),
		Roll:        int16(x.Roll),
		BreakChance: int16(x.BreakChance),
		BreakRoll:   breakRoll, //nolint:gosec // levels, chances and rolls are small
		Gold:        x.Gold,
		Stone:       x.Stone,
		Stones:      int16(x.Stones),
		Essence:     x.Essence,
		TriedAt:     x.TriedAt,
		Now:         t.now, //nolint:gosec // stones are 1 to 5
	})
}

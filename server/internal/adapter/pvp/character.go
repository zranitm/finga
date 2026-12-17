package pvp

import (
	"context"

	"finga/internal/application/character"
	"finga/internal/model/kernel"
	model "finga/internal/model/pvp"
)

// CharacterModule is the character module as the pvp module reads it.
type CharacterModule interface {
	Find(ctx context.Context, ids []kernel.CharacterID) ([]character.Character, error)
	Owned(ctx context.Context, id kernel.CharacterID, account kernel.AccountID) (character.Character, error)
	Skills(ctx context.Context, id kernel.CharacterID) ([]character.SkillPoints, error)
}

// Characters is the character module as pvp's port.
type Characters struct{ c CharacterModule }

// NewCharacters adapts c.
func NewCharacters(c CharacterModule) Characters { return Characters{c: c} }

// Character is a character as pvp reads them, of any account: whose, their class, and their world bar and the
// traits they chose; ErrCharacterNotFound for none.
func (c Characters) Character(ctx context.Context, id kernel.CharacterID) (model.Character, error) {
	found, err := c.c.Find(ctx, []kernel.CharacterID{id})
	if err != nil {
		return model.Character{}, err
	}
	if len(found) == 0 {
		return model.Character{}, kernel.ErrCharacterNotFound
	}
	return c.read(ctx, found[0])
}

// Owned is one of the account's characters as Character reads them, by the character module's own check;
// another account's is ErrCharacterNotFound.
func (c Characters) Owned(
	ctx context.Context,
	account kernel.AccountID,
	id kernel.CharacterID,
) (model.Character, error) {
	ch, err := c.c.Owned(ctx, id, account)
	if err != nil {
		return model.Character{}, err
	}
	return c.read(ctx, ch)
}

func (c Characters) read(ctx context.Context, ch character.Character) (model.Character, error) {
	skills, err := c.c.Skills(ctx, ch.ID)
	if err != nil {
		return model.Character{}, err
	}
	out := model.Character{
		Account: ch.AccountID,
		Class:   ch.Class,
		Bar:     ch.SkillBar,
		Traits:  map[string]string{},
	}
	for _, s := range skills {
		if s.Trait != "" {
			out.Traits[s.ID] = s.Trait
		}
	}
	return out, nil
}

// Names are the characters by id, those that exist.
func (c Characters) Names(ctx context.Context, ids []kernel.CharacterID) (map[kernel.CharacterID]model.Named, error) {
	found, err := c.c.Find(ctx, ids)
	out := make(map[kernel.CharacterID]model.Named, len(found))
	for _, f := range found {
		out[f.ID] = model.Named{Name: f.Name, Class: f.Class}
	}
	return out, err
}

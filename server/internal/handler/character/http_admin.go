package character

import (
	"context"
	"fmt"
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"

	"finga/internal/application/character"
	"finga/internal/application/item"
	"finga/internal/handler/adminapi"
	"finga/internal/handler/transport"
	"finga/internal/shared/kernel"
)

// Characters reads a character, which its account owns.
type adminCharacters interface {
	Load(ctx context.Context, id kernel.CharacterID, account kernel.AccountID) (character.Loaded, error)
}

// adminItems reads and grants a character's items, and unlocks its account's wardrobe.
type adminItems interface {
	Inventory(ctx context.Context, owner kernel.CharacterID) (item.Inventory, error)
	Add(ctx context.Context, actor item.Actor, r item.AddRequest) (item.Result, error)
	UnlockPieces(ctx context.Context, account kernel.AccountID, pieces []string) ([]string, error)
	AddMany(ctx context.Context, actor item.Actor, drops []item.AddRequest) (item.Batch, error)
}

// AdminDeps are what the character's admin routes call: the character, which item's inventory the routes read and grant into.
type AdminDeps struct {
	Characters adminCharacters
	Items      adminItems
}

// adminRoutes serves a character's progress and items to the admin API.
type adminRoutes struct {
	AdminDeps
	admin *transport.Admin
}

// AdminRoutes adds the character's admin routes: its progress, and the items it holds and is granted. They sit here because the character's use cases call the item's, and these routes call both.
func AdminRoutes(d AdminDeps) transport.AdminRoutes {
	return func(a *transport.Admin) {
		s := &adminRoutes{AdminDeps: d, admin: a}
		a.Handle(http.MethodGet, adminapi.PathCharacter, s.character)
		a.Handle(http.MethodGet, adminapi.PathItems, s.items)
		a.Handle(http.MethodPost, adminapi.PathItems, s.grant)
		a.Handle(http.MethodPost, adminapi.PathPieces, s.pieces)
		a.Handle(http.MethodPost, adminapi.PathGold, s.gold)
	}
}

func (s *adminRoutes) character(c *gin.Context) {
	id, _, loaded, err := transport.AdminOwned(c, s.Characters.Load)
	if err != nil {
		s.admin.Fail(c, err)
		return
	}
	ch := loaded.Character
	skills := make(map[string]int, len(loaded.Skills))
	for _, sk := range loaded.Skills {
		skills[sk.ID] = sk.Points
	}
	found := make([]string, len(loaded.Waypoints))
	for i, wp := range loaded.Waypoints {
		found[i] = wp.ID
	}
	inv, err := s.Items.Inventory(c.Request.Context(), id)
	if err != nil {
		s.admin.Fail(c, err)
		return
	}
	transport.WriteJSON(
		c,
		http.StatusOK,
		adminapi.Character{
			Class:              string(ch.Class),
			Level:              ch.Level,
			UnspentPoints:      ch.UnspentPoints,
			UnspentSkillPoints: ch.UnspentSkillPoints,
			Skills:             skills,
			Waypoints:          found,
			Gold:               inv.Gold,
		},
	)
}

func (s *adminRoutes) items(c *gin.Context) {
	id, _, _, err := transport.AdminOwned(c, s.Characters.Load)
	if err != nil {
		s.admin.Fail(c, err)
		return
	}
	inv, err := s.Items.Inventory(c.Request.Context(), id)
	if err != nil {
		s.admin.Fail(c, err)
		return
	}
	out := make([]adminapi.Item, len(inv.Items))
	for i, it := range inv.Items {
		out[i] = adminapi.Item{
			ID:          it.ID.String(),
			Template:    it.TemplateID,
			Quantity:    it.Quantity,
			EquipSlot:   it.EquipSlot,
			Enhancement: it.Enhancement,
		}
	}
	transport.WriteJSON(c, http.StatusOK, out)
}

func (s *adminRoutes) grant(c *gin.Context) {
	id, account, _, err := transport.AdminOwned(c, s.Characters.Load)
	if err != nil {
		s.admin.Fail(c, err)
		return
	}
	var g adminapi.Grant
	if err := transport.AdminDecode(c, &g); err != nil {
		s.admin.Fail(c, err)
		return
	}
	key, err := uuid.Parse(g.Key)
	if err != nil {
		s.admin.Fail(c, fmt.Errorf("%w: key: %w", transport.ErrAdminBadBody, err))
		return
	}
	if _, err := s.Items.Add(c.Request.Context(), item.Actor{Account: account, Character: id}, item.AddRequest{
		Key:        g.Key,
		TemplateID: g.Template,
		Quantity:   g.Quantity,
		Cause:      item.Cause{Type: item.CauseDrop, ID: key},
		Stats:      g.Roll,
	}); err != nil {
		s.admin.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (s *adminRoutes) pieces(c *gin.Context) {
	_, account, _, err := transport.AdminOwned(c, s.Characters.Load)
	if err != nil {
		s.admin.Fail(c, err)
		return
	}
	var in adminapi.Pieces
	if err := transport.AdminDecode(c, &in); err != nil {
		s.admin.Fail(c, err)
		return
	}
	added, err := s.Items.UnlockPieces(c.Request.Context(), account, in.IDs)
	if kernel.IsRule(err) { // a piece the data doesn't have: the caller's body
		err = fmt.Errorf("%w: %w", transport.ErrAdminBadBody, err)
	}
	if err != nil {
		s.admin.Fail(c, err)
		return
	}
	transport.WriteJSON(c, http.StatusOK, adminapi.Unlocked{Added: len(added)})
}

// gold credits a character's wallet as a drop does, once under its key: a retried call changes nothing.
func (s *adminRoutes) gold(c *gin.Context) {
	id, account, _, err := transport.AdminOwned(c, s.Characters.Load)
	if err != nil {
		s.admin.Fail(c, err)
		return
	}
	var in adminapi.GoldGrant
	if err := transport.AdminDecode(c, &in); err != nil {
		s.admin.Fail(c, err)
		return
	}
	key, err := uuid.Parse(in.Key)
	if err != nil || in.Amount < 1 {
		s.admin.Fail(c, fmt.Errorf("%w: a key and a positive amount", transport.ErrAdminBadBody))
		return
	}
	batch, err := s.Items.AddMany(
		c.Request.Context(),
		item.Actor{Account: account, Character: id},
		[]item.AddRequest{
			{Key: in.Key, Gold: in.Amount, GoldCause: item.GoldDrop, Cause: item.Cause{Type: item.CauseDrop, ID: key}},
		},
	)
	if err == nil && len(batch.Outcomes) == 1 {
		err = batch.Outcomes[0].Err
	}
	if err != nil {
		s.admin.Fail(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

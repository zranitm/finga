package item

import (
	"context"
	"fmt"
	"testing"

	"github.com/google/uuid"

	application "finga/internal/application/item"
	model "finga/internal/model/item"
	"finga/internal/repository/dbtest"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
	"finga/internal/shared/progression"
	"finga/pkg/uuidv7"
)

// The joined reads decode a roll by its column names through ItemStats' JSON tags, so each must read what the typed mapping of the same row does.
func TestTheJoinedReadsGiveTheRollTheTypedMappingDoes(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	pool := dbtest.DB(t)
	store := NewPostgres(pool, nil)
	seller := kernel.NewCharacterID()
	rolled := progression.ItemStats{
		STR:             1,
		DEX:             2,
		INT:             3,
		AGI:             4,
		VIT:             5,
		PhysicalAttack:  6,
		MagicAttack:     7,
		PhysicalDefense: 8,
		MagicDefense:    9,
		MaxHP:           10,
		Accuracy:        11,
		Evasion:         12,
		CritRate:        13,
		CritDamage:      14,
		Penetration:     15,
		HPRegen:         16,
		CooldownSpeed:   17,
		MoveSpeed:       18,
	}
	sword := model.Item{
		ID:         kernel.NewItemID(),
		TemplateID: "wooden_sword",
		Owner:      seller,
		Tab:        gamedata.Equip,
		Slot:       0,
		Quantity:   1,
		Stats:      &rolled,
	}
	listing := model.Listing{
		ID:       uuidv7.New(),
		Seller:   seller,
		Item:     sword.ID,
		Template: sword.TemplateID,
		Quantity: 1,
		Price:    100,
		Kind:     "weapon",
		Name:     "wooden sword",
		ListedAt: t0,
		Expires:  t0.AddDate(10, 0, 0),
	}
	sale := model.ShopSale{
		ID:       uuidv7.New(),
		Key:      uuidv7.New(),
		Owner:    seller,
		Item:     sword.ID,
		Template: sword.TemplateID,
		Quantity: 1,
		Price:    5,
		SoldAt:   t0,
	}
	err := store.InTx(ctx, func(uow application.UnitOfWork) error {
		if err := uow.Items().Insert(ctx, sword); err != nil {
			return err
		}
		if err := uow.Market().Insert(ctx, listing); err != nil {
			return err
		}
		if err := uow.Market().SetCollect(ctx, sword.ID); err != nil {
			return err
		}
		return uow.Sales().Record(ctx, sale)
	})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := store.q.ListRolls(ctx, []uuid.UUID{uuid.UUID(sword.ID)})
	if err != nil || len(rows) != 1 {
		t.Fatalf("the roll: %v, %d rows", err, len(rows))
	}
	typed := statsOf(rows[0])
	if *typed != rolled {
		t.Fatalf("the typed mapping read %+v, want %+v", *typed, rolled)
	}

	reads := map[string]func() (*progression.ItemStats, error){
		"Listings": func() (*progression.ItemStats, error) {
			got, err := store.Listings(ctx, model.Search{Name: "wooden sword", PageSize: 10})
			if err != nil || len(got) != 1 {
				return nil, errOf(err, len(got))
			}
			return got[0].Stats, nil
		},
		"MyListings": func() (*progression.ItemStats, error) {
			got, err := store.MyListings(ctx, seller, 10)
			if err != nil || len(got) != 1 {
				return nil, errOf(err, len(got))
			}
			return got[0].Stats, nil
		},
		"Waiting": func() (*progression.ItemStats, error) {
			got, err := store.Waiting(ctx, seller)
			if err != nil || len(got) != 1 {
				return nil, errOf(err, len(got))
			}
			return got[0].Stats, nil
		},
		"OpenSales": func() (*progression.ItemStats, error) {
			got, err := store.OpenSales(ctx, seller, 10)
			if err != nil || len(got) != 1 {
				return nil, errOf(err, len(got))
			}
			return got[0].Stats, nil
		},
	}
	for name, read := range reads {
		t.Run(name, func(t *testing.T) {
			got, err := read()
			if err != nil {
				t.Fatal(err)
			}
			if got == nil || *got != *typed {
				t.Fatalf("read %+v, want %+v as the typed mapping gives", got, typed)
			}
		})
	}
}

func errOf(err error, n int) error {
	if err != nil {
		return err
	}
	return fmt.Errorf("want one row, got %d", n)
}

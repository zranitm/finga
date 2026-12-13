package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"

	clientv1 "finga/api/gen/client/v1"
	"finga/internal/handler/adminapi"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
	"finga/internal/shared/progression"
	"finga/pkg/uuidv7"
)

// seeder keeps the test accounts: the player's paths where there are some, the game's admin API where there are none.
type seeder struct {
	data     *gamedata.Data
	gw       server
	admin    adminapi.Client
	password string
}

// keep makes t's account and character as plan has them, doing only what is still undone, so an account already kept changes nothing: what it did, for the log.
func (s seeder) keep(ctx context.Context, t tester) (string, error) {
	sd, err := plan(s.data, t)
	if err != nil {
		return "", err
	}
	made, err := s.gw.SignUp(ctx, t.username, s.password)
	if err != nil {
		return "", fmt.Errorf("sign up: %w", err)
	}
	token, err := s.gw.login(ctx, t.username, s.password)
	if err != nil {
		return "", fmt.Errorf("log in: %w", err)
	}
	ch, err := s.gw.character(ctx, token, t.name)
	if err != nil {
		return "", fmt.Errorf("character: %w", err)
	}
	id := ch.ID
	did := "kept"
	if made {
		did = "made"
	}
	loaded, err := s.admin.Character(ctx, token, id)
	if err != nil {
		return "", fmt.Errorf("load: %w", err)
	}
	// Only a character below its seed's level is still as created; one played since keeps its own progress.
	if loaded.Level < sd.level {
		if err := s.progress(ctx, token, id, sd); err != nil {
			return "", fmt.Errorf("progression: %w", err)
		}
		if loaded, err = s.admin.Character(ctx, token, id); err != nil {
			return "", fmt.Errorf("load: %w", err)
		}
		did += ", levelled"
	}
	found, err := s.findWaypoints(ctx, token, id, sd)
	if err != nil {
		return "", fmt.Errorf("waypoints: %w", err)
	}
	if found > 0 {
		did += fmt.Sprintf(", %d waypoints found", found)
	}
	unlocked, err := s.admin.UnlockPieces(ctx, token, id, sd.pieces)
	if err != nil {
		return "", fmt.Errorf("wardrobe: %w", err)
	}
	if unlocked > 0 {
		did += fmt.Sprintf(", %d pieces unlocked", unlocked)
	}
	added, err := s.give(ctx, token, id, append(sd.gear, sd.potions...))
	if err != nil {
		return "", fmt.Errorf("items: %w", err)
	}
	if added > 0 {
		did += fmt.Sprintf(", %d items given", added)
	}
	played, token, err := s.play(ctx, token, id, loaded, sd)
	if err != nil {
		return "", err
	}
	if played != "" {
		did += ", " + played
	}
	forged, err := s.stockForge(ctx, token, id, sd)
	if err != nil {
		return "", fmt.Errorf("forge: %w", err)
	}
	if forged != "" {
		did += ", " + forged
	}
	set, err := s.fillBar(ctx, token, id, ch.SkillBar, sd)
	if err != nil {
		return "", fmt.Errorf("skill bar: %w", err)
	}
	if set {
		did += ", skill bar set"
	}
	return did, nil
}

// fillBar gives an empty skill bar the skills the character has, through the player's path; a bar arranged already is kept.
func (s seeder) fillBar(ctx context.Context, token, id string, current []string, sd seed) (bool, error) {
	c, err := s.admin.Character(ctx, token, id) // after play, with the points it spent
	if err != nil {
		return false, err
	}
	class, ok := s.data.Class(kernel.Class(c.Class))
	if !ok {
		return false, fmt.Errorf("no class %q in the data", c.Class)
	}
	bar, ok := barToSet(s.data, class, sd.main, c.Skills, current)
	if !ok {
		return false, nil
	}
	return true, s.gw.setSkillBar(ctx, token, id, bar)
}

// progress writes the seed's level, class, trial, full HP and full energy, with the level's points unspent, as the world's checkpoint does: in town, before the character first joins.
// The login kicks a session playing the character, whose map then saves it: progress waits that long at most.
const leaveWait = 15 * time.Second

func (s seeder) progress(ctx context.Context, token, id string, sd seed) error {
	town := s.data.StartTown()
	p := adminapi.Progress{
		Class: string(
			sd.class.ID,
		),
		MapID:              town.ID,
		X:                  town.PlayerSpawn.X,
		Z:                  town.PlayerSpawn.Z,
		Yaw:                float32(town.SpawnYaw),
		HP:                 sd.hp,
		Energy:             sd.energy,
		Level:              sd.level,
		UnspentPoints:      sd.unspent,
		UnspentSkillPoints: sd.unspentSkills,
		Quests:             sd.quests,
	}
	deadline := time.Now().Add(leaveWait)
	for {
		err := s.admin.SetProgress(ctx, token, id, p)
		if e, ok := errors.AsType[adminapi.StatusError](
			err,
		); !ok || e.Status != http.StatusConflict ||
			time.Now().After(deadline) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond): // still on a map, or its last save under way
		}
	}
}

// findWaypoints adds the waypoints the seed lists that the character has not found, which it only adds and never takes away; like progress, it waits for a character still on a map: how many it added.
func (s seeder) findWaypoints(ctx context.Context, token, id string, sd seed) (int, error) {
	c, err := s.admin.Character(ctx, token, id)
	if err != nil {
		return 0, err
	}
	var missing []string
	for _, w := range sd.waypoints {
		if !slices.Contains(c.Waypoints, w) {
			missing = append(missing, w)
		}
	}
	if len(missing) == 0 {
		return 0, nil
	}
	deadline := time.Now().Add(leaveWait)
	for {
		err := s.admin.FindWaypoints(ctx, token, id, missing)
		if e, ok := errors.AsType[adminapi.StatusError](
			err,
		); !ok || e.Status != http.StatusConflict ||
			time.Now().After(deadline) {
			return len(missing), err
		}
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}

// give adds each piece the character holds too few of, as drops, under keys of the character and the piece, so a run cut short and run again adds none twice: how many it added.
func (s seeder) give(ctx context.Context, token, id string, pieces []piece) (int, error) {
	inv, err := s.admin.Items(ctx, token, id)
	if err != nil {
		return 0, err
	}
	held := map[string]int{}
	for _, it := range inv {
		held[it.Template]++
	}
	owner, err := uuid.Parse(id)
	if err != nil {
		return 0, err
	}
	nth, added := map[string]int{}, 0
	for _, p := range pieces {
		k := nth[p.template]
		nth[p.template]++
		if k < held[p.template] {
			continue
		}
		key := uuidv7.Derived(owner, "testers:"+p.template+":"+strconv.Itoa(k)).String()
		if err := s.admin.Grant(
			ctx,
			token,
			id,
			adminapi.Grant{Key: key, Template: p.template, Quantity: p.quantity, Roll: p.roll},
		); err != nil {
			return added, fmt.Errorf("%s: %w", p.template, err)
		}
		added++
	}
	return added, nil
}

// play joins the world, as a client, for what only a player does: spending the level's points, unless spent already, and wearing each piece of gear its slot doesn't hold yet.
// A join rotates the session's token, and the one it replaced ends the session if used again: current is the token to go on with.
func (s seeder) play(
	ctx context.Context,
	token, id string,
	c adminapi.Character,
	sd seed,
) (did string, current string, err error) {
	spendStats := sd.stats.Total() > 0 && c.UnspentPoints == sd.unspent
	spendSkills := len(sd.skills) > 0 && len(c.Skills) == 0 && c.UnspentSkillPoints == sd.unspentSkills
	inv, err := s.admin.Items(ctx, token, id)
	if err != nil {
		return "", "", fmt.Errorf("items: %w", err)
	}
	wear := toWear(inv, sd.gear)
	if !spendStats && !spendSkills && len(wear) == 0 {
		return "", token, nil
	}
	sess, welcome, err := s.gw.join(ctx, token, id)
	if err != nil {
		return "", "", fmt.Errorf("join: %w", err)
	}
	defer sess.close()
	var done []string
	if spendStats {
		p := sd.stats
		if err := sess.do(
			ctx,
			&clientv1.SpendPoints{ExpectedUnspent: int32(sd.unspent), Points: &clientv1.Stats{ //nolint:gosec // small
				Str: int32(
					p.STR,
				),
				Dex: int32(p.DEX),
				Int: int32(p.INT),
				Agi: int32(p.AGI),
				Vit: int32(p.VIT), //nolint:gosec // small
			}},
		); err != nil {
			return "", "", fmt.Errorf("spend points: %w", err)
		}
		done = append(done, "points spent")
	}
	if spendSkills {
		if err := sess.do(
			ctx,
			&clientv1.SpendSkillPoints{ExpectedUnspent: int32(sd.unspentSkills), Points: sd.skills},
		); err != nil { //nolint:gosec // small
			return "", "", fmt.Errorf("spend skill points: %w", err)
		}
		done = append(done, "skill points spent")
	}
	for _, w := range wear {
		if err := sess.do(
			ctx,
			&clientv1.Equip{IdempotencyKey: uuidv7.NewString(), ItemId: w.item, EquipSlot: w.slot},
		); err != nil {
			return "", "", fmt.Errorf("equip %s: %w", w.slot, err)
		}
	}
	if len(wear) > 0 {
		done = append(done, fmt.Sprintf("%d worn", len(wear)))
	}
	drunk, err := topUp(ctx, sess.do, inv, sd.potions)
	if err != nil {
		return "", "", fmt.Errorf("potions: %w", err)
	}
	switch {
	case drunk == 1:
		done = append(done, "a potion drunk to full HP")
	case drunk > 1:
		done = append(done, fmt.Sprintf("%d potions drunk to full HP", drunk))
	}
	return strings.Join(done, ", "), welcome.GetToken(), nil
}

// maxDrinks bounds topUp; the best potion fills what any tester's points and gear add in a few.
const maxDrinks = 20

// topUp drinks the potions in the bag until the world says HP is full, as a player would once points and gear raised the max: how many it drank.
func topUp(
	ctx context.Context,
	do func(context.Context, proto.Message) error,
	items []adminapi.Item,
	potions []piece,
) (int, error) {
	if len(potions) == 0 {
		return 0, nil
	}
	p := potions[0]
	k := slices.IndexFunc(items, func(it adminapi.Item) bool { return it.Template == p.template && it.EquipSlot == "" })
	if k < 0 {
		return 0, nil
	}
	for n := range maxDrinks {
		err := do(ctx, &clientv1.UseItem{IdempotencyKey: uuidv7.NewString(), ItemId: items[k].ID, Template: p.template})
		if r, ok := errors.AsType[refused](err); ok && r.code == hpFull {
			return n, nil
		}
		if err != nil {
			return n, err
		}
	}
	return maxDrinks, fmt.Errorf("HP still not full after %d potions", maxDrinks)
}

type wearing struct{ item, slot string }

// toWear pairs each piece of gear whose slot doesn't hold its template, empty or holding a starter, with an item of its template still in the bag.
func toWear(items []adminapi.Item, gear []piece) []wearing {
	worn := map[string]string{}
	bag := map[string][]string{}
	for _, it := range items {
		if it.EquipSlot != "" {
			worn[it.EquipSlot] = it.Template
		} else {
			bag[it.Template] = append(bag[it.Template], it.ID)
		}
	}
	var out []wearing
	for _, p := range gear {
		if worn[p.slot] == p.template || len(bag[p.template]) == 0 {
			continue
		}
		out = append(out, wearing{item: bag[p.template][0], slot: p.slot})
		bag[p.template] = bag[p.template][1:]
	}
	return out
}

// stockForge tops the character up to the forge's kit and raises its worn weapon to the highest level, only adding: gold and materials to their amounts, never past them, a spare weapon at +0 when none is bagged, and the worn weapon's level, which waits for a character still on a map as progress does.
func (s seeder) stockForge(ctx context.Context, token, id string, sd seed) (string, error) {
	c, err := s.admin.Character(ctx, token, id)
	if err != nil {
		return "", err
	}
	items, err := s.admin.Items(ctx, token, id)
	if err != nil {
		return "", err
	}
	steps := sd.forgeFor(s.data, c.Gold, items)
	if steps.none() {
		return "", nil
	}
	owner, err := uuid.Parse(id)
	if err != nil {
		return "", err
	}
	var did []string
	if steps.gold > 0 {
		key := uuidv7.Derived(owner, "testers:forge-gold:"+strconv.FormatInt(c.Gold, 10)).String()
		if err := s.admin.GrantGold(ctx, token, id, adminapi.GoldGrant{Key: key, Amount: steps.gold}); err != nil {
			return "", fmt.Errorf("gold: %w", err)
		}
		did = append(did, fmt.Sprintf("%d gold", steps.gold))
	}
	for _, r := range steps.stock {
		key := uuidv7.Derived(owner, "testers:forge:"+r.item+":"+strconv.Itoa(r.held)).String()
		if err := s.admin.Grant(
			ctx,
			token,
			id,
			adminapi.Grant{Key: key, Template: r.item, Quantity: r.count},
		); err != nil {
			return "", fmt.Errorf("%s: %w", r.item, err)
		}
		did = append(did, fmt.Sprintf("%d %s", r.count, r.item))
	}
	if steps.spare {
		tmpl, _ := s.data.Item(steps.spareOf)
		roll := progression.Lowest(tmpl.Rolls)
		key := uuidv7.Derived(owner, "testers:forge-spare").String()
		if err := s.admin.Grant(
			ctx,
			token,
			id,
			adminapi.Grant{Key: key, Template: steps.spareOf, Quantity: 1, Roll: &roll},
		); err != nil {
			return "", fmt.Errorf("spare weapon: %w", err)
		}
		did = append(did, "a spare "+steps.spareOf)
	}
	for _, weapon := range steps.raise {
		if err := s.raise(ctx, token, id, weapon); err != nil {
			return "", fmt.Errorf("enhancement: %w", err)
		}
		did = append(did, "weapon at +15")
	}
	return "forge stocked: " + strings.Join(did, ", "), nil
}

// raise raises a weapon to the highest level, waiting for a character still on a map to leave it, as progress does.
func (s seeder) raise(ctx context.Context, token, id, weapon string) error {
	deadline := time.Now().Add(leaveWait)
	for {
		err := s.admin.RaiseEnhancement(
			ctx,
			token,
			id,
			adminapi.Enhancement{Item: weapon, Level: gamedata.MaxEnhancement},
		)
		if e, ok := errors.AsType[adminapi.StatusError](
			err,
		); !ok || e.Status != http.StatusConflict ||
			time.Now().After(deadline) {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
	}
}

package world

import (
	clientv1 "finga/api/gen/client/v1"
	"finga/internal/application/world"
	"finga/internal/wire"
)

var conditionKinds = map[world.ConditionKind]clientv1.PromotionConditionKind{
	world.ConditionLevel: clientv1.PromotionConditionKind_PROMOTION_CONDITION_KIND_LEVEL,
	world.ConditionStat:  clientv1.PromotionConditionKind_PROMOTION_CONDITION_KIND_STAT,
	world.ConditionSkill: clientv1.PromotionConditionKind_PROMOTION_CONDITION_KIND_SKILL,
	world.ConditionQuest: clientv1.PromotionConditionKind_PROMOTION_CONDITION_KIND_QUEST,
}

var lootKinds = map[world.LootKind]clientv1.LootKind{
	world.LootTaken: clientv1.LootKind_LOOT_KIND_TAKEN,
	world.LootLeft:  clientv1.LootKind_LOOT_KIND_LEFT,
}

var offerStates = map[world.OfferState]clientv1.QuestOfferState{
	world.OfferAvailable: clientv1.QuestOfferState_QUEST_OFFER_STATE_AVAILABLE,
	world.OfferActive:    clientv1.QuestOfferState_QUEST_OFFER_STATE_ACTIVE,
	world.OfferFinished:  clientv1.QuestOfferState_QUEST_OFFER_STATE_FINISHED,
	world.OfferUnmet:     clientv1.QuestOfferState_QUEST_OFFER_STATE_CONDITIONS_UNMET,
}

var pieceCauses = map[world.PieceCause]string{
	world.PieceFromQuest: "quest",
	world.PieceFromFeat:  "feat",
}

func enhanceResult(r string) clientv1.EnhanceResult {
	switch r {
	case "succeeded":
		return clientv1.EnhanceResult_ENHANCE_RESULT_SUCCEEDED
	case "failed":
		return clientv1.EnhanceResult_ENHANCE_RESULT_FAILED
	case "broken":
		return clientv1.EnhanceResult_ENHANCE_RESULT_BROKEN
	}
	return clientv1.EnhanceResult_ENHANCE_RESULT_UNSPECIFIED
}

func enhanced(p world.Enhanced) *clientv1.Enhanced {
	out := &clientv1.Enhanced{
		ItemId:      p.Item.String(),
		Result:      enhanceResult(p.Result),
		From:        int32(p.From),
		To:          int32(p.To),
		Chance:      int32(p.Chance),
		Roll:        int32(p.Roll),
		BreakChance: int32(p.BreakChance),
	} //nolint:gosec // levels, chances and rolls are small
	if p.BreakRoll != nil {
		r := int32(*p.BreakRoll) //nolint:gosec // a roll is 0 to 99
		out.BreakRoll = &r
	}
	return out
}

// inventoryChanged is the slots and equip slots a change touched.
func inventoryChanged(ic world.InventoryChanged) *clientv1.InventoryChanged {
	slots := make([]*clientv1.InventorySlot, 0, len(ic.Slots))
	for _, s := range ic.Slots {
		slot := &clientv1.InventorySlot{Tab: string(s.Tab), Slot: int32(s.Slot)} //nolint:gosec // a slot is small
		if s.Item != nil {
			slot.Item = slotItem(s.Item, string(s.Tab), s.Slot)
		}
		slots = append(slots, slot)
	}
	var equipment []*clientv1.EquipSlot
	for _, s := range ic.Equipment {
		slot := &clientv1.EquipSlot{EquipSlot: s.Slot}
		if s.Item != nil {
			slot.Item = slotItem(s.Item, "", 0)
		}
		equipment = append(equipment, slot)
	}
	return &clientv1.InventoryChanged{Slots: slots, Revision: ic.Revision, Equipment: equipment}
}

func loot(p world.Loot) *clientv1.Loot {
	items := make([]*clientv1.LootItem, 0, len(p.Items))
	for _, it := range p.Items {
		items = append(
			items,
			&clientv1.LootItem{Template: it.Template, Quantity: int32(it.Quantity)},
		) //nolint:gosec // a stack's size
	}
	return &clientv1.Loot{
		Kind:      lootKinds[p.Kind],
		MapId:     p.MapID,
		PouchId:   uint32(p.Pouch),
		OwnerId:   p.Owner.String(),
		OwnerName: p.OwnerName,
		Items:     items,
	} //nolint:gosec // pouch IDs count up within one map instance
}

// marketSold is the seller's notice of a sale, with their gold after it.
func marketSold(p world.MarketSold) *clientv1.MarketSold {
	return &clientv1.MarketSold{
		Template: p.Template,
		Quantity: uint32(p.Quantity),
		Price:    p.Price,
		Fee:      p.Fee,
		Gold:     p.Balance,
	} //nolint:gosec // a stack is small
}

func npcDialog(d world.NpcDialog) *clientv1.NpcDialog {
	out := &clientv1.NpcDialog{NpcId: d.NPC}
	for _, o := range d.Gives {
		offer := &clientv1.QuestOffer{QuestId: o.Quest, State: offerStates[o.State]}
		if o.State == world.OfferUnmet {
			offer.Unmet = &clientv1.QuestConditions{
				Level:  int32(o.Unmet.Level),
				Class:  o.Unmet.Class.String(),
				Quests: o.Unmet.Quests,
			} //nolint:gosec // a level is small
		}
		out.Gives = append(out.Gives, offer)
	}
	for _, t := range d.Takes {
		out.Takes = append(out.Takes, &clientv1.QuestTurnIn{QuestId: t.Quest, Ready: t.Ready})
	}
	if p := d.Promotion; p != nil {
		out.Promotion = &clientv1.PromotionOffer{Class: p.Class.String()}
		for _, c := range p.Conditions {
			out.Promotion.Conditions = append(
				out.Promotion.Conditions,
				&clientv1.PromotionCondition{
					Kind: conditionKinds[c.Kind],
					Id:   c.ID,
					Need: int32(c.Need),
					Have: int32(c.Have),
				},
			) //nolint:gosec // conditions are small
		}
	}
	return out
}

func piecesAdded(p world.PiecesAdded) *clientv1.PiecesAdded {
	pieces := make([]*clientv1.AddedPiece, 0, len(p.Pieces))
	for _, id := range p.Pieces {
		pieces = append(pieces, &clientv1.AddedPiece{Id: id, Cause: pieceCauses[p.Cause]})
	}
	return &clientv1.PiecesAdded{Pieces: pieces}
}

func slotItem(it *world.SlotItem, tab string, slot int) *clientv1.ItemView {
	return &clientv1.ItemView{
		ItemId:      it.ID.String(),
		Template:    it.Template,
		Tab:         tab,
		Slot:        int32(slot),
		Quantity:    int32(it.Quantity),
		Stats:       wire.ItemStats(it.Stats),
		Enhancement: int32(it.Enhancement),
	} //nolint:gosec // a slot and a stack are small
}

func tradeEnded(p world.TradeEnded) *clientv1.TradeEnded {
	reasons := map[world.TradeEnd]clientv1.TradeEnd{
		"done":      clientv1.TradeEnd_TRADE_END_DONE,
		"cancelled": clientv1.TradeEnd_TRADE_END_CANCELLED,
		"expired":   clientv1.TradeEnd_TRADE_END_EXPIRED,
		"combat":    clientv1.TradeEnd_TRADE_END_COMBAT,
		"died":      clientv1.TradeEnd_TRADE_END_DIED,
		"left":      clientv1.TradeEnd_TRADE_END_LEFT,
		"apart":     clientv1.TradeEnd_TRADE_END_APART,
	}
	return &clientv1.TradeEnded{TradeId: p.Trade.String(), Reason: reasons[p.Reason]}
}

func tradeInvited(p world.TradeInvited) *clientv1.TradeInvited {
	return &clientv1.TradeInvited{
		TradeId:     p.Trade.String(),
		FromId:      p.From.String(),
		FromName:    p.Name,
		ExpiresTick: p.Expires,
	}
}

func tradeState(p world.TradeState) *clientv1.TradeState {
	out := &clientv1.TradeState{TradeId: p.Trade.String(), Open: p.Open}
	if r := p.Refused; r != nil {
		reasons := map[world.TradeRefusalReason]clientv1.TradeRefusalReason{
			world.RefusedEquipTabFull:  clientv1.TradeRefusalReason_TRADE_REFUSAL_REASON_EQUIP_TAB_FULL,
			world.RefusedUseTabFull:    clientv1.TradeRefusalReason_TRADE_REFUSAL_REASON_USE_TAB_FULL,
			world.RefusedEtcTabFull:    clientv1.TradeRefusalReason_TRADE_REFUSAL_REASON_ETC_TAB_FULL,
			world.RefusedNotEnoughGold: clientv1.TradeRefusalReason_TRADE_REFUSAL_REASON_NOT_ENOUGH_GOLD,
		}
		out.Refused = &clientv1.TradeRefusal{CharacterId: r.Character.String(), Reason: reasons[r.Reason]}
	}
	for _, s := range p.Sides {
		side := &clientv1.TradeSide{
			CharacterId: s.Character.String(),
			Name:        s.Name,
			Gold:        s.Gold,
			Locked:      s.Locked,
			Confirmed:   s.Confirmed,
		}
		for _, it := range s.Items {
			shown := world.SlotItem(it)
			side.Items = append(side.Items, slotItem(&shown, "", 0))
		}
		out.Sides = append(out.Sides, side)
	}
	return out
}

func walletChanged(p world.WalletChanged) *clientv1.WalletChanged {
	return &clientv1.WalletChanged{
		Gold:     p.Balance,
		Delta:    p.Delta,
		Cause:    p.Cause,
		Mob:      uint32(p.Mob),
		Revision: p.Revision,
	} //nolint:gosec // mob IDs are small
}

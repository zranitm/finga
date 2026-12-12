package item

import (
	"encoding/json"
	"fmt"

	application "finga/internal/application/item"
	model "finga/internal/model/item"
	"finga/internal/shared/gamedata"
	"finga/internal/shared/kernel"
	"finga/internal/shared/progression"
)

// reply is a Result as idempotency_keys and quest_hand_ins store it; its JSON names are stored, so never rename or remove one, only add.
type reply struct {
	Changed   []replySlot     `json:"changed"`
	Revision  uint64          `json:"revision,omitempty"`
	Equipment []replyWornSlot `json:"equipment,omitempty"`
	Worn      []replyItem     `json:"worn,omitempty"`
	Piece     string          `json:"piece,omitempty"`
	Pieces    []string        `json:"pieces,omitempty"`
	Look      *replyLook      `json:"look,omitempty"`
	Wallet    *replyWallet    `json:"wallet,omitempty"`
	Enhanced  *replyEnhanced  `json:"enhanced,omitempty"`
}

// replyEnhanced is a forge try's outcome.
type replyEnhanced struct {
	Result      string `json:"result"`
	From        int    `json:"from"`
	To          int    `json:"to"`
	Chance      int    `json:"chance"`
	Roll        int    `json:"roll"`
	BreakChance int    `json:"break_chance,omitempty"`
	BreakRoll   *int   `json:"break_roll,omitempty"`
}

// replyWallet is gold a credit or a debit moved, and the balance it left.
type replyWallet struct {
	Balance  int64 `json:"balance"`
	Delta    int64 `json:"delta"`
	Revision int64 `json:"revision,omitempty"`
}

// replyLook is a look, its picks as piece ids.
type replyLook struct {
	Outfit       string `json:"outfit,omitempty"`
	Headwear     string `json:"headwear,omitempty"`
	Face         string `json:"face,omitempty"`
	Weapon       string `json:"weapon,omitempty"`
	Wings        string `json:"wings,omitempty"`
	HideHeadwear bool   `json:"hide_headwear,omitempty"`
	Revision     uint64 `json:"revision,omitempty"`
}

type replySlot struct {
	Tab  string     `json:"tab"`
	Slot int        `json:"slot"`
	Item *replyItem `json:"item,omitempty"`
}

type replyWornSlot struct {
	Slot string     `json:"slot"`
	Item *replyItem `json:"item,omitempty"`
}

type replyItem struct {
	ID          string      `json:"ID"`
	TemplateID  string      `json:"TemplateID"`
	Owner       string      `json:"Owner"`
	Tab         string      `json:"Tab"`
	Slot        int         `json:"Slot"`
	Quantity    int         `json:"Quantity"`
	Stats       *replyStats `json:"Stats,omitempty"`
	EquipSlot   string      `json:"EquipSlot,omitempty"`
	Enhancement int         `json:"Enhancement,omitempty"`
}

// replyStats is a roll; a stat at 0 is left out.
type replyStats struct {
	STR             int `json:"STR,omitempty"`
	DEX             int `json:"DEX,omitempty"`
	INT             int `json:"INT,omitempty"`
	AGI             int `json:"AGI,omitempty"`
	VIT             int `json:"VIT,omitempty"`
	PhysicalAttack  int `json:"PhysicalAttack,omitempty"`
	MagicAttack     int `json:"MagicAttack,omitempty"`
	PhysicalDefense int `json:"PhysicalDefense,omitempty"`
	MagicDefense    int `json:"MagicDefense,omitempty"`
	MaxHP           int `json:"MaxHP,omitempty"`
	Accuracy        int `json:"Accuracy,omitempty"`
	Evasion         int `json:"Evasion,omitempty"`
	CritRate        int `json:"CritRate,omitempty"`
	CritDamage      int `json:"CritDamage,omitempty"`
	Penetration     int `json:"Penetration,omitempty"`
	HPRegen         int `json:"HPRegen,omitempty"`
	CooldownSpeed   int `json:"CooldownSpeed,omitempty"`
	MoveSpeed       int `json:"MoveSpeed,omitempty"`
}

func encodeReply(res application.Changes) ([]byte, error) {
	r := reply{Revision: res.Revision, Piece: res.Piece, Pieces: res.Pieces}
	if l := res.Look; l != nil {
		r.Look = &replyLook{
			Outfit:       l.Outfit,
			Headwear:     l.Headwear,
			Face:         l.Face,
			Weapon:       l.Weapon,
			Wings:        l.Wings,
			HideHeadwear: l.HideHeadwear,
			Revision:     l.Revision,
		}
	}
	if w := res.Wallet; w != nil {
		r.Wallet = &replyWallet{Balance: w.Balance, Delta: w.Delta, Revision: w.Revision}
	}
	if e := res.Enhanced; e != nil {
		r.Enhanced = &replyEnhanced{
			Result:      string(e.Result),
			From:        e.From,
			To:          e.To,
			Chance:      e.Chance,
			Roll:        e.Roll,
			BreakChance: e.BreakChance,
			BreakRoll:   e.BreakRoll,
		}
	}
	if res.Changed != nil {
		r.Changed = make([]replySlot, 0, len(res.Changed))
	}
	for _, s := range res.Changed {
		r.Changed = append(r.Changed, replySlot{Tab: string(s.Tab), Slot: s.Slot, Item: encodeItem(s.Item)})
	}
	for _, s := range res.Equipment {
		r.Equipment = append(r.Equipment, replyWornSlot{Slot: s.Slot, Item: encodeItem(s.Item)})
	}
	for _, it := range res.Worn {
		r.Worn = append(r.Worn, *encodeItem(&it))
	}
	return json.Marshal(r)
}

func encodeItem(it *model.Item) *replyItem {
	if it == nil {
		return nil
	}
	out := &replyItem{
		ID:          it.ID.String(),
		TemplateID:  it.TemplateID,
		Owner:       it.Owner.String(),
		Tab:         string(it.Tab),
		Slot:        it.Slot,
		Quantity:    it.Quantity,
		EquipSlot:   it.EquipSlot,
		Enhancement: it.Enhancement,
	}
	if st := it.Stats; st != nil {
		out.Stats = &replyStats{
			STR:             st.STR,
			DEX:             st.DEX,
			INT:             st.INT,
			AGI:             st.AGI,
			VIT:             st.VIT,
			PhysicalAttack:  st.PhysicalAttack,
			MagicAttack:     st.MagicAttack,
			PhysicalDefense: st.PhysicalDefense,
			MagicDefense:    st.MagicDefense,
			MaxHP:           st.MaxHP,
			Accuracy:        st.Accuracy,
			Evasion:         st.Evasion,
			CritRate:        st.CritRate,
			CritDamage:      st.CritDamage,
			Penetration:     st.Penetration,
			HPRegen:         st.HPRegen,
			CooldownSpeed:   st.CooldownSpeed,
			MoveSpeed:       st.MoveSpeed,
		}
	}
	return out
}

func decodeReply(raw []byte) (application.Changes, error) {
	if len(raw) == 0 {
		return application.Changes{}, nil
	}
	var r reply
	if err := json.Unmarshal(raw, &r); err != nil {
		return application.Changes{}, fmt.Errorf("item: stored reply: %w", err)
	}
	res := application.Changes{Revision: r.Revision, Piece: r.Piece, Pieces: r.Pieces}
	if l := r.Look; l != nil {
		res.Look = &model.Look{
			Outfit:       l.Outfit,
			Headwear:     l.Headwear,
			Face:         l.Face,
			Weapon:       l.Weapon,
			Wings:        l.Wings,
			HideHeadwear: l.HideHeadwear,
			Revision:     l.Revision,
		}
	}
	if w := r.Wallet; w != nil {
		res.Wallet = &model.Wallet{Balance: w.Balance, Delta: w.Delta, Revision: w.Revision}
	}
	if e := r.Enhanced; e != nil {
		res.Enhanced = &model.Enhanced{
			Result:      model.EnhanceResult(e.Result),
			From:        e.From,
			To:          e.To,
			Chance:      e.Chance,
			Roll:        e.Roll,
			BreakChance: e.BreakChance,
			BreakRoll:   e.BreakRoll,
		}
	}
	if r.Changed != nil {
		res.Changed = make([]model.Slot, 0, len(r.Changed))
	}
	for _, rs := range r.Changed {
		it, err := decodeItem(rs.Item)
		if err != nil {
			return application.Changes{}, err
		}
		res.Changed = append(res.Changed, model.Slot{Tab: gamedata.Tab(rs.Tab), Slot: rs.Slot, Item: it})
	}
	for _, rs := range r.Equipment {
		it, err := decodeItem(rs.Item)
		if err != nil {
			return application.Changes{}, err
		}
		res.Equipment = append(res.Equipment, model.WornSlot{Slot: rs.Slot, Item: it})
	}
	for _, ri := range r.Worn {
		it, err := decodeItem(&ri)
		if err != nil {
			return application.Changes{}, err
		}
		res.Worn = append(res.Worn, *it)
	}
	return res, nil
}

func decodeItem(ri *replyItem) (*model.Item, error) {
	if ri == nil {
		return nil, nil
	}
	id, err := kernel.ParseItemID(ri.ID)
	if err != nil {
		return nil, fmt.Errorf("item: stored reply: %w", err)
	}
	owner, err := kernel.ParseCharacterID(ri.Owner)
	if err != nil {
		return nil, fmt.Errorf("item: stored reply: %w", err)
	}
	it := &model.Item{
		ID:          id,
		TemplateID:  ri.TemplateID,
		Owner:       owner,
		Tab:         gamedata.Tab(ri.Tab),
		Slot:        ri.Slot,
		Quantity:    ri.Quantity,
		EquipSlot:   ri.EquipSlot,
		Enhancement: ri.Enhancement,
	}
	if st := ri.Stats; st != nil {
		it.Stats = &progression.ItemStats{
			STR:             st.STR,
			DEX:             st.DEX,
			INT:             st.INT,
			AGI:             st.AGI,
			VIT:             st.VIT,
			PhysicalAttack:  st.PhysicalAttack,
			MagicAttack:     st.MagicAttack,
			PhysicalDefense: st.PhysicalDefense,
			MagicDefense:    st.MagicDefense,
			MaxHP:           st.MaxHP,
			Accuracy:        st.Accuracy,
			Evasion:         st.Evasion,
			CritRate:        st.CritRate,
			CritDamage:      st.CritDamage,
			Penetration:     st.Penetration,
			HPRegen:         st.HPRegen,
			CooldownSpeed:   st.CooldownSpeed,
			MoveSpeed:       st.MoveSpeed,
		}
	}
	return it, nil
}

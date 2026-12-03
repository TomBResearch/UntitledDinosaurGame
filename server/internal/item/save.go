package item

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// The saved form of a Holder (characters.items, jsonb), with only the filled slots:
//
//	{"inventory": [{"slot": 0, "item": "shells", "qty": 250}],
//	 "equipment": [{"slot": "legs", "item": "pelt_loincloth", "qty": 1}]}
type saved struct {
	Inventory []savedInv   `json:"inventory"`
	Equipment []savedEquip `json:"equipment"`
	// Kit is the starting-kit top-up version the holder has had; left out for 0 (saves from before
	// top-ups existed).
	Kit int `json:"kit,omitempty"`
	// IDs is the rename version (data/items.json renames) the item ids are at; left out for 0 (saves
	// from before renames).
	IDs int `json:"ids,omitempty"`
}

type savedInv struct {
	Slot int    `json:"slot"`
	Item string `json:"item"`
	Qty  int32  `json:"qty"`
}

type savedEquip struct {
	Slot string `json:"slot"`
	Item string `json:"item"`
	Qty  int32  `json:"qty"`
}

// Marshal is the holder as saved in the database.
func (h *Holder) Marshal() []byte {
	s := saved{Inventory: []savedInv{}, Equipment: []savedEquip{}, Kit: h.kit, IDs: h.ids}
	for i, st := range h.inv {
		if !st.Empty() {
			s.Inventory = append(s.Inventory, savedInv{Slot: i, Item: st.Def.ID, Qty: st.Qty})
		}
	}
	for i, st := range h.equip {
		if !st.Empty() {
			s.Equipment = append(s.Equipment, savedEquip{Slot: Slot(i).String(), Item: st.Def.ID, Qty: st.Qty})
		}
	}
	b, err := json.Marshal(s)
	if err != nil {
		panic(err) // plain strings and numbers always marshal
	}
	return b
}

// Load reads a saved holder. It refuses anything it can't load exactly as saved (an item that's no
// longer in data/items.json, a slot it can't be worn in, a broken stack), rather than lose items:
// the world then refuses the join, and the data needs fixing. Items saved under an old id are moved to
// the new one first (data/items.json renames), and the holder is then at the latest rename version.
func (c *Catalog) Load(raw []byte) (Holder, error) {
	var h Holder
	var s saved
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return h, fmt.Errorf("item: saved items: %w", err)
	}
	if err := c.checkRenameVersion("items", s.IDs); err != nil {
		return h, err
	}
	stack := func(id string, qty int32) (Stack, error) {
		id = c.renamed(id, s.IDs)
		d := c.byID[id]
		switch {
		case d == nil:
			return Stack{}, fmt.Errorf("item: saved items: unknown item %q", id)
		case qty < 1 || !d.Stackable && qty != 1:
			return Stack{}, fmt.Errorf("item: saved items: %d of %q", qty, id)
		}
		return Stack{Def: d, Qty: qty}, nil
	}
	seen := map[*Def]bool{}
	for _, si := range s.Inventory {
		st, err := stack(si.Item, si.Qty)
		if err != nil {
			return Holder{}, err
		}
		if si.Slot < 0 || si.Slot >= InventorySize || !h.inv[si.Slot].Empty() {
			return Holder{}, fmt.Errorf("item: saved items: bad or repeated inventory slot %d", si.Slot)
		}
		if st.Def.Stackable && seen[st.Def] {
			return Holder{}, fmt.Errorf("item: saved items: two stacks of %q", st.Def.ID)
		}
		seen[st.Def] = true
		h.inv[si.Slot] = st
	}
	for _, se := range s.Equipment {
		st, err := stack(se.Item, se.Qty)
		if err != nil {
			return Holder{}, err
		}
		slot, ok := ParseSlot(se.Slot)
		if !ok || !h.equip[slot].Empty() || st.Def.Equip == nil || st.Def.Equip.Slot != slot {
			return Holder{}, fmt.Errorf("item: saved items: %q can't be worn in %q", se.Item, se.Slot)
		}
		h.equip[slot] = st
	}
	if main := h.equip[MainHand]; !main.Empty() && main.Def.Equip.TwoHanded && !h.equip[OffHand].Empty() {
		return Holder{}, fmt.Errorf("item: saved items: a two-handed weapon and an off-hand item")
	}
	if s.Kit < 0 || s.Kit > len(c.topUps) {
		return Holder{}, fmt.Errorf("item: saved items: kit version %d, but the data has %d", s.Kit, len(c.topUps))
	}
	h.kit, h.ids = s.Kit, len(c.renames)
	return h, nil
}

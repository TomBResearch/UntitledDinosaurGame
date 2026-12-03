package region

import (
	"errors"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/skills"
)

// levels are a player's skill levels, for equipment requirements.
func (e *entity) levels() item.Levels { return skillLevels{&e.skills} }

// skillLevels shows a player's skills to the item module. A skill that doesn't exist counts as level
// 0, so a requirement for one is never met (dataval refuses them anyway).
type skillLevels struct{ s *skills.Set }

func (l skillLevels) Level(skill string) int {
	level, _ := l.s.LevelOf(skill)
	return level
}

// joinItems gives a joining player their items and sends them every filled slot, straight after
// welcome.
func (r *Region) joinItems(e *entity, h *item.Holder) {
	if h != nil {
		e.items = *h
		e.hasItems = true
	}
	e.savedItems = e.items.Version()
	e.items.TakeDirty()
	r.wornOf(e)
	r.sendItems(e, 1<<item.InventorySize-1, 1<<item.NumSlots-1, true)
}

// itemIntent handles item_action and item_move (docs/architecture/security.md): the slot must hold the
// item the client named, and the item must offer that option. Then the item module does the rest,
// and the player gets the slots that changed. A fair action against the rules (no room, level too
// low) is refused with item_refused; anything else is an invalid intent.
func (r *Region) itemIntent(e *entity, msg proto.Message) {
	if !e.itemTokens.take(r.cfg.ItemLimit, r.tick, r.ticksPerMinute) {
		r.Stats.ItemRateLimited++
		r.invalid(e)
		return
	}
	var err error
	switch m := msg.(type) {
	case *proto.ItemMove:
		err = e.items.Move(int(m.From), int(m.To))
	case *proto.ItemAction:
		err = r.itemAction(e, m)
	}
	var level *item.LevelError
	switch {
	case errors.Is(err, errTooSoon):
		r.Stats.EatTooSoon++
		return
	case errors.Is(err, errStronger):
		return // drink told them
	case err == nil:
		r.Stats.ItemDone++
	case errors.Is(err, item.ErrNoRoom):
		r.refuseItem(e, proto.ItemRefused{Reason: proto.ItemRefusalNoRoom})
	case errors.As(err, &level):
		r.refuseItem(e, proto.ItemRefused{Reason: proto.ItemRefusalLevelTooLow, Skill: level.Skill, Level: uint8(min(level.Level, 255))})
	default:
		r.Stats.ItemInvalid++
		r.invalid(e)
		return // the player may have been dropped
	}
	r.itemsChanged(e)
}

// itemsChanged sends the player the inventory and equipment slots that changed, and everyone who can
// see them worn_changed if their equipment did.
func (r *Region) itemsChanged(e *entity) {
	inv, equip := e.items.TakeDirty()
	r.sendItems(e, inv, equip, false)
	if equip != 0 {
		r.wornOf(e)
		r.mWorn = proto.WornChanged{Entity: uint32(e.id), Worn: e.worn}
		r.broadcast(e, &r.mWorn)
		r.mWorn.Worn = nil
		r.sendAbilities(e) // the weapon (or a modifier) may have changed what's on a key
	}
}

func (r *Region) itemAction(e *entity, m *proto.ItemAction) error {
	switch m.Container {
	case proto.ItemContainerInventory:
		st := e.items.Inventory(int(m.Slot))
		if st.Empty() || st.Def.ID != m.ItemID {
			return item.ErrInvalid
		}
		switch {
		case m.Option == proto.ItemOptionEquip && st.Def.Has(item.OptionEquip):
			return e.items.Equip(int(m.Slot), e.levels())
		case m.Option == proto.ItemOptionDrop && st.Def.Has(item.OptionDrop):
			return r.dropItem(e, int(m.Slot))
		case m.Option == proto.ItemOptionEat && st.Def.Food != nil:
			return r.eat(e, int(m.Slot), st.Def)
		case m.Option == proto.ItemOptionDrink && st.Def.Potion != nil:
			return r.drink(e, int(m.Slot), st.Def)
		}
	case proto.ItemContainerEquipment:
		s := item.Slot(m.Slot)
		st := e.items.Equipped(s)
		if st.Empty() || st.Def.ID != m.ItemID || m.Option != proto.ItemOptionRemove {
			return item.ErrInvalid
		}
		return e.items.Unequip(s)
	}
	return item.ErrInvalid
}

func (r *Region) refuseItem(e *entity, m proto.ItemRefused) {
	r.Stats.ItemRefused++
	r.mRefused = m
	e.out = mustAppend(e.out, &r.mRefused)
}

// sendItems sends the player the inventory and equipment slots in the masks (bit i: slot i), as
// inventory_changed and equipment_changed; filledOnly leaves out empty slots (at join, where the
// client starts empty).
func (r *Region) sendItems(e *entity, inv uint32, equip uint16, filledOnly bool) {
	if inv != 0 {
		r.mInv.Slots = r.mInv.Slots[:0]
		for i := range item.InventorySize {
			st := e.items.Inventory(i)
			if inv&(1<<i) == 0 || filledOnly && st.Empty() {
				continue
			}
			s := proto.InventorySlot{Slot: uint8(i)}
			if !st.Empty() {
				s.ItemID, s.Qty = st.Def.ID, uint32(st.Qty)
			}
			r.mInv.Slots = append(r.mInv.Slots, s)
		}
		if len(r.mInv.Slots) > 0 {
			e.out = mustAppend(e.out, &r.mInv)
		}
	}
	if equip != 0 {
		r.mEquip.Slots = r.mEquip.Slots[:0]
		for s := range item.NumSlots {
			st := e.items.Equipped(s)
			if equip&(1<<s) == 0 || filledOnly && st.Empty() {
				continue
			}
			es := proto.EquipmentSlot{Slot: proto.EquipSlot(s)}
			if !st.Empty() {
				es.ItemID, es.Qty = st.Def.ID, uint32(st.Qty)
			}
			r.mEquip.Slots = append(r.mEquip.Slots, es)
		}
		if len(r.mEquip.Slots) > 0 {
			e.out = mustAppend(e.out, &r.mEquip)
		}
	}
}

// wornOf refreshes e.worn from the player's equipment.
func (r *Region) wornOf(e *entity) {
	e.worn = e.worn[:0]
	for s := range item.NumSlots {
		if st := e.items.Equipped(s); !st.Empty() {
			e.worn = append(e.worn, st.Def.ID)
		}
	}
}

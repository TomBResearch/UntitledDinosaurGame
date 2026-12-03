package item

// Ground items (docs/design/items-and-bank.md, "Drops and ground items"). A stack on the ground is
// held by whoever put it there (the region, as a ground item entity): it's moved there from an
// inventory by Drop, or created there by Spawn (a creature's drop), and it leaves by Take (into an
// inventory) or Despawn (it disappeared). Whoever holds a ground stack must do one of those with it;
// it's never just forgotten.

// Drop moves the whole stack in inventory slot i out of the holder, to lie on the ground. The caller
// now holds it.
func (h *Holder) Drop(i int) (Stack, error) {
	if i < 0 || i >= InventorySize || h.inv[i].Empty() {
		return Stack{}, invalid("drop from slot %d", i)
	}
	n := h.containers
	s := n.inv[i]
	n.inv[i] = Stack{}
	h.commit(&n)
	return s, nil
}

// Take moves a ground stack into the inventory, all of it or none (ErrNoRoom), and empties *g.
// Ammo of the kind worn in the ammo slot goes back there instead (recovered shot), if it fits.
func (h *Holder) Take(g *Stack) error {
	if g.Empty() || g.Qty < 1 || !g.Def.Stackable && g.Qty != 1 {
		return invalid("take %d of %v", g.Qty, g.Def)
	}
	n := h.containers
	if worn := &n.equip[Ammo]; worn.Def == g.Def && int64(worn.Qty)+int64(g.Qty) <= int64(MaxStack) {
		worn.Qty += g.Qty
	} else if !n.place(*g, -1) {
		return ErrNoRoom
	}
	h.commit(&n)
	*g = Stack{}
	return nil
}

// FireAmmo takes one of the ammo worn in the ammo slot out of the holder, to be fired. The caller now
// holds it, like a dropped stack: it lands on the ground (recovered) or is Despawned (ReasonFired).
func (h *Holder) FireAmmo() (Stack, error) {
	worn := h.equip[Ammo]
	if worn.Empty() || worn.Def.Ammo == nil {
		return Stack{}, invalid("fire: no ammo worn")
	}
	n := h.containers
	if n.equip[Ammo].Qty--; n.equip[Ammo].Qty == 0 {
		n.equip[Ammo] = Stack{}
	}
	h.commit(&n)
	return Stack{Def: worn.Def, Qty: 1}, nil
}

// Spawn creates a stack on the ground (a source), such as a creature's drop. An item that doesn't
// stack is spawned one at a time.
func Spawn(d *Def, qty int32, r Reason, l Ledger) (Stack, error) {
	if d == nil || qty < 1 || !d.Stackable && qty != 1 {
		return Stack{}, invalid("spawn %d of %v", qty, d)
	}
	if l != nil {
		l.Record(r, d, int64(qty))
	}
	return Stack{Def: d, Qty: qty}, nil
}

// Despawn destroys a ground stack (a sink): it disappeared. *g is emptied.
func Despawn(g *Stack, r Reason, l Ledger) {
	if g.Empty() {
		return
	}
	if l != nil {
		l.Record(r, g.Def, -int64(g.Qty))
	}
	*g = Stack{}
}

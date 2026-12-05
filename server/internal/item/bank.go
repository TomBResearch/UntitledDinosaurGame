package item

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
)

// BankSize is how many different items a bank holds: 400 slots to start (docs/design/items-and-bank.md).
const BankSize = 400

// ErrBankFull refuses a deposit: the bank has no slot for a new item (or its stack is at MaxStack).
var ErrBankFull = errors.New("item: not enough bank space")

type bankContents struct {
	slots [BankSize]Stack
	// n is how many slots are filled: slots[:n] hold one stack each, of different items, and the rest
	// are empty. Taking the last of an item closes the gap, so the bank never has holes.
	n int
}

// Bank is one player's bank: up to BankSize different items, each in one stack however many there
// are (everything stacks in the bank). Only the item module changes it, and only together with a
// Holder (deposits and withdrawals). Keep it behind a pointer: it's 6 KB.
type Bank struct {
	bankContents
	dirty   [(BankSize + 63) / 64]uint64
	version uint64
	// ids is the rename version its item ids are at, saved with it like a Holder's (ADR 0021). A new,
	// never-saved bank comes from Catalog.NewBank.
	ids int
}

// Len is how many slots are filled (slots 0 to Len()-1).
func (b *Bank) Len() int { return b.n }

// Slot is what bank slot i holds (empty if it's past the end).
func (b *Bank) Slot(i int) Stack {
	if i < 0 || i >= BankSize {
		return Stack{}
	}
	return b.slots[i]
}

// Version changes whenever the bank does.
func (b *Bank) Version() uint64 { return b.version }

// Count is how many of an item the bank has.
func (b *Bank) Count(d *Def) int64 {
	if i := b.find(d); i >= 0 {
		return int64(b.slots[i].Qty)
	}
	return 0
}

// TakeDirty appends the slots that changed since the last call to out, in order, and clears them.
func (b *Bank) TakeDirty(out []int) []int {
	for w, bits := range b.dirty {
		for bits != 0 {
			bit := 0
			for bits&(1<<bit) == 0 {
				bit++
			}
			out = append(out, w*64+bit)
			bits &^= 1 << bit
		}
		b.dirty[w] = 0
	}
	return out
}

func (c *bankContents) find(d *Def) int {
	for i := range c.n {
		if c.slots[i].Def == d {
			return i
		}
	}
	return -1
}

// put adds up to qty of d (joining its stack, or in a new slot at the end) and returns how many fit.
func (c *bankContents) put(d *Def, qty int32) int32 {
	if i := c.find(d); i >= 0 {
		n := min(qty, MaxStack-c.slots[i].Qty)
		c.slots[i].Qty += n
		return n
	}
	if c.n == BankSize {
		return 0
	}
	c.slots[c.n] = Stack{Def: d, Qty: qty}
	c.n++
	return qty
}

// take removes qty (at most what's there) from slot i, closing the gap if it's the last of them.
func (c *bankContents) take(i int, qty int32) {
	if c.slots[i].Qty -= qty; c.slots[i].Qty > 0 {
		return
	}
	copy(c.slots[i:c.n], c.slots[i+1:c.n])
	c.n--
	c.slots[c.n] = Stack{}
}

// commit makes nb the bank's contents, marking every slot that changed.
func (b *Bank) commit(nb *bankContents) {
	changed := false
	for i := range max(b.n, nb.n) {
		if nb.slots[i] != b.slots[i] {
			b.dirty[i/64] |= 1 << (i % 64)
			changed = true
		}
	}
	if changed {
		b.bankContents = *nb
		b.version++
	}
}

// Add creates qty of an item in the bank (a source): a quest reward that didn't fit in the
// inventory. It adds all of them or none (ErrBankFull).
func (b *Bank) Add(d *Def, qty int32, r Reason, l Ledger) error {
	if d == nil || qty < 1 {
		return invalid("bank add %d of %v", qty, d)
	}
	nb := b.bankContents
	if nb.put(d, qty) != qty {
		return ErrBankFull
	}
	b.commit(&nb)
	if l != nil {
		l.Record(r, d, int64(qty))
	}
	return nil
}

// Deposit puts up to qty of the item in inventory slot i into the bank: from that slot first, then,
// for an item that doesn't stack, from the other inventory slots holding it. It deposits as many as
// the bank has room for; short reports that it couldn't take everything asked for that the player
// had. Nothing fitting at all is refused (ErrBankFull) and changes nothing.
func (h *Holder) Deposit(b *Bank, i int, qty int32) (short bool, err error) {
	if i < 0 || i >= InventorySize || h.inv[i].Empty() || qty < 1 {
		return false, invalid("deposit %d from slot %d", qty, i)
	}
	d := h.inv[i].Def
	n, nb := h.containers, b.bankContents
	left := qty
	from := func(j int) bool {
		if n.inv[j].Def != d || left == 0 {
			return true
		}
		want := min(left, n.inv[j].Qty)
		got := nb.put(d, want)
		if n.inv[j].Qty -= got; n.inv[j].Qty == 0 {
			n.inv[j] = Stack{}
		}
		left -= got
		return got == want
	}
	short = !from(i)
	for j := 0; j < InventorySize && !short && left > 0 && !d.Stackable; j++ {
		if j != i {
			short = !from(j)
		}
	}
	if left == qty {
		return false, ErrBankFull
	}
	h.commit(&n)
	b.commit(&nb)
	return short, nil
}

// DepositInventory puts everything in the inventory into the bank, slot by slot, as far as it has
// room. short reports that something didn't fit. With nothing to deposit, nothing happens; with no
// room for any of it, it's refused (ErrBankFull).
func (h *Holder) DepositInventory(b *Bank) (short bool, err error) {
	n, nb := h.containers, b.bankContents
	return h.depositAll(b, &n, &nb, n.inv[:])
}

// DepositEquipment puts everything worn into the bank, like DepositInventory.
func (h *Holder) DepositEquipment(b *Bank) (short bool, err error) {
	n, nb := h.containers, b.bankContents
	return h.depositAll(b, &n, &nb, n.equip[:])
}

// depositAll deposits every stack in slots, which is part of n, then commits n and nb.
func (h *Holder) depositAll(b *Bank, n *containers, nb *bankContents, slots []Stack) (bool, error) {
	any, short := false, false
	for j := range slots {
		s := slots[j]
		if s.Empty() {
			continue
		}
		got := nb.put(s.Def, s.Qty)
		if got > 0 {
			any = true
		}
		if got < s.Qty {
			short = true
			slots[j].Qty -= got
			continue
		}
		slots[j] = Stack{}
	}
	if !any {
		if short {
			return false, ErrBankFull
		}
		return false, nil
	}
	h.commit(n)
	b.commit(nb)
	return short, nil
}

// Withdraw takes up to qty of the item in bank slot i into the inventory: one stack for a stackable
// item, otherwise one slot each. It takes as many as fit; short reports that fewer than asked for
// fit (asking for more than the bank has isn't short: "all" asks for the most there could be).
// Nothing fitting at all is refused (ErrNoRoom) and changes nothing.
func (h *Holder) Withdraw(b *Bank, i int, qty int32) (short bool, err error) {
	if i < 0 || i >= b.n || qty < 1 {
		return false, invalid("withdraw %d from bank slot %d", qty, i)
	}
	n, nb := h.containers, b.bankContents
	d := nb.slots[i].Def
	want := min(qty, nb.slots[i].Qty)
	var got int32
	if d.Stackable {
		room := MaxStack
		if j := n.stackOf(d); j >= 0 {
			room -= n.inv[j].Qty
		} else if n.free() == 0 {
			room = 0
		}
		if got = min(want, room); got > 0 {
			n.place(Stack{Def: d, Qty: got}, -1)
		}
	} else {
		for got < want && n.place(Stack{Def: d, Qty: 1}, -1) {
			got++
		}
	}
	if got == 0 {
		return false, ErrNoRoom
	}
	nb.take(i, got)
	h.commit(&n)
	b.commit(&nb)
	return got < want, nil
}

// stackOf is the inventory slot holding d, or -1.
func (n *containers) stackOf(d *Def) int {
	for i := range n.inv {
		if n.inv[i].Def == d {
			return i
		}
	}
	return -1
}

// free is how many inventory slots are empty.
func (n *containers) free() int {
	k := 0
	for i := range n.inv {
		if n.inv[i].Empty() {
			k++
		}
	}
	return k
}

// The saved form of a Bank (characters.bank, jsonb), slots in order:
//
//	{"slots": [{"item": "shells", "qty": 250}, {"item": "logs", "qty": 1}]}
type savedBank struct {
	Slots []savedBankSlot `json:"slots"`
	// IDs is the rename version the item ids are at; left out for 0 (saves from before renames).
	IDs int `json:"ids,omitempty"`
}

type savedBankSlot struct {
	Item string `json:"item"`
	Qty  int32  `json:"qty"`
}

// Marshal is the bank as saved in the database.
func (b *Bank) Marshal() []byte {
	s := savedBank{Slots: make([]savedBankSlot, 0, b.n), IDs: b.ids}
	for _, st := range b.slots[:b.n] {
		s.Slots = append(s.Slots, savedBankSlot{Item: st.Def.ID, Qty: st.Qty})
	}
	out, err := json.Marshal(s)
	if err != nil {
		panic(err) // plain strings and numbers always marshal
	}
	return out
}

// LoadBank reads a saved bank, as strictly as Load reads a holder: anything it can't load exactly as
// saved is an error, so the world refuses the join rather than lose items. Items saved under an old
// id are moved to the new one first (data/items.json renames), and the bank is then at the latest
// rename version.
func (c *Catalog) LoadBank(raw []byte) (*Bank, error) {
	var s savedBank
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&s); err != nil {
		return nil, fmt.Errorf("item: saved bank: %w", err)
	}
	if err := c.checkRenameVersion("bank", s.IDs); err != nil {
		return nil, err
	}
	if len(s.Slots) > BankSize {
		return nil, fmt.Errorf("item: saved bank: %d slots, the bank has %d", len(s.Slots), BankSize)
	}
	b := c.NewBank()
	for i, ss := range s.Slots {
		ss.Item = c.renamed(ss.Item, s.IDs)
		d := c.byID[ss.Item]
		switch {
		case d == nil:
			return nil, fmt.Errorf("item: saved bank: unknown item %q", ss.Item)
		case ss.Qty < 1:
			return nil, fmt.Errorf("item: saved bank: %d of %q", ss.Qty, ss.Item)
		case b.find(d) >= 0:
			return nil, fmt.Errorf("item: saved bank: two stacks of %q", ss.Item)
		}
		b.slots[i] = Stack{Def: d, Qty: ss.Qty}
		b.n++
	}
	return b, nil
}

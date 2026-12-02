package item

import (
	"encoding/binary"
	"errors"
	"math/rand/v2"
	"testing"
)

// The item invariant test (world-server.md, "Item safety"; security.md, "Required tests"): random
// sequences of every operation, valid and not, never create or destroy an item except through a
// source or sink (Add and Remove, which tell the ledger), never leave a container in a state the
// rules don't allow, and change nothing at all when they fail. It's driven by bytes, so it runs as a
// seeded random test in the fast check and as a fuzz target (go test -fuzz FuzzItemInvariant).

// ledger sums what Add and Remove report, per item.
type ledger map[*Def]int64

func (l ledger) Record(_ Reason, d *Def, delta int64) { l[d] += delta }

// ops reads operations from bytes.
type ops struct{ b []byte }

func (o *ops) byte() byte {
	if len(o.b) == 0 {
		return 0
	}
	v := o.b[0]
	o.b = o.b[1:]
	return v
}

func (o *ops) u32() uint32 {
	var buf [4]byte
	for i := range buf {
		buf[i] = o.byte()
	}
	return binary.LittleEndian.Uint32(buf[:])
}

// slot is mostly a real inventory slot, sometimes one out of range.
func (o *ops) slot() int { return int(int8(o.byte())) % (InventorySize + 3) }

func (o *ops) qty() int32 {
	switch o.byte() % 4 {
	case 0:
		return int32(o.byte()%3) - 1 // -1, 0, 1
	case 1:
		return int32(o.byte()) + 1
	case 2:
		return MaxStack - int32(o.byte())
	}
	return int32(o.u32())
}

// runInvariant applies the operations in b to a holder, checking the invariants after each one.
func runInvariant(t *testing.T, c *Catalog, b []byte) {
	h := c.Start()
	l := ledger{}
	start := map[*Def]int64{}
	for _, d := range c.All() {
		start[d] = h.Count(d)
	}
	o := &ops{b: b}
	defs := c.All()
	for step := 0; len(o.b) > 0; step++ {
		before := h
		var err error
		var what string
		switch o.byte() % 6 {
		case 0:
			what = "add"
			err = h.Add(defs[int(o.byte())%len(defs)], o.qty(), ReasonTest, l)
		case 1:
			what = "remove"
			err = h.Remove(o.slot(), o.qty(), ReasonTest, l)
		case 2:
			what = "move"
			err = h.Move(o.slot(), o.slot())
		case 3:
			what = "equip"
			err = h.Equip(o.slot(), FixedLevels(o.byte()%12))
		case 4:
			what = "unequip"
			err = h.Unequip(Slot(o.byte() % (uint8(NumSlots) + 2)))
		case 5:
			what = "save and load"
			loaded, lerr := c.Load(h.Marshal())
			if lerr != nil {
				t.Fatalf("step %d: a holder that can't be loaded back: %v\n%s", step, lerr, h.Marshal())
			}
			if loaded.containers != h.containers {
				t.Fatalf("step %d: loaded back differently", step)
			}
		}
		if err != nil {
			if !errors.Is(err, ErrInvalid) && !Refused(err) {
				t.Fatalf("step %d %s: unexpected error %v", step, what, err)
			}
			if h != before {
				t.Fatalf("step %d: a failed %s (%v) changed the holder", step, what, err)
			}
		}
		checkHolder(t, c, &h, start, l, step, what)
	}
}

func checkHolder(t *testing.T, c *Catalog, h *Holder, start map[*Def]int64, l ledger, step int, what string) {
	t.Helper()
	for _, d := range c.All() {
		if got, want := h.Count(d), start[d]+l[d]; got != want {
			t.Fatalf("step %d %s: %d of %s, want %d: an item was made or lost outside a source or sink", step, what, got, d.ID, want)
		}
	}
	stacks := map[*Def]int{}
	for i, s := range h.inv {
		if s.Empty() {
			if s.Qty != 0 {
				t.Fatalf("step %d %s: empty slot %d has qty %d", step, what, i, s.Qty)
			}
			continue
		}
		if s.Qty < 1 || !s.Def.Stackable && s.Qty != 1 {
			t.Fatalf("step %d %s: slot %d holds %d of %s", step, what, i, s.Qty, s.Def.ID)
		}
		if s.Def.Stackable {
			if stacks[s.Def]++; stacks[s.Def] > 1 {
				t.Fatalf("step %d %s: two stacks of %s", step, what, s.Def.ID)
			}
		}
	}
	for sl, s := range h.equip {
		if s.Empty() {
			continue
		}
		if s.Def.Equip == nil || s.Def.Equip.Slot != Slot(sl) || s.Qty < 1 || !s.Def.Stackable && s.Qty != 1 {
			t.Fatalf("step %d %s: %d of %s worn in %v", step, what, s.Qty, s.Def.ID, Slot(sl))
		}
	}
	if m := h.equip[MainHand]; !m.Empty() && m.Def.Equip.TwoHanded && !h.equip[OffHand].Empty() {
		t.Fatalf("step %d %s: a two-hander and an off-hand item", step, what)
	}
}

func TestItemInvariant(t *testing.T) {
	c := testCatalog(t)
	rng := rand.New(rand.NewPCG(1, 2))
	for range 300 {
		b := make([]byte, 400)
		for i := range b {
			b[i] = byte(rng.Uint32())
		}
		runInvariant(t, c, b)
	}
}

func FuzzItemInvariant(f *testing.F) {
	f.Add([]byte{0, 3, 1, 50, 3, 0, 5, 4, 4, 2, 0, 1})
	f.Add([]byte{0, 4, 1, 1, 0, 5, 1, 1, 3, 1, 11, 3, 2, 11})
	c := testCatalog(f)
	f.Fuzz(func(t *testing.T, b []byte) { runInvariant(t, c, b) })
}

package item

import (
	"errors"
	"testing"
)

func TestMoveSwapsSlots(t *testing.T) {
	c := testCatalog(t)
	var h Holder
	mustAdd(t, &h, c.Get("pebble"), 1)
	mustAdd(t, &h, c.Get("shells"), 5)
	h.TakeDirty()
	if err := h.Move(0, 1); err != nil {
		t.Fatal(err)
	}
	if h.Inventory(0).Def != c.Get("shells") || h.Inventory(1).Def != c.Get("pebble") {
		t.Fatal("not swapped")
	}
	if inv, _ := h.TakeDirty(); inv != 0b11 {
		t.Fatalf("dirty %b", inv)
	}
	if err := h.Move(1, 29); err != nil || h.Inventory(29).Def != c.Get("pebble") || !h.Inventory(1).Empty() {
		t.Fatal("move to an empty slot")
	}
	for _, m := range [][2]int{{2, 3}, {-1, 0}, {0, 30}, {30, 0}} {
		if err := h.Move(m[0], m[1]); !errors.Is(err, ErrInvalid) {
			t.Errorf("move %v: %v", m, err)
		}
	}
	v := h.Version()
	if err := h.Move(0, 0); err != nil || h.Version() != v {
		t.Fatal("moving to the same slot changed something")
	}
}

func TestStacking(t *testing.T) {
	c := testCatalog(t)
	var h Holder
	shells, pebble := c.Get("shells"), c.Get("pebble")
	mustAdd(t, &h, pebble, 3)
	mustAdd(t, &h, shells, 100)
	mustAdd(t, &h, shells, 50)
	if h.Inventory(3).Qty != 150 || h.Count(shells) != 150 || h.Count(pebble) != 3 {
		t.Fatalf("stacks: %+v", h.inv)
	}
	if err := h.Add(shells, MaxStack-150+1, ReasonTest, nil); !errors.Is(err, ErrNoRoom) {
		t.Fatalf("overfilling a stack: %v", err)
	}
	mustAdd(t, &h, shells, MaxStack-150)
	if h.Inventory(3).Qty != MaxStack {
		t.Fatal("full stack")
	}
	mustAdd(t, &h, pebble, 26)
	if err := h.Add(pebble, 1, ReasonTest, nil); !errors.Is(err, ErrNoRoom) {
		t.Fatalf("full inventory: %v", err)
	}
	if err := h.Add(pebble, 0, ReasonTest, nil); !errors.Is(err, ErrInvalid) {
		t.Fatal("added none")
	}
	// All or nothing.
	var g Holder
	mustAdd(t, &g, pebble, 28)
	if err := g.Add(pebble, 3, ReasonTest, nil); !errors.Is(err, ErrNoRoom) || g.Count(pebble) != 28 {
		t.Fatalf("partial add: %v, %d", err, g.Count(pebble))
	}
}

func TestRemove(t *testing.T) {
	c := testCatalog(t)
	var h Holder
	mustAdd(t, &h, c.Get("shells"), 10)
	if err := h.Remove(0, 4, ReasonTest, nil); err != nil || h.Inventory(0).Qty != 6 {
		t.Fatal(err)
	}
	if err := h.Remove(0, 7, ReasonTest, nil); !errors.Is(err, ErrInvalid) {
		t.Fatal("removed more than there was")
	}
	if err := h.Remove(0, 6, ReasonTest, nil); err != nil || !h.Inventory(0).Empty() {
		t.Fatal("removing the last of a stack")
	}
	if err := h.Remove(0, 1, ReasonTest, nil); !errors.Is(err, ErrInvalid) {
		t.Fatal("removed from an empty slot")
	}
}

func TestEquipAndUnequip(t *testing.T) {
	c := testCatalog(t)
	h := c.Start()
	loin := c.Get("loincloth")
	if err := h.Unequip(Legs); err != nil {
		t.Fatal(err)
	}
	if h.Inventory(0).Def != loin || !h.Equipped(Legs).Empty() {
		t.Fatal("unequip")
	}
	if inv, eq := h.TakeDirty(); inv != 1 || eq != 1<<Legs {
		t.Fatalf("dirty %b %b", inv, eq)
	}
	if err := h.Equip(0, FixedLevels(1)); err != nil || h.Equipped(Legs).Def != loin || !h.Inventory(0).Empty() {
		t.Fatal("equip")
	}
	if err := h.Unequip(Head); !errors.Is(err, ErrInvalid) {
		t.Fatal("unequipped an empty slot")
	}
	mustAdd(t, &h, c.Get("shells"), 1)
	if err := h.Equip(0, FixedLevels(1)); !errors.Is(err, ErrInvalid) {
		t.Fatal("equipped shells")
	}
	if err := h.Equip(5, FixedLevels(1)); !errors.Is(err, ErrInvalid) {
		t.Fatal("equipped from an empty slot")
	}
}

func TestEquipSwapsIntoTheSameSlot(t *testing.T) {
	c := testCatalog(t)
	var h Holder
	club, shield := c.Get("club"), c.Get("shield")
	mustAdd(t, &h, c.Get("pebble"), 1)
	mustAdd(t, &h, club, 2)
	if err := h.Equip(1, FixedLevels(1)); err != nil {
		t.Fatal(err)
	}
	if err := h.Equip(2, FixedLevels(1)); err != nil {
		t.Fatal(err)
	}
	if h.Equipped(MainHand).Def != club || h.Inventory(2).Def != club || !h.Inventory(1).Empty() {
		t.Fatal("the club that came off should go where the new one was")
	}
	mustAdd(t, &h, shield, 1)
	if err := h.Equip(1, FixedLevels(1)); err != nil || h.Equipped(OffHand).Def != shield {
		t.Fatal("shield")
	}
}

func TestTwoHanded(t *testing.T) {
	c := testCatalog(t)
	club, big, shield := c.Get("club"), c.Get("big_club"), c.Get("shield")
	setup := func() Holder {
		var h Holder
		mustAdd(t, &h, club, 1)
		mustAdd(t, &h, shield, 1)
		mustAdd(t, &h, big, 1)
		for _, i := range []int{0, 1} {
			if err := h.Equip(i, FixedLevels(1)); err != nil {
				t.Fatal(err)
			}
		}
		return h
	}
	h := setup()
	if err := h.Equip(2, FixedLevels(9)); !Refused(err) {
		t.Fatalf("strength 9: %v", err)
	}
	var le *LevelError
	if err := h.Equip(2, FixedLevels(9)); !errors.As(err, &le) || le.Skill != "strength" || le.Level != 10 {
		t.Fatalf("level error %v", err)
	}
	// Both hands come off: the club into the big club's slot, the shield into the next free one.
	if err := h.Equip(2, FixedLevels(10)); err != nil {
		t.Fatal(err)
	}
	if h.Equipped(MainHand).Def != big || !h.Equipped(OffHand).Empty() || h.Inventory(2).Def != club || h.Inventory(0).Def != shield {
		t.Fatalf("after the two-hander: %+v / %+v", h.inv[:3], h.equip)
	}
	// A shield takes the two-hander off.
	if err := h.Equip(0, FixedLevels(1)); err != nil {
		t.Fatal(err)
	}
	if h.Equipped(OffHand).Def != shield || !h.Equipped(MainHand).Empty() || h.Inventory(0).Def != big {
		t.Fatal("shield over a two-hander")
	}
	// A full inventory: both hands can't come off for a two-hander, so nothing changes.
	h = setup()
	mustAdd(t, &h, c.Get("pebble"), InventorySize-1)
	before := h
	if err := h.Equip(2, FixedLevels(10)); !errors.Is(err, ErrNoRoom) {
		t.Fatalf("full: %v", err)
	}
	if h != before {
		t.Fatal("a refused equip changed something")
	}
}

func TestStackedAmmo(t *testing.T) {
	c := testCatalog(t)
	darts, arrows := c.Get("darts"), c.Get("arrows")
	var h Holder
	mustAdd(t, &h, darts, 10)
	if err := h.Equip(0, FixedLevels(1)); err != nil {
		t.Fatal(err)
	}
	mustAdd(t, &h, darts, 5)
	if err := h.Equip(0, FixedLevels(1)); err != nil || h.Equipped(Ammo).Qty != 15 || !h.Inventory(0).Empty() {
		t.Fatal("ammo should add to the worn stack")
	}
	mustAdd(t, &h, arrows, 7)
	if err := h.Equip(0, FixedLevels(1)); err != nil || h.Equipped(Ammo).Def != arrows || h.Inventory(0).Qty != 15 {
		t.Fatal("swapping ammo")
	}
	// Taking ammo off joins the inventory's stack of it.
	mustAdd(t, &h, arrows, 3)
	if err := h.Unequip(Ammo); err != nil || h.Count(arrows) != 10 || h.Inventory(1).Qty != 10 {
		t.Fatalf("unequip ammo: %v %+v", err, h.inv[:2])
	}
	// A worn stack can't overflow.
	if err := h.Equip(0, FixedLevels(1)); err != nil {
		t.Fatal(err)
	}
	mustAdd(t, &h, darts, MaxStack-14)
	if err := h.Equip(0, FixedLevels(1)); !errors.Is(err, ErrNoRoom) {
		t.Fatalf("overflowing worn ammo: %v", err)
	}
}

func TestSaveRoundTrip(t *testing.T) {
	c := testCatalog(t)
	h := c.Start()
	mustAdd(t, &h, c.Get("shells"), 1234)
	mustAdd(t, &h, c.Get("pebble"), 2)
	mustAdd(t, &h, c.Get("darts"), 9)
	if err := h.Equip(3, FixedLevels(1)); err != nil {
		t.Fatal(err)
	}
	raw := h.Marshal()
	want := `{"inventory":[{"slot":0,"item":"shells","qty":1234},{"slot":1,"item":"pebble","qty":1},{"slot":2,"item":"pebble","qty":1}],` +
		`"equipment":[{"slot":"legs","item":"loincloth","qty":1},{"slot":"ammo","item":"darts","qty":9}]}`
	if string(raw) != want {
		t.Fatalf("saved as\n%s\nwant\n%s", raw, want)
	}
	g, err := c.Load(raw)
	if err != nil {
		t.Fatal(err)
	}
	if g.containers != h.containers {
		t.Fatal("loaded differently")
	}
	var empty Holder
	if string(empty.Marshal()) != `{"inventory":[],"equipment":[]}` {
		t.Fatal(string(empty.Marshal()))
	}
}

func TestLoadRefusesWhatItCantLoadExactly(t *testing.T) {
	c := testCatalog(t)
	for _, raw := range []string{
		``,
		`{"inventory":[{"slot":0,"item":"gone","qty":1}],"equipment":[]}`,
		`{"inventory":[{"slot":30,"item":"pebble","qty":1}],"equipment":[]}`,
		`{"inventory":[{"slot":-1,"item":"pebble","qty":1}],"equipment":[]}`,
		`{"inventory":[{"slot":0,"item":"pebble","qty":1},{"slot":0,"item":"pebble","qty":1}],"equipment":[]}`,
		`{"inventory":[{"slot":0,"item":"pebble","qty":2}],"equipment":[]}`,
		`{"inventory":[{"slot":0,"item":"shells","qty":0}],"equipment":[]}`,
		`{"inventory":[{"slot":0,"item":"shells","qty":1},{"slot":1,"item":"shells","qty":1}],"equipment":[]}`,
		`{"inventory":[],"equipment":[{"slot":"head","item":"loincloth","qty":1}]}`,
		`{"inventory":[],"equipment":[{"slot":"tail","item":"loincloth","qty":1}]}`,
		`{"inventory":[],"equipment":[{"slot":"legs","item":"loincloth","qty":1},{"slot":"legs","item":"loincloth","qty":1}]}`,
		`{"inventory":[],"equipment":[{"slot":"main_hand","item":"big_club","qty":1},{"slot":"off_hand","item":"shield","qty":1}]}`,
		`{"inventory":[],"equipment":[],"bank":[]}`,
	} {
		if _, err := c.Load([]byte(raw)); err == nil {
			t.Errorf("loaded %s", raw)
		}
	}
}

func TestFitsMatchesAdd(t *testing.T) {
	c := testCatalog(t)
	var h Holder
	pebble, shells := c.Get("pebble"), c.Get("shells")
	mustAdd(t, &h, shells, 5)
	for range InventorySize - 2 {
		mustAdd(t, &h, pebble, 1)
	}
	v := h.Version()
	if !h.Fits(pebble, 1) || h.Fits(pebble, 2) || !h.Fits(shells, 1000) || h.Fits(nil, 1) || h.Fits(pebble, 0) {
		t.Fatal("Fits with one free slot")
	}
	mustAdd(t, &h, pebble, 1)
	if h.Fits(pebble, 1) || !h.Fits(shells, 1) || h.Fits(shells, MaxStack) {
		t.Fatal("Fits when full")
	}
	if h.Version() != v+1 {
		t.Fatal("Fits changed the holder")
	}
}

func TestMakeTakesTheInputsAndPutsTheFirstOutputInTheirPlace(t *testing.T) {
	c := testCatalog(t)
	raw, fish, shells, pebble := c.Get("raw_fish"), c.Get("fish"), c.Get("shells"), c.Get("pebble")
	var h Holder
	mustAdd(t, &h, pebble, 1) // slot 0
	mustAdd(t, &h, raw, 2)    // slots 1 and 2
	mustAdd(t, &h, shells, 10)
	h.TakeDirty()
	l := ledger{}
	if err := h.Make([]Stack{{raw, 1}, {shells, 4}}, []Stack{{fish, 1}}, ReasonMake, l); err != nil {
		t.Fatal(err)
	}
	if got := h.Inventory(1); got.Def != fish {
		t.Errorf("slot 1 holds %v, want the cooked fish where the raw one was", got.Def)
	}
	if h.Inventory(2).Def != raw || h.Count(shells) != 6 {
		t.Errorf("took the wrong inputs: slot 2 %v, %d shells", h.Inventory(2).Def, h.Count(shells))
	}
	if l[raw] != -1 || l[shells] != -4 || l[fish] != 1 {
		t.Errorf("ledger %v", l)
	}
	if inv, _ := h.TakeDirty(); inv != 1<<1|1<<3 {
		t.Errorf("dirty slots %b", inv)
	}
}

func TestMakeChangesNothingWhenItCant(t *testing.T) {
	c := testCatalog(t)
	raw, fish, pebble := c.Get("raw_fish"), c.Get("fish"), c.Get("pebble")
	var h Holder
	mustAdd(t, &h, raw, 1)
	before := h
	if err := h.Make([]Stack{{raw, 2}}, []Stack{{fish, 1}}, ReasonMake, nil); !errors.Is(err, ErrMissing) || h != before {
		t.Errorf("two raw from one: %v", err)
	}
	if !Refused(ErrMissing) {
		t.Error("a missing input is a refusal, not an invalid operation")
	}
	for h.Fits(pebble, 1) {
		mustAdd(t, &h, pebble, 1)
	}
	before = h
	if err := h.Make([]Stack{{raw, 1}}, []Stack{{fish, 1}, {pebble, 1}}, ReasonMake, nil); !errors.Is(err, ErrNoRoom) || h != before {
		t.Errorf("two outputs into one freed slot: %v", err)
	}
	if err := h.Make([]Stack{{raw, 1}}, []Stack{{fish, 1}}, ReasonMake, nil); err != nil {
		t.Errorf("one output into the freed slot: %v", err)
	}
	if err := h.Make([]Stack{{nil, 1}}, nil, ReasonMake, nil); !errors.Is(err, ErrInvalid) {
		t.Errorf("nil input: %v", err)
	}
}

func TestHasAllCountsOnlyTheInventory(t *testing.T) {
	c := testCatalog(t)
	h := c.Start()
	loincloth := c.Get("loincloth")
	if h.HasAll([]Stack{{loincloth, 1}}) {
		t.Error("a worn item counted as an input")
	}
	mustAdd(t, &h, c.Get("raw_fish"), 2)
	if !h.HasAll([]Stack{{c.Get("raw_fish"), 2}}) || h.HasAll([]Stack{{c.Get("raw_fish"), 3}}) {
		t.Error("wrong count")
	}
}

// Firing takes one worn ammo out for the caller to hold; picking up the same ammo puts it back in the
// ammo slot, and other ammo goes in the inventory.
func TestFireAmmoAndPickItBackUp(t *testing.T) {
	c := testCatalog(t)
	darts, arrows := c.Get("darts"), c.Get("arrows")
	var h Holder
	if _, err := h.FireAmmo(); !errors.Is(err, ErrInvalid) {
		t.Fatalf("fired with nothing worn: %v", err)
	}
	mustAdd(t, &h, darts, 2)
	if err := h.Equip(0, FixedLevels(1)); err != nil {
		t.Fatal(err)
	}
	h.TakeDirty()
	shot, err := h.FireAmmo()
	if err != nil || shot.Def != darts || shot.Qty != 1 || h.Equipped(Ammo).Qty != 1 {
		t.Fatalf("fired %+v (%v), %d left", shot, err, h.Equipped(Ammo).Qty)
	}
	if _, equip := h.TakeDirty(); equip != 1<<Ammo {
		t.Fatalf("dirty equipment %b", equip)
	}
	last, _ := h.FireAmmo()
	if !h.Equipped(Ammo).Empty() {
		t.Fatal("the last dart is still worn")
	}
	mustAdd(t, &h, darts, 1) // so a picked-up dart has somewhere to go back to
	if err := h.Equip(0, FixedLevels(1)); err != nil {
		t.Fatal(err)
	}
	pile := Stack{Def: darts, Qty: shot.Qty + last.Qty}
	if err := h.Take(&pile); err != nil || !pile.Empty() || h.Equipped(Ammo).Qty != 3 || h.Count(darts) != 3 {
		t.Fatalf("took %v: %d worn, %d in all", err, h.Equipped(Ammo).Qty, h.Count(darts))
	}
	other := Stack{Def: arrows, Qty: 4}
	if err := h.Take(&other); err != nil || h.Inventory(0) != (Stack{Def: arrows, Qty: 4}) || h.Equipped(Ammo).Def != darts {
		t.Fatalf("arrows went to %v; worn %v", h.Inventory(0), h.Equipped(Ammo))
	}
}

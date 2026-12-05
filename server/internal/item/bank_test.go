package item

import (
	"errors"
	"fmt"
	"slices"
	"testing"
)

func bankItems(b *Bank) []string {
	var out []string
	for i := range b.Len() {
		s := b.Slot(i)
		out = append(out, fmt.Sprintf("%s×%d", s.Def.ID, s.Qty))
	}
	return out
}

func TestDepositStacksEverything(t *testing.T) {
	c := testCatalog(t)
	h, b := Holder{}, &Bank{}
	pebble, shells := c.Get("pebble"), c.Get("shells")
	mustAdd(t, &h, pebble, 4)
	mustAdd(t, &h, shells, 100)
	// Three pebbles from four slots: the clicked slot first, then the others in order.
	if short, err := h.Deposit(b, 2, 3); err != nil || short {
		t.Fatalf("deposit: short %v, %v", short, err)
	}
	if got := bankItems(b); !slices.Equal(got, []string{"pebble×3"}) {
		t.Fatalf("bank %v", got)
	}
	if h.Inventory(2).Def != nil || h.Inventory(0).Def != nil || h.Inventory(1).Def != nil || h.Inventory(3).Def != pebble {
		t.Fatalf("took the wrong pebbles")
	}
	// All of them (asking for more than there is isn't short), and the shells join a new slot.
	if short, err := h.Deposit(b, 3, MaxStack); err != nil || short {
		t.Fatalf("deposit all: short %v, %v", short, err)
	}
	if _, err := h.Deposit(b, 4, 40); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Deposit(b, 4, 60); err != nil {
		t.Fatal(err)
	}
	if got := bankItems(b); !slices.Equal(got, []string{"pebble×4", "shells×100"}) {
		t.Fatalf("bank %v", got)
	}
	if h.Count(pebble) != 0 || h.Count(shells) != 0 {
		t.Fatal("deposited items are still in the inventory")
	}
	if dirty := b.TakeDirty(nil); !slices.Equal(dirty, []int{0, 1}) {
		t.Fatalf("dirty %v", dirty)
	}
	if dirty := b.TakeDirty(nil); len(dirty) != 0 {
		t.Fatalf("dirty again %v", dirty)
	}
}

func TestWithdraw(t *testing.T) {
	c := testCatalog(t)
	h, b := Holder{}, &Bank{}
	pebble, shells, club := c.Get("pebble"), c.Get("shells"), c.Get("club")
	mustAdd(t, &h, club, 1)
	mustAdd(t, &h, pebble, 5)
	mustAdd(t, &h, shells, 10)
	if _, err := h.DepositInventory(b); err != nil {
		t.Fatal(err)
	}
	if got := bankItems(b); !slices.Equal(got, []string{"club×1", "pebble×5", "shells×10"}) {
		t.Fatalf("bank %v", got)
	}
	b.TakeDirty(nil)
	// Taking the last club closes the gap.
	if short, err := h.Withdraw(b, 0, 1); err != nil || short {
		t.Fatalf("withdraw: %v %v", short, err)
	}
	if got := bankItems(b); !slices.Equal(got, []string{"pebble×5", "shells×10"}) {
		t.Fatalf("bank %v", got)
	}
	if dirty := b.TakeDirty(nil); !slices.Equal(dirty, []int{0, 1, 2}) {
		t.Fatalf("dirty %v", dirty)
	}
	// Fill all but one slot (club, darts, 26 pebbles, shells): withdrawing five pebbles takes one,
	// and says it fell short.
	mustAdd(t, &h, c.Get("darts"), 1)
	mustAdd(t, &h, pebble, 26)
	mustAdd(t, &h, shells, 1)
	before := h.Count(pebble)
	if short, err := h.Withdraw(b, 0, 5); err != nil || !short {
		t.Fatalf("withdraw 5 into 1 free slot: short %v, %v", short, err)
	}
	if h.Count(pebble) != before+1 || b.Count(pebble) != 4 {
		t.Fatalf("pebbles: %d held, %d banked", h.Count(pebble), b.Count(pebble))
	}
	// A full inventory takes no more pebbles, but shells join their stack.
	hb, bb := h, *b
	if _, err := h.Withdraw(b, 0, 1); !errors.Is(err, ErrNoRoom) || h != hb || *b != bb {
		t.Fatalf("withdraw into a full inventory: %v", err)
	}
	if short, err := h.Withdraw(b, 1, 3); err != nil || short || h.Count(shells) != 4 {
		t.Fatalf("withdraw shells: %v %v, %d", short, err, h.Count(shells))
	}
	// Invalid: out of range, past the end, nothing.
	for _, tc := range []struct{ slot, qty int }{{-1, 1}, {2, 1}, {BankSize, 1}, {0, 0}, {0, -3}} {
		if _, err := h.Withdraw(b, tc.slot, int32(tc.qty)); !errors.Is(err, ErrInvalid) {
			t.Errorf("withdraw %d from %d: %v", tc.qty, tc.slot, err)
		}
	}
}

func TestStacksNeverOverflow(t *testing.T) {
	c := testCatalog(t)
	h, b := Holder{}, &Bank{}
	shells := c.Get("shells")
	mustAdd(t, &h, shells, MaxStack)
	if _, err := h.Deposit(b, 0, MaxStack); err != nil {
		t.Fatal(err)
	}
	mustAdd(t, &h, shells, 10)
	hb, bb := h, *b
	if _, err := h.Deposit(b, 0, 10); !errors.Is(err, ErrBankFull) || h != hb || *b != bb {
		t.Fatalf("depositing past MaxStack: %v", err)
	}
	// Withdrawing tops the inventory stack up to MaxStack and no further.
	if short, err := h.Withdraw(b, 0, MaxStack); err != nil || !short || h.Count(shells) != int64(MaxStack) {
		t.Fatalf("withdraw: %v %v, %d", short, err, h.Count(shells))
	}
	if h.Count(shells)+b.Count(shells) != int64(MaxStack)+10 {
		t.Fatal("shells were lost")
	}
}

// A bank with all 400 slots filled takes more of what it has, but nothing new.
func TestTheBankFillsUp(t *testing.T) {
	f := testFile()
	for i := range BankSize {
		f.Items = append(f.Items, DefFile{ID: fmt.Sprintf("thing_%d", i), Name: "Thing", Examine: "x", Options: []string{"drop", "examine"}})
	}
	c, problems := NewCatalog(f, testSkills, 100)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	h, b := Holder{}, &Bank{}
	for i := range BankSize {
		mustAdd(t, &h, c.Get(fmt.Sprintf("thing_%d", i)), 1)
		if _, err := h.DepositInventory(b); err != nil {
			t.Fatal(err)
		}
	}
	if b.Len() != BankSize {
		t.Fatalf("%d slots filled", b.Len())
	}
	mustAdd(t, &h, c.Get("pebble"), 1)
	hb, bb := h, *b
	if _, err := h.Deposit(b, 0, 1); !errors.Is(err, ErrBankFull) || h != hb || *b != bb {
		t.Fatalf("deposit into a full bank: %v", err)
	}
	if _, err := h.DepositInventory(b); !errors.Is(err, ErrBankFull) || h != hb || *b != bb {
		t.Fatalf("deposit inventory into a full bank: %v", err)
	}
	// A quest reward: more of what's there fits, anything new doesn't, and nothing changes then.
	l := ledger{}
	if err := b.Add(c.Get("pebble"), 1, ReasonQuest, l); !errors.Is(err, ErrBankFull) || *b != bb || l[c.Get("pebble")] != 0 {
		t.Fatalf("a new item into a full bank: %v", err)
	}
	if err := b.Add(c.Get("thing_3"), 2, ReasonQuest, l); err != nil || b.Count(c.Get("thing_3")) != 3 || l[c.Get("thing_3")] != 2 {
		t.Fatalf("more of an item already there: %v, %d", err, b.Count(c.Get("thing_3")))
	}
	bb = *b
	// One that fits and one that doesn't: the first goes in, and it's short.
	mustAdd(t, &h, c.Get("thing_7"), 1)
	if short, err := h.DepositInventory(b); err != nil || !short || h.Count(c.Get("thing_7")) != 0 || h.Count(c.Get("pebble")) != 1 {
		t.Fatalf("partly full: short %v, %v", short, err)
	}
	// Saved and loaded back as it was.
	lb, err := c.LoadBank(b.Marshal())
	if err != nil || lb.bankContents != b.bankContents {
		t.Fatalf("load: %v", err)
	}
}

func TestDepositEquipment(t *testing.T) {
	c := testCatalog(t)
	h, b := c.Start(), &Bank{}
	mustAdd(t, &h, c.Get("darts"), 20)
	if err := h.Equip(0, FixedLevels(1)); err != nil {
		t.Fatal(err)
	}
	if short, err := h.DepositEquipment(b); err != nil || short {
		t.Fatalf("%v %v", short, err)
	}
	for s := range NumSlots {
		if !h.Equipped(s).Empty() {
			t.Fatalf("still wearing %v", s)
		}
	}
	if got := bankItems(b); !slices.Equal(got, []string{"loincloth×1", "darts×20"}) {
		t.Fatalf("bank %v", got)
	}
	// Nothing worn: nothing happens, and it isn't an error.
	v := h.Version()
	if short, err := h.DepositEquipment(b); err != nil || short || h.Version() != v {
		t.Fatalf("again: %v %v", short, err)
	}
}

func TestLoadBankRefusesWhatItCantLoad(t *testing.T) {
	c := testCatalog(t)
	for _, raw := range []string{
		`{"slots":[{"item":"nope","qty":1}]}`,
		`{"slots":[{"item":"pebble","qty":0}]}`,
		`{"slots":[{"item":"pebble","qty":1},{"item":"pebble","qty":2}]}`,
		`{"slots":[],"tabs":[]}`,
		`[]`,
	} {
		if _, err := c.LoadBank([]byte(raw)); err == nil {
			t.Errorf("loaded %s", raw)
		}
	}
	b, err := c.LoadBank([]byte(`{"slots":[{"item":"pebble","qty":7},{"item":"shells","qty":99}]}`))
	if err != nil || !slices.Equal(bankItems(b), []string{"pebble×7", "shells×99"}) {
		t.Fatalf("%v %v", bankItems(b), err)
	}
}

func TestGroundStacks(t *testing.T) {
	c := testCatalog(t)
	h := Holder{}
	shells, pebble := c.Get("shells"), c.Get("pebble")
	mustAdd(t, &h, shells, 30)
	g, err := h.Drop(0)
	if err != nil || g.Def != shells || g.Qty != 30 || h.Count(shells) != 0 {
		t.Fatalf("drop: %v %v", g, err)
	}
	if _, err := h.Drop(0); !errors.Is(err, ErrInvalid) {
		t.Fatalf("drop from an empty slot: %v", err)
	}
	for range InventorySize {
		mustAdd(t, &h, pebble, 1)
	}
	hb, gb := h, g
	if err := h.Take(&g); !errors.Is(err, ErrNoRoom) || h != hb || g != gb {
		t.Fatalf("take into a full inventory: %v", err)
	}
	if err := h.Remove(0, 1, ReasonTest, nil); err != nil {
		t.Fatal(err)
	}
	if err := h.Take(&g); err != nil || !g.Empty() || h.Count(shells) != 30 {
		t.Fatalf("take: %v, %v", err, g)
	}
	if _, err := Spawn(pebble, 2, ReasonLoot, nil); !errors.Is(err, ErrInvalid) {
		t.Fatalf("spawned two of an item that doesn't stack: %v", err)
	}
	l := ledger{}
	s, err := Spawn(shells, 5, ReasonLoot, l)
	if err != nil || l[shells] != 5 {
		t.Fatal(err)
	}
	Despawn(&s, ReasonExpired, l)
	if !s.Empty() || l[shells] != 0 {
		t.Fatalf("despawn: %v %v", s, l[shells])
	}
}

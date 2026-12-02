package region

import (
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/navmesh"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/persist"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// The bank through the region: walking up to a Stash Cave opens it, deposits and withdrawals move
// items and save straight away, walking away closes it, and a bad request changes nothing
// (security.md, "Required tests").

// The test region's Stash Cave is exported from the scene: it must be on the navmesh, near the spawn.
func TestTheTestRegionHasABank(t *testing.T) {
	h := newHarness(t)
	if len(h.r.banks) == 0 {
		t.Fatal("test_greybox has no bank: place a BankMarker in client/regions/test_greybox/region.tscn and export it")
	}
	if d := h.r.banks[0].Dist(h.r.spawns[0]); d > 40 {
		t.Fatalf("the bank is %.0f m from the spawn: put it nearer", d)
	}
}

// bankHarness has one bank, 6 m east of the spawn, so tests don't depend on where the scene's is.
func bankHarness(t *testing.T) (*harness, *fakeSaver) {
	h, f := saverHarness(t)
	h.r.banks = []navmesh.Vec3{dequantise(quantise(h.ground(0, 14)))}
	return h, f
}

func (h *harness) bankIntent(s SessionID, m proto.Message) {
	h.send(Input{Kind: InputIntent, Session: s, Msg: m})
}

// joinBanker joins a saved character with items and a bank.
func (h *harness) joinBanker(s SessionID, character string, items item.Holder, bank *item.Bank) *fakeClient {
	h.t.Helper()
	c := &fakeClient{t: h.t, r: h.r}
	h.clients[s] = c
	h.send(Input{Kind: InputJoin, Session: s, Client: c, Name: "Grug", Character: character,
		Lease: "lease-" + character, HP: persist.HPFull, Items: &items, Bank: bank})
	h.r.Step()
	w, ok := first[*proto.Welcome](c.take())
	if !ok {
		h.t.Fatal("no welcome")
	}
	h.ids[s] = EntityID(w.Entity)
	return c
}

// openBank asks to open bank 0 and steps until it opens, returning what bank_opened held.
func (h *harness) openBank(s SessionID) []proto.BankSlot {
	h.t.Helper()
	h.bankIntent(s, &proto.BankOpen{Bank: 0})
	var got []proto.BankSlot
	h.stepUntil(10*h.hz, "bank_opened", func() bool {
		m, ok := first[*proto.BankOpened](h.clients[s].take())
		if ok {
			got = m.Slots
		}
		return ok
	})
	return got
}

func TestWalkingUpToABankOpensIt(t *testing.T) {
	h, _ := bankHarness(t)
	c := itemCatalog(t)
	bank := &item.Bank{}
	kit := starterKit(t, c)
	if _, err := kit.Deposit(bank, 0, 40); err != nil {
		t.Fatal(err)
	}
	me := h.joinBanker(1, "c1", kit, bank)
	e := h.entity(1)
	if h.r.inReach(e, h.r.banks[0]) {
		t.Fatal("the test bank should start out of reach")
	}
	h.bankIntent(1, &proto.BankOpen{Bank: 0})
	h.r.Step()
	if _, ok := first[*proto.PathStarted](me.take()); !ok || !e.moving {
		t.Fatal("asking for the bank from afar should walk you there")
	}
	slots := h.openBank(1)
	if !h.r.inReach(e, h.r.banks[0]) || !e.bankOpen {
		t.Fatal("opened out of reach")
	}
	if len(slots) != 1 || slots[0] != (proto.BankSlot{Slot: 0, ItemID: "shells", Qty: 40}) {
		t.Fatalf("bank_opened %+v", slots)
	}
	// Asking again, in reach, opens it straight away.
	h.bankIntent(1, &proto.BankOpen{Bank: 0})
	h.r.Step()
	if _, ok := first[*proto.BankOpened](me.take()); !ok {
		t.Fatal("no bank_opened when already there")
	}
	// Walking away closes it.
	h.moveTo(1, h.ground(-6, 14))
	h.r.Step()
	if _, ok := first[*proto.BankClosed](me.take()); !ok || e.bankOpen {
		t.Fatal("walking away should close the bank")
	}
}

func TestClickingElsewhereCancelsWalkingToTheBank(t *testing.T) {
	h, _ := bankHarness(t)
	me := h.joinBanker(1, "c1", item.Holder{}, &item.Bank{})
	h.bankIntent(1, &proto.BankOpen{Bank: 0})
	h.r.Step()
	h.moveTo(1, h.ground(-10, 18))
	h.steps(10 * h.hz)
	for _, m := range me.take() {
		if _, ok := m.(*proto.BankOpened); ok {
			t.Fatal("the bank opened after clicking somewhere else")
		}
	}
}

func TestDepositAndWithdraw(t *testing.T) {
	h, f := bankHarness(t)
	c := itemCatalog(t)
	me := h.joinBanker(1, "c1", starterKit(t, c), &item.Bank{})
	h.openBank(1)
	f.take()
	e := h.entity(1)

	// Deposit 30 shells from slot 0: the inventory and the bank change, and it's saved at once.
	h.bankIntent(1, &proto.BankDeposit{Slot: 0, ItemID: "shells", Qty: 30})
	h.r.Step()
	msgs := me.take()
	inv, _ := first[*proto.InventoryChanged](msgs)
	bc, _ := first[*proto.BankChanged](msgs)
	if inv == nil || len(inv.Slots) != 1 || inv.Slots[0] != (proto.InventorySlot{Slot: 0, ItemID: "shells", Qty: 70}) {
		t.Fatalf("inventory_changed %+v", inv)
	}
	if bc == nil || len(bc.Slots) != 1 || bc.Slots[0] != (proto.BankSlot{Slot: 0, ItemID: "shells", Qty: 30}) {
		t.Fatalf("bank_changed %+v", bc)
	}
	saves := f.take()
	if len(saves) != 1 || saves[0].Bank == nil || saves[0].Items == nil {
		t.Fatalf("a deposit should save the items and the bank straight away: %+v", saves)
	}
	if b, err := c.LoadBank(saves[0].Bank); err != nil || b.Count(c.Get("shells")) != 30 {
		t.Fatalf("saved bank %s: %v", saves[0].Bank, err)
	}

	// Deposit everything worn, then everything carried.
	h.bankIntent(1, &proto.BankDepositAll{Container: proto.ItemContainerEquipment})
	h.r.Step()
	if w, ok := first[*proto.WornChanged](me.take()); !ok || len(w.Worn) != 0 {
		t.Fatalf("depositing your equipment should change what you wear: %+v", w)
	}
	h.bankIntent(1, &proto.BankDepositAll{Container: proto.ItemContainerInventory})
	h.r.Step()
	me.take()
	for i := range item.InventorySize {
		if !e.items.Inventory(i).Empty() {
			t.Fatalf("slot %d still holds %v", i, e.items.Inventory(i))
		}
	}
	if e.bank.Count(c.Get("shells")) != 100 || e.bank.Count(c.Get("pelt_loincloth")) != 1 || e.bank.Count(c.Get("pebble")) != 1 {
		t.Fatalf("bank: %s", e.bank.Marshal())
	}

	// Withdraw "all" (the largest u32) of the shells, then the loincloth (slot 1).
	h.bankIntent(1, &proto.BankWithdraw{Slot: 0, ItemID: "shells", Qty: 1<<32 - 1})
	h.r.Step()
	msgs = me.take()
	bc, _ = first[*proto.BankChanged](msgs)
	if bc == nil || len(bc.Slots) != 3 || bc.Slots[0].ItemID != "pelt_loincloth" || bc.Slots[2] != (proto.BankSlot{Slot: 2}) {
		t.Fatalf("taking the last shells should move the rest down: %+v", bc)
	}
	if e.items.Count(c.Get("shells")) != 100 {
		t.Fatalf("withdrew %d shells", e.items.Count(c.Get("shells")))
	}
	if saves := f.take(); len(saves) != 3 {
		t.Fatalf("%d saves for 3 bank moves", len(saves))
	}
	if h.r.Stats.BankMoves != 4 || h.r.Stats.ItemInvalid != 0 {
		t.Fatalf("stats %+v", h.r.Stats)
	}
}

func TestBankRefusals(t *testing.T) {
	h, _ := bankHarness(t)
	c := itemCatalog(t)
	bank := &item.Bank{}
	kit := starterKit(t, c)
	if _, err := kit.Deposit(bank, 1, 1); err != nil { // the pebble
		t.Fatal(err)
	}
	me := h.joinBanker(1, "c1", kit, bank)
	h.openBank(1)
	e := h.entity(1)
	if err := e.items.Add(c.Get("pebble"), item.InventorySize-1, item.ReasonTest, nil); err != nil {
		t.Fatal(err)
	}
	e.items.TakeDirty()
	// A full inventory: the pebble stays in the bank.
	h.bankIntent(1, &proto.BankWithdraw{Slot: 0, ItemID: "pebble", Qty: 1})
	h.r.Step()
	msgs := me.take()
	if r, ok := first[*proto.ItemRefused](msgs); !ok || r.Reason != proto.ItemRefusalNoRoom {
		t.Fatalf("withdrawing into a full inventory: %+v", msgs)
	}
	if _, ok := first[*proto.BankChanged](msgs); ok || e.bank.Count(c.Get("pebble")) != 1 {
		t.Fatal("a refused withdrawal changed the bank")
	}
}

func TestBadBankIntentsChangeNothing(t *testing.T) {
	h, f := bankHarness(t)
	c := itemCatalog(t)
	bank := &item.Bank{}
	kit := starterKit(t, c)
	if _, err := kit.Deposit(bank, 0, 10); err != nil {
		t.Fatal(err)
	}
	me := h.joinBanker(1, "c1", kit, bank)
	e := h.entity(1)
	items, banked := e.items, *e.bank

	bad := []proto.Message{
		// The bank isn't open yet.
		&proto.BankDeposit{Slot: 0, ItemID: "shells", Qty: 1},
		&proto.BankWithdraw{Slot: 0, ItemID: "shells", Qty: 1},
		&proto.BankDepositAll{Container: proto.ItemContainerInventory},
		// No such bank.
		&proto.BankOpen{Bank: 1},
	}
	for _, m := range bad {
		h.bankIntent(1, m)
	}
	h.r.Step()
	h.openBank(1)
	f.take()
	bad = []proto.Message{
		&proto.BankDeposit{Slot: 0, ItemID: "pebble", Qty: 1},    // slot 0 holds shells
		&proto.BankDeposit{Slot: 5, ItemID: "shells", Qty: 1},    // empty slot
		&proto.BankDeposit{Slot: 200, ItemID: "shells", Qty: 1},  // no such slot
		&proto.BankDeposit{Slot: 0, ItemID: "shells", Qty: 0},    // nothing
		&proto.BankWithdraw{Slot: 0, ItemID: "pebble", Qty: 1},   // bank slot 0 holds shells
		&proto.BankWithdraw{Slot: 1, ItemID: "shells", Qty: 1},   // past the end
		&proto.BankWithdraw{Slot: 399, ItemID: "", Qty: 1},       // empty
		&proto.BankWithdraw{Slot: 0, ItemID: "shells", Qty: 0},   // nothing
		&proto.BankDepositAll{Container: proto.ItemContainer(7)}, // no such container
	}
	for _, m := range bad {
		h.bankIntent(1, m)
		h.r.Step()
	}
	for _, m := range me.take() {
		switch m.(type) {
		case *proto.InventoryChanged, *proto.BankChanged, *proto.ItemRefused:
			t.Fatalf("a bad bank intent was answered: %+v", m)
		}
	}
	if e.items != items || e.bank.Marshal() == nil || string(e.bank.Marshal()) != string(banked.Marshal()) {
		t.Fatal("a bad bank intent changed something")
	}
	if len(f.take()) != 0 {
		t.Fatal("a bad bank intent was saved")
	}
	if h.r.Stats.ItemInvalid != 13 {
		t.Fatalf("%d invalid, want 13", h.r.Stats.ItemInvalid)
	}
}

// A dev player has an empty bank that's never saved.
func TestADevPlayersBankIsNeverSaved(t *testing.T) {
	h, f := bankHarness(t)
	c := itemCatalog(t)
	h.joinWithItems(1, "Grug", starterKit(t, c))
	if slots := h.openBank(1); len(slots) != 0 {
		t.Fatalf("a dev player's bank holds %+v", slots)
	}
	h.bankIntent(1, &proto.BankDeposit{Slot: 0, ItemID: "shells", Qty: 5})
	h.r.Step()
	if h.entity(1).bank.Count(c.Get("shells")) != 5 || len(f.take()) != 0 {
		t.Fatal("a dev player's deposit should work and never be saved")
	}
}

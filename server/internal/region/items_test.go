package region

import (
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/persist"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// Items through the region: what a player is sent, what each item intent does, and that a bad one
// changes nothing (security.md, "Required tests").

func itemCatalog(t *testing.T) *item.Catalog {
	t.Helper()
	c, problems := item.NewCatalog(item.File{
		Start: item.StartFile{Equipment: map[string]string{"legs": "pelt_loincloth"}},
		Items: []item.DefFile{
			{ID: "pelt_loincloth", Name: "Pelt loincloth", Examine: "x", Options: []string{"equip", "drop", "examine"},
				Equip: &item.EquipFile{Slot: "legs"}},
			{ID: "shells", Name: "Shells", Examine: "x", Stackable: true, Options: []string{"drop", "examine"}},
			{ID: "pebble", Name: "Pebble", Examine: "x", Options: []string{"examine"}},
			{ID: "flint", Name: "Flint", Examine: "x", Options: []string{"drop", "examine"}},
			{ID: "skull_helm", Name: "Skull helm", Examine: "x", Options: []string{"equip", "examine"},
				Equip: &item.EquipFile{Slot: "head", Requirements: map[string]int{"defence": 5}}},
		},
	}, map[string]bool{"defence": true}, 100)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	return c
}

// joinWithItems joins a player carrying h, and returns what they were sent at join.
func (h *harness) joinWithItems(s SessionID, name string, items item.Holder) (*fakeClient, []proto.Message) {
	h.t.Helper()
	c := &fakeClient{t: h.t, r: h.r}
	h.clients[s] = c
	h.send(Input{Kind: InputJoin, Session: s, Client: c, Name: name, Items: &items})
	h.r.Step()
	msgs := c.take()
	w, ok := first[*proto.Welcome](msgs)
	if !ok {
		h.t.Fatal("no welcome")
	}
	h.ids[s] = EntityID(w.Entity)
	return c, msgs
}

func (h *harness) itemAction(s SessionID, container proto.ItemContainer, slot uint8, id string, option proto.ItemOption) {
	h.send(Input{Kind: InputIntent, Session: s, Msg: &proto.ItemAction{Container: container, Slot: slot, ItemID: id, Option: option}})
}

// starterKit is the starting kit plus 100 shells (slot 0) and a pebble (slot 1).
func starterKit(t *testing.T, c *item.Catalog) item.Holder {
	h := c.Start()
	if err := h.Add(c.Get("shells"), 100, item.ReasonTest, nil); err != nil {
		t.Fatal(err)
	}
	if err := h.Add(c.Get("pebble"), 1, item.ReasonTest, nil); err != nil {
		t.Fatal(err)
	}
	return h
}

func TestJoiningSendsYourItems(t *testing.T) {
	h := newHarness(t)
	c := itemCatalog(t)
	_, msgs := h.joinWithItems(1, "Grug", starterKit(t, c))
	if _, ok := msgs[0].(*proto.Welcome); !ok {
		t.Fatalf("welcome should come first, got %T", msgs[0])
	}
	inv, ok := first[*proto.InventoryChanged](msgs)
	if !ok || len(inv.Slots) != 2 || inv.Slots[0] != (proto.InventorySlot{Slot: 0, ItemID: "shells", Qty: 100}) ||
		inv.Slots[1] != (proto.InventorySlot{Slot: 1, ItemID: "pebble", Qty: 1}) {
		t.Fatalf("inventory at join: %+v", inv)
	}
	eq, ok := first[*proto.EquipmentChanged](msgs)
	if !ok || len(eq.Slots) != 1 || eq.Slots[0] != (proto.EquipmentSlot{Slot: proto.EquipSlotLegs, ItemID: "pelt_loincloth", Qty: 1}) {
		t.Fatalf("equipment at join: %+v", eq)
	}
	enter, ok := first[*proto.EntityEnter](msgs)
	if !ok || len(enter.Worn) != 1 || enter.Worn[0] != "pelt_loincloth" {
		t.Fatalf("your own entity_enter should show what you wear: %+v", enter)
	}
	// Someone else sees it too.
	_, msgs = h.joinWithItems(2, "Ugg", item.Holder{})
	for _, e := range all[*proto.EntityEnter](msgs) {
		if e.Entity == uint32(h.ids[1]) && (len(e.Worn) != 1 || e.Worn[0] != "pelt_loincloth") {
			t.Fatalf("others see %v", e.Worn)
		}
	}
	if _, ok := first[*proto.InventoryChanged](msgs); ok {
		t.Fatal("an empty inventory needs no inventory_changed")
	}
}

func TestEquipAndRemove(t *testing.T) {
	h := newHarness(t)
	c := itemCatalog(t)
	me, _ := h.joinWithItems(1, "Grug", starterKit(t, c))
	other, _ := h.joinWithItems(2, "Ugg", item.Holder{})
	me.take()

	h.itemAction(1, proto.ItemContainerEquipment, uint8(proto.EquipSlotLegs), "pelt_loincloth", proto.ItemOptionRemove)
	h.r.Step()
	msgs := me.take()
	inv, _ := first[*proto.InventoryChanged](msgs)
	eq, _ := first[*proto.EquipmentChanged](msgs)
	if inv == nil || len(inv.Slots) != 1 || inv.Slots[0] != (proto.InventorySlot{Slot: 2, ItemID: "pelt_loincloth", Qty: 1}) {
		t.Fatalf("inventory after removing: %+v", inv)
	}
	if eq == nil || len(eq.Slots) != 1 || eq.Slots[0] != (proto.EquipmentSlot{Slot: proto.EquipSlotLegs}) {
		t.Fatalf("equipment after removing: %+v", eq)
	}
	worn := all[*proto.WornChanged](other.take())
	if len(worn) != 1 || worn[0].Entity != uint32(h.ids[1]) || len(worn[0].Worn) != 0 {
		t.Fatalf("others should see the loincloth come off: %+v", worn)
	}
	if mine := all[*proto.WornChanged](msgs); len(mine) != 1 {
		t.Fatalf("you should get worn_changed too: %+v", mine)
	}

	h.itemAction(1, proto.ItemContainerInventory, 2, "pelt_loincloth", proto.ItemOptionEquip)
	h.r.Step()
	msgs = me.take()
	if eq, _ := first[*proto.EquipmentChanged](msgs); eq == nil || eq.Slots[0].ItemID != "pelt_loincloth" {
		t.Fatalf("equipping: %+v", msgs)
	}
	if w := all[*proto.WornChanged](other.take()); len(w) != 1 || len(w[0].Worn) != 1 {
		t.Fatalf("others should see it go back on: %+v", w)
	}
	if h.r.Stats.ItemDone != 2 || h.r.Stats.ItemInvalid != 0 {
		t.Fatalf("stats %+v", h.r.Stats)
	}
}

func TestMovingSlots(t *testing.T) {
	h := newHarness(t)
	c := itemCatalog(t)
	me, _ := h.joinWithItems(1, "Grug", starterKit(t, c))
	h.send(Input{Kind: InputIntent, Session: 1, Msg: &proto.ItemMove{From: 0, To: 29}})
	h.r.Step()
	inv, _ := first[*proto.InventoryChanged](me.take())
	if inv == nil || len(inv.Slots) != 2 || inv.Slots[0] != (proto.InventorySlot{Slot: 0}) ||
		inv.Slots[1] != (proto.InventorySlot{Slot: 29, ItemID: "shells", Qty: 100}) {
		t.Fatalf("after the move: %+v", inv)
	}
	if got := h.entity(1).items.Inventory(29); got.Def != c.Get("shells") {
		t.Fatal("not moved")
	}
}

func TestRefusedItemActions(t *testing.T) {
	h := newHarness(t)
	c := itemCatalog(t)
	kit := starterKit(t, c)
	if err := kit.Add(c.Get("skull_helm"), 1, item.ReasonTest, nil); err != nil {
		t.Fatal(err)
	}
	me, _ := h.joinWithItems(1, "Grug", kit)

	expect := func(what string, want proto.ItemRefused) {
		t.Helper()
		h.r.Step()
		msgs := me.take()
		r, ok := first[*proto.ItemRefused](msgs)
		if !ok || *r != want {
			t.Fatalf("%s: got %+v, want %+v", what, msgs, want)
		}
		if _, ok := first[*proto.InventoryChanged](msgs); ok {
			t.Fatalf("%s: a refusal changed the inventory", what)
		}
	}
	h.itemAction(1, proto.ItemContainerInventory, 2, "skull_helm", proto.ItemOptionEquip)
	expect("level", proto.ItemRefused{Reason: proto.ItemRefusalLevelTooLow, Skill: "defence", Level: 5})

	// A full inventory: the loincloth can't come off.
	e := h.entity(1)
	if err := e.items.Add(c.Get("pebble"), item.InventorySize-3, item.ReasonTest, nil); err != nil {
		t.Fatal(err)
	}
	e.items.TakeDirty()
	h.itemAction(1, proto.ItemContainerEquipment, uint8(proto.EquipSlotLegs), "pelt_loincloth", proto.ItemOptionRemove)
	expect("full", proto.ItemRefused{Reason: proto.ItemRefusalNoRoom})
	if h.r.Stats.ItemRefused != 2 || h.r.Stats.ItemInvalid != 0 {
		t.Fatalf("stats %+v", h.r.Stats)
	}
	if e.items.Equipped(item.Legs).Empty() {
		t.Fatal("the loincloth came off")
	}
}

func TestInvalidItemIntentsChangeNothing(t *testing.T) {
	h := newHarness(t)
	c := itemCatalog(t)
	me, _ := h.joinWithItems(1, "Grug", starterKit(t, c))
	e := h.entity(1)
	before := e.items
	for _, m := range []proto.Message{
		&proto.ItemAction{Container: proto.ItemContainerInventory, Slot: 5, ItemID: "shells", Option: proto.ItemOptionDrop},                                    // empty slot
		&proto.ItemAction{Container: proto.ItemContainerInventory, Slot: 0, ItemID: "pebble", Option: proto.ItemOptionDrop},                                    // wrong item
		&proto.ItemAction{Container: proto.ItemContainerInventory, Slot: 30, ItemID: "shells", Option: proto.ItemOptionDrop},                                   // no such slot
		&proto.ItemAction{Container: proto.ItemContainerInventory, Slot: 0, ItemID: "shells", Option: proto.ItemOptionEquip},                                   // not wearable
		&proto.ItemAction{Container: proto.ItemContainerInventory, Slot: 1, ItemID: "pebble", Option: proto.ItemOptionDrop},                                    // no drop option
		&proto.ItemAction{Container: proto.ItemContainerInventory, Slot: 0, ItemID: "shells", Option: proto.ItemOptionRemove},                                  // remove from the pack
		&proto.ItemAction{Container: proto.ItemContainerEquipment, Slot: uint8(proto.EquipSlotHead), ItemID: "pelt_loincloth", Option: proto.ItemOptionRemove}, // nothing there
		&proto.ItemAction{Container: proto.ItemContainerEquipment, Slot: uint8(proto.EquipSlotLegs), ItemID: "shells", Option: proto.ItemOptionRemove},         // wrong item
		&proto.ItemAction{Container: proto.ItemContainerEquipment, Slot: uint8(proto.EquipSlotLegs), ItemID: "pelt_loincloth", Option: proto.ItemOptionEquip},  // wrong option
		&proto.ItemAction{Container: proto.ItemContainerEquipment, Slot: 200, ItemID: "pelt_loincloth", Option: proto.ItemOptionRemove},                        // no such slot
		&proto.ItemMove{From: 5, To: 6},  // empty
		&proto.ItemMove{From: 0, To: 30}, // no such slot
	} {
		h.send(Input{Kind: InputIntent, Session: 1, Msg: m})
		h.steps(2) // under the rate limit
	}
	if msgs := me.take(); len(msgs) != 0 {
		t.Fatalf("invalid intents got answers: %+v", msgs)
	}
	if e.items != before {
		t.Fatal("an invalid intent changed the items")
	}
	if h.r.Stats.ItemInvalid != 12 {
		t.Fatalf("counted %d invalid, want 12", h.r.Stats.ItemInvalid)
	}
}

func TestItemIntentsAreRateLimited(t *testing.T) {
	h := newHarness(t)
	c := itemCatalog(t)
	h.joinWithItems(1, "Grug", starterKit(t, c))
	for range 11 {
		h.send(Input{Kind: InputIntent, Session: 1, Msg: &proto.ItemMove{From: 0, To: 1}})
	}
	h.r.Step()
	if h.r.Stats.ItemDone != 10 || h.r.Stats.ItemRateLimited != 1 {
		t.Fatalf("stats %+v", h.r.Stats)
	}
	// 10 a second: two more ticks give one more token.
	h.steps(2)
	h.send(Input{Kind: InputIntent, Session: 1, Msg: &proto.ItemMove{From: 0, To: 1}})
	h.r.Step()
	if h.r.Stats.ItemDone != 11 {
		t.Fatalf("stats %+v", h.r.Stats)
	}
}

func TestItemChangesAreSaved(t *testing.T) {
	h, f := saverHarness(t)
	c := itemCatalog(t)
	kit := starterKit(t, c)
	saved := quantise(h.ground(20, 10))
	cl := &fakeClient{t: t, r: h.r}
	h.clients[1] = cl
	h.send(Input{Kind: InputJoin, Session: 1, Client: cl, Name: "Grug", Character: "c1", Lease: "l1", Start: &saved,
		HP: hpFullSaved, Items: &kit, XP: map[string]int64{"hitpoints": 1805}}) // full: no regeneration to save
	h.r.Step()
	w, _ := first[*proto.Welcome](cl.take())
	h.ids[1] = EntityID(w.Entity)
	h.steps(int(h.r.cfg.SaveEvery))
	if s := f.take(); len(s) != 0 {
		t.Fatalf("nothing changed, but saved %+v", s)
	}
	h.send(Input{Kind: InputIntent, Session: 1, Msg: &proto.ItemMove{From: 0, To: 7}})
	h.steps(int(h.r.cfg.SaveEvery))
	saves := f.take()
	if len(saves) != 1 {
		t.Fatalf("an item move should be saved at the next check: %+v", saves)
	}
	got, err := c.Load(saves[0].Items)
	if err != nil {
		t.Fatal(err)
	}
	if got.Inventory(7).Def != c.Get("shells") || got.Equipped(item.Legs).Def != c.Get("pelt_loincloth") {
		t.Fatalf("saved %s", saves[0].Items)
	}
}

func TestAPlayerWithoutLoadedItemsDoesntSaveThem(t *testing.T) {
	h, f := saverHarness(t)
	h.joinSaved(1, "c1", nil, persist.HPFull)
	h.send(Input{Kind: InputLeave, Session: 1})
	h.r.Step()
	saves := f.take()
	if len(saves) == 0 || saves[len(saves)-1].Items != nil {
		t.Fatalf("saves %+v", saves)
	}
}

func TestEquipSlotsMatchTheProtocol(t *testing.T) {
	want := map[item.Slot]proto.EquipSlot{item.Head: proto.EquipSlotHead, item.Neck: proto.EquipSlotNeck,
		item.Back: proto.EquipSlotBack, item.Body: proto.EquipSlotBody, item.Legs: proto.EquipSlotLegs,
		item.Hands: proto.EquipSlotHands, item.Feet: proto.EquipSlotFeet, item.Ring: proto.EquipSlotRing,
		item.MainHand: proto.EquipSlotMainHand, item.OffHand: proto.EquipSlotOffHand, item.Ammo: proto.EquipSlotAmmo}
	if len(want) != int(item.NumSlots) {
		t.Fatal("a slot is missing here")
	}
	for s, p := range want {
		if uint8(s) != uint8(p) {
			t.Errorf("%v is %d in the item module and %d in the protocol", s, s, p)
		}
	}
}

// Equipment requirements use the player's real levels: refused at defence 4, worn once XP reaches
// level 5.
func TestEquipNeedsTheRealLevel(t *testing.T) {
	h := newHarness(t)
	c := itemCatalog(t)
	kit := starterKit(t, c)
	if err := kit.Add(c.Get("skull_helm"), 1, item.ReasonTest, nil); err != nil {
		t.Fatal(err)
	}
	me, _ := h.joinWithItems(1, "Grug", kit)
	e := h.entity(1)
	defence := h.skill("defence")
	xp := h.r.cfg.Skills.Table().XPForLevel(5)
	h.r.grantXP(e, defence, xp-1)
	if level, _ := h.r.levelOf(e, "defence"); level != 4 {
		t.Fatalf("defence %d, want 4", level)
	}
	me.take()
	h.itemAction(1, proto.ItemContainerInventory, 2, "skull_helm", proto.ItemOptionEquip)
	h.r.Step()
	if r, ok := first[*proto.ItemRefused](me.take()); !ok || r.Reason != proto.ItemRefusalLevelTooLow || r.Level != 5 {
		t.Fatalf("at level 4: %+v", r)
	}
	h.r.grantXP(e, defence, 1)
	h.itemAction(1, proto.ItemContainerInventory, 2, "skull_helm", proto.ItemOptionEquip)
	h.r.Step()
	if eq, ok := first[*proto.EquipmentChanged](me.take()); !ok || eq.Slots[0] != (proto.EquipmentSlot{Slot: proto.EquipSlotHead, ItemID: "skull_helm", Qty: 1}) {
		t.Fatalf("at level 5: %+v", eq)
	}
}

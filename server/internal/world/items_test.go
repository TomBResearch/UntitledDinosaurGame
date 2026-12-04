package world

import (
	"context"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/persist"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// Items over a real connection: what a character joins with, and that it's saved.

func TestANewCharacterStartsInTheStartingKitAndIsSavedWithIt(t *testing.T) {
	store := persist.NewMemStore()
	store.AddCharacter(ticketAccount, ticketCharacter)
	w := ticketWorldWith(t, store, nil)
	ctx := testCtx(t)
	c := w.dial(ctx, "/w/1")
	send(t, ctx, c, w.hello(joinTicket(t, ticketKey, nil)))
	readUntil[*proto.Welcome](t, ctx, c)
	eq := readUntil[*proto.EquipmentChanged](t, ctx, c)
	if len(eq.Slots) != 1 || eq.Slots[0] != (proto.EquipmentSlot{Slot: proto.EquipSlotLegs, ItemID: "pelt_loincloth", Qty: 1}) {
		t.Fatalf("a new character wears %+v", eq.Slots)
	}
	_ = c.Close(websocket.StatusNormalClosure, "")
	row := w.waitRow(ctx, ticketCharacter, "the save on leaving", func(r persist.MemCharacter) bool { return r.World == 0 })
	h, err := w.srv.cfg.Items.Load(row.Items)
	if err != nil {
		t.Fatalf("saved %s: %v", row.Items, err)
	}
	if h.Count(w.srv.cfg.Items.Get("pelt_loincloth")) != 1 {
		t.Fatalf("saved %s", row.Items)
	}
}

func saveItems(t *testing.T, store *persist.MemStore, items string) {
	t.Helper()
	saveItemsAndBank(t, store, items, "")
}

// saveItemsAndBank saves a character's items, and its bank unless bank is "".
func saveItemsAndBank(t *testing.T, store *persist.MemStore, items, bank string) {
	t.Helper()
	var b []byte
	if bank != "" {
		b = []byte(bank)
	}
	ctx := context.Background()
	lease := persist.NewLease()
	if _, err := store.Claim(ctx, persist.Claim{AccountID: ticketAccount, CharacterID: ticketCharacter, World: 1, Lease: lease,
		Now: ticketNow.Add(-time.Hour), Until: ticketNow.Add(-time.Hour + time.Minute)}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Write(ctx, 1, []persist.Save{{CharacterID: ticketCharacter, Lease: lease, Region: "test_greybox",
		HP: persist.HPFull, Items: []byte(items), Bank: b, Release: true}}, ticketNow.Add(-time.Hour), ticketNow); err != nil {
		t.Fatal(err)
	}
}

func TestSavedItemsAreLoaded(t *testing.T) {
	store := persist.NewMemStore()
	store.AddCharacter(ticketAccount, ticketCharacter)
	saveItems(t, store, `{"inventory":[{"slot":4,"item":"shells","qty":77},{"slot":9,"item":"pelt_loincloth","qty":1}],"equipment":[],"kit":4}`)
	w := ticketWorldWith(t, store, nil)
	ctx := testCtx(t)
	c := w.dial(ctx, "/w/1")
	send(t, ctx, c, w.hello(joinTicket(t, ticketKey, nil)))
	inv := readUntil[*proto.InventoryChanged](t, ctx, c)
	if len(inv.Slots) != 2 || inv.Slots[0] != (proto.InventorySlot{Slot: 4, ItemID: "shells", Qty: 77}) ||
		inv.Slots[1] != (proto.InventorySlot{Slot: 9, ItemID: "pelt_loincloth", Qty: 1}) {
		t.Fatalf("loaded %+v", inv.Slots)
	}
	// Nothing worn: the loincloth was taken off and stays off.
	self := readUntil[*proto.EntityEnter](t, ctx, c)
	if len(self.Worn) != 0 {
		t.Fatalf("wearing %v", self.Worn)
	}
}

// Items the world can't load exactly (here an item that's no longer in data/items.json) refuse the
// join rather than lose them, and give the lease back.
func TestUnloadableItemsRefuseTheJoin(t *testing.T) {
	store := persist.NewMemStore()
	store.AddCharacter(ticketAccount, ticketCharacter)
	saveItems(t, store, `{"inventory":[{"slot":0,"item":"removed_item","qty":1}],"equipment":[]}`)
	w := ticketWorldWith(t, store, nil)
	ctx := testCtx(t)
	c := w.dial(ctx, "/w/1")
	send(t, ctx, c, w.hello(joinTicket(t, ticketKey, nil)))
	expectKick(t, ctx, c, proto.KickReasonUnavailable)
	row := w.waitRow(ctx, ticketCharacter, "the lease given back", func(r persist.MemCharacter) bool { return r.World == 0 })
	if string(row.Items) != `{"inventory":[{"slot":0,"item":"removed_item","qty":1}],"equipment":[]}` {
		t.Fatalf("the saved items changed: %s", row.Items)
	}
}

// A bank the world can't load exactly refuses the join in the same way.
func TestAnUnloadableBankRefusesTheJoin(t *testing.T) {
	store := persist.NewMemStore()
	store.AddCharacter(ticketAccount, ticketCharacter)
	bank := `{"slots":[{"item":"removed_item","qty":3}]}`
	saveItemsAndBank(t, store, `{"inventory":[],"equipment":[]}`, bank)
	w := ticketWorldWith(t, store, nil)
	ctx := testCtx(t)
	c := w.dial(ctx, "/w/1")
	send(t, ctx, c, w.hello(joinTicket(t, ticketKey, nil)))
	expectKick(t, ctx, c, proto.KickReasonUnavailable)
	row := w.waitRow(ctx, ticketCharacter, "the lease given back", func(r persist.MemCharacter) bool { return r.World == 0 })
	if string(row.Bank) != bank {
		t.Fatalf("the saved bank changed: %s", row.Bank)
	}
}

// A saved bank loads, and playing without using it leaves it as it was.
func TestASavedBankIsKept(t *testing.T) {
	store := persist.NewMemStore()
	store.AddCharacter(ticketAccount, ticketCharacter)
	bank := `{"slots":[{"item":"shells","qty":40}]}`
	saveItemsAndBank(t, store, `{"inventory":[],"equipment":[]}`, bank)
	w := ticketWorldWith(t, store, nil)
	ctx := testCtx(t)
	c := w.dial(ctx, "/w/1")
	send(t, ctx, c, w.hello(joinTicket(t, ticketKey, nil)))
	readUntil[*proto.EntityEnter](t, ctx, c)
	_ = c.Close(websocket.StatusNormalClosure, "")
	row := w.waitRow(ctx, ticketCharacter, "the save on leaving", func(r persist.MemCharacter) bool { return r.World == 0 })
	if string(row.Bank) != bank {
		t.Fatalf("the bank became %s", row.Bank)
	}
}

func TestDevPlayersGetTheDevKit(t *testing.T) {
	w := startWorld(t, nil)
	ctx := testCtx(t)
	c := w.dial(ctx, "/w/dev")
	send(t, ctx, c, w.hello("dev:Ugg"))
	inv := readUntil[*proto.InventoryChanged](t, ctx, c)
	// The starting kit's tools, then the shells, then the tools it doesn't have.
	want := []proto.InventorySlot{{Slot: 0, ItemID: "stone_axe", Qty: 1}, {Slot: 1, ItemID: "stone_pick", Qty: 1},
		{Slot: 2, ItemID: "stone_shovel", Qty: 1}, {Slot: 3, ItemID: "bone_club", Qty: 1},
		{Slot: 4, ItemID: "wooden_fishing_spear", Qty: 1}, {Slot: 5, ItemID: "fern_slingshot", Qty: 1},
		{Slot: 6, ItemID: "stone_shot", Qty: 50}, {Slot: 7, ItemID: "fern_staff", Qty: 1},
		{Slot: 8, ItemID: "bone_charm_stone", Qty: 50}, {Slot: 9, ItemID: "shells", Qty: devShells},
		{Slot: 10, ItemID: "bone_axe", Qty: 1}, {Slot: 11, ItemID: "flint_axe", Qty: 1}}
	if len(inv.Slots) < len(want) {
		t.Fatalf("dev kit %+v", inv.Slots)
	}
	for i, w := range want {
		if inv.Slots[i] != w {
			t.Fatalf("dev kit %+v, want %+v first", inv.Slots, want)
		}
	}
	readUntil[*proto.EquipmentChanged](t, ctx, c)
	// They can use them.
	send(t, ctx, c, &proto.ItemMove{From: 9, To: 28})
	inv = readUntil[*proto.InventoryChanged](t, ctx, c)
	if len(inv.Slots) != 2 || inv.Slots[1] != (proto.InventorySlot{Slot: 28, ItemID: "shells", Qty: devShells}) {
		t.Fatalf("after moving %+v", inv.Slots)
	}
}

// A character saved before the starting-kit top-ups gets them once, when it next joins: the Bone
// club (top-up 1), the Wooden fishing spear (top-up 2), the Fern slingshot with 50 stone shot
// (top-up 3, M5) and the Fern staff with 50 bone charm stones (top-up 4, M5), with kit_added saying so. The kit version
// is saved with the items, so the next join adds nothing.
func TestAnOlderCharacterGetsTheKitTopUpOnce(t *testing.T) {
	store := persist.NewMemStore()
	store.AddCharacter(ticketAccount, ticketCharacter)
	saveItems(t, store, `{"inventory":[{"slot":0,"item":"logs","qty":1}],"equipment":[]}`)
	w := ticketWorldWith(t, store, nil)
	ctx := testCtx(t)
	join := func(first bool) *proto.InventoryChanged {
		c := w.dial(ctx, "/w/1")
		send(t, ctx, c, w.hello(joinTicket(t, ticketKey, nil)))
		inv := readUntil[*proto.InventoryChanged](t, ctx, c)
		if first {
			if kit := readUntil[*proto.KitAdded](t, ctx, c); !slices.Equal(kit.Items, []string{"bone_club", "wooden_fishing_spear", "fern_slingshot", "stone_shot", "fern_staff", "bone_charm_stone"}) {
				t.Fatalf("kit_added %+v", kit)
			}
		}
		readUntil[*proto.EntityEnter](t, ctx, c)
		_ = c.Close(websocket.StatusNormalClosure, "")
		w.waitRow(ctx, ticketCharacter, "the save on leaving", func(r persist.MemCharacter) bool { return r.World == 0 })
		return inv
	}
	inv := join(true)
	if len(inv.Slots) != 7 || inv.Slots[1] != (proto.InventorySlot{Slot: 1, ItemID: "bone_club", Qty: 1}) ||
		inv.Slots[2] != (proto.InventorySlot{Slot: 2, ItemID: "wooden_fishing_spear", Qty: 1}) ||
		inv.Slots[3] != (proto.InventorySlot{Slot: 3, ItemID: "fern_slingshot", Qty: 1}) ||
		inv.Slots[4] != (proto.InventorySlot{Slot: 4, ItemID: "stone_shot", Qty: 50}) ||
		inv.Slots[5] != (proto.InventorySlot{Slot: 5, ItemID: "fern_staff", Qty: 1}) ||
		inv.Slots[6] != (proto.InventorySlot{Slot: 6, ItemID: "bone_charm_stone", Qty: 50}) {
		t.Fatalf("joined with %+v", inv.Slots)
	}
	row, _ := store.Get(ticketCharacter)
	if !strings.Contains(string(row.Items), `"kit":4`) || !strings.Contains(string(row.Items), "bone_charm_stone") {
		t.Fatalf("saved %s", row.Items)
	}
	if inv = join(false); len(inv.Slots) != 7 {
		t.Fatalf("topped up again: %+v", inv.Slots)
	}
}

// The starters were renamed in M4's Crafting task (data/items.json renames, ADR 0021): a character
// saved before then joins with its Flint axe, Antler pick, Bone shovel and Bone fishing spear as the
// Stone axe, Stone pick, Stone shovel and Wooden fishing spear, worn or carried, and not as the new
// Flint and Bone tools that took the old ids. It already had top-up 2, so it gets no second spear
// (only top-ups 3 and 4: the slingshot and shot, and the staff and charm stones).
// The save records the rename version, so a Bone shovel made since stays one.
func TestAnOlderCharactersStartersMoveToTheirNewIds(t *testing.T) {
	store := persist.NewMemStore()
	store.AddCharacter(ticketAccount, ticketCharacter)
	bank := `{"slots":[{"item":"bone_shovel","qty":1},{"item":"shells","qty":40}]}`
	saveItemsAndBank(t, store, `{"inventory":[{"slot":0,"item":"antler_pick","qty":1},{"slot":1,"item":"bone_shovel","qty":1},`+
		`{"slot":2,"item":"bone_club","qty":1},{"slot":3,"item":"bone_fishing_spear","qty":1}],`+
		`"equipment":[{"slot":"legs","item":"pelt_loincloth","qty":1},{"slot":"main_hand","item":"flint_axe","qty":1}],"kit":2}`, bank)
	w := ticketWorldWith(t, store, nil)
	ctx := testCtx(t)
	join := func(wearing bool) (*proto.InventoryChanged, *proto.EquipmentChanged) {
		c := w.dial(ctx, "/w/1")
		send(t, ctx, c, w.hello(joinTicket(t, ticketKey, nil)))
		inv := readUntil[*proto.InventoryChanged](t, ctx, c)
		var eq *proto.EquipmentChanged
		if wearing {
			eq = readUntil[*proto.EquipmentChanged](t, ctx, c)
		}
		readUntil[*proto.EntityEnter](t, ctx, c)
		_ = c.Close(websocket.StatusNormalClosure, "")
		w.waitRow(ctx, ticketCharacter, "the save on leaving", func(r persist.MemCharacter) bool { return r.World == 0 })
		return inv, eq
	}
	wantInv := []proto.InventorySlot{{Slot: 0, ItemID: "stone_pick", Qty: 1}, {Slot: 1, ItemID: "stone_shovel", Qty: 1},
		{Slot: 2, ItemID: "bone_club", Qty: 1}, {Slot: 3, ItemID: "wooden_fishing_spear", Qty: 1},
		{Slot: 4, ItemID: "fern_slingshot", Qty: 1}, {Slot: 5, ItemID: "stone_shot", Qty: 50},
		{Slot: 6, ItemID: "fern_staff", Qty: 1}, {Slot: 7, ItemID: "bone_charm_stone", Qty: 50}}
	check := func(when string, inv *proto.InventoryChanged, eq *proto.EquipmentChanged) {
		t.Helper()
		if len(inv.Slots) != len(wantInv) {
			t.Fatalf("%s: joined with %+v", when, inv.Slots)
		}
		for i, s := range wantInv {
			if inv.Slots[i] != s {
				t.Fatalf("%s: joined with %+v, want %+v", when, inv.Slots, wantInv)
			}
		}
		axe := false
		for _, s := range eq.Slots {
			axe = axe || s.Slot == proto.EquipSlotMainHand && s.ItemID == "stone_axe"
		}
		if !axe {
			t.Fatalf("%s: wearing %+v, want the Stone axe in the main hand", when, eq.Slots)
		}
	}
	inv, eq := join(true)
	check("first join", inv, eq)
	row, _ := store.Get(ticketCharacter)
	if s := string(row.Items); !strings.Contains(s, `"ids":1`) || !strings.Contains(s, `"kit":4`) ||
		strings.Contains(s, "flint_axe") || strings.Contains(s, "antler_pick") || strings.Contains(s, `"bone_shovel"`) {
		t.Fatalf("saved %s", s)
	}
	// The bank wasn't used, so it isn't rewritten: it's still at version 0, and renamed again each load.
	if string(row.Bank) != bank {
		t.Fatalf("the bank became %s", row.Bank)
	}
	inv, eq = join(true)
	check("second join", inv, eq)

	// Saved at the new version, a Bone shovel is the new tier-10 one.
	saveItems(t, store, `{"inventory":[{"slot":0,"item":"bone_shovel","qty":1}],"equipment":[],"kit":4,"ids":1}`)
	inv, _ = join(false)
	if len(inv.Slots) != 1 || inv.Slots[0].ItemID != "bone_shovel" {
		t.Fatalf("a new bone shovel became %+v", inv.Slots)
	}
}

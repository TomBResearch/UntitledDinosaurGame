package region

import (
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/navmesh"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// Ground items through the region: dropping, seeing only your own, picking up by walking to it,
// disappearing after the ground item time, creature loot, and refusals (security.md, "Required
// tests").

// groundKit is starterKit plus a flint (slot 2): something to drop that doesn't stack.
func groundKit(t *testing.T, c *item.Catalog) item.Holder {
	h := starterKit(t, c)
	if err := h.Add(c.Get("flint"), 1, item.ReasonTest, nil); err != nil {
		t.Fatal(err)
	}
	return h
}

// dropFrom drops inventory slot slot and steps once, returning the ground_item its owner got.
func (h *harness) dropFrom(s SessionID, slot uint8, id string) *proto.GroundItem {
	h.t.Helper()
	h.itemAction(s, proto.ItemContainerInventory, slot, id, proto.ItemOptionDrop)
	h.r.Step()
	g, ok := first[*proto.GroundItem](h.clients[s].take())
	if !ok {
		h.t.Fatalf("dropping %s: no ground_item", id)
	}
	return g
}

func TestDroppedItemsAreSeenOnlyByTheirOwner(t *testing.T) {
	h := newHarness(t)
	c := itemCatalog(t)
	me, _ := h.joinWithItems(1, "Grug", groundKit(t, c))
	other, _ := h.joinWithItems(2, "Ugg", groundKit(t, c))
	me.take()
	g := h.dropFrom(1, 0, "shells")
	e := h.entity(1)
	if g.ItemID != "shells" || g.Qty != 100 || g.Position != quantise(e.pos) {
		t.Fatalf("ground_item %+v, want 100 shells at your feet %v", g, quantise(e.pos))
	}
	if !e.items.Inventory(0).Empty() {
		t.Fatal("the shells are still in the inventory")
	}
	for _, m := range other.take() {
		if _, ok := m.(*proto.GroundItem); ok {
			t.Fatal("another player saw your dropped item")
		}
	}
	// Someone joining in view doesn't see it either; you do again after logging back in.
	late, _ := h.joinWithItems(3, "Zog", item.Holder{})
	if _, ok := first[*proto.GroundItem](late.take()); ok {
		t.Fatal("a player joining in view saw your dropped item")
	}
	h.send(Input{Kind: InputLeave, Session: 1})
	h.r.Step()
	_, msgs := h.joinWithItems(4, "Grug", item.Holder{})
	if again, ok := first[*proto.GroundItem](msgs); !ok || again.Entity != g.Entity {
		t.Fatalf("logging back in: %+v", msgs)
	}
	// Taking someone else's item is invalid, and changes nothing.
	h.send(Input{Kind: InputIntent, Session: 2, Msg: &proto.GroundTake{Entity: g.Entity}})
	h.r.Step()
	if h.r.Stats.ItemInvalid != 1 || h.r.get(EntityID(g.Entity)) == nil {
		t.Fatalf("taking another's item: %+v", h.r.Stats)
	}
}

func TestPickingUpWalksToTheItem(t *testing.T) {
	h := newHarness(t)
	c := itemCatalog(t)
	me, _ := h.joinWithItems(1, "Grug", groundKit(t, c))
	g := h.dropFrom(1, 2, "flint")
	// Walk 10 m away, then ask for it back: the player walks there and takes it on arrival.
	h.moveTo(1, h.ground(4, 14))
	h.stepUntil(10*h.hz, "the walk away", func() bool { return !h.entity(1).moving })
	me.take()
	h.send(Input{Kind: InputIntent, Session: 1, Msg: &proto.GroundTake{Entity: g.Entity}})
	h.r.Step()
	if !h.entity(1).moving {
		t.Fatal("asking for a far item should walk you to it")
	}
	h.stepUntil(10*h.hz, "picking it up", func() bool { return h.r.get(EntityID(g.Entity)) == nil })
	msgs := me.take()
	if l, ok := first[*proto.EntityLeave](msgs); !ok || l.Entity != g.Entity {
		t.Fatalf("no entity_leave for the item: %+v", msgs)
	}
	if inv, ok := first[*proto.InventoryChanged](msgs); !ok || len(inv.Slots) != 1 || inv.Slots[0].ItemID != "flint" {
		t.Fatalf("inventory_changed %+v", inv)
	}
	if h.entity(1).items.Count(c.Get("flint")) != 1 || h.r.Stats.ItemsTaken != 1 {
		t.Fatal("not picked up")
	}
	// Asking for it again: it's gone.
	h.send(Input{Kind: InputIntent, Session: 1, Msg: &proto.GroundTake{Entity: g.Entity}})
	h.r.Step()
	if r, ok := first[*proto.ItemRefused](me.take()); !ok || r.Reason != proto.ItemRefusalGone {
		t.Fatal("taking an item that's gone should be refused (gone)")
	}
}

func TestGroundItemsDisappear(t *testing.T) {
	h := newHarness(t)
	c := itemCatalog(t)
	me, _ := h.joinWithItems(1, "Grug", groundKit(t, c))
	if h.r.cfg.GroundTicks != uint32(120*h.hz) {
		t.Fatalf("ground items last %d ticks, want 120 s", h.r.cfg.GroundTicks)
	}
	g := h.dropFrom(1, 0, "shells")
	h.steps(int(h.r.cfg.GroundTicks) - 2)
	if h.r.get(EntityID(g.Entity)) == nil {
		t.Fatal("gone too soon")
	}
	h.steps(2)
	if h.r.get(EntityID(g.Entity)) != nil {
		t.Fatal("still there after 120 s")
	}
	if l, ok := first[*proto.EntityLeave](me.take()); !ok || l.Entity != g.Entity || h.r.Stats.ItemsExpired != 1 {
		t.Fatal("no entity_leave when it disappeared")
	}
}

func TestPickingUpNeedsRoom(t *testing.T) {
	h := newHarness(t)
	c := itemCatalog(t)
	me, _ := h.joinWithItems(1, "Grug", groundKit(t, c))
	g := h.dropFrom(1, 2, "flint")
	e := h.entity(1)
	if err := e.items.Add(c.Get("pebble"), item.InventorySize-2, item.ReasonTest, nil); err != nil {
		t.Fatal(err)
	}
	e.items.TakeDirty()
	h.send(Input{Kind: InputIntent, Session: 1, Msg: &proto.GroundTake{Entity: g.Entity}})
	h.r.Step()
	if r, ok := first[*proto.ItemRefused](me.take()); !ok || r.Reason != proto.ItemRefusalNoRoom {
		t.Fatal("picking up into a full inventory should be refused (no room)")
	}
	if h.r.get(EntityID(g.Entity)) == nil {
		t.Fatal("the item vanished")
	}
}

func TestAnItemYouCantReachIsRefused(t *testing.T) {
	h := newHarness(t)
	c := itemCatalog(t)
	me, _ := h.joinWithItems(1, "Grug", groundKit(t, c))
	// Loot stuck 8 m up a tree (off the navmesh): there's no walk there, so it's out of reach.
	up := h.entity(1).pos.Add(navmesh.Vec3{X: 3, Y: 8})
	if err := h.r.loot(h.entity(1).key, up, c.Get("shells"), 7); err != nil {
		t.Fatal(err)
	}
	h.r.Step()
	g, ok := first[*proto.GroundItem](me.take())
	if !ok {
		t.Fatal("no ground_item for the loot")
	}
	h.send(Input{Kind: InputIntent, Session: 1, Msg: &proto.GroundTake{Entity: g.Entity}})
	h.stepUntil(40*h.hz, "the refusal", func() bool {
		r, ok := first[*proto.ItemRefused](me.take())
		return ok && r.Reason == proto.ItemRefusalCantReach
	})
}

// Creature drops (M3's hook): each item lands for the player who did the most damage, and only they
// see it; an item that doesn't stack lands one at a time.
func TestLootGoesToItsOwner(t *testing.T) {
	h := newHarness(t)
	c := itemCatalog(t)
	me, _ := h.joinWithItems(1, "Grug", item.Holder{})
	other, _ := h.joinWithItems(2, "Ugg", item.Holder{})
	me.take()
	at := h.ground(-4, 16)
	if err := h.r.loot(h.entity(1).key, at, c.Get("pebble"), 3); err != nil {
		t.Fatal(err)
	}
	if err := h.r.loot(h.entity(1).key, at, c.Get("shells"), 25); err != nil {
		t.Fatal(err)
	}
	h.r.Step()
	got := all[*proto.GroundItem](me.take())
	if len(got) != 4 || got[0].ItemID != "pebble" || got[0].Qty != 1 || got[3].ItemID != "shells" || got[3].Qty != 25 {
		t.Fatalf("ground items %+v", got)
	}
	if len(all[*proto.GroundItem](other.take())) != 0 || h.r.Stats.ItemsLooted != 4 {
		t.Fatal("another player saw your loot")
	}
	if err := h.r.loot(h.entity(1).key, at, c.Get("pebble"), 0); err == nil {
		t.Fatal("looted nothing")
	}
}

// Clicking an item at your feet while walking stops you and picks it up at once.
func TestTakingAnItemInReach(t *testing.T) {
	h := newHarness(t)
	c := itemCatalog(t)
	me, _ := h.joinWithItems(1, "Grug", groundKit(t, c))
	g := h.dropFrom(1, 0, "shells")
	h.moveTo(1, h.ground(4, 14))
	h.r.Step()
	h.send(Input{Kind: InputIntent, Session: 1, Msg: &proto.GroundTake{Entity: g.Entity}})
	h.r.Step()
	msgs := me.take()
	if _, ok := first[*proto.PathStopped](msgs); !ok || h.entity(1).moving {
		t.Fatal("taking an item in reach should stop you")
	}
	if _, ok := first[*proto.InventoryChanged](msgs); !ok || h.entity(1).items.Count(c.Get("shells")) != 100 {
		t.Fatal("not picked up at once")
	}
}

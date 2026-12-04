package region

import (
	"math"
	"slices"
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/content"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// Weapon-Crafting through the region, on the real greybox (its knapping stone) and the real data:
// walking up to the stone, the menu (filtered by the item used), multi-input recipes made on time with
// every input used up, the level checks for making and for wielding, and the new trees and rocks
// placed and gatherable. Every number is worked out from the data, not written in.

func (h *harness) useKnappingStone(s SessionID, slot uint8, itemID string) {
	h.send(Input{Kind: InputIntent, Session: s, Msg: &proto.StationUse{Station: proto.StationKindKnappingStone, Slot: slot, ItemID: itemID}})
}

// carrying is a holder with qty of each item, in order (unstackable items take a slot each).
func carrying(t *testing.T, c *content.Content, stacks ...any) item.Holder {
	t.Helper()
	var h item.Holder
	for i := 0; i < len(stacks); i += 2 {
		if err := h.Add(c.Items.Get(stacks[i].(string)), int32(stacks[i+1].(int)), item.ReasonTest, nil); err != nil {
			t.Fatal(err)
		}
	}
	return h
}

// knappingMenu walks player s to the knapping stone (using the item in slot, if itemID is set) and
// returns the menu they're sent there.
func (h *harness) knappingMenu(s SessionID, c *fakeClient, slot uint8, itemID string) *proto.MakeMenu {
	h.t.Helper()
	h.useKnappingStone(s, slot, itemID)
	var menu *proto.MakeMenu
	h.stepUntil(30*h.hz, "make_menu at the knapping stone", func() bool {
		m, ok := first[*proto.MakeMenu](c.take())
		menu = m
		return ok
	})
	return menu
}

func TestTheRegionHasAKnappingStoneAndTheNewTreesAndRocks(t *testing.T) {
	_, rf := testData(t)
	stones, fires := rf.StationsOf("knapping_stone"), rf.StationsOf("camp_fire")
	if len(stones) == 0 {
		t.Fatal("no knapping stone in the greybox")
	}
	if d := stones[0].Dist(fires[0]); d > 10 {
		t.Errorf("the knapping stone is %.0f m from the spawn camp fire", d)
	}
	placed := map[string]int{}
	for _, n := range rf.ResourceNodes {
		placed[n.NodeID]++
	}
	for _, id := range []string{"pine_tree", "hornbeam_tree", "ginkgo_tree", "redwood_tree", "granite_rock", "basalt_rock"} {
		if placed[id] < 2 {
			t.Errorf("%d %s in the greybox, want at least 2", placed[id], id)
		}
	}
}

// Every Weapon-Crafting input can be gathered at or below the level of the first recipe that needs
// it, or comes from a creature; and nobody can make a weapon they'd need more Strength to wield
// than the recipe's level.
func TestWeaponCraftingInputsComeInTime(t *testing.T) {
	c, _ := testData(t)
	gatherLevel := map[*item.Def]int{}
	for _, n := range c.Nodes.All() {
		for _, g := range n.Gives {
			if l, ok := gatherLevel[g.Def]; !ok || n.Level < l {
				gatherLevel[g.Def] = n.Level
			}
		}
	}
	dropped := map[*item.Def]bool{}
	for _, cr := range c.Creatures.All() {
		if cr.Drops == nil {
			continue
		}
		for _, e := range append(slices.Clone(cr.Drops.Always), cr.Drops.Table...) {
			if e.Def != nil {
				dropped[e.Def] = true
			}
		}
	}
	made, slingshots, shot, staffs := 0, 0, 0, 0
	for _, rc := range c.Recipes.All() {
		if rc.SkillID != "weaponcrafting" {
			continue
		}
		made++
		if rc.Station.ID != "knapping_stone" || rc.CanFail {
			t.Errorf("%s: at %s, can fail %v: want the knapping stone, never failing", rc.ID, rc.Station.ID, rc.CanFail)
		}
		for _, in := range rc.Inputs {
			l, gathered := gatherLevel[in.Def]
			switch {
			case gathered && l > rc.Level:
				t.Errorf("%s (level %d) needs %s, gathered from level %d", rc.ID, rc.Level, in.Def.ID, l)
			case !gathered && !dropped[in.Def] && in.Def.ID != "raptors_eye": // the Raptor matriarch's rare drop: her task adds it
				t.Errorf("%s needs %s, which nothing gives", rc.ID, in.Def.ID)
			case !in.Def.Has(item.OptionUse):
				t.Errorf("%s can't be used on the knapping stone (no use option)", in.Def.ID)
			}
		}
		out := rc.Outputs[0].Def
		if out.Ammo != nil {
			// Shot (M5): 15 from one rock of its tier, made at the level it takes Ranged to fire.
			if rc.Outputs[0].Qty != 15 || len(rc.Inputs) != 1 || rc.Inputs[0].Qty != 1 {
				t.Errorf("%s: want 15 shot from one rock", rc.ID)
			}
			shot++
			continue
		}
		if out.Equip == nil || out.Equip.Weapon == nil || out.Equip.Slot != item.MainHand {
			t.Errorf("%s makes %s, which isn't a weapon", rc.ID, out.ID)
			continue
		}
		skill := "strength"
		switch out.Equip.Weapon.Style.Class() {
		case item.Ranged:
			skill = "ranged"
			slingshots++
		case item.Voodoo:
			// Staffs (M5, the owner): 3 logs of one wood, wielded with Voodoo 10 levels under the
			// level they're made at (Fern: none).
			skill = "voodoo"
			if out.ID == "raptors_eye_staff" {
				// The owner's (2026-12-03): the eye and 3 hornbeam logs at 36, wielded at Voodoo 36,
				// with Blast; between the Hornbeam and Ginkgo staffs.
				if len(rc.Inputs) != 2 || rc.Level != 36 || out.Equip.Weapon.Special != "blast" ||
					len(out.Equip.Requirements) != 1 || out.Equip.Requirements[0] != (item.Requirement{Skill: "voodoo", Level: 36}) {
					t.Errorf("the Raptor's eye staff: %+v, made at %d from %v", out.Equip, rc.Level, rc.Inputs)
				}
				continue
			}
			staffs++
			if len(rc.Inputs) != 1 || rc.Inputs[0].Qty != 3 {
				t.Errorf("%s: want 3 logs of one wood", rc.ID)
			}
			if reqs := out.Equip.Requirements; rc.Level > 1 && (len(reqs) != 1 || reqs[0].Level != rc.Level/10*10) {
				t.Errorf("%s (made at %d) needs %v to wield", out.ID, rc.Level, reqs)
			}
			continue
		}
		for _, req := range out.Equip.Requirements {
			if req.Skill != skill || req.Level > rc.Level {
				t.Errorf("%s needs %s %d to wield, made at level %d", out.ID, req.Skill, req.Level, rc.Level)
			}
		}
	}
	if made != 13+6+5+6+1 || slingshots != 6 || shot != 5 || staffs != 6 {
		t.Errorf("%d Weapon-Crafting recipes (%d slingshots, %d shot, %d staffs), want the owner's 13 melee weapons, 6 slingshots, 5 shot, 6 staffs and the Raptor's eye staff",
			made, slingshots, shot, staffs)
	}
}

func TestKnappingSpearsUsesEveryInputOnTime(t *testing.T) {
	c, _ := testData(t)
	h := newHarness(t)
	ledger := &itemLedger{}
	h.r.cfg.Ledger = ledger
	rc := c.Recipes.Get("flint_spear")
	// Enough for exactly two flint spears (2 pine logs and a flint each), plus a stone and two
	// bones that the spear doesn't use.
	grug, _ := h.joinWithItems(1, "Grug", carrying(t, c, "pine_logs", 4, "flint", 2, "stone", 1, "bones", 2))
	e := h.entity(1)
	h.setLevel(c, 1, "weaponcrafting", rc.Level)
	before := map[*item.Def]int64{}
	for _, d := range c.Items.All() {
		before[d] = e.items.Count(d)
	}
	// Clicking the stone from the spawn walks there and lists what they have the inputs for, in data
	// order: stone shot (a stone), the bone club (2 bones), the flint spear, flint shot, the pine
	// slingshot (2 pine logs), the pine staff (3) and the stone club (the last two above their level:
	// the client greys them out).
	menu := h.knappingMenu(1, grug, 0, "")
	if menu.Station != proto.StationKindKnappingStone || menu.Index != 0 ||
		!slices.Equal(menu.Recipes, []string{"stone_shot", "bone_club", "flint_spear", "flint_shot", "pine_slingshot", "pine_staff", "stone_club"}) {
		t.Fatalf("menu %+v", menu)
	}
	if !h.r.inReach(e, h.r.stations[proto.StationKindKnappingStone][0]) || e.moving {
		t.Fatalf("got the menu at %v, not by the stone", e.pos)
	}
	// The stone club is above their level.
	h.make(1, "stone_club", 1)
	h.r.Step()
	if m, ok := first[*proto.MakeMessage](grug.take()); !ok || m.Note != proto.MakeNoteLevelTooLow || m.Skill != "weaponcrafting" || int(m.Level) != c.Recipes.Get("stone_club").Level {
		t.Fatalf("want level_too_low for the stone club, got %+v", m)
	}
	h.make(1, "flint_spear", math.MaxInt32)
	h.r.Step()
	start := h.r.Tick()
	if _, ok := first[*proto.MakeStarted](grug.take()); !ok {
		t.Fatal("no make_started")
	}
	ticks := rc.ActionTicks(h.hz)
	spear, pine, flint := c.Items.Get("flint_spear"), c.Items.Get("pine_logs"), c.Items.Get("flint")
	for n := int64(1); n <= 2; n++ {
		h.stepUntil(int(ticks)+1, "a spear", func() bool { return e.items.Count(spear) == n })
		if got := h.r.tick - start; got != uint32(n)*ticks {
			t.Fatalf("spear %d made after %d ticks, want %d", n, got, uint32(n)*ticks)
		}
		if m, ok := first[*proto.MakeMessage](grug.take()); !ok || m.Note != proto.MakeNoteMade || m.Recipe != "flint_spear" {
			t.Fatalf("want made, got %+v", m)
		}
	}
	// Out of flint and pine: they stop on their own, with nothing else used up.
	if e.making != nil {
		t.Fatal("still making with no inputs left")
	}
	if e.items.Count(pine) != 0 || e.items.Count(flint) != 0 || e.items.Count(c.Items.Get("stone")) != 1 || e.items.Count(c.Items.Get("bones")) != 2 {
		t.Fatalf("left with %d pine, %d flint, %d stone, %d bones", e.items.Count(pine), e.items.Count(flint),
			e.items.Count(c.Items.Get("stone")), e.items.Count(c.Items.Get("bones")))
	}
	if xp := e.skills.XP(rc.Skill); xp != c.XP.XPForLevel(rc.Level)+2*rc.XP {
		t.Fatalf("%d Weapon-Crafting XP, want the level's plus 2 × %d", xp, rc.XP)
	}
	// The ledger balances: what was used up and made is exactly the recipe, twice.
	for d, n := range ledger.byItem {
		if want := e.items.Count(d) - before[d]; n != want {
			t.Errorf("%s: ledger %+d, inventory %+d", d.ID, n, want)
		}
	}
	if ledger.byItem[pine] != -4 || ledger.byItem[flint] != -2 || ledger.byItem[spear] != 2 {
		t.Errorf("ledger %v", ledger.byItem)
	}
}

func TestUsingAMaterialOnTheStoneListsOnlyWhatUsesIt(t *testing.T) {
	c, _ := testData(t)
	h := newHarness(t)
	grug, _ := h.joinWithItems(1, "Grug", carrying(t, c, "bones", 3, "hardwood_logs", 2, "logs", 2, "razor_sharp_tooth", 1))
	// Slot 0 is bones: every recipe that uses bones and that they have the rest for.
	if m := h.knappingMenu(1, grug, 0, "bones"); !slices.Equal(m.Recipes, []string{"bone_club", "hardwood_bone_spear", "hardwood_bone_club", "sharp_tooth_dagger"}) {
		t.Fatalf("using bones: %v", m.Recipes)
	}
	// Logs make the wooden spear and the fern slingshot.
	if m := h.knappingMenu(1, grug, 5, "logs"); !slices.Equal(m.Recipes, []string{"wooden_spear", "fern_slingshot"}) {
		t.Fatalf("using logs: %v", m.Recipes)
	}
	// The wooden spear, from level 1: one action, two logs gone, a spear in their place.
	h.make(1, "wooden_spear", 5)
	e := h.entity(1)
	h.stepUntil(int(c.Recipes.Get("wooden_spear").ActionTicks(h.hz))+2, "a wooden spear", func() bool {
		return e.items.Count(c.Items.Get("wooden_spear")) == 1
	})
	h.r.Step()
	if e.making != nil || e.items.Count(c.Items.Get("logs")) != 0 {
		t.Fatalf("making %v with %d logs left: want stopped with none", e.making, e.items.Count(c.Items.Get("logs")))
	}
	if m, ok := lastOf[*proto.MakeMessage](grug.take()); !ok || m.Note != proto.MakeNoteMade {
		t.Fatalf("want made, got %+v", m)
	}
}

// A new weapon needs its Strength level to wield, from items.json.
func TestWieldingANewWeaponNeedsItsStrength(t *testing.T) {
	c, _ := testData(t)
	h := newHarness(t)
	me, _ := h.joinWithItems(1, "Grug", carrying(t, c, "granite_spear", 1))
	need := c.Items.Get("granite_spear").Equip.Requirements
	if len(need) != 1 || need[0].Skill != "strength" {
		t.Fatalf("granite spear requirements %v", need)
	}
	h.setLevel(c, 1, "strength", need[0].Level-1)
	h.itemAction(1, proto.ItemContainerInventory, 0, "granite_spear", proto.ItemOptionEquip)
	h.r.Step()
	if r, ok := first[*proto.ItemRefused](me.take()); !ok || r.Reason != proto.ItemRefusalLevelTooLow || r.Skill != "strength" || int(r.Level) != need[0].Level {
		t.Fatalf("want level_too_low for strength %d, got %+v", need[0].Level, r)
	}
	h.setLevel(c, 1, "strength", need[0].Level)
	h.itemAction(1, proto.ItemContainerInventory, 0, "granite_spear", proto.ItemOptionEquip)
	h.r.Step()
	if w := h.entity(1).items.Equipped(item.MainHand); w.Def == nil || w.Def.ID != "granite_spear" {
		t.Fatalf("wielding %v", w.Def)
	}
}

// The new trees and rocks give their logs and ore, at their level, through gathering.
func TestTheNewTreesAndRocksCanBeGathered(t *testing.T) {
	c, _ := testData(t)
	for _, tc := range []struct{ node, tool, skill string }{
		{"redwood_tree", "stone_axe", "lumberjacking"},
		{"basalt_rock", "stone_pick", "excavating"},
	} {
		t.Run(tc.node, func(t *testing.T) {
			h := newNodesHarness(t)
			h.joinWithItems(1, "Grug", kit(t, c, tc.tool))
			n := h.node(tc.node)
			h.setLevel(c, 1, tc.skill, n.node.def.Level)
			n.node.left = 1 << 20
			h.placeBy(1, n)
			h.gatherFrom(1, n)
			give := n.node.def.Gives[0].Def
			h.stepUntil(300*h.hz, "a "+give.ID, func() bool { return h.entity(1).items.Count(give) > 0 })
		})
	}
}

// lastOf is the last message of type T, if any.
func lastOf[T proto.Message](msgs []proto.Message) (T, bool) {
	var out T
	found := false
	for _, m := range msgs {
		if t, ok := m.(T); ok {
			out, found = t, true
		}
	}
	return out, found
}

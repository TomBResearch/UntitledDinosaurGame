package region

import (
	"math"
	"slices"
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/gather"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// Crafting through the region, on the real greybox (its workbench) and the real data
// (docs/design/skills.md, "Crafting in M4"): the tool ladder, hide armour and shell jewellery made
// at the workbench, never failing, with every input used up on time; and what's made being usable:
// worn with its Defence level, or the faster tool picked for gathering.

// toolLadder is the owner's tool ladder (2026-12-03): each tier's level and speed, and the
// materials it's made from (data/recipes/crafting.json).
var toolLadder = []struct {
	level, speedPct int
	wood, hard      string
}{
	{1, 100, "logs", "stone"},
	{10, 105, "hardwood_logs", "bones"},
	{20, 110, "pine_logs", "flint"},
	{30, 120, "hornbeam_logs", "granite"},
	{40, 135, "ginkgo_logs", "basalt"},
	{50, 150, "redwood_logs", "obsidian"},
}

func TestTheRegionHasAWorkbench(t *testing.T) {
	_, rf := testData(t)
	benches, stones := rf.StationsOf("workbench"), rf.StationsOf("knapping_stone")
	if len(benches) == 0 {
		t.Fatal("no workbench in the greybox")
	}
	if d := benches[0].Dist(stones[0]); d > 10 {
		t.Errorf("the workbench is %.0f m from the knapping stone", d)
	}
	// Away from the Protoceratops herd's leash, so crafting is never interrupted by it.
	for _, sp := range rf.CreatureSpawns {
		if d := benches[0].Dist(sp.Pos); d < 20 {
			t.Errorf("the workbench is %.0f m from the %s spawn", d, sp.CreatureID)
		}
	}
}

// Every gathering tool has the six tiers of the ladder, each made at the workbench at the level
// it's used at, from that tier's wood and stone or bone. Hide armour needs Defence 10; jewellery
// needs nothing. Every input can be gathered by the recipe's level or comes from a creature, and
// can be used on the workbench, except shells: they're the money, so a left click on them stays
// harmless (examine), and jewellery is made by clicking the workbench.
func TestCraftingFollowsTheLadder(t *testing.T) {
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
		if cr.Drops != nil {
			for _, e := range append(slices.Clone(cr.Drops.Always), cr.Drops.Table...) {
				if e.Def != nil {
					dropped[e.Def] = true
				}
			}
		}
	}
	tools := map[string][]*item.Def{} // by skill, in recipe order
	made, charms := 0, 0
	for _, rc := range c.Recipes.All() {
		if rc.SkillID != "crafting" {
			continue
		}
		made++
		if out := rc.Outputs[0].Def; out.Ammo != nil {
			// Charm stones (M5, the owner): 20 from one Stone and one secondary, made at the level it
			// takes Voodoo to cast them.
			if out.Ammo.Class != item.Voodoo || rc.Outputs[0].Qty != 20 || len(rc.Inputs) != 2 || rc.Inputs[0].Def.ID != "stone" ||
				rc.Inputs[0].Qty != 1 || rc.Inputs[1].Qty != 1 {
				t.Errorf("%s: want 20 charm stones from one Stone and one secondary", rc.ID)
			}
			for _, req := range out.Equip.Requirements {
				if req.Skill != "voodoo" || req.Level != rc.Level {
					t.Errorf("%s needs %s %d to cast, made at level %d", out.ID, req.Skill, req.Level, rc.Level)
				}
			}
			charms++
			continue
		}
		if rc.Station.ID != "workbench" || rc.CanFail || rc.ActionMs != 3000 || len(rc.Outputs) != 1 || rc.Outputs[0].Qty != 1 {
			t.Errorf("%s: at %s, can fail %v, %d ms: want the workbench, never failing, 3 s, one item", rc.ID, rc.Station.ID, rc.CanFail, rc.ActionMs)
		}
		for _, in := range rc.Inputs {
			l, gathered := gatherLevel[in.Def]
			switch {
			case gathered && l > rc.Level:
				t.Errorf("%s (level %d) needs %s, gathered from level %d", rc.ID, rc.Level, in.Def.ID, l)
			case !gathered && !dropped[in.Def]:
				t.Errorf("%s needs %s, which nothing gives", rc.ID, in.Def.ID)
			case !in.Def.Has(item.OptionUse) && in.Def.ID != "shells":
				t.Errorf("%s can't be used on the workbench (no use option)", in.Def.ID)
			}
		}
		out := rc.Outputs[0].Def
		switch {
		case out.Tool != nil:
			tools[out.Tool.Skill] = append(tools[out.Tool.Skill], out)
			if out.Tool.Level != rc.Level {
				t.Errorf("%s is made at %d but used from %d", out.ID, rc.Level, out.Tool.Level)
			}
		case out.Equip != nil && out.Equip.Weapon == nil:
			reqs := out.Equip.Requirements
			hide := slices.ContainsFunc(rc.Inputs, func(s item.Stack) bool { return s.Def.ID == "protoceratops_hide" })
			if hide && (len(reqs) != 1 || reqs[0] != item.Requirement{Skill: "defence", Level: 10}) {
				t.Errorf("hide armour %s needs %v to wear, want Defence 10", out.ID, reqs)
			}
			if !hide && len(reqs) != 0 {
				t.Errorf("jewellery %s needs %v to wear, want nothing", out.ID, reqs)
			}
		default:
			t.Errorf("%s makes %s, which is neither a tool nor something to wear", rc.ID, out.ID)
		}
	}
	if made != 35 || charms != 3 {
		t.Errorf("%d Crafting recipes (%d charm stones), want 24 tools, 5 hide armour pieces, 3 jewellery and 3 charm stones", made, charms)
	}
	for _, skill := range []string{"lumberjacking", "excavating", "digging", "angling"} {
		if len(tools[skill]) != len(toolLadder) {
			t.Errorf("%s: %d tools made, want %d", skill, len(tools[skill]), len(toolLadder))
			continue
		}
		for i, d := range tools[skill] {
			want := toolLadder[i]
			rc := c.Recipes.Get(d.ID)
			if d.Tool.Tier != i+1 || d.Tool.Level != want.level || d.Tool.SpeedPct != want.speedPct {
				t.Errorf("%s: tier %d, level %d, %d%%: want tier %d, level %d, %d%%", d.ID, d.Tool.Tier, d.Tool.Level, d.Tool.SpeedPct, i+1, want.level, want.speedPct)
			}
			// Using it needs the same level, to hold it too.
			reqs := d.Equip.Requirements
			if want.level == 1 && len(reqs) != 0 || want.level > 1 && (len(reqs) != 1 || reqs[0] != item.Requirement{Skill: skill, Level: want.level}) {
				t.Errorf("%s needs %v to hold", d.ID, reqs)
			}
			var ins []string
			for _, in := range rc.Inputs {
				ins = append(ins, in.Def.ID)
			}
			if !slices.Contains(ins, want.wood) || (i > 0 || skill != "angling") && !slices.Contains(ins, want.hard) {
				t.Errorf("%s is made from %v, want %s and %s", d.ID, ins, want.wood, want.hard)
			}
		}
	}
	// Every tool in the game is on the ladder, so nothing is left that can't be made.
	for _, d := range c.Items.All() {
		if d.Tool != nil && c.Recipes.Get(d.ID) == nil {
			t.Errorf("nothing makes the %s", d.ID)
		}
	}
}

func (h *harness) workbenchMenu(s SessionID, c *fakeClient, slot uint8, itemID string) *proto.MakeMenu {
	h.t.Helper()
	h.send(Input{Kind: InputIntent, Session: s, Msg: &proto.StationUse{Station: proto.StationKindWorkbench, Slot: slot, ItemID: itemID}})
	var menu *proto.MakeMenu
	h.stepUntil(30*h.hz, "make_menu at the workbench", func() bool {
		m, ok := first[*proto.MakeMenu](c.take())
		menu = m
		return ok
	})
	return menu
}

// Walking up to the workbench with hides, and making the tunic until the hides run out: each one on
// time, three hides each, the XP for each, and the ledger balancing. Then wearing it needs Defence 10.
func TestCraftAHideTunicAndWearIt(t *testing.T) {
	c, _ := testData(t)
	h := newHarness(t)
	ledger := &itemLedger{}
	h.r.cfg.Ledger = ledger
	rc := c.Recipes.Get("hide_tunic")
	grug, _ := h.joinWithItems(1, "Grug", carrying(t, c, "protoceratops_hide", 7, "logs", 1))
	e := h.entity(1)
	h.setLevel(c, 1, "crafting", rc.Level)
	hide, tunic := c.Items.Get("protoceratops_hide"), c.Items.Get("hide_tunic")
	// Using a hide lists only what's made from hides, in data order.
	menu := h.workbenchMenu(1, grug, 0, "protoceratops_hide")
	if menu.Station != proto.StationKindWorkbench ||
		!slices.Equal(menu.Recipes, []string{"hide_boots", "hide_gloves", "hide_cap", "hide_leggings", "hide_tunic"}) {
		t.Fatalf("menu %+v", menu)
	}
	if !h.r.inReach(e, h.r.stations[proto.StationKindWorkbench][0]) || e.moving {
		t.Fatalf("got the menu at %v, not by the workbench", e.pos)
	}
	h.make(1, "hide_tunic", math.MaxInt32)
	h.r.Step()
	start := h.r.Tick()
	if _, ok := first[*proto.MakeStarted](grug.take()); !ok {
		t.Fatal("no make_started")
	}
	ticks := rc.ActionTicks(h.hz)
	for n := int64(1); n <= 2; n++ {
		h.stepUntil(int(ticks)+1, "a tunic", func() bool { return e.items.Count(tunic) == n })
		if got := h.r.tick - start; got != uint32(n)*ticks {
			t.Fatalf("tunic %d made after %d ticks, want %d", n, got, uint32(n)*ticks)
		}
	}
	// One hide left, not enough for a third: they stop, and the logs are untouched.
	h.r.Step()
	if e.making != nil || e.items.Count(hide) != 1 || e.items.Count(c.Items.Get("logs")) != 1 {
		t.Fatalf("making %v with %d hides and %d logs left", e.making, e.items.Count(hide), e.items.Count(c.Items.Get("logs")))
	}
	if xp := e.skills.XP(rc.Skill); xp != c.XP.XPForLevel(rc.Level)+2*rc.XP {
		t.Fatalf("%d Crafting XP, want the level's plus 2 × %d", xp, rc.XP)
	}
	if ledger.byItem[hide] != -6 || ledger.byItem[tunic] != 2 {
		t.Errorf("ledger %v", ledger.byItem)
	}
	// Wearing it needs Defence 10, and then it counts towards defence.
	slot := uint8(0)
	for i := range item.InventorySize {
		if e.items.Inventory(i).Def == tunic {
			slot = uint8(i)
			break
		}
	}
	h.setLevel(c, 1, "defence", 9)
	h.itemAction(1, proto.ItemContainerInventory, slot, "hide_tunic", proto.ItemOptionEquip)
	h.r.Step()
	if r, ok := first[*proto.ItemRefused](grug.take()); !ok || r.Reason != proto.ItemRefusalLevelTooLow || r.Skill != "defence" || r.Level != 10 {
		t.Fatalf("want level_too_low for Defence 10, got %+v", r)
	}
	h.setLevel(c, 1, "defence", 10)
	h.itemAction(1, proto.ItemContainerInventory, slot, "hide_tunic", proto.ItemOptionEquip)
	h.r.Step()
	if e.items.Equipped(item.Body).Def != tunic || e.items.Bonuses().Defence[item.Melee] != tunic.Equip.Bonuses.Defence[item.Melee] {
		t.Fatalf("wearing %v with bonuses %+v", e.items.Equipped(item.Body).Def, e.items.Bonuses())
	}
}

// Shell jewellery takes its shells from the one stack, leaving the rest.
func TestAShellRingUsesFifteenShellsFromTheStack(t *testing.T) {
	c, _ := testData(t)
	h := newHarness(t)
	rc := c.Recipes.Get("shell_ring")
	need := rc.Inputs[0].Qty
	grug, _ := h.joinWithItems(1, "Grug", carrying(t, c, "shells", int(2*need+5)))
	e := h.entity(1)
	h.setLevel(c, 1, "crafting", rc.Level)
	// Clicking the workbench lists what they have the inputs for: the ring and the necklace.
	if m := h.workbenchMenu(1, grug, 0, ""); !slices.Equal(m.Recipes, []string{"shell_ring", "shell_necklace"}) {
		t.Fatalf("menu: %v", m.Recipes)
	}
	h.make(1, "shell_ring", math.MaxInt32)
	ring, shells := c.Items.Get("shell_ring"), c.Items.Get("shells")
	h.stepUntil(int(3*rc.ActionTicks(h.hz)), "two rings", func() bool { return e.items.Count(ring) == 2 })
	h.r.Step()
	if e.making != nil || e.items.Count(shells) != 5 {
		t.Fatalf("making %v with %d shells left, want stopped with 5", e.making, e.items.Count(shells))
	}
	h.itemAction(1, proto.ItemContainerInventory, 1, "shell_ring", proto.ItemOptionEquip)
	h.r.Step()
	if e.items.Equipped(item.Ring).Def != ring || e.items.Bonuses().Accuracy != [item.NumClasses]int{1, 1, 1} {
		t.Fatalf("wearing %v, bonuses %+v", e.items.Equipped(item.Ring).Def, e.items.Bonuses())
	}
}

// A crafted tool is picked over the starter once the player has its level, and gathers faster.
func TestACraftedToolIsUsedOnceYouHaveItsLevel(t *testing.T) {
	c, _ := testData(t)
	n := c.Nodes.Get("fern_tree")
	h := carrying(t, c, "stone_axe", 1, "bone_axe", 1, "flint_axe", 1)
	for _, tc := range []struct {
		level int
		want  string
	}{{1, "stone_axe"}, {9, "stone_axe"}, {10, "bone_axe"}, {19, "bone_axe"}, {20, "flint_axe"}, {99, "flint_axe"}} {
		if got := gather.BestTool(n, &h, tc.level).Use; got == nil || got.ID != tc.want {
			t.Errorf("Lumberjacking %d uses %v, want %s", tc.level, got, tc.want)
		}
	}
	stone, bone := c.Items.Get("stone_axe").Tool, c.Items.Get("bone_axe").Tool
	if n.AttemptTicks(bone.SpeedPct, 20) >= n.AttemptTicks(stone.SpeedPct, 20) {
		t.Error("the bone axe isn't faster than the stone axe")
	}
}

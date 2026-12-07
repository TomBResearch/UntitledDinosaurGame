package region

import (
	"math"
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// Herbology through the region, on the real greybox (its herb patches and brewing pot) and the real
// data (docs/design/herbology.md): herbs are picked by hand with nothing in the inventory, brewing
// takes a herb and a secondary and never fails, and the tonic drinks.

// nearStation puts player s beside station i of a kind, standing.
func (h *harness) nearStation(s SessionID, kind proto.StationKind, i int) {
	h.t.Helper()
	at := h.r.stations[kind][i]
	loc, ok := h.mesh.ClosestPoint(at, 3)
	if !ok {
		h.t.Fatal("no ground by the station")
	}
	p := loc.Pos
	if p.Dist(at) < 0.5 {
		p.X += h.r.cfg.StandM
		loc, _ = h.mesh.ClosestPoint(p, 3)
		p = loc.Pos
	}
	h.place(s, p)
	if !h.r.inReach(h.entity(s), at) {
		h.t.Fatalf("%v isn't in reach of the station at %v", p, at)
	}
}

func TestTheRegionHasHerbPatchesAndABrewingPot(t *testing.T) {
	_, rf := testData(t)
	if len(rf.StationsOf("brewing_pot")) == 0 {
		t.Fatal("no brewing pot in the greybox")
	}
	h := newNodesHarness(t)
	for _, id := range []string{"horsetail_patch", "ginkgo_sapling", "magnolia_bush"} {
		h.node(id) // fails if missing
	}
}

func TestPickHerbsByHand(t *testing.T) {
	c, _ := testData(t)
	h := newNodesHarness(t)
	ledger := &itemLedger{}
	h.r.cfg.Ledger = ledger
	grug, _ := h.joinWithItems(1, "Grug", item.Holder{}) // nothing at all: no tool needed
	e := h.entity(1)
	patch := h.node("horsetail_patch")
	def := patch.node.def
	h.placeBy(1, patch)
	h.gatherFrom(1, patch)
	h.r.Step()
	started := h.r.Tick()
	if m, ok := first[*proto.GatherStarted](grug.take()); !ok || m.Node != uint32(patch.id) || m.ToolID != "" {
		t.Fatalf("picking didn't start, by hand: %+v", m)
	}
	// By hand is speed 100: an attempt every attempt_ms.
	if e.nextAttempt != started+def.AttemptTicks(100, h.hz) {
		t.Fatalf("next attempt at %d, want %d", e.nextAttempt, started+def.AttemptTicks(100, h.hz))
	}
	horsetail := c.Items.Get("horsetail")
	h.stepUntil(60*h.hz, "a herb", func() bool { return e.items.Count(horsetail) > 0 })
	herb := skill(t, c, "herbology")
	if got := e.skills.XP(herb); got != def.XP*e.items.Count(horsetail) {
		t.Fatalf("%d Herbology XP for %d herbs", got, e.items.Count(horsetail))
	}
	if ledger.byReason[item.ReasonGather] == 0 {
		t.Fatal("picking didn't go through the ledger")
	}
	// The next patch needs its level.
	sapling := h.node("ginkgo_sapling")
	h.r.Step()
	grug.take()
	h.placeBy(1, sapling)
	h.gatherFrom(1, sapling)
	h.r.Step()
	if m, ok := first[*proto.GatherMessage](grug.take()); !ok || m.Note != proto.GatherNoteLevelTooLow || m.Skill != "herbology" || int(m.Level) != sapling.node.def.Level {
		t.Fatalf("want level_too_low for the ginkgo sapling, got %+v", m)
	}
}

func TestBrewEveryTonicAtThePotThenDrinkIt(t *testing.T) {
	c, _ := testData(t)
	h := newHarness(t)
	ledger := &itemLedger{}
	h.r.cfg.Ledger = ledger
	const each = 2
	ids := []string{}
	for range each {
		ids = append(ids, "horsetail", "small_tooth", "ginkgo_leaf", "bones", "magnolia_flower", "fossil_fragment")
	}
	grug, _ := h.joinWithItems(1, "Grug", kit(t, c, ids...))
	e := h.entity(1)
	setLevel(t, c, e, "herbology", 25)
	h.nearStation(1, proto.StationKindBrewingPot, 0)
	// Clicking the pot lists all three tonics.
	h.send(Input{Kind: InputIntent, Session: 1, Msg: &proto.StationUse{Station: proto.StationKindBrewingPot}})
	h.r.Step()
	m, ok := first[*proto.MakeMenu](grug.take())
	if !ok || m.Station != proto.StationKindBrewingPot || len(m.Recipes) != 3 {
		t.Fatalf("the pot's menu: %+v", m)
	}
	herb := skill(t, c, "herbology")
	var xp int64
	for _, id := range []string{"strength_tonic", "defence_tonic", "battle_tonic"} {
		rc := c.Recipes.Get(id)
		if rc.CanFail {
			t.Fatalf("%s can fail; brewing never does", id)
		}
		h.send(Input{Kind: InputIntent, Session: 1, Msg: &proto.StationUse{Station: proto.StationKindBrewingPot}})
		h.r.Step()
		h.make(1, id, math.MaxInt32)
		h.stepUntil(int(each*rc.ActionTicks(h.hz))+2, id, func() bool { return e.making == nil && e.items.Count(rc.Outputs[0].Def) == each })
		xp += each * rc.XP
		for _, in := range rc.Inputs {
			if n := e.items.Count(in.Def); n != 0 {
				t.Fatalf("%s: %d %s left", id, n, in.Def.ID)
			}
		}
	}
	if got := e.skills.XP(herb) - c.XP.XPForLevel(25); got != xp {
		t.Fatalf("%d Herbology XP from brewing, want %d", got, xp)
	}
	if h.r.Stats.MakeFailed != 0 {
		t.Fatal("a brew failed")
	}
	// And the battle tonic drinks.
	grug.take()
	for slot := range item.InventorySize {
		if st := e.items.Inventory(slot); !st.Empty() && st.Def.ID == "battle_tonic" {
			h.drink(1, uint8(slot), "battle_tonic")
			break
		}
	}
	if b, ok := boostsOf(grug.take()); !ok || len(b) != 2 {
		t.Fatalf("drinking a brewed battle tonic: %+v", b)
	}
}

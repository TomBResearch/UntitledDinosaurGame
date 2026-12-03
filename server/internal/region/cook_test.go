package region

import (
	"math"
	"slices"
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/content"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// Angling, cooking and eating through the region, on the real greybox (its fishing spots and camp
// fires) and the real data: fishing with the starting spear until the inventory is full and banking
// it, the make menu, cooking on time, burn rates by level, everything that stops cooking, and eating.
// Every number is worked out from the data, not written in.

// itemLedger sums what the region creates and destroys, per item and per reason.
type itemLedger struct {
	byItem   map[*item.Def]int64
	byReason map[item.Reason]int64
}

func (l *itemLedger) Record(r item.Reason, d *item.Def, delta int64) {
	if l.byItem == nil {
		l.byItem, l.byReason = map[*item.Def]int64{}, map[item.Reason]int64{}
	}
	l.byItem[d] += delta
	l.byReason[r] += max(delta, -delta)
}

// fill is a holder with these items (one each, in order), then ids[last] repeated until n slots
// are full.
func fill(t *testing.T, c *content.Content, n int, ids ...string) item.Holder {
	t.Helper()
	h := kit(t, c, ids...)
	last := c.Items.Get(ids[len(ids)-1])
	for range n - len(ids) {
		if err := h.Add(last, 1, item.ReasonTest, nil); err != nil {
			t.Fatal(err)
		}
	}
	return h
}

func (h *harness) useStation(s SessionID, index int, slot uint8, itemID string) {
	h.send(Input{Kind: InputIntent, Session: s, Msg: &proto.StationUse{Station: proto.StationKindCampFire, Index: uint8(index), Slot: slot, ItemID: itemID}})
}

func (h *harness) make(s SessionID, recipe string, count uint32) {
	h.send(Input{Kind: InputIntent, Session: s, Msg: &proto.Make{Recipe: recipe, Count: count}})
}

// nearFire puts player s beside camp fire i, standing.
func (h *harness) nearFire(s SessionID, i int) {
	h.t.Helper()
	at := h.r.stations[proto.StationKindCampFire][i]
	loc, ok := h.mesh.ClosestPoint(at, 3)
	if !ok {
		h.t.Fatal("no ground by the fire")
	}
	p := loc.Pos
	if p.Dist(at) < 0.5 {
		p.X += h.r.cfg.StandM
		loc, _ = h.mesh.ClosestPoint(p, 3)
		p = loc.Pos
	}
	h.place(s, p)
	if !h.r.inReach(h.entity(s), at) {
		h.t.Fatalf("%v isn't in reach of the fire at %v", p, at)
	}
}

// menuAt opens the make menu at fire 0 for player s (standing by it) and returns it.
func (h *harness) menuAt(s SessionID, c *fakeClient, slot uint8, itemID string) *proto.MakeMenu {
	h.t.Helper()
	h.useStation(s, 0, slot, itemID)
	h.r.Step()
	m, ok := first[*proto.MakeMenu](c.take())
	if !ok {
		h.t.Fatal("no make_menu standing by the fire")
	}
	return m
}

func TestTheRegionHasFishingSpotsAndCampFires(t *testing.T) {
	c, rf := testData(t)
	fires := rf.StationsOf("camp_fire")
	if len(fires) < 2 {
		t.Fatalf("%d camp fires; want one by the spawn and one by the river", len(fires))
	}
	spawn := rf.PlayerSpawns[0]
	if d := fires[0].Dist(spawn); d > 15 {
		t.Errorf("the first camp fire is %.0f m from the spawn", d)
	}
	for _, id := range []string{"muddy_shallows", "deep_pool"} {
		found := false
		for _, n := range rf.ResourceNodes {
			if n.NodeID == id {
				found = true
				// The river camp fire is a short walk from the shallows.
				if id == "muddy_shallows" && n.Pos.Dist(fires[1]) > 10 {
					t.Errorf("shallows at %v are far from the river fire at %v", n.Pos, fires[1])
				}
			}
		}
		if !found {
			t.Errorf("no %s in the region", id)
		}
	}
	// stations.json is in StationKind order.
	want := map[string]proto.StationKind{"camp_fire": proto.StationKindCampFire, "knapping_stone": proto.StationKindKnappingStone,
		"brewing_pot": proto.StationKindBrewingPot, "workbench": proto.StationKindWorkbench}
	st := c.Recipes.Stations()
	if len(st) != len(want) {
		t.Fatalf("%d stations in data/stations.json, %d in the StationKind enum", len(st), len(want))
	}
	for _, s := range st {
		if k, ok := want[s.ID]; !ok || int(k) != s.Index {
			t.Errorf("station %s at %d doesn't match the StationKind enum", s.ID, s.Index)
		}
	}
}

func TestFishWithTheStartingSpearUntilFullThenBankIt(t *testing.T) {
	c, _ := testData(t)
	h := newNodesHarness(t)
	h.r.cfg.IdleTicks = 0
	start := c.Items.Start()
	free := 0
	for i := range item.InventorySize {
		if start.Inventory(i).Empty() {
			free++
		}
	}
	free -= 5 // leave five spaces for fish
	for range free {
		if err := start.Add(c.Items.Get("stone"), 1, item.ReasonTest, nil); err != nil {
			t.Fatal(err)
		}
	}
	grug := h.joinBanker(1, "char-1", start, &item.Bank{})
	e := h.entity(1)
	spot := h.node("muddy_shallows")
	spot.node.left = 1 << 20
	raw := c.Items.Get("raw_lungfish")
	// From the spawn: the spot is in the water, so they walk to the bank of the river, then fish.
	h.gatherFrom(1, spot)
	h.stepUntil(60*h.hz, "fishing", func() bool { return e.gathering })
	if !h.r.inReach(e, spot.pos) {
		t.Fatalf("fishing from %v, out of reach of the spot at %v", e.pos, spot.pos)
	}
	h.stepUntil(120*h.hz, "a full inventory", func() bool { return e.items.Count(raw) == 5 })
	h.r.Step()
	if m, ok := first[*proto.GatherMessage](grug.take()); !ok || m.Note != proto.GatherNoteInventoryFull || m.NodeID != "muddy_shallows" {
		t.Fatalf("want inventory_full for the shallows, got %+v", m)
	}
	if xp := e.skills.XP(spot.node.def.Skill); xp != 5*spot.node.def.XP {
		t.Fatalf("%d Angling XP for 5 fish", xp)
	}
	h.place(1, h.r.spawns[0]) // the bank is a long walk from the river
	h.openBank(1)
	for i := range item.InventorySize {
		if st := e.items.Inventory(i); st.Def == raw {
			h.bankIntent(1, &proto.BankDeposit{Slot: uint8(i), ItemID: raw.ID, Qty: math.MaxInt32})
			break
		}
	}
	h.r.Step()
	if e.items.Count(raw) != 0 || e.bank.Count(raw) != 5 {
		t.Fatalf("%d fish carried, %d banked: want them all banked", e.items.Count(raw), e.bank.Count(raw))
	}
	// And fish again.
	h.gatherFrom(1, spot)
	h.stepUntil(60*h.hz, "fishing again", func() bool { return e.items.Count(raw) > 0 })
}

func TestTheDeepPoolNeedsItsLevel(t *testing.T) {
	c, _ := testData(t)
	h := newNodesHarness(t)
	grug, _ := h.joinWithItems(1, "Grug", c.Items.Start())
	pool := h.node("deep_pool")
	h.placeBy(1, pool)
	h.gatherFrom(1, pool)
	h.r.Step()
	if m, ok := first[*proto.GatherMessage](grug.take()); !ok || m.Note != proto.GatherNoteLevelTooLow || m.Skill != "angling" || int(m.Level) != pool.node.def.Level {
		t.Fatalf("want level_too_low for the deep pool, got %+v", m)
	}
	h.setLevel(c, 1, "angling", pool.node.def.Level)
	h.gatherFrom(1, pool)
	pool.node.left = 1 << 20
	h.stepUntil(200*h.hz, "a coelacanth", func() bool { return h.entity(1).items.Count(c.Items.Get("raw_coelacanth")) > 0 })
}

func TestClickingAFireWalksThereAndShowsWhatYouCanCook(t *testing.T) {
	c, _ := testData(t)
	h := newHarness(t)
	grug, _ := h.joinWithItems(1, "Grug", kit(t, c, "wooden_fishing_spear", "raw_lungfish", "raw_coelacanth"))
	e := h.entity(1)
	h.useStation(1, 0, 0, "")
	h.r.Step()
	if _, ok := first[*proto.PathStarted](grug.take()); !ok {
		t.Fatal("clicking the fire from the spawn didn't walk there")
	}
	var menu *proto.MakeMenu
	h.stepUntil(20*h.hz, "make_menu", func() bool {
		m, ok := first[*proto.MakeMenu](grug.take())
		menu = m
		return ok
	})
	if !h.r.inReach(e, h.r.stations[proto.StationKindCampFire][0]) || e.moving {
		t.Fatalf("got the menu at %v, not standing by the fire at %v", e.pos, h.r.stations[proto.StationKindCampFire][0])
	}
	// Both fish are listed (the client greys out the coelacanth, above their level).
	if menu.Station != proto.StationKindCampFire || menu.Index != 0 || !slices.Equal(menu.Recipes, []string{"lungfish", "coelacanth"}) {
		t.Fatalf("menu %+v", menu)
	}
	// Using a fish on the fire lists only what it cooks.
	if m := h.menuAt(1, grug, 2, "raw_coelacanth"); !slices.Equal(m.Recipes, []string{"coelacanth"}) {
		t.Fatalf("using a coelacanth: %v", m.Recipes)
	}
	// Too low a level to cook it.
	h.make(1, "coelacanth", 1)
	h.r.Step()
	if m, ok := first[*proto.MakeMessage](grug.take()); !ok || m.Note != proto.MakeNoteLevelTooLow || m.Skill != "cooking" || m.Level != 20 {
		t.Fatalf("want level_too_low, got %+v", m)
	}
	if e.making != nil {
		t.Fatal("making something above their level")
	}
	// Nothing to cook: the spear isn't food.
	h.useStation(1, 0, 0, "wooden_fishing_spear")
	h.r.Step()
	if h.entity(1) == nil || h.clients[1].gone != 0 {
		t.Fatal("using a spear on the fire was treated as more than invalid")
	}
	h.useStation(1, 0, 0, "")
	_ = e.items.Remove(1, 1, item.ReasonTest, nil)
	_ = e.items.Remove(2, 1, item.ReasonTest, nil)
	h.r.Step()
	if m, ok := first[*proto.MakeMessage](grug.take()); !ok || m.Note != proto.MakeNoteNothingToMake {
		t.Fatalf("with nothing raw: want nothing_to_make, got %+v", m)
	}
}

func TestCookingMakesOneEveryActionUntilTheFishRunOut(t *testing.T) {
	c, _ := testData(t)
	h := newHarness(t)
	ledger := &itemLedger{}
	h.r.cfg.Ledger = ledger
	const fish = 6
	grug, _ := h.joinWithItems(1, "Grug", fill(t, c, fish+1, "wooden_fishing_spear", "raw_lungfish"))
	e := h.entity(1)
	before := map[*item.Def]int64{}
	for _, d := range c.Items.All() {
		before[d] = e.items.Count(d)
	}
	h.nearFire(1, 0)
	h.menuAt(1, grug, 1, "raw_lungfish")
	rc := c.Recipes.Get("lungfish")
	ticks := rc.ActionTicks(h.hz)
	h.make(1, "lungfish", math.MaxInt32) // all
	h.r.Step()
	started := h.r.Tick()
	if m, ok := first[*proto.MakeStarted](grug.take()); !ok || m.Entity != uint32(e.id) || m.Recipe != "lungfish" {
		t.Fatalf("want make_started, got %+v", m)
	}
	var made, burnt int
	var msgs []proto.Message
	for i := uint32(1); i <= fish; i++ {
		h.steps(int(started + i*ticks - h.r.Tick() - 1))
		if n := h.r.Stats.Made + h.r.Stats.MakeFailed; n != uint64(i-1) {
			t.Fatalf("action %d came early, at tick %d", i, h.r.Tick())
		}
		h.r.Step()
		msgs = grug.take()
		m, ok := first[*proto.MakeMessage](msgs)
		if !ok || m.Recipe != "lungfish" {
			t.Fatalf("action %d: no make_message at tick %d", i, started+i*ticks)
		}
		switch m.Note {
		case proto.MakeNoteMade:
			made++
		case proto.MakeNoteFailed:
			burnt++
		default:
			t.Fatalf("action %d: %+v", i, m)
		}
		inv, ok := first[*proto.InventoryChanged](msgs)
		if !ok || len(inv.Slots) != 1 || inv.Slots[0].Slot != uint8(i) {
			t.Fatalf("action %d: the cooked fish didn't take the raw one's place (slot %d): %+v", i, i, inv)
		}
	}
	if _, ok := first[*proto.MakeStopped](msgs); !ok || e.making != nil {
		t.Fatal("cooking didn't stop with the last fish")
	}
	cooked, burnt2 := e.items.Count(c.Items.Get("lungfish")), e.items.Count(c.Items.Get("burnt_fish"))
	if made+burnt != fish || int64(made) != cooked || int64(burnt) != burnt2 || e.items.Count(c.Items.Get("raw_lungfish")) != 0 {
		t.Fatalf("%d made and %d burnt, %d cooked and %d burnt fish in the inventory", made, burnt, cooked, burnt2)
	}
	if xp := e.skills.XP(rc.Skill); xp != int64(made)*rc.XP {
		t.Fatalf("%d Cooking XP for %d cooked (none for burnt)", xp, made)
	}
	// The item invariant: nothing appeared or vanished except through the ledger, and all of it as
	// make.
	for _, d := range c.Items.All() {
		if got, want := e.items.Count(d), before[d]+ledger.byItem[d]; got != want {
			t.Errorf("%s: %d, want %d", d.ID, got, want)
		}
	}
	if ledger.byReason[item.ReasonMake] != 2*fish || len(ledger.byReason) != 1 {
		t.Errorf("ledger reasons %v", ledger.byReason)
	}
}

func TestBurnRateFollowsLevel(t *testing.T) {
	c, _ := testData(t)
	rc := c.Recipes.Get("lungfish")
	raw := c.Items.Get("raw_lungfish")
	const actions = 1200
	for _, level := range []int{1, 11, rc.NoFailLevel() - 1, rc.NoFailLevel()} {
		h := newHarness(t)
		h.r.cfg.IdleTicks = 0
		grug, _ := h.joinWithItems(1, "Grug", item.Holder{})
		e := h.entity(1)
		h.nearFire(1, 0)
		for guard := 0; h.r.Stats.Made+h.r.Stats.MakeFailed < actions; guard++ {
			if guard > actions*int(rc.ActionTicks(h.hz))*2 {
				t.Fatalf("level %d: stuck after %d actions", level, h.r.Stats.Made+h.r.Stats.MakeFailed)
			}
			if e.making == nil {
				for i := range item.InventorySize { // cooked and burnt fish go, the raw ones stay
					if st := e.items.Inventory(i); !st.Empty() && st.Def != raw {
						_ = e.items.Remove(i, 1, item.ReasonTest, nil)
					}
				}
				for e.items.Fits(raw, 1) {
					_ = e.items.Add(raw, 1, item.ReasonTest, nil)
				}
				h.menuAt(1, grug, 0, "")
				h.make(1, "lungfish", math.MaxInt32)
			}
			h.setLevel(c, 1, "cooking", level) // hold the level: the XP would raise it
			h.r.Step()
			if m, ok := first[*proto.MakeMessage](grug.take()); ok && m.Note > proto.MakeNoteFailed {
				t.Fatalf("level %d: %+v", level, m)
			}
		}
		t.Logf("level %d: burnt %d of %d, tick %d", level, h.r.Stats.MakeFailed, h.r.Stats.Made+h.r.Stats.MakeFailed, h.r.Tick())
		p := float64(rc.FailBP(level)) / 10_000
		want := p * actions
		sd := math.Sqrt(actions * p * (1 - p))
		if got := float64(h.r.Stats.MakeFailed); math.Abs(got-want) > 4*sd+0.5 {
			t.Errorf("level %d: burnt %v of %d, want %.0f ± %.0f", level, got, actions, want, 4*sd)
		}
	}
}

func TestEverythingElseStopsCooking(t *testing.T) {
	c, _ := testData(t)
	cases := map[string]func(h *harness){
		"walking":    func(h *harness) { h.moveTo(1, h.ground(-6, 10)) },
		"eating":     func(h *harness) { h.itemAction(1, proto.ItemContainerInventory, 0, "lungfish", proto.ItemOptionEat) },
		"a node":     func(h *harness) { h.gatherFrom(1, h.node("fern_tree")) },
		"the fire":   func(h *harness) { h.useStation(1, 0, 0, "") },
		"other fire": func(h *harness) { h.useStation(1, 1, 0, "") },
		"the bank":   func(h *harness) { h.bankIntent(1, &proto.BankOpen{Bank: 0}) },
		"dropping":   func(h *harness) { h.itemAction(1, proto.ItemContainerInventory, 0, "lungfish", proto.ItemOptionDrop) },
		"equip spear": func(h *harness) {
			h.itemAction(1, proto.ItemContainerInventory, 1, "wooden_fishing_spear", proto.ItemOptionEquip)
		},
	}
	for name, do := range cases {
		t.Run(name, func(t *testing.T) {
			h := newNodesHarness(t)
			grug, _ := h.joinWithItems(1, "Grug", fill(t, c, 10, "lungfish", "wooden_fishing_spear", "raw_lungfish"))
			e := h.entity(1)
			h.nearFire(1, 0)
			h.menuAt(1, grug, 2, "raw_lungfish")
			h.make(1, "lungfish", 5)
			h.r.Step()
			if e.making == nil {
				t.Fatal("didn't start")
			}
			grug.take()
			do(h)
			h.r.Step()
			if e.making != nil {
				t.Fatal("still cooking")
			}
			if _, ok := first[*proto.MakeStopped](grug.take()); !ok {
				t.Fatal("no make_stopped")
			}
			// The menu closed with it: make now says they're not at a fire, unless they clicked one
			// they're in reach of.
			if name == "the fire" {
				return
			}
			h.make(1, "lungfish", 1)
			h.r.Step()
			if m, ok := first[*proto.MakeMessage](grug.take()); !ok || m.Note != proto.MakeNoteCantReach {
				t.Fatalf("make after %s: want cant_reach, got %+v", name, m)
			}
		})
	}
}

func TestNewcomersSeeSomeoneCooking(t *testing.T) {
	c, _ := testData(t)
	h := newHarness(t)
	grug, _ := h.joinWithItems(1, "Grug", fill(t, c, 5, "raw_lungfish"))
	h.nearFire(1, 0)
	h.menuAt(1, grug, 0, "raw_lungfish")
	h.make(1, "lungfish", 5)
	h.r.Step()
	ugg := h.join(2, "Ugg")
	msgs := ugg.take()
	if m, ok := first[*proto.MakeStarted](msgs); !ok || m.Entity != uint32(h.ids[1]) || m.Recipe != "lungfish" || m.Station != proto.StationKindCampFire {
		t.Fatalf("a newcomer didn't see Grug cooking: %+v", m)
	}
}

func TestBadMakeIntentsAreInvalid(t *testing.T) {
	c, _ := testData(t)
	cases := map[string]proto.Message{
		"no such fire":       &proto.StationUse{Station: proto.StationKindCampFire, Index: 200},
		"no such kind":       &proto.StationUse{Station: 9, Index: 0},
		"item not in slot":   &proto.StationUse{Station: proto.StationKindCampFire, Index: 0, Slot: 3, ItemID: "raw_lungfish"},
		"slot out of range":  &proto.StationUse{Station: proto.StationKindCampFire, Index: 0, Slot: 99, ItemID: "raw_lungfish"},
		"item can't be used": &proto.StationUse{Station: proto.StationKindCampFire, Index: 0, Slot: 1, ItemID: "lungfish"},
		"unknown recipe":     &proto.Make{Recipe: "roast_raptor", Count: 1},
		"none":               &proto.Make{Recipe: "lungfish", Count: 0},
		"eat raw fish":       &proto.ItemAction{Container: proto.ItemContainerInventory, Slot: 0, ItemID: "raw_lungfish", Option: proto.ItemOptionEat},
		"eat the spear":      &proto.ItemAction{Container: proto.ItemContainerInventory, Slot: 2, ItemID: "wooden_fishing_spear", Option: proto.ItemOptionEat},
		"eat what's worn":    &proto.ItemAction{Container: proto.ItemContainerEquipment, Slot: uint8(item.Legs), ItemID: "pelt_loincloth", Option: proto.ItemOptionEat},
	}
	for name, msg := range cases {
		t.Run(name, func(t *testing.T) {
			h := newHarness(t)
			h.r.cfg.InvalidLimit = Limit{PerMinute: 1, Burst: 1}
			h.joinWithItems(1, "Grug", kit(t, c, "raw_lungfish", "lungfish", "wooden_fishing_spear"))
			loin := c.Items.Get("pelt_loincloth")
			_ = h.entity(1).items.Add(loin, 1, item.ReasonTest, nil)
			_ = h.entity(1).items.Equip(3, item.FixedLevels(1))
			h.send(Input{Kind: InputIntent, Session: 1, Msg: msg})
			h.send(Input{Kind: InputIntent, Session: 1, Msg: msg})
			h.r.Step()
			if h.clients[1].gone != DisconnectMisbehaving {
				t.Fatal("two of them didn't count as invalid intents")
			}
		})
	}
}

// Eating uses the food up through the ledger, and a second eat inside the delay is ignored.
func TestEatingUsesTheFoodAndDelays(t *testing.T) {
	c, _ := testData(t)
	h := newHarness(t)
	ledger := &itemLedger{}
	h.r.cfg.Ledger = ledger
	grug, _ := h.joinWithItems(1, "Grug", kit(t, c, "lungfish", "coelacanth"))
	e := h.entity(1)
	lung, coel := c.Items.Get("lungfish"), c.Items.Get("coelacanth")
	h.itemAction(1, proto.ItemContainerInventory, 0, "lungfish", proto.ItemOptionEat)
	h.r.Step()
	ate := h.r.Tick()
	msgs := grug.take()
	if m, ok := first[*proto.Ate](msgs); !ok || m.ItemID != "lungfish" {
		t.Fatalf("want ate lungfish, got %+v", m)
	}
	if e.items.Count(lung) != 0 || ledger.byItem[lung] != -1 || ledger.byReason[item.ReasonEat] != 1 {
		t.Fatalf("%d left, ledger %v", e.items.Count(lung), ledger.byReason)
	}
	if inv, ok := first[*proto.InventoryChanged](msgs); !ok || inv.Slots[0] != (proto.InventorySlot{Slot: 0}) {
		t.Fatal("the eaten slot wasn't sent empty")
	}
	delay := h.r.cfg.EatTicks
	if want := uint32(c.Progression.Eating.DelayMs * h.hz / 1000); delay != want || delay == 0 {
		t.Fatalf("eat delay %d ticks, want %d", delay, want)
	}
	if e.eatUntil != ate+delay {
		t.Fatalf("can eat again at %d, want %d", e.eatUntil, ate+delay)
	}
	// Too soon: ignored, not invalid, nothing eaten.
	for h.r.Tick() < ate+delay-1 {
		h.itemAction(1, proto.ItemContainerInventory, 1, "coelacanth", proto.ItemOptionEat)
		h.r.Step()
		if _, ok := first[*proto.Ate](grug.take()); ok || e.items.Count(coel) != 1 {
			t.Fatalf("ate again at tick %d, %d after eating", h.r.Tick(), h.r.Tick()-ate)
		}
	}
	if h.r.Stats.EatTooSoon == 0 || h.r.Stats.ItemInvalid != 0 {
		t.Fatalf("too soon %d, invalid %d", h.r.Stats.EatTooSoon, h.r.Stats.ItemInvalid)
	}
	h.itemAction(1, proto.ItemContainerInventory, 1, "coelacanth", proto.ItemOptionEat)
	h.r.Step()
	if m, ok := first[*proto.Ate](grug.take()); !ok || m.ItemID != "coelacanth" || e.items.Count(coel) != 0 {
		t.Fatalf("couldn't eat once the delay was over (tick %d)", h.r.Tick()-ate)
	}
}

func TestEatingAtFullHPIsAllowedAndHealsNothing(t *testing.T) {
	c, _ := testData(t)
	h := newHarness(t) // a new player is at full HP
	grug, _ := h.joinWithItems(1, "Grug", kit(t, c, "lungfish"))
	h.itemAction(1, proto.ItemContainerInventory, 0, "lungfish", proto.ItemOptionEat)
	h.r.Step()
	if m, ok := first[*proto.Ate](grug.take()); !ok || m.Healed != 0 || h.entity(1).items.Count(c.Items.Get("lungfish")) != 0 {
		t.Fatalf("eating at full HP: %+v", m)
	}
}

func TestCatchCookAndEat(t *testing.T) {
	// The M3 loop end to end with the starting kit: fish at the shallows, walk to the river fire,
	// cook everything, eat what didn't burn.
	c, _ := testData(t)
	h := newNodesHarness(t)
	h.r.cfg.IdleTicks = 0
	grug, _ := h.joinWithItems(1, "Grug", c.Items.Start())
	e := h.entity(1)
	spot := h.node("muddy_shallows")
	spot.node.left = 1 << 20
	raw, cooked := c.Items.Get("raw_lungfish"), c.Items.Get("lungfish")
	h.gatherFrom(1, spot)
	h.stepUntil(300*h.hz, "three fish", func() bool { return e.items.Count(raw) == 3 })
	h.moveTo(1, e.pos) // stop fishing
	slot := -1
	for i := range item.InventorySize {
		if e.items.Inventory(i).Def == raw {
			slot = i
			break
		}
	}
	h.r.Step()
	h.send(Input{Kind: InputIntent, Session: 1, Msg: &proto.StationUse{Station: proto.StationKindCampFire, Index: 1, Slot: uint8(slot), ItemID: raw.ID}})
	h.stepUntil(30*h.hz, "the menu at the river fire", func() bool {
		m, ok := first[*proto.MakeMenu](grug.take())
		return ok && m.Index == 1 && slices.Equal(m.Recipes, []string{"lungfish"})
	})
	h.make(1, "lungfish", math.MaxInt32)
	h.stepUntil(30*h.hz, "cooking all three", func() bool { return e.items.Count(raw) == 0 && e.making == nil })
	n := e.items.Count(cooked)
	for i := range item.InventorySize {
		if e.items.Inventory(i).Def == cooked {
			h.steps(int(h.r.cfg.EatTicks))
			h.itemAction(1, proto.ItemContainerInventory, uint8(i), cooked.ID, proto.ItemOptionEat)
			h.r.Step()
		}
	}
	if h.r.Stats.Eaten != uint64(n) || e.items.Count(cooked) != 0 {
		t.Fatalf("ate %d of %d cooked fish", h.r.Stats.Eaten, n)
	}
}

// With combat's HP: food heals up to its heal (never past the maximum), everyone sees the new HP,
// eating keeps the player's target, and their next swing waits for the eat delay.
func TestEatingHealsAndDelaysTheNextSwing(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	grug := h.joinFighter(1, c, nil)
	e := h.entity(1)
	lung := c.Items.Get("lungfish")
	for range 3 {
		if err := e.items.Add(lung, 1, item.ReasonTest, nil); err != nil {
			t.Fatal(err)
		}
	}
	slot := func() uint8 {
		for i := range item.InventorySize {
			if e.items.Inventory(i).Def == lung {
				return uint8(i)
			}
		}
		t.Fatal("no lungfish left")
		return 0
	}
	if e.maxHP != 100 || e.hp != 100 {
		t.Fatalf("HP %d/%d, want a new character's 100/100", e.hp, e.maxHP)
	}
	raptor := h.raptors()[0]
	h.attack(1, raptor.id)
	h.r.Step()
	h.r.damage(e, nil, 50)
	grug.take()
	h.itemAction(1, proto.ItemContainerInventory, slot(), "lungfish", proto.ItemOptionEat)
	h.r.Step()
	ate := h.r.Tick()
	msgs := grug.take()
	if m, ok := first[*proto.Ate](msgs); !ok || int(m.Healed) != lung.Food.Heal || e.hp != int32(50+lung.Food.Heal) {
		t.Fatalf("ate %+v, HP %d: want %d healed", m, e.hp, lung.Food.Heal)
	}
	if hps := all[*proto.OwnHP](msgs); len(hps) == 0 || int32(hps[len(hps)-1].HP) != e.hp {
		t.Fatalf("own_hp %+v, HP %d", hps, e.hp)
	}
	if _, ok := first[*proto.HPChanged](msgs); !ok {
		t.Fatal("no hp_changed for those in view")
	}
	if e.target != raptor.id {
		t.Fatal("eating dropped the target")
	}
	if e.nextSwing < ate+h.r.cfg.EatTicks {
		t.Fatalf("next swing at %d, before the eat delay ends at %d", e.nextSwing, ate+h.r.cfg.EatTicks)
	}
	// Nearly full: it heals only what's missing. Then full: allowed, heals nothing.
	h.steps(int(h.r.cfg.EatTicks))
	missing := e.maxHP - e.hp
	h.itemAction(1, proto.ItemContainerInventory, slot(), "lungfish", proto.ItemOptionEat)
	h.r.Step()
	if m, ok := first[*proto.Ate](grug.take()); !ok || int32(m.Healed) != missing || e.hp != e.maxHP {
		t.Fatalf("nearly full: %+v, HP %d/%d", m, e.hp, e.maxHP)
	}
	h.steps(int(h.r.cfg.EatTicks))
	h.itemAction(1, proto.ItemContainerInventory, slot(), "lungfish", proto.ItemOptionEat)
	h.r.Step()
	if m, ok := first[*proto.Ate](grug.take()); !ok || m.Healed != 0 || e.items.Count(lung) != 0 {
		t.Fatalf("at full HP: %+v, %d lungfish left", m, e.items.Count(lung))
	}
}

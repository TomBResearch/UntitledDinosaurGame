package region

import (
	"math"
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/content"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/navmesh"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// Gathering through the region, on the real greybox nodes and data/nodes/: walking up, attempts on
// time, success rates, nodes running out and coming back, and everything that stops it. Every
// number is worked out from the data, not written in.

// kit is a holder carrying these items from data/items.json, one each, in order.
func kit(t *testing.T, c *content.Content, ids ...string) item.Holder {
	t.Helper()
	var h item.Holder
	for _, id := range ids {
		d := c.Items.Get(id)
		if d == nil {
			t.Fatalf("no item %q", id)
		}
		if err := h.Add(d, 1, item.ReasonTest, nil); err != nil {
			t.Fatal(err)
		}
	}
	return h
}

// node is the first node of this type in the region (in the scene's order).
func (h *harness) node(typeID string) *entity {
	h.t.Helper()
	for _, id := range h.r.nodes {
		if n := h.r.get(id); n.typeID == typeID {
			return n
		}
	}
	h.t.Fatalf("no %s in the region", typeID)
	return nil
}

// setLevel gives player s exactly the XP for level in skill.
func (h *harness) setLevel(c *content.Content, s SessionID, skill string, level int) {
	h.entity(s).skills.Load(map[string]int64{skill: c.XP.XPForLevel(level)})
}

// placeBy puts player s beside node n (stand distance away, on the navmesh), standing.
func (h *harness) placeBy(s SessionID, n *entity) {
	h.t.Helper()
	loc, ok := h.mesh.ClosestPoint(navmesh.Vec3{X: n.pos.X + h.r.cfg.StandM, Y: n.pos.Y, Z: n.pos.Z}, 3)
	if !ok {
		h.t.Fatal("no ground beside the node")
	}
	e := h.entity(s)
	e.pos = dequantise(quantise(loc.Pos))
	h.r.updateInterest()
}

func (h *harness) gatherFrom(s SessionID, n *entity) {
	h.send(Input{Kind: InputIntent, Session: s, Msg: &proto.Gather{Entity: uint32(n.id)}})
}

func TestNodesAreEntitiesEveryoneNearbySees(t *testing.T) {
	c, _ := testData(t)
	h := newNodesHarness(t)
	_, msgs := h.joinWithItems(1, "Grug", item.Holder{})
	nodes := 0
	for _, m := range all[*proto.EntityEnter](msgs) {
		if m.Kind != proto.EntityKindResourceNode {
			continue
		}
		nodes++
		n := h.r.get(EntityID(m.Entity))
		if n == nil || n.typeID != m.TypeID || c.Nodes.Get(m.TypeID) == nil || m.Position != quantise(n.pos) {
			t.Errorf("node entity_enter %+v doesn't match the region's node", m)
		}
	}
	if nodes == 0 || nodes > len(h.r.nodes) {
		t.Fatalf("saw %d of the region's %d nodes", nodes, len(h.r.nodes))
	}
	if _, ok := first[*proto.NodeState](msgs); ok {
		t.Error("an available node came with node_state")
	}
}

func TestGatheringWalksUpThenAttemptsOnTime(t *testing.T) {
	c, _ := testData(t)
	h := newNodesHarness(t)
	ledger := &countLedger{}
	h.r.cfg.Ledger = ledger
	grug, _ := h.joinWithItems(1, "Grug", kit(t, c, "stone_axe"))
	tree := h.node("fern_tree")
	def := tree.node.def
	tree.node.left = 1 << 20 // it mustn't run out here
	h.gatherFrom(1, tree)
	h.r.Step()
	if _, ok := first[*proto.PathStarted](grug.take()); !ok {
		t.Fatal("clicking a tree from the spawn didn't walk to it")
	}
	var started uint32
	h.stepUntil(20*h.hz, "gather_started", func() bool {
		if _, ok := first[*proto.GatherStarted](grug.take()); ok {
			started = h.r.Tick()
			return true
		}
		return false
	})
	e := h.entity(1)
	if !h.r.inReach(e, tree.pos) || e.moving {
		t.Fatalf("started gathering at %v, not standing in reach of %v", e.pos, tree.pos)
	}
	ticks := def.AttemptTicks(c.Items.Get("stone_axe").Tool.SpeedPct, h.hz)
	// The attempts land exactly every AttemptTicks from the start.
	for i := uint32(1); i <= 5; i++ {
		before := h.r.Stats.GatherAttempts
		h.steps(int(started + i*ticks - h.r.Tick() - 1))
		if h.r.Stats.GatherAttempts != before {
			t.Fatalf("attempt %d came early, at tick %d", i, h.r.Tick())
		}
		h.r.Step()
		if h.r.Stats.GatherAttempts != before+1 {
			t.Fatalf("attempt %d didn't come at tick %d", i, started+i*ticks)
		}
	}
	// Each success gave one log and the node's XP, through the item module and grantXP.
	logs := c.Items.Get("logs")
	got := e.items.Count(logs)
	if got != int64(h.r.Stats.GatherSuccesses) || ledger.created[logs.ID] != got || ledger.reasons[item.ReasonGather] != got {
		t.Fatalf("%d logs for %d successes (ledger %v)", got, h.r.Stats.GatherSuccesses, ledger)
	}
	if xp := e.skills.XP(def.Skill); xp != got*def.XP {
		t.Fatalf("%d XP for %d logs at %d each", xp, got, def.XP)
	}
}

func TestABetterToolIsFasterAndNeedsItsLevel(t *testing.T) {
	c, _ := testData(t)
	axe := c.Items.Get("obsidian_axe")
	stone := c.Items.Get("stone_axe")
	tree := c.Nodes.Get("fern_tree")
	slow, fast := tree.AttemptTicks(stone.Tool.SpeedPct, 20), tree.AttemptTicks(axe.Tool.SpeedPct, 20)
	if fast >= slow || axe.Tool.Tier <= stone.Tool.Tier || axe.Tool.Level <= stone.Tool.Level {
		t.Fatalf("the obsidian axe should be a better tier, faster (%d vs %d ticks) and need a higher level", fast, slow)
	}
	for _, tc := range []struct {
		level int
		want  uint32
	}{{axe.Tool.Level - 1, slow}, {axe.Tool.Level, fast}} {
		h := newNodesHarness(t)
		h.joinWithItems(1, "Grug", kit(t, c, "stone_axe", "obsidian_axe"))
		h.setLevel(c, 1, "lumberjacking", tc.level)
		n := h.node("fern_tree")
		n.node.left = 1 << 20
		h.placeBy(1, n)
		h.gatherFrom(1, n)
		h.r.Step()
		start := h.r.Tick()
		h.stepUntil(int(slow)+1, "an attempt", func() bool { return h.r.Stats.GatherAttempts == 1 })
		if got := h.r.Tick() - start; got != tc.want {
			t.Errorf("level %d: the first attempt took %d ticks, want %d", tc.level, got, tc.want)
		}
	}
}

// gather_started names the tool the server gathers with (the one whose speed the attempts use), so
// everyone who sees the player sees it in their hand: the best they can use, from the inventory or
// the main hand.
func TestGatherStartedNamesTheToolUsed(t *testing.T) {
	c, _ := testData(t)
	axe := c.Items.Get("obsidian_axe")
	tree := c.Nodes.Get("fern_tree")
	for _, tc := range []struct {
		level int
		want  string
	}{{axe.Tool.Level - 1, "stone_axe"}, {axe.Tool.Level, "obsidian_axe"}} {
		h := newNodesHarness(t)
		grug, _ := h.joinWithItems(1, "Grug", kit(t, c, "stone_axe", "obsidian_axe"))
		ugg, _ := h.joinWithItems(2, "Ugg", item.Holder{})
		h.setLevel(c, 1, "lumberjacking", tc.level)
		n := h.node("fern_tree")
		n.node.left = 1 << 20
		h.placeBy(1, n)
		h.gatherFrom(1, n)
		h.r.Step()
		start := h.r.Tick()
		for who, s := range map[string]*fakeClient{"Grug": grug, "Ugg": ugg} {
			m, ok := first[*proto.GatherStarted](s.take())
			if !ok || m.Entity != uint32(h.ids[1]) || m.ToolID != tc.want {
				t.Fatalf("level %d: %s saw gather_started %+v, want the tool %s", tc.level, who, m, tc.want)
			}
		}
		// It is the tool the attempts are timed by.
		used := c.Items.Get(tc.want)
		h.stepUntil(100, "an attempt", func() bool { return h.r.Stats.GatherAttempts == 1 })
		if got := h.r.Tick() - start; got != tree.AttemptTicks(used.Tool.SpeedPct, h.hz) {
			t.Errorf("level %d: the first attempt took %d ticks, not the %s's", tc.level, got, tc.want)
		}
		// Someone coming into view sees it too.
		_, joined := h.joinWithItems(3, "Zog", item.Holder{})
		if m, ok := first[*proto.GatherStarted](joined); !ok || m.ToolID != tc.want {
			t.Errorf("level %d: a newcomer saw %+v", tc.level, m)
		}
	}
}

// When the tool they gather with changes while they gather (here: they reach the level for a better
// one they carry), everyone is told again.
func TestANewToolIsShown(t *testing.T) {
	c, _ := testData(t)
	axe := c.Items.Get("obsidian_axe")
	h := newNodesHarness(t)
	grug, _ := h.joinWithItems(1, "Grug", kit(t, c, "stone_axe", "obsidian_axe"))
	h.setLevel(c, 1, "lumberjacking", axe.Tool.Level-1)
	n := h.node("fern_tree")
	n.node.left = 1 << 20
	h.placeBy(1, n)
	h.gatherFrom(1, n)
	h.r.Step()
	if m, ok := first[*proto.GatherStarted](grug.take()); !ok || m.ToolID != "stone_axe" {
		t.Fatalf("started with %+v", m)
	}
	h.setLevel(c, 1, "lumberjacking", axe.Tool.Level)
	h.stepUntil(100, "an attempt", func() bool { return h.r.Stats.GatherAttempts == 1 })
	if m, ok := first[*proto.GatherStarted](grug.take()); !ok || m.ToolID != "obsidian_axe" {
		t.Fatalf("the obsidian axe in use wasn't shown: %+v", m)
	}
	if !h.entity(1).gathering {
		t.Fatal("stopped gathering")
	}
}

// The success rate at a level matches the data's chance, to within 4 standard deviations.
func TestSuccessRateFollowsLevel(t *testing.T) {
	c, _ := testData(t)
	def := c.Nodes.Get("fern_tree")
	const attempts = 1500
	for _, level := range []int{1, 15} {
		h := newNodesHarness(t)
		h.r.cfg.IdleTicks = 0 // this is a long sit by one tree
		h.joinWithItems(1, "Grug", kit(t, c, "stone_axe"))
		h.setLevel(c, 1, "lumberjacking", level)
		n := h.node("fern_tree")
		n.node.left = 1 << 30
		h.placeBy(1, n)
		h.gatherFrom(1, n)
		e := h.entity(1)
		for h.r.Stats.GatherAttempts < attempts {
			h.setLevel(c, 1, "lumberjacking", level) // hold the level: the XP would raise it
			h.r.Step()
			for i := 1; i < item.InventorySize; i++ { // keep the axe in slot 0, bin the logs
				if !e.items.Inventory(i).Empty() {
					_ = e.items.Remove(i, 1, item.ReasonTest, nil)
				}
			}
			if !e.gathering && e.gatherNode == 0 {
				t.Fatal("gathering stopped")
			}
		}
		p := float64(def.ChanceBP(level)) / 10_000
		want := p * attempts
		sd := math.Sqrt(attempts * p * (1 - p))
		if got := float64(h.r.Stats.GatherSuccesses); math.Abs(got-want) > 4*sd {
			t.Errorf("level %d: %v successes in %d attempts, want %.0f ± %.0f", level, got, attempts, want, 4*sd)
		}
	}
}

func TestNodesRunOutAndComeBack(t *testing.T) {
	c, _ := testData(t)
	h := newNodesHarness(t)
	h.r.cfg.IdleTicks = 0
	grug, _ := h.joinWithItems(1, "Grug", kit(t, c, "stone_axe"))
	ugg, _ := h.joinWithItems(2, "Ugg", item.Holder{})
	h.setLevel(c, 1, "lumberjacking", 50) // succeed most of the time
	tree := h.node("fern_tree")
	def := tree.node.def
	h.placeBy(1, tree)
	h.gatherFrom(1, tree)
	h.r.Step()
	grug.take()
	ugg.take()
	h.stepUntil(int(def.AttemptTicks(100, h.hz))*def.YieldMax*20, "the tree running out", func() bool { return tree.node.left == 0 })
	ranOut := h.r.Tick()
	got := h.entity(1).items.Count(c.Items.Get("logs"))
	if got < int64(def.YieldMin) || got > int64(def.YieldMax) {
		t.Fatalf("the tree gave %d logs, want %d..%d", got, def.YieldMin, def.YieldMax)
	}
	gm := grug.take()
	if m, ok := first[*proto.GatherMessage](gm); !ok || m.Note != proto.GatherNoteDepleted || m.NodeID != def.ID {
		t.Fatalf("the gatherer wasn't told the tree ran out: %v", gm)
	}
	stopped, _ := first[*proto.GatherStopped](gm)
	if stopped == nil || stopped.Entity != uint32(h.ids[1]) || h.entity(1).gatherNode != 0 {
		t.Fatal("the gatherer didn't stop")
	}
	// Everyone nearby sees it run out and Grug stop.
	um := ugg.take()
	if s, ok := first[*proto.NodeState](um); !ok || !s.Depleted || s.Entity != uint32(tree.id) {
		t.Fatalf("a bystander wasn't told the tree ran out: %v", um)
	}
	if _, ok := first[*proto.GatherStopped](um); !ok {
		t.Fatal("a bystander didn't see Grug stop")
	}
	// Someone arriving now is told it's used up, straight after its entity_enter.
	zog, joined := h.joinWithItems(3, "Zog", item.Holder{})
	for i, m := range joined {
		if e, ok := m.(*proto.EntityEnter); ok && e.Entity == uint32(tree.id) {
			if s, ok := joined[i+1].(*proto.NodeState); !ok || !s.Depleted {
				t.Fatalf("a used-up node's entity_enter wasn't followed by node_state: %v", joined[i+1])
			}
		}
	}
	// Clicking it now says so, without starting.
	h.gatherFrom(1, tree)
	h.r.Step()
	if m, ok := first[*proto.GatherMessage](grug.take()); !ok || m.Note != proto.GatherNoteDepleted {
		t.Fatalf("gathering a used-up tree: %v", m)
	}
	// It comes back exactly RespawnTicks after it ran out, for everyone.
	back := tree.node.back
	if want := def.RespawnTicks(h.hz); back-ranOut != want {
		t.Fatalf("the tree comes back %d ticks after it ran out, want %d", back-ranOut, want)
	}
	h.steps(int(back - h.r.Tick() - 1))
	if _, ok := first[*proto.NodeState](zog.take()); ok || tree.node.left != 0 {
		t.Fatal("the tree came back early")
	}
	h.r.Step()
	for _, cl := range []*fakeClient{grug, ugg, zog} {
		if s, ok := first[*proto.NodeState](cl.take()); !ok || s.Depleted || s.Entity != uint32(tree.id) {
			t.Fatal("not everyone saw the tree come back")
		}
	}
	if tree.node.left < def.YieldMin || tree.node.left > def.YieldMax {
		t.Fatalf("it came back with %d logs", tree.node.left)
	}
}

func TestAFullInventoryStopsGathering(t *testing.T) {
	c, _ := testData(t)
	h := newNodesHarness(t)
	stones := make([]string, item.InventorySize-2)
	for i := range stones {
		stones[i] = "stone"
	}
	grug, _ := h.joinWithItems(1, "Grug", kit(t, c, append([]string{"stone_axe"}, stones...)...))
	h.setLevel(c, 1, "lumberjacking", 50)
	tree := h.node("fern_tree")
	tree.node.left = 1 << 20
	h.placeBy(1, tree)
	h.gatherFrom(1, tree)
	h.stepUntil(2000, "the inventory filling", func() bool { return h.r.Stats.GatherSuccesses == 1 })
	msgs := grug.take()
	if m, ok := first[*proto.GatherMessage](msgs); !ok || m.Note != proto.GatherNoteInventoryFull {
		t.Fatalf("no inventory full message: %v", msgs)
	}
	if _, ok := first[*proto.GatherStopped](msgs); !ok || h.entity(1).gatherNode != 0 {
		t.Fatal("still gathering with a full inventory")
	}
	// Clicking again with a full inventory doesn't start.
	h.gatherFrom(1, tree)
	h.r.Step()
	msgs = grug.take()
	if m, ok := first[*proto.GatherMessage](msgs); !ok || m.Note != proto.GatherNoteInventoryFull {
		t.Fatalf("no inventory full message: %v", msgs)
	}
	if _, ok := first[*proto.GatherStarted](msgs); ok {
		t.Fatal("started with a full inventory")
	}
}

func TestGatheringIsRefusedWithReasons(t *testing.T) {
	c, _ := testData(t)
	cases := []struct {
		name  string
		node  string
		items []string
		level int
		tier  int // the node's minimum tool tier, if raised for the test
		want  proto.GatherMessage
	}{
		{"level too low", "hardwood_tree", []string{"stone_axe"}, 9, 0,
			proto.GatherMessage{Note: proto.GatherNoteLevelTooLow, NodeID: "hardwood_tree", Skill: "lumberjacking", Level: 10}},
		{"no tool", "fern_tree", nil, 1, 0, proto.GatherMessage{Note: proto.GatherNoteNoTool, NodeID: "fern_tree"}},
		{"the wrong tool", "rock", []string{"stone_axe", "stone_shovel"}, 1, 0, proto.GatherMessage{Note: proto.GatherNoteNoTool, NodeID: "rock"}},
		{"tool level too high", "fern_tree", []string{"obsidian_axe"}, 49, 0,
			proto.GatherMessage{Note: proto.GatherNoteToolLevel, NodeID: "fern_tree", Skill: "lumberjacking", Level: 50, ItemID: "obsidian_axe"}},
		{"tool too weak", "fern_tree", []string{"stone_axe"}, 1, 3,
			proto.GatherMessage{Note: proto.GatherNoteToolTier, NodeID: "fern_tree", ItemID: "stone_axe"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h := newNodesHarness(t)
			grug, _ := h.joinWithItems(1, "Grug", kit(t, c, tc.items...))
			h.setLevel(c, 1, c.Nodes.Get(tc.node).SkillID, tc.level)
			n := h.node(tc.node)
			if tc.tier > 0 {
				strict := *n.node.def
				strict.MinToolTier = tc.tier
				n.node.def = &strict
			}
			h.placeBy(1, n)
			h.gatherFrom(1, n)
			h.r.Step()
			msgs := grug.take()
			if m, ok := first[*proto.GatherMessage](msgs); !ok || *m != tc.want {
				t.Fatalf("got %v, want %+v", msgs, tc.want)
			}
			if _, ok := first[*proto.GatherStarted](msgs); ok || h.entity(1).gatherNode != 0 {
				t.Fatal("it started anyway")
			}
		})
	}
}

func TestANodeOutOfReachCantBeGathered(t *testing.T) {
	c, _ := testData(t)
	h := newNodesHarness(t)
	grug, _ := h.joinWithItems(1, "Grug", kit(t, c, "stone_axe"))
	tree := h.node("fern_tree")
	tree.pos.Y += 3 * h.r.cfg.Reach // up in the air: the path ends below it
	h.gatherFrom(1, tree)
	h.stepUntil(30*h.hz, "a message", func() bool { return len(grug.frames) > grug.seen && h.entity(1).gatherNode == 0 })
	msgs := grug.take()
	if m, ok := first[*proto.GatherMessage](msgs); !ok || m.Note != proto.GatherNoteCantReach {
		t.Fatalf("want can't reach, got %v", msgs)
	}
}

func TestMovingOrUsingAnItemStopsGathering(t *testing.T) {
	c, _ := testData(t)
	stop := map[string]func(h *harness){
		"move": func(h *harness) { h.moveTo(1, h.ground(-6, 14)) },
		"equip": func(h *harness) {
			h.itemAction(1, proto.ItemContainerInventory, 0, "stone_axe", proto.ItemOptionEquip)
		},
		"another node": func(h *harness) { h.gatherFrom(1, h.node("rock")) },
	}
	for name, do := range stop {
		t.Run(name, func(t *testing.T) {
			h := newNodesHarness(t)
			grug, _ := h.joinWithItems(1, "Grug", kit(t, c, "stone_axe", "stone_pick"))
			tree := h.node("fern_tree")
			tree.node.left = 1 << 20
			h.placeBy(1, tree)
			h.gatherFrom(1, tree)
			h.r.Step()
			if _, ok := first[*proto.GatherStarted](grug.take()); !ok {
				t.Fatal("didn't start")
			}
			h.steps(5)
			do(h)
			h.r.Step()
			msgs := grug.take()
			if s, ok := first[*proto.GatherStopped](msgs); !ok || s.Entity != uint32(h.ids[1]) {
				t.Fatalf("didn't stop: %v", msgs)
			}
			if _, ok := first[*proto.GatherMessage](msgs); ok {
				t.Error("stopping on purpose came with a message")
			}
			if e := h.entity(1); e.gatherNode == tree.id {
				t.Fatal("still gathering the tree")
			}
		})
	}
	// Rearranging the inventory doesn't stop it.
	h := newNodesHarness(t)
	grug, _ := h.joinWithItems(1, "Grug", kit(t, c, "stone_axe"))
	tree := h.node("fern_tree")
	tree.node.left = 1 << 20
	h.placeBy(1, tree)
	h.gatherFrom(1, tree)
	h.steps(2)
	h.send(Input{Kind: InputIntent, Session: 1, Msg: &proto.ItemMove{From: 0, To: 7}})
	h.r.Step()
	if _, ok := first[*proto.GatherStopped](grug.take()); ok || !h.entity(1).gathering {
		t.Fatal("moving an inventory slot stopped gathering")
	}
}

func TestBadGatherIntentsAreInvalid(t *testing.T) {
	c, _ := testData(t)
	h := newNodesHarness(t)
	h.joinWithItems(1, "Grug", kit(t, c, "stone_axe"))
	h.joinWithItems(2, "Ugg", item.Holder{})
	for _, target := range []uint32{0, 999_999, uint32(h.ids[2]), uint32(h.ids[1])} {
		h.send(Input{Kind: InputIntent, Session: 1, Msg: &proto.Gather{Entity: target}})
	}
	h.r.Step()
	if h.r.Stats.GatherInvalid != 4 || h.entity(1).gatherNode != 0 {
		t.Fatalf("%d of 4 bad gathers counted invalid", h.r.Stats.GatherInvalid)
	}
	// A node further than a click can reach.
	far := h.node("fern_tree")
	h.entity(1).pos = h.ground(58, -52)
	far.pos.X -= h.r.cfg.MaxClickDistance
	h.gatherFrom(1, far)
	h.r.Step()
	if h.r.Stats.GatherInvalid != 5 {
		t.Fatal("a node out of click range was accepted")
	}
}

// Chopping from level 1 levels up through grantXP: level_up comes with the success that crossed it.
func TestGatheringLevelsUp(t *testing.T) {
	c, _ := testData(t)
	h := newNodesHarness(t)
	grug, _ := h.joinWithItems(1, "Grug", kit(t, c, "stone_axe"))
	tree := h.node("fern_tree")
	tree.node.left = 1 << 20
	h.placeBy(1, tree)
	h.gatherFrom(1, tree)
	skill := tree.node.def.Skill
	var up *proto.LevelUp
	h.stepUntil(20_000, "a level-up", func() bool {
		up, _ = first[*proto.LevelUp](grug.take())
		return up != nil
	})
	successes := int64(h.r.Stats.GatherSuccesses)
	need := (c.XP.XPForLevel(2) + tree.node.def.XP - 1) / tree.node.def.XP
	if up.Skill != uint8(skill) || up.Level != 2 || successes != need {
		t.Fatalf("level_up %+v after %d logs, want level 2 after %d", up, successes, need)
	}
}

// A player who comes into view while someone is gathering sees them at it.
func TestNewcomersSeeSomeoneGathering(t *testing.T) {
	c, _ := testData(t)
	h := newNodesHarness(t)
	h.joinWithItems(1, "Grug", kit(t, c, "stone_axe"))
	tree := h.node("fern_tree")
	tree.node.left = 1 << 20
	h.placeBy(1, tree)
	h.gatherFrom(1, tree)
	h.steps(2)
	_, joined := h.joinWithItems(2, "Ugg", item.Holder{})
	for i, m := range joined {
		if e, ok := m.(*proto.EntityEnter); ok && e.Entity == uint32(h.ids[1]) {
			if g, ok := joined[i+1].(*proto.GatherStarted); !ok || g.Node != uint32(tree.id) {
				t.Fatalf("Grug's entity_enter wasn't followed by gather_started: %v", joined[i+1])
			}
			return
		}
	}
	t.Fatal("Ugg didn't see Grug")
}

// countLedger counts items created and destroyed, by item and by reason.
type countLedger struct {
	created map[string]int64
	reasons map[item.Reason]int64
}

func (l *countLedger) Record(r item.Reason, d *item.Def, delta int64) {
	if l.created == nil {
		l.created, l.reasons = map[string]int64{}, map[item.Reason]int64{}
	}
	l.created[d.ID] += delta
	l.reasons[r] += delta
}

// A new character can train every gathering skill with what they start with: the starting kit has a
// tool for each, and each skill has a level 1 node.
func TestTheStartingKitGathersEverything(t *testing.T) {
	c, _ := testData(t)
	for _, skill := range []string{"lumberjacking", "excavating", "digging"} {
		t.Run(skill, func(t *testing.T) {
			h := newNodesHarness(t)
			h.joinWithItems(1, "Grug", c.Items.Start())
			var n *entity
			for _, id := range h.r.nodes {
				if e := h.r.get(id); e.node.def.SkillID == skill && e.node.def.Level == 1 {
					n = e
					break
				}
			}
			if n == nil {
				t.Fatalf("no level 1 %s node in the region", skill)
			}
			h.placeBy(1, n)
			h.gatherFrom(1, n)
			h.stepUntil(100*h.hz, "a success", func() bool { return h.r.Stats.GatherSuccesses > 0 })
		})
	}
}

// Gathering and the bank together (M2's acceptance): chop until the inventory is full, walk to the
// bank and deposit everything, then chop again. An axe in the hand stays out of the bank; one in the
// inventory goes in with the logs, and then there's nothing to chop with.
func TestChopUntilFullBankItAllAndChopAgain(t *testing.T) {
	c, _ := testData(t)
	for _, wield := range []bool{true, false} {
		h := newNodesHarness(t)
		h.r.cfg.IdleTicks = 0
		if len(h.r.banks) == 0 {
			t.Fatal("the greybox has no bank")
		}
		items := c.Items.Start() // the tools, the bone club, the slingshot and its shot, the staff and its charm stones
		for range item.InventorySize - 10 {
			if err := items.Add(c.Items.Get("stone"), 1, item.ReasonTest, nil); err != nil {
				t.Fatal(err)
			}
		}
		grug := h.joinBanker(1, "char-1", items, &item.Bank{})
		h.setLevel(c, 1, "lumberjacking", 50)
		e := h.entity(1)
		if wield {
			h.itemAction(1, proto.ItemContainerInventory, 0, "stone_axe", proto.ItemOptionEquip)
			h.r.Step()
		}
		// The fern tree nearest the bank.
		var tree *entity
		for _, id := range h.r.nodes {
			if n := h.r.get(id); n.typeID == "fern_tree" && (tree == nil || n.pos.Dist(h.r.banks[0]) < tree.pos.Dist(h.r.banks[0])) {
				tree = n
			}
		}
		tree.node.left = 1 << 20
		logs := c.Items.Get("logs")
		chop := func(want int64) {
			t.Helper()
			h.gatherFrom(1, tree)
			h.stepUntil(60*h.hz, "the inventory filling", func() bool { return e.items.Count(logs) == want })
			h.r.Step()
			if m, ok := first[*proto.GatherMessage](grug.take()); !ok || m.Note != proto.GatherNoteInventoryFull {
				t.Fatalf("wield %v: no inventory full message", wield)
			}
		}
		free := int64(1)
		if wield {
			free = 2 // equipping freed the axe's slot
		}
		chop(free)

		// Walk to the bank, which stops nothing (gathering already stopped) and opens it.
		h.openBank(1)
		h.bankIntent(1, &proto.BankDepositAll{Container: proto.ItemContainerInventory})
		h.r.Step()
		for i := range item.InventorySize {
			if !e.items.Inventory(i).Empty() {
				t.Fatalf("wield %v: slot %d still holds %v after depositing everything", wield, i, e.items.Inventory(i).Def.ID)
			}
		}
		if got := e.bank.Count(logs); got != free {
			t.Fatalf("wield %v: %d logs in the bank, want %d", wield, got, free)
		}
		grug.take()

		h.gatherFrom(1, tree)
		if !wield {
			h.stepUntil(60*h.hz, "a message", func() bool { return e.goal.kind == goalNone && !e.gathering })
			if m, ok := first[*proto.GatherMessage](grug.take()); !ok || m.Note != proto.GatherNoteNoTool {
				t.Fatalf("with the axe banked: want no_tool, got %v", m)
			}
			continue
		}
		h.stepUntil(60*h.hz, "chopping again", func() bool { return e.items.Count(logs) > 0 })
		if e.items.Equipped(item.MainHand).Def != c.Items.Get("stone_axe") {
			t.Fatal("the wielded axe moved")
		}
	}
}

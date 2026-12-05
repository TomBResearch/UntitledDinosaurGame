package region

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/content"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/navmesh"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/persist"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/quest"
)

// Quests through Region.Step, with the test quests in server/internal/quest/testdata (docs/design/quests.md):
//   - test_den, shaped like Grug's Cave Problem: kill 3 small raptors inside the test den, then bring
//     Test Grug 3 bones; 200 Crafting XP, a Shell necklace and 1 quest point.
//   - test_errand, which needs test_den and level 5 Lumberjacking: a talk option, reach the glade,
//     hold 2 logs, use bones on a bone pit, shells in the glade, a tooth on a raptor and flint on
//     Test Grug, then a stage only dialogue moves on; XP, 2 Lungfish and 5 logs, 2 quest points.
//   - test_premium: Premium only.
// Test Grug here is a stand-in NPC entity with no dialogue, and talking is QuestTalked or ::quest talk;
// quest_dialogue_test.go has the real Test Grug, talked to through dialogue.

// The test quest areas, added to the greybox: the den round the raptors' spawn, and the glade just
// north of the player spawn.
var (
	testDen   = navmesh.QuestArea{ID: "test_den", Shape: navmesh.QuestAreaBox, Pos: navmesh.Vec3{X: -18, Y: 2.3, Z: 40}, Size: navmesh.Vec3{X: 30, Y: 20, Z: 30}, Yaw: 0.3}
	testGlade = navmesh.QuestArea{ID: "test_glade", Shape: navmesh.QuestAreaCylinder, Pos: navmesh.Vec3{X: -2, Y: 1.3, Z: 6}, Radius: 3, Height: 6}
)

func testQuests(t testing.TB, c *content.Content) *quest.Catalog {
	t.Helper()
	paths, _ := filepath.Glob("../quest/testdata/quests/*.json")
	var files []quest.NamedFile
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		var f quest.File
		if err := json.Unmarshal(raw, &f); err != nil {
			t.Fatal(err)
		}
		files = append(files, quest.NamedFile{Name: "quests/" + filepath.Base(p), File: f})
	}
	cat, problems := quest.NewCatalog(files, quest.Refs{
		Items:    c.Items,
		Skill:    func(id string) bool { _, ok := c.SkillSet.Index(id); return ok },
		Creature: func(id string) bool { return c.Creatures.Get(id) != nil },
		Node:     func(id string) bool { return c.Nodes.Get(id) != nil },
		Area:     func(id string) bool { return id == testDen.ID || id == testGlade.ID },
		MaxLevel: c.Progression.MaxLevel, MaxXP: c.Progression.MaxXP,
	})
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	return cat
}

// questHarness is the whole greybox (creatures and nodes) with the test quests and areas, a saver
// and an item ledger.
func questHarness(t *testing.T) (*harness, *content.Content, *fakeSaver) {
	t.Helper()
	c, rf := testData(t)
	withAreas := *rf
	withAreas.QuestAreas = append([]navmesh.QuestArea{testDen, testGlade}, rf.QuestAreas...)
	h := harnessFor(t, c, &withAreas)
	h.r.cfg.Quests = testQuests(t, c)
	f := &fakeSaver{}
	h.r.cfg.Saver = f
	return h, c, f
}

// joinQuester joins a saved character with the starting kit and these quests, and steps once. It
// returns the client and the quests message it got.
func (h *harness) joinQuester(s SessionID, c *content.Content, premium bool, quests []persist.Quest, points int) (*fakeClient, *proto.Quests) {
	h.t.Helper()
	items := c.Items.Start()
	cl := &fakeClient{t: h.t, r: h.r}
	h.clients[s] = cl
	h.send(Input{Kind: InputJoin, Session: s, Client: cl, Name: "Grug", Character: fmt.Sprintf("char-q%d", s), Lease: fmt.Sprintf("lease-q%d", s),
		HP: persist.HPFull, Items: &items, Bank: c.Items.NewBank(), XP: map[string]int64{"hitpoints": 1805}, AutoRetaliate: true,
		Premium: premium, Quests: quests, QuestPoints: points})
	h.r.Step()
	msgs := cl.take()
	w, ok := first[*proto.Welcome](msgs)
	if !ok {
		h.t.Fatal("no welcome")
	}
	h.ids[s] = EntityID(w.Entity)
	q, ok := first[*proto.Quests](msgs)
	if !ok {
		h.t.Fatal("no quests message at join")
	}
	return cl, q
}

// hand puts items straight into player s's inventory, as if they'd picked them up.
func (h *harness) hand(s SessionID, c *content.Content, id string, qty int32) {
	h.t.Helper()
	e := h.entity(s)
	if err := e.items.Add(c.Items.Get(id), qty, item.ReasonTest, nil); err != nil {
		h.t.Fatalf("give %d %s: %v", qty, id, err)
	}
	h.r.itemsChanged(e)
}

// testGrug puts a stand-in NPC (Test Grug) at p and returns it.
func (h *harness) testGrug(p navmesh.Vec3) *entity {
	n := h.r.alloc()
	n.kind, n.typeID, n.name, n.pos = proto.EntityKindNPC, "test_grug", "Test Grug", p
	h.r.grid.insert(h.r, n)
	return n
}

// killRaptorFor kills a live raptor at p as if player s had done all the damage, and steps once.
func (h *harness) killRaptorFor(s SessionID, p navmesh.Vec3) {
	h.t.Helper()
	raps := h.raptors()
	if len(raps) == 0 {
		h.t.Fatal("no live raptor")
	}
	rap := raps[0]
	if rap.moving {
		h.r.stop(rap, true)
	}
	rap.pos = p
	rap.creature.hurtBy(h.entity(s).key, 1)
	rap.hp = 0
	h.r.die(rap)
	h.r.Step()
}

// questChanges are the quest_changed states in msgs.
func questChanges(msgs []proto.Message) []proto.QuestState {
	var out []proto.QuestState
	for _, m := range all[*proto.QuestChanged](msgs) {
		out = append(out, m.Quest)
	}
	return out
}

func TestTheDenQuestFromStartToFinish(t *testing.T) {
	h, c, saves := questHarness(t)
	cl, joined := h.joinQuester(1, c, false, nil, 0)
	if len(joined.Quests) != 0 || joined.QuestPoints != 0 {
		t.Fatalf("a new character has quests %+v", joined)
	}
	id := h.ids[1]
	if h.r.QuestStage(id, "test_den") != 0 || !h.r.QuestCanStart(id, "test_den") {
		t.Fatal("test_den should be ready to start")
	}
	// Dialogue starts it.
	if !h.r.QuestStart(id, "test_den") || h.r.QuestStart(id, "test_den") {
		t.Fatal("a quest starts once")
	}
	h.r.Step()
	if got := questChanges(cl.take()); len(got) != 1 || got[0] != (proto.QuestState{QuestID: "test_den", Stage: 1}) {
		t.Fatalf("start sent %+v", got)
	}

	// A raptor killed outside the den doesn't count; nor does one whose drops went to someone else.
	h.killRaptorFor(1, h.ground(-6, 14))
	h.joinQuester(2, c, false, nil, 0)
	h.killRaptorFor(2, testDen.Pos)
	if p := h.entity(1).quests.Progress("test_den"); p != 0 {
		t.Fatalf("progress %d after kills that don't count", p)
	}
	cl.take()
	// Three inside it do: 1/3, 2/3, then the next stage.
	for i := range 3 {
		for len(h.raptors()) == 0 {
			h.r.Step() // wait for one to respawn
		}
		cl.take()
		h.killRaptorFor(1, testDen.Pos.Add(navmesh.Vec3{X: float64(i)}))
		want := proto.QuestState{QuestID: "test_den", Stage: 1, Progress: uint16(i + 1)}
		if i == 2 {
			want = proto.QuestState{QuestID: "test_den", Stage: 2}
		}
		if got := questChanges(cl.take()); len(got) != 1 || got[0] != want {
			t.Fatalf("kill %d sent %+v", i+1, got)
		}
	}

	// Talking to Test Grug without the bones does nothing; with them, he takes them and it's done.
	grug := h.testGrug(h.ground(-4, 14))
	h.r.QuestTalked(id, grug.typeID, "")
	if h.r.QuestStage(id, "test_den") != 2 {
		t.Fatal("moved on without the bones")
	}
	h.hand(1, c, "bones", 3)
	h.hand(1, c, "bones", 1)
	h.r.Step()
	cl.take()
	saves.take()
	crafting, _ := c.SkillSet.Index("crafting")
	before := h.entity(1).skills.XP(crafting)
	h.r.QuestTalked(id, "test_grug", "")
	h.r.Step()
	msgs := cl.take()
	e := h.entity(1)
	if h.r.QuestStage(id, "test_den") != quest.Done || e.quests.Points() != 1 {
		t.Fatalf("stage %d, %d points", h.r.QuestStage(id, "test_den"), e.quests.Points())
	}
	if got := questChanges(msgs); len(got) != 1 || got[0].Stage != quest.Done {
		t.Fatalf("completion sent %+v", got)
	}
	done, ok := first[*proto.QuestComplete](msgs)
	if !ok || done.QuestID != "test_den" || done.QuestPoints != 1 || done.Bank || done.Ground {
		t.Fatalf("quest_complete %+v", done)
	}
	if e.skills.XP(crafting)-before != 200 || e.items.Count(c.Items.Get("bones")) != 1 || e.items.Count(c.Items.Get("shell_necklace")) != 1 {
		t.Fatalf("rewards: %d XP, %d bones left, %d necklaces", e.skills.XP(crafting)-before,
			e.items.Count(c.Items.Get("bones")), e.items.Count(c.Items.Get("shell_necklace")))
	}
	if xp, ok := first[*proto.XPGained](msgs); !ok || int(xp.Skill) != crafting || xp.Amount != 200 {
		t.Fatalf("xp_gained %+v", xp)
	}
	// Saved at once, with the quest done and the point.
	sv := saves.take()
	if len(sv) != 1 || sv[0].QuestPoints != 1 || len(sv[0].Quests) != 1 || sv[0].Quests[0].Stage != quest.Done || sv[0].Items == nil {
		t.Fatalf("saves %+v", sv)
	}
	// Done is done: no talking, killing or hook moves it again.
	h.r.QuestTalked(id, "test_grug", "")
	if h.r.QuestAdvance(id, "test_den") || h.r.QuestStart(id, "test_den") || e.quests.Points() != 1 {
		t.Fatal("a done quest changed")
	}
}

func TestRequirementsAndPremium(t *testing.T) {
	h, c, _ := questHarness(t)
	h.joinQuester(1, c, false, nil, 0)
	h.joinQuester(2, c, true, nil, 0)
	free, premium := h.ids[1], h.ids[2]
	if h.r.QuestCanStart(free, "test_premium") || h.r.QuestStart(free, "test_premium") {
		t.Error("a free player started a premium quest")
	}
	if !h.r.QuestStart(premium, "test_premium") {
		t.Error("a Premium player couldn't start a premium quest")
	}
	// test_errand needs test_den done and level 5 Lumberjacking.
	if h.r.QuestStart(free, "test_errand") {
		t.Error("started test_errand without test_den")
	}
	e := h.entity(1)
	e.quests.Start("test_den")
	e.quests.SetStage("test_den", quest.Done)
	if h.r.QuestStart(free, "test_errand") {
		t.Error("started test_errand at level 1 Lumberjacking")
	}
	// A boost doesn't count: requirements are base levels.
	h.setLevel(c, 1, "lumberjacking", 4)
	lj, _ := c.SkillSet.Index("lumberjacking")
	e.boosts = append(e.boosts, boost{skill: lj, amount: 5, until: h.r.tick + 100})
	if h.r.QuestStart(free, "test_errand") {
		t.Error("a boost met a requirement")
	}
	h.setLevel(c, 1, "lumberjacking", 5)
	if !h.r.QuestStart(free, "test_errand") || h.r.QuestStage(free, "test_errand") != 1 {
		t.Error("couldn't start test_errand with everything it needs")
	}
}

// errandAt starts test_errand for player s (test_den done, level 5 Lumberjacking) and moves it to
// stage.
func (h *harness) errandAt(s SessionID, c *content.Content, stage int) {
	h.t.Helper()
	e := h.entity(s)
	e.quests.Start("test_den")
	e.quests.SetStage("test_den", quest.Done)
	h.setLevel(c, s, "lumberjacking", 5)
	if !h.r.QuestStart(h.ids[s], "test_errand") {
		h.t.Fatal("couldn't start test_errand")
	}
	if stage > 1 && !h.r.QuestSetStage(h.ids[s], "test_errand", stage) {
		h.t.Fatalf("couldn't set test_errand to stage %d", stage)
	}
	h.r.Step()
	h.clients[s].take()
}

func (h *harness) useOn(s SessionID, slot uint8, itemID string, target EntityID) {
	h.send(Input{Kind: InputIntent, Session: s, Msg: &proto.ItemUseOn{Slot: slot, ItemID: itemID, Target: uint32(target)}})
}

// slotOf is the first inventory slot holding the item.
func (h *harness) slotOf(s SessionID, id string) uint8 {
	h.t.Helper()
	e := h.entity(s)
	for i := range item.InventorySize {
		if st := e.items.Inventory(i); !st.Empty() && st.Def.ID == id {
			return uint8(i)
		}
	}
	h.t.Fatalf("no %s in the inventory", id)
	return 0
}

func TestTheErrandsTriggers(t *testing.T) {
	h, c, _ := questHarness(t)
	cl, _ := h.joinQuester(1, c, false, nil, 0)
	id := h.ids[1]
	h.errandAt(1, c, 1)
	stage := func() int { return h.r.QuestStage(id, "test_errand") }

	// 1. Talk, with the right option only.
	h.r.QuestTalked(id, "test_grug", "")
	h.r.QuestTalked(id, "someone_else", "ask_glade")
	if stage() != 1 {
		t.Fatal("moved on without the ask_glade option")
	}
	h.r.QuestTalked(id, "test_grug", "ask_glade")
	if stage() != 2 {
		t.Fatalf("stage %d after asking", stage())
	}

	// 2. Reach the glade by walking there.
	h.moveTo(1, h.ground(testGlade.Pos.X, testGlade.Pos.Z))
	h.stepUntil(20*h.hz, "the glade", func() bool { return stage() == 3 })
	if !testGlade.Contains(h.entity(1).pos) {
		t.Fatal("moved on outside the glade")
	}

	// 3. Hold 2 logs: one isn't enough, the second moves it on in the next tick.
	h.hand(1, c, "logs", 1)
	h.steps(2)
	if stage() != 3 {
		t.Fatal("moved on with one log")
	}
	h.hand(1, c, "logs", 1)
	h.r.Step()
	if stage() != 4 || h.entity(1).items.Count(c.Items.Get("logs")) != 2 {
		t.Fatal("2 logs didn't move it on, or were taken")
	}

	// 4. Use bones on a bone pit: walked there, then the bone is used up. Bones on the wrong node,
	// or shells on the pit, do nothing.
	h.hand(1, c, "bones", 1)
	h.hand(1, c, "shells", 10)
	h.r.Step()
	cl.take()
	pit, rock := h.node("bone_pit"), h.node("rock")
	h.placeBy(1, rock)
	h.useOn(1, h.slotOf(1, "bones"), "bones", rock.id)
	h.steps(2)
	if m, ok := first[*proto.QuestMessage](cl.take()); !ok || m.Note != proto.QuestNoteNothingHappens || stage() != 4 {
		t.Fatal("bones on a rock should do nothing")
	}
	h.useOn(1, h.slotOf(1, "shells"), "shells", pit.id)
	h.stepUntil(30*h.hz, "nothing happens", func() bool { _, ok := first[*proto.QuestMessage](cl.take()); return ok })
	h.useOn(1, h.slotOf(1, "bones"), "bones", pit.id)
	h.stepUntil(30*h.hz, "the bone pit", func() bool { return stage() == 5 })
	if h.entity(1).items.Count(c.Items.Get("bones")) != 0 || h.entity(1).pos.Dist(pit.pos) > h.r.cfg.Reach {
		t.Fatal("the bone wasn't used up there")
	}

	// 5. Shells on the ground: outside the glade nothing happens; inside it moves on, keeping them.
	h.useOn(1, h.slotOf(1, "shells"), "shells", 0)
	h.r.Step()
	if _, ok := first[*proto.QuestMessage](cl.take()); !ok || stage() != 5 {
		t.Fatal("shells outside the glade should do nothing")
	}
	h.place(1, h.ground(testGlade.Pos.X+1, testGlade.Pos.Z))
	h.useOn(1, h.slotOf(1, "shells"), "shells", 0)
	h.r.Step()
	if stage() != 6 || h.entity(1).items.Count(c.Items.Get("shells")) != 10 {
		t.Fatalf("stage %d after shells in the glade", stage())
	}

	// 6. A tooth on a raptor (alive).
	h.hand(1, c, "small_tooth", 1)
	rap := h.besideRaptor(1)
	h.useOn(1, h.slotOf(1, "small_tooth"), "small_tooth", rap)
	h.stepUntil(10*h.hz, "the raptor", func() bool { return stage() == 7 })

	// 7. Flint on Test Grug, used up.
	h.hand(1, c, "flint", 1)
	grug := h.testGrug(h.ground(h.entity(1).pos.X+4, h.entity(1).pos.Z))
	h.useOn(1, h.slotOf(1, "flint"), "flint", grug.id)
	h.stepUntil(10*h.hz, "Test Grug", func() bool { return stage() == 8 })
	if h.entity(1).items.Count(c.Items.Get("flint")) != 0 {
		t.Fatal("the flint wasn't used up")
	}

	// 8. Only dialogue moves this one on: nothing else does.
	h.r.QuestTalked(id, "test_grug", "")
	h.steps(2)
	if stage() != 8 {
		t.Fatal("a stage without a trigger moved on")
	}
	cl.take()
	if !h.r.QuestAdvance(id, "test_errand") || stage() != quest.Done {
		t.Fatal("dialogue couldn't finish it")
	}
	h.r.Step()
	done, ok := first[*proto.QuestComplete](cl.take())
	if !ok || done.QuestPoints != 2 || h.entity(1).items.Count(c.Items.Get("lungfish")) != 2 {
		t.Fatalf("quest_complete %+v", done)
	}
}

func TestAHaveStageAlreadyMetMovesOnAtOnce(t *testing.T) {
	h, c, _ := questHarness(t)
	h.joinQuester(1, c, false, nil, 0)
	h.hand(1, c, "logs", 2)
	h.errandAt(1, c, 3)
	if s := h.r.QuestStage(h.ids[1], "test_errand"); s != 4 {
		t.Fatalf("stage %d: holding the logs already should have moved it on", s)
	}
}

// fillInventory fills every empty inventory slot with stone (it doesn't stack).
func (h *harness) fillInventory(s SessionID, c *content.Content) {
	h.t.Helper()
	e := h.entity(s)
	for e.items.Fits(c.Items.Get("stone"), 1) {
		if err := e.items.Add(c.Items.Get("stone"), 1, item.ReasonTest, nil); err != nil {
			h.t.Fatal(err)
		}
	}
	h.r.itemsChanged(e)
}

func TestRewardsThatDontFitInTheInventoryGoToTheBank(t *testing.T) {
	h, c, _ := questHarness(t)
	cl, _ := h.joinQuester(1, c, false, nil, 0)
	id := h.ids[1]
	// The errand's rewards are 2 Lungfish and 5 logs (neither stacks); one slot is free.
	h.errandAt(1, c, 8)
	h.fillInventory(1, c)
	e := h.entity(1)
	if err := e.items.Remove(int(h.slotOf(1, "stone")), 1, item.ReasonTest, nil); err != nil {
		t.Fatal(err)
	}
	h.r.Step()
	cl.take()
	if !h.r.QuestAdvance(id, "test_errand") {
		t.Fatal("couldn't finish")
	}
	h.r.Step()
	done, _ := first[*proto.QuestComplete](cl.take())
	lungfish, logs := c.Items.Get("lungfish"), c.Items.Get("logs")
	if !done.Bank || done.Ground || e.items.Count(lungfish) != 1 || e.bank.Count(lungfish) != 1 || e.bank.Count(logs) != 5 {
		t.Fatalf("quest_complete %+v; inventory %d lungfish, bank %d lungfish and %d logs", done,
			e.items.Count(lungfish), e.bank.Count(lungfish), e.bank.Count(logs))
	}
}

func TestRewardsThatDontFitAnywhereLandOnTheGround(t *testing.T) {
	h, c, _ := questHarness(t)
	cl, _ := h.joinQuester(1, c, false, nil, 0)
	h.errandAt(1, c, 8)
	h.fillInventory(1, c)
	// A bank that can't take any more Lungfish or logs: it holds as many as a stack can.
	e := h.entity(1)
	for _, id := range []string{"lungfish", "logs"} {
		if err := e.bank.Add(c.Items.Get(id), item.MaxStack, item.ReasonTest, nil); err != nil {
			t.Fatal(err)
		}
	}
	h.r.Step()
	cl.take()
	h.r.QuestAdvance(h.ids[1], "test_errand")
	h.steps(2)
	msgs := cl.take()
	done, _ := first[*proto.QuestComplete](msgs)
	ids := groundIDs(msgs)
	if !done.Ground || done.Bank || len(ids) != 7 {
		t.Fatalf("quest_complete %+v, ground items %v", done, ids)
	}
}

func TestQuestsAreSavedAndLoaded(t *testing.T) {
	h, c, saves := questHarness(t)
	saved := []persist.Quest{{Quest: "test_den", Stage: quest.Done}, {Quest: "test_errand", Stage: 2, Flags: map[string]int{"asked": 1}},
		{Quest: "gone_quest", Stage: 3}}
	cl, joined := h.joinQuester(1, c, false, saved, 1)
	if len(joined.Quests) != 2 || joined.Quests[0] != (proto.QuestState{QuestID: "test_den", Stage: 255}) ||
		joined.Quests[1] != (proto.QuestState{QuestID: "test_errand", Stage: 2}) || joined.QuestPoints != 1 {
		t.Fatalf("quests at join %+v", joined)
	}
	id := h.ids[1]
	if h.r.QuestFlag(id, "test_errand", "asked") != 1 {
		t.Fatal("flags weren't loaded")
	}
	// Nothing changed: the periodic save leaves quests out.
	saves.take()
	h.steps(int(h.r.cfg.SaveEvery) + 1)
	for _, sv := range saves.take() {
		if sv.Quests != nil {
			t.Fatalf("saved unchanged quests %+v", sv.Quests)
		}
	}
	// A flag changes: the next save has every quest.
	if !h.r.QuestSetFlag(id, "test_errand", "asked", 2) || h.r.QuestSetFlag(id, "test_premium", "x", 1) {
		t.Fatal("flags")
	}
	h.steps(int(h.r.cfg.SaveEvery) + 1)
	sv := saves.take()
	if len(sv) != 1 || len(sv[0].Quests) != 2 || sv[0].Quests[1].Flags["asked"] != 2 || sv[0].QuestPoints != 1 {
		t.Fatalf("saves %+v", sv)
	}
	// Leaving saves them too.
	cl.take()
	h.send(Input{Kind: InputLeave, Session: 1})
	h.r.Step()
	if sv := saves.take(); len(sv) != 1 || !sv[0].Release {
		t.Fatalf("leave saves %+v", sv)
	}
}

func TestDevPlayersQuestsAreNeitherLoadedNorSaved(t *testing.T) {
	h, c, saves := questHarness(t)
	cl := &fakeClient{t: t, r: h.r}
	h.clients[1] = cl
	items := c.Items.Start()
	h.send(Input{Kind: InputJoin, Session: 1, Client: cl, Name: "Dev", Items: &items,
		Quests: []persist.Quest{{Quest: "test_den", Stage: quest.Done}}, QuestPoints: 5})
	h.r.Step()
	msgs := cl.take()
	q, _ := first[*proto.Quests](msgs)
	if len(q.Quests) != 0 || q.QuestPoints != 0 {
		t.Fatalf("a dev player got %+v", q)
	}
	w, _ := first[*proto.Welcome](msgs)
	if !h.r.QuestStart(EntityID(w.Entity), "test_den") {
		t.Fatal("a dev player can still do quests")
	}
	h.steps(int(h.r.cfg.SaveEvery) + 1)
	if sv := saves.take(); len(sv) != 0 {
		t.Fatalf("a dev player was saved: %+v", sv)
	}
}

func TestTheHooksRefuseWhatTheyShould(t *testing.T) {
	h, c, _ := questHarness(t)
	h.joinQuester(1, c, false, nil, 0)
	id := h.ids[1]
	grug := h.testGrug(h.ground(-4, 14))
	for name, ok := range map[string]bool{
		"an unknown quest starts":        h.r.QuestStart(id, "no_such_quest"),
		"an unknown player starts":       h.r.QuestStart(grug.id, "test_den"),
		"a quest not started advances":   h.r.QuestAdvance(id, "test_den"),
		"a quest not started sets stage": h.r.QuestSetStage(id, "test_den", 2),
		"a flag on a quest not started":  h.r.QuestSetFlag(id, "test_den", "x", 1),
	} {
		if ok {
			t.Error(name)
		}
	}
	if h.r.QuestStage(grug.id, "test_den") != 0 || h.r.QuestFlag(EntityID(12345), "test_den", "x") != 0 {
		t.Error("an unknown player has a stage or flag")
	}
	h.r.QuestTalked(EntityID(999999), "test_grug", "") // no player: nothing happens, no panic
	h.r.QuestStart(id, "test_den")
	if !h.r.QuestSetStage(id, "test_den", 2) || h.r.QuestSetStage(id, "test_den", 1) || h.r.QuestSetStage(id, "test_den", 2) {
		t.Error("stages only move forward")
	}
	if !h.r.QuestSetStage(id, "test_den", quest.Done) || h.r.QuestStage(id, "test_den") != quest.Done || h.entity(1).quests.Points() != 1 {
		t.Error("setting Done should complete it")
	}
}

// A client can only do things: no message sets a stage. Forged item_use_on messages are invalid
// and change nothing.
func TestForgedQuestMessagesAreRefused(t *testing.T) {
	h, c, _ := questHarness(t)
	cl, _ := h.joinQuester(1, c, false, nil, 0)
	h.joinQuester(2, c, false, nil, 0)
	h.errandAt(1, c, 4)
	h.hand(1, c, "bones", 1)
	h.r.Step()
	cl.take()
	slot := h.slotOf(1, "bones")
	pit := h.node("bone_pit")
	far := h.node("redwood_tree")
	h.placeBy(1, pit)
	h.r.cfg.MaxClickDistance = 20 // the redwood is about 50 m from the pit
	for name, m := range map[string]*proto.ItemUseOn{
		"wrong item":        {Slot: slot, ItemID: "flint", Target: uint32(pit.id)},
		"empty slot":        {Slot: 29, ItemID: "bones", Target: uint32(pit.id)},
		"slot out of range": {Slot: 200, ItemID: "bones", Target: uint32(pit.id)},
		"no such entity":    {Slot: slot, ItemID: "bones", Target: 77777},
		"a player":          {Slot: slot, ItemID: "bones", Target: uint32(h.ids[2])},
		"too far":           {Slot: slot, ItemID: "bones", Target: uint32(far.id)},
	} {
		before := h.r.Stats.ItemInvalid
		h.send(Input{Kind: InputIntent, Session: 1, Msg: m})
		h.r.Step()
		if h.r.Stats.ItemInvalid != before+1 {
			t.Errorf("%s: not counted invalid", name)
		}
	}
	if h.r.QuestStage(h.ids[1], "test_errand") != 4 || h.entity(1).items.Count(c.Items.Get("bones")) != 1 || h.entity(1).goal.kind != goalNone {
		t.Fatal("a forged message changed something")
	}
	// item_use_on shares item_action's rate limit.
	limited := h.r.Stats.ItemRateLimited
	for range 20 {
		h.useOn(1, slot, "bones", 0)
	}
	h.r.Step()
	if h.r.Stats.ItemRateLimited == limited {
		t.Error("item_use_on isn't rate limited")
	}
}

// Kills count for the player who gets the drops, so a kill stage can't be shared by a whole group.
func TestKillsCountForWhoeverGetsTheDrops(t *testing.T) {
	h, c, _ := questHarness(t)
	h.joinQuester(1, c, false, nil, 0)
	h.joinQuester(2, c, false, nil, 0)
	h.r.QuestStart(h.ids[1], "test_den")
	h.r.QuestStart(h.ids[2], "test_den")
	raps := h.raptors()
	rap := raps[0]
	rap.creature.hurtBy(h.entity(1).key, 5)
	rap.creature.hurtBy(h.entity(2).key, 3)
	rap.pos = testDen.Pos
	rap.hp = 0
	h.r.die(rap)
	h.r.Step()
	if h.entity(1).quests.Progress("test_den") != 1 || h.entity(2).quests.Progress("test_den") != 0 {
		t.Fatalf("progress %d and %d", h.entity(1).quests.Progress("test_den"), h.entity(2).quests.Progress("test_den"))
	}
}

// "::quest" is a dev aid only: dev players can drive quests with it, saved characters can't.
func TestQuestDevCommands(t *testing.T) {
	h, c, _ := questHarness(t)
	h.r.cfg.DevCommands = true
	h.joinQuester(1, c, false, nil, 0)
	dev := &fakeClient{t: t, r: h.r}
	h.clients[2] = dev
	items := c.Items.Start()
	h.send(Input{Kind: InputJoin, Session: 2, Client: dev, Name: "Dev", Items: &items})
	h.r.Step()
	w, _ := first[*proto.Welcome](dev.take())
	h.ids[2] = EntityID(w.Entity)
	for _, s := range []SessionID{1, 2} {
		for _, line := range []string{"::quest start test_den", "::quest stage test_den 2", "::quest talk test_grug"} {
			h.say(s, line)
			h.steps(2 * h.hz) // past the chat rate limit
		}
	}
	if h.r.QuestStage(h.ids[1], "test_den") != 0 {
		t.Error("a saved character used ::quest")
	}
	if h.r.QuestStage(h.ids[2], "test_den") != 2 {
		t.Fatalf("dev player's test_den is at stage %d, want 2 (no bones to bring)", h.r.QuestStage(h.ids[2], "test_den"))
	}
	h.say(2, "::quest stage test_den done")
	h.r.Step()
	if h.r.QuestStage(h.ids[2], "test_den") != quest.Done {
		t.Error("::quest stage done didn't finish it")
	}
}

package region

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/dialogue"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/navmesh"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// NPCs and dialogue through the region (dialogue.go): walking up to an NPC opens the conversation,
// lines and options follow the dialogue's conditions, effects happen all together or not at all,
// walking away or doing something else ends it, and an answer that wasn't offered is refused
// whatever the client sends. The NPC is testdata/npcs/test_elder.json, with
// testdata/dialogue/test_elder.json; quests are a fake (fakeQuests).

// fakeQuests is an in-memory quest engine: each player's stage in each quest, and every event.
type fakeQuests struct {
	stages  map[EntityID]map[string]int
	refuse  bool // CanStart says no
	talked  []string
	chosen  []DialogueChoice
	actions int
}

func (q *fakeQuests) Stage(p EntityID, quest string) int { return q.stages[p][quest] }
func (q *fakeQuests) CanStart(p EntityID, quest string) bool {
	return !q.refuse && q.stages[p][quest] == 0
}
func (q *fakeQuests) Start(p EntityID, quest string) { q.SetStage(p, quest, 1) }
func (q *fakeQuests) SetStage(p EntityID, quest string, stage int) {
	if q.stages[p] == nil {
		q.stages[p] = map[string]int{}
	}
	q.stages[p][quest] = stage
}
func (q *fakeQuests) Talked(p EntityID, npc string)      { q.talked = append(q.talked, npc) }
func (q *fakeQuests) Chose(p EntityID, c DialogueChoice) { q.chosen = append(q.chosen, c) }

// testDialogue loads the test NPC and its dialogue from testdata.
func testDialogue(t testing.TB) *dialogue.Catalog {
	t.Helper()
	c, _ := testData(t)
	var df dialogue.File
	var nf dialogue.NPCFile
	for _, f := range []struct {
		path string
		into any
	}{{"testdata/dialogue/test_elder.json", &df}, {"testdata/npcs/test_elder.json", &nf}} {
		raw, err := os.ReadFile(f.path)
		if err != nil {
			t.Fatal(err)
		}
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(f.into); err != nil {
			t.Fatalf("%s: %v", f.path, err)
		}
	}
	skill := func(id string) bool { _, ok := c.SkillSet.Index(id); return ok }
	cat, problems := dialogue.NewCatalog(
		[]dialogue.NamedFile{{Name: "dialogue/" + filepath.Base("test_elder.json"), File: df}},
		[]dialogue.NamedNPCFile{{Name: "npcs/test_elder.json", File: nf}},
		dialogue.Content{Items: c.Items, Skill: skill, MaxLevel: c.Progression.MaxLevel})
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	return cat
}

// talkHarness has the test elder 8 m east of the spawn, facing west (towards it), and the fake quest
// engine and test hooks wired in.
func talkHarness(t *testing.T) (*harness, *fakeQuests, *entity) {
	t.Helper()
	c, rf := testData(t)
	bare := *rf
	bare.ResourceNodes, bare.CreatureSpawns = nil, nil
	at := rf.PlayerSpawns[0]
	at.X += 8
	bare.NPCs = []navmesh.NPC{{NPCID: "test_elder", Pos: at, Yaw: 1.5707963}}
	q := &fakeQuests{stages: map[EntityID]map[string]int{}}
	cfg := ConfigFor(c)
	cfg.Seed = 1
	cfg.Dialogue = testDialogue(t)
	cfg.Hooks = DialogueHooks{
		Quests:    q,
		Listeners: []DialogueListener{q},
		Checks:    map[string]func(EntityID) bool{"test_secret": func(EntityID) bool { return false }},
		Actions: map[string]DialogueAction{"test_bonus": {
			CanDo: func(EntityID) bool { return true },
			Do:    func(EntityID) { q.actions++ },
		}},
		Texts: map[string]func(EntityID) string{"task": func(EntityID) string { return "Three raptors left." }},
	}
	r, err := New(&bare, cfg)
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, r: r, mesh: rf.Mesh, hz: c.Progression.Server.TickHz,
		clients: map[SessionID]*fakeClient{}, ids: map[SessionID]EntityID{}}
	var npc *entity
	for i := range r.ents {
		if r.ents[i].npc != nil {
			npc = &r.ents[i]
		}
	}
	return h, q, npc
}

// gameItems is data/items.json, which the test dialogue's items come from.
func gameItems(t testing.TB) *item.Catalog {
	t.Helper()
	c, _ := testData(t)
	return c.Items
}

func (h *harness) intent(s SessionID, m proto.Message) {
	h.send(Input{Kind: InputIntent, Session: s, Msg: m})
}

// talk asks to talk to the NPC and steps until its first line arrives.
func (h *harness) talk(s SessionID, npc *entity) *proto.Dialogue {
	h.t.Helper()
	h.intent(s, &proto.TalkTo{Entity: uint32(npc.id)})
	return h.nextLine(s)
}

// nextLine steps until the player's next dialogue line arrives.
func (h *harness) nextLine(s SessionID) *proto.Dialogue {
	h.t.Helper()
	var line *proto.Dialogue
	h.stepUntil(10*h.hz, "dialogue", func() bool {
		m, ok := first[*proto.Dialogue](h.clients[s].take())
		line = m
		return ok
	})
	return line
}

// reply answers line with option (0: continue) and steps once, returning what came back.
func (h *harness) reply(s SessionID, line *proto.Dialogue, option uint8) []proto.Message {
	h.intent(s, &proto.DialogueReply{Step: line.Step, Option: option})
	h.r.Step()
	return h.clients[s].take()
}

func TestNPCsComeFromTheRegionFile(t *testing.T) {
	h, _, npc := talkHarness(t)
	if npc == nil || npc.kind != proto.EntityKindNPC || npc.typeID != "test_elder" || npc.name != "Test Elder" {
		t.Fatalf("npc %+v", npc)
	}
	me := h.join(1, "Grug")
	msgs := me.take()
	var enter *proto.EntityEnter
	for _, m := range all[*proto.EntityEnter](msgs) {
		if m.Entity == uint32(npc.id) {
			enter = m
		}
	}
	if enter == nil || enter.Kind != proto.EntityKindNPC || enter.TypeID != "test_elder" || enter.Name != "Test Elder" {
		t.Fatalf("entity_enter for the NPC: %+v", enter)
	}
	// A quarter turn counter-clockwise: 64 of 256.
	if f, ok := first[*proto.NPCFacing](msgs); !ok || f.Entity != uint32(npc.id) || f.Yaw != 64 {
		t.Errorf("npc_facing %+v, %v", f, ok)
	}
	if got := []uint8{yawByte(0), yawByte(-1.5707963), yawByte(3.1415926), yawByte(6.2831853)}; !slices.Equal(got, []uint8{0, 192, 128, 0}) {
		t.Errorf("yawByte %v", got)
	}
}

func TestTalkingWalksUpAndOpensTheConversation(t *testing.T) {
	h, q, npc := talkHarness(t)
	h.join(1, "Grug")
	e := h.entity(1)
	if h.r.inReach(e, npc.pos) {
		t.Fatal("the test NPC should start out of reach")
	}
	line := h.talk(1, npc)
	if !h.r.inReach(e, npc.pos) {
		t.Error("talked from out of reach")
	}
	if line.NPC != uint32(npc.id) || line.Name != "Test Elder" || line.Text != "Hello, Grug. Me Elder." {
		t.Errorf("first line %+v", line)
	}
	// No flint, so no trade; the quest isn't started, so it's offered.
	if want := []string{"Who are you?", "Got a bone?", "Need help?"}; !slices.Equal(line.Options, want) {
		t.Errorf("options %q, want %q", line.Options, want)
	}
	if !slices.Equal(q.talked, []string{"test_elder"}) {
		t.Errorf("talked events %v", q.talked)
	}

	// Continue through a line with no options, to one whose options depend on skill and items.
	who := h.reply(1, line, 1)
	line, _ = first[*proto.Dialogue](who)
	if line == nil || line.Text != "Me old. Strong arms, though." || len(line.Options) != 0 {
		t.Fatalf("who: %+v", line)
	}
	line, _ = first[*proto.Dialogue](h.reply(1, line, 0))
	if line == nil || !slices.Equal(line.Options, []string{"Not now.", "Back."}) {
		t.Fatalf("who_more (level 1, no axe anywhere) %+v", line)
	}
	if len(q.chosen) != 1 || q.chosen[0] != (DialogueChoice{NPC: "test_elder", Dialogue: "test_elder", Node: "hello", Option: "who"}) {
		t.Errorf("chose events %+v", q.chosen)
	}
	// "Back." (no id) goes back to hello: its label is its number among the node's options.
	line, _ = first[*proto.Dialogue](h.reply(1, line, 2))
	if line == nil || line.Text != "Hello, Grug. Me Elder." || q.chosen[1].Option != "3" {
		t.Fatalf("back: %+v, %+v", line, q.chosen)
	}
	if h.r.Stats.Talks != 1 || h.r.Stats.DialogueChoices != 2 {
		t.Errorf("stats %+v", h.r.Stats)
	}
}

func TestASkillLevelOpensAnOption(t *testing.T) {
	h, _, npc := talkHarness(t)
	h.join(1, "Grug")
	e := h.entity(1)
	i, _ := h.r.cfg.Skills.Index("lumberjacking")
	h.r.grantXP(e, i, h.r.cfg.Skills.Table().XPForLevel(10))
	h.clients[1].take()
	line := h.talk(1, npc)
	line, _ = first[*proto.Dialogue](h.reply(1, line, 1))
	line, _ = first[*proto.Dialogue](h.reply(1, line, 0))
	if !slices.Equal(line.Options, []string{"Teach me.", "Not now.", "Back."}) {
		t.Fatalf("options at level 10: %q", line.Options)
	}
	line, _ = first[*proto.Dialogue](h.reply(1, line, 1))
	if line.Text != "You already know. Go chop." {
		t.Fatalf("taught: %+v", line)
	}
	// A line with no options and no next: continuing ends the conversation.
	if _, ok := first[*proto.DialogueClosed](h.reply(1, line, 0)); !ok || e.talk.npc != 0 {
		t.Error("the conversation didn't end")
	}
}

func TestOptionsGiveAndTakeItems(t *testing.T) {
	h, _, npc := talkHarness(t)
	h.join(1, "Grug")
	e := h.entity(1)
	items := gameItems(t)
	bones, flint, stone := items.Get("bones"), items.Get("flint"), items.Get("stone")
	before := e.items.Count(bones)
	line := h.talk(1, npc)
	msgs := h.reply(1, line, 2) // Got a bone?
	if got := e.items.Count(bones) - before; got != 2 {
		t.Errorf("given %d bones, want 2", got)
	}
	if _, ok := first[*proto.InventoryChanged](msgs); !ok {
		t.Error("no inventory_changed")
	}
	if line, _ = first[*proto.Dialogue](msgs); line == nil || line.Text != "There. Two bones." {
		t.Fatalf("gave: %+v", line)
	}

	// With a flint, the trade is offered: one flint for three stones, together.
	if err := e.items.Add(flint, 1, item.ReasonTest, nil); err != nil {
		t.Fatal(err)
	}
	h.reply(1, line, 0)
	line = h.talk(1, npc)
	if !slices.Contains(line.Options, "Here, have a flint.") {
		t.Fatalf("no trade with a flint: %q", line.Options)
	}
	stones := e.items.Count(stone)
	msgs = h.reply(1, line, uint8(slices.Index(line.Options, "Here, have a flint.")+1))
	if e.items.Count(flint) != 0 || e.items.Count(stone) != stones+3 {
		t.Errorf("after the trade: %d flint, %d stones (had %d)", e.items.Count(flint), e.items.Count(stone), stones)
	}
	if line, _ = first[*proto.Dialogue](msgs); line == nil || line.Text != "Ooh, shiny. Have some stones." {
		t.Fatalf("thanks: %+v", line)
	}
}

func TestAFullInventoryRefusesTheWholeOption(t *testing.T) {
	h, _, npc := talkHarness(t)
	h.join(1, "Grug")
	e := h.entity(1)
	items := gameItems(t)
	pebble := items.Get("logs") // any item that doesn't stack
	for e.items.Fits(pebble, 1) {
		if err := e.items.Add(pebble, 1, item.ReasonTest, nil); err != nil {
			t.Fatal(err)
		}
	}
	// One slot free: two bones don't fit, so none are given.
	for i := range item.InventorySize {
		if e.items.Inventory(i).Def == pebble {
			if err := e.items.Remove(i, 1, item.ReasonTest, nil); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	version := e.items.Version()
	line := h.talk(1, npc)
	msgs := h.reply(1, line, 2)
	if m, ok := first[*proto.DialogueMessage](msgs); !ok || m.Note != proto.DialogueNoteInventoryFull {
		t.Errorf("dialogue_message %+v, %v", m, ok)
	}
	if e.items.Version() != version {
		t.Error("items moved")
	}
	// The line is shown again, as a new step, and the conversation goes on.
	again, ok := first[*proto.Dialogue](msgs)
	if !ok || again.Step == line.Step || again.Text != line.Text || e.talk.npc != npc.id {
		t.Errorf("after the refusal: %+v, talking to %d", again, e.talk.npc)
	}
}

func TestQuestConditionsAndEffectsGoThroughTheHooks(t *testing.T) {
	h, q, npc := talkHarness(t)
	h.join(1, "Grug")
	e := h.entity(1)

	q.refuse = true // the quest engine says no: nothing happens, and the line is shown again
	line := h.talk(1, npc)
	msgs := h.reply(1, line, 3)
	if q.stages[e.id]["test_quest"] != 0 || len(q.chosen) != 0 {
		t.Fatalf("a refused start still started: %v, %v", q.stages, q.chosen)
	}
	if again, _ := first[*proto.Dialogue](msgs); again == nil || again.Text != line.Text {
		t.Fatalf("after a refused start: %+v", again)
	}

	q.refuse = false
	line = h.talk(1, npc)
	line, _ = first[*proto.Dialogue](h.reply(1, line, 3))
	if q.stages[e.id]["test_quest"] != 1 || line.Text != "Kill raptors. Come back." {
		t.Fatalf("starting: stage %d, %+v", q.stages[e.id]["test_quest"], line)
	}
	h.reply(1, line, 0)

	// Stage 1 opens on another line, with a registered text filled in and a check that fails.
	line = h.talk(1, npc)
	if line.Text != "Still busy? Three raptors left." || !slices.Equal(line.Options, []string{"All done.", "Bye."}) {
		t.Fatalf("busy: %+v", line)
	}
	line, _ = first[*proto.Dialogue](h.reply(1, line, 1))
	if q.stages[e.id]["test_quest"] != 2 || q.actions != 1 || line.Text != "Good work, Grug." {
		t.Fatalf("finishing: stage %d, %d actions, %+v", q.stages[e.id]["test_quest"], q.actions, line)
	}
	if last := q.chosen[len(q.chosen)-1]; last.Node != "busy" || last.Option != "finish" {
		t.Errorf("last choice %+v", last)
	}
}

func TestWalkingAwayOrDoingSomethingElseEndsTheConversation(t *testing.T) {
	cases := map[string]func(h *harness, e *entity, npc *entity){
		"walking away": func(h *harness, e, npc *entity) {
			h.moveTo(1, h.ground(e.pos.X-6, e.pos.Z))
		},
		"closing the box": func(h *harness, e, npc *entity) {
			h.intent(1, &proto.DialogueReply{Step: e.talkStep, Close: true})
		},
		"using an item": func(h *harness, e, npc *entity) {
			if err := e.items.Add(gameItems(t).Get("stone"), 1, item.ReasonTest, nil); err != nil {
				h.t.Fatal(err)
			}
			st := e.items.Inventory(0)
			h.intent(1, &proto.ItemAction{Container: proto.ItemContainerInventory, Slot: 0, ItemID: st.Def.ID, Option: proto.ItemOptionDrop})
		},
		"pushed out of reach": func(h *harness, e, npc *entity) {
			h.r.grid.remove(h.r, e)
			e.pos = h.ground(e.pos.X-5, e.pos.Z)
			h.r.grid.insert(h.r, e)
		},
		"dying": func(h *harness, e, npc *entity) {
			e.dead = true
		},
	}
	for name, do := range cases {
		t.Run(name, func(t *testing.T) {
			h, _, npc := talkHarness(t)
			h.join(1, "Grug")
			e := h.entity(1)
			h.talk(1, npc)
			do(h, e, npc)
			h.r.Step()
			if _, ok := first[*proto.DialogueClosed](h.clients[1].take()); !ok || e.talk.npc != 0 {
				t.Errorf("not closed: talking to %d", e.talk.npc)
			}
		})
	}
	t.Run("chat and rearranging keep it", func(t *testing.T) {
		h, _, npc := talkHarness(t)
		h.join(1, "Grug")
		e := h.entity(1)
		h.talk(1, npc)
		h.intent(1, &proto.ChatSay{Text: "hm"})
		h.intent(1, &proto.ItemMove{From: 0, To: 5})
		h.steps(3)
		if _, ok := first[*proto.DialogueClosed](h.clients[1].take()); ok || e.talk.npc != npc.id {
			t.Error("closed")
		}
	})
}

func TestAnswersThatWerentOfferedAreRefused(t *testing.T) {
	h, _, npc := talkHarness(t)
	h.join(1, "Grug")
	e := h.entity(1)
	items := gameItems(t)
	line := h.talk(1, npc)
	if len(line.Options) != 3 {
		t.Fatalf("options %q", line.Options)
	}
	// Option 4 exists in the data (the flint trade, third there), but wasn't offered: there's no
	// number for it, so a forged 4 is invalid and does nothing.
	invalid := h.r.Stats.DialogueInvalid
	msgs := h.reply(1, line, 4)
	if h.r.Stats.DialogueInvalid != invalid+1 || len(all[*proto.Dialogue](msgs)) != 0 || e.items.Count(items.Get("stone")) != 0 {
		t.Errorf("forged option 4: %+v", msgs)
	}
	// Continuing a line that has options isn't fair either.
	h.reply(1, line, 0)
	if h.r.Stats.DialogueInvalid != invalid+2 || e.talk.node.ID != "hello" {
		t.Errorf("continued past options: at %s", e.talk.node.ID)
	}
	// An answer to an older line is ignored (a double press), not counted as invalid.
	next, _ := first[*proto.Dialogue](h.reply(1, line, 1))
	stale := h.r.Stats.DialogueStale
	msgs = h.reply(1, line, 2)
	if h.r.Stats.DialogueStale != stale+1 || len(msgs) != 0 || e.talk.node.ID != "who" {
		t.Errorf("stale answer: %+v at %s", msgs, e.talk.node.ID)
	}
	_ = next

	// The trade is offered while you hold a flint; drop it before answering and it's refused,
	// and the line comes back without it.
	h.reply(1, next, 0)
	if err := e.items.Add(items.Get("flint"), 1, item.ReasonTest, nil); err != nil {
		t.Fatal(err)
	}
	h.intent(1, &proto.DialogueReply{Step: e.talkStep, Close: true})
	line = h.talk(1, npc)
	trade := uint8(slices.Index(line.Options, "Here, have a flint.") + 1)
	if trade == 0 {
		t.Fatalf("no trade offered: %q", line.Options)
	}
	for i := range item.InventorySize {
		if st := e.items.Inventory(i); st.Def == items.Get("flint") {
			if err := e.items.Remove(i, 1, item.ReasonTest, nil); err != nil {
				t.Fatal(err)
			}
		}
	}
	refused := h.r.Stats.DialogueRefused
	msgs = h.reply(1, line, trade)
	m, _ := first[*proto.DialogueMessage](msgs)
	again, _ := first[*proto.Dialogue](msgs)
	if h.r.Stats.DialogueRefused != refused+1 || m == nil || m.Note != proto.DialogueNoteNotNow ||
		again == nil || slices.Contains(again.Options, "Here, have a flint.") || e.items.Count(items.Get("stone")) != 0 {
		t.Errorf("refused trade: %+v, %+v", m, again)
	}

	// Replies when not talking at all are late, not unfair; talk_to something that isn't an NPC is.
	h.intent(1, &proto.DialogueReply{Step: e.talkStep, Close: true})
	h.r.Step()
	h.reply(1, again, 1)
	talkInvalid := h.r.Stats.TalkInvalid
	h.intent(1, &proto.TalkTo{Entity: uint32(e.id)})
	h.r.Step()
	if h.r.Stats.TalkInvalid != talkInvalid+1 {
		t.Error("talking to yourself wasn't invalid")
	}
}

func TestTalkingFromTooFarAwayIsInvalid(t *testing.T) {
	h, _, npc := talkHarness(t)
	h.join(1, "Grug")
	e := h.entity(1)
	h.r.grid.remove(h.r, e)
	e.pos = navmesh.Vec3{X: npc.pos.X + h.r.cfg.MaxClickDistance + 1, Y: npc.pos.Y, Z: npc.pos.Z}
	h.r.grid.insert(h.r, e)
	h.intent(1, &proto.TalkTo{Entity: uint32(npc.id)})
	h.r.Step()
	if h.r.Stats.TalkInvalid != 1 || e.goal.kind != goalNone {
		t.Errorf("talk from %v m: %d invalid", e.pos.Dist(npc.pos), h.r.Stats.TalkInvalid)
	}
}

func TestDialogueNeedsItsHooks(t *testing.T) {
	c, rf := testData(t)
	cfg := ConfigFor(c)
	cfg.Dialogue = testDialogue(t)
	cfg.Quests = nil // no quest engine, so nothing registers QuestHooks
	bare := *rf
	bare.NPCs = nil // the greybox's own NPCs aren't in the test dialogue
	_, err := New(&bare, cfg)
	for _, want := range []string{"uses quests", `check "test_secret"`, `action "test_bonus"`, "text {task}"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("New without hooks: %v, want %q", err, want)
		}
	}
}

func TestTheDevNPCCommand(t *testing.T) {
	h, _, _ := talkHarness(t)
	h.r.cfg.DevCommands = true
	h.join(1, "Grug")
	e := h.entity(1)
	h.intent(1, &proto.ChatSay{Text: "::npc test_elder"})
	h.intent(1, &proto.ChatSay{Text: "::npc nobody"})
	h.r.Step()
	var added *proto.EntityEnter
	for _, m := range all[*proto.EntityEnter](h.clients[1].take()) {
		if m.Kind == proto.EntityKindNPC {
			added = m
		}
	}
	if added == nil || h.r.devNPCs != 1 {
		t.Fatalf("::npc added %+v (%d)", added, h.r.devNPCs)
	}
	npc := h.r.get(EntityID(added.Entity))
	if !h.r.inReach(e, npc.pos) || npc.npc.yaw != 128 {
		t.Errorf("dev NPC at %v facing %d", npc.pos, npc.npc.yaw)
	}
	if line := h.talk(1, npc); line.Name != "Test Elder" {
		t.Errorf("talking to the dev NPC: %+v", line)
	}
}

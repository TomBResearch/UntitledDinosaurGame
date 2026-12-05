package region

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/content"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/dialogue"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/navmesh"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/quest"
)

// Quests through real conversations: the region's own quest engine wired to dialogue as New does it
// (questDialogue), with no fake hooks. Test Grug and his dialogue are in
// server/internal/quest/testdata/{npcs,dialogue}; the quests are the test quests (quests_test.go).
//   - test_talks: Grug's "Need help?" starts it; stage 1 is a talk stage naming his "ask_feast"
//     option, stage 2 a bring stage (2 bones); a Lungfish and 1 quest point.

// grugDialogue is Test Grug and his dialogue.
func grugDialogue(t testing.TB, c *content.Content) *dialogue.Catalog {
	t.Helper()
	var df dialogue.File
	var nf dialogue.NPCFile
	for path, into := range map[string]any{
		"../quest/testdata/dialogue/test_grug.json": &df,
		"../quest/testdata/npcs/test_grug.json":     &nf,
	} {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.DisallowUnknownFields()
		if err := dec.Decode(into); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
	}
	skill := func(id string) bool { _, ok := c.SkillSet.Index(id); return ok }
	cat, problems := dialogue.NewCatalog(
		[]dialogue.NamedFile{{Name: "dialogue/test_grug.json", File: df}},
		[]dialogue.NamedNPCFile{{Name: "npcs/test_grug.json", File: nf}},
		dialogue.Content{Items: c.Items, Skill: skill, MaxLevel: c.Progression.MaxLevel})
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	return cat
}

// grugHarness has Test Grug 8 m east of the spawn, facing it, with the test quests and his dialogue
// in the config before New (so New wires them together), and a saver.
func grugHarness(t *testing.T) (*harness, *content.Content, *entity) {
	t.Helper()
	c, rf := testData(t)
	bare := *rf
	bare.ResourceNodes, bare.CreatureSpawns = nil, nil
	bare.QuestAreas = append([]navmesh.QuestArea{testDen, testGlade}, rf.QuestAreas...)
	at := rf.PlayerSpawns[0]
	at.X += 8
	bare.NPCs = []navmesh.NPC{{NPCID: "test_grug", Pos: at, Yaw: 1.5707963}}
	cfg := ConfigFor(c)
	cfg.Seed = 1
	cfg.Quests = testQuests(t, c)
	cfg.Dialogue = grugDialogue(t, c)
	cfg.Saver = &fakeSaver{}
	r, err := New(&bare, cfg)
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, r: r, mesh: rf.Mesh, hz: c.Progression.Server.TickHz,
		speed:   uint32(math.Round(c.Progression.Movement.WalkSpeed * 100)),
		clients: map[SessionID]*fakeClient{}, ids: map[SessionID]EntityID{}}
	var grug *entity
	for i := range r.ents {
		if r.ents[i].npc != nil {
			grug = &r.ents[i]
		}
	}
	if grug == nil {
		t.Fatal("no Test Grug")
	}
	return h, c, grug
}

// talkFully asks to talk to Grug and steps until his first line arrives, returning everything that
// came with it (talk only returns the line).
func (h *harness) talkFully(s SessionID, npc *entity) (*proto.Dialogue, []proto.Message) {
	h.t.Helper()
	h.intent(s, &proto.TalkTo{Entity: uint32(npc.id)})
	var got []proto.Message
	var line *proto.Dialogue
	h.stepUntil(10*h.hz, "dialogue", func() bool {
		got = append(got, h.clients[s].take()...)
		m, ok := first[*proto.Dialogue](got)
		line = m
		return ok
	})
	return line, got
}

func TestAQuestThroughRealDialogue(t *testing.T) {
	h, c, grug := grugHarness(t)
	h.joinQuester(1, c, false, nil, 0)
	me := h.ids[1]
	stage := func() int { return h.r.QuestStage(me, "test_talks") }

	// "Need help?" starts the quest. Picking it doesn't also finish stage 1, though that's a talk
	// stage for Grug: only his "ask_feast" option does that.
	line := h.talk(1, grug)
	if line.Text != "Grug here." || len(line.Options) != 4 || line.Options[0] != "Need help?" {
		t.Fatalf("opening line %+v", line)
	}
	msgs := h.reply(1, line, 1)
	if ch := questChanges(msgs); len(ch) != 1 || ch[0] != (proto.QuestState{QuestID: "test_talks", Stage: 1}) || stage() != 1 {
		t.Fatalf("starting: changes %+v, stage %d", ch, stage())
	}
	next, ok := first[*proto.Dialogue](msgs)
	if !ok || next.Text != "Good. Talk to Grug again." {
		t.Fatalf("after starting: %+v", msgs)
	}
	if _, ok := first[*proto.DialogueClosed](h.reply(1, next, 0)); !ok {
		t.Fatal("the conversation should end")
	}

	// Talking again opens on his stage-1 line. Just talking doesn't move a talk stage that names an
	// option; picking the option does.
	line = h.talk(1, grug)
	if line.Text != "Yes?" || stage() != 1 {
		t.Fatalf("stage 1 line %+v, stage %d", line, stage())
	}
	msgs = h.reply(1, line, 1)
	if ch := questChanges(msgs); len(ch) != 1 || ch[0].Stage != 2 || stage() != 2 {
		t.Fatalf("ask_feast: changes %+v, stage %d", ch, stage())
	}
	if next, ok = first[*proto.Dialogue](msgs); !ok || next.Text != "Bring Grug 2 bones." {
		t.Fatalf("after ask_feast: %+v", msgs)
	}
	h.reply(1, next, 0)

	// Without the bones, talking doesn't move the bring stage on.
	line = h.talk(1, grug)
	if line.Text != "Where Grug's bones?" || stage() != 2 {
		t.Fatalf("no bones: line %+v, stage %d", line, stage())
	}
	h.reply(1, line, 0)

	// With them, starting to talk takes them and finishes the quest, before his first line is
	// chosen: so it's the one for a finished quest.
	h.hand(1, c, "bones", 3)
	h.clients[1].take()
	line, msgs = h.talkFully(1, grug)
	done, ok := first[*proto.QuestComplete](msgs)
	if !ok || done.QuestID != "test_talks" || done.QuestPoints != 1 || stage() != quest.Done {
		t.Fatalf("bring: %+v, stage %d", msgs, stage())
	}
	if line.Text != "Feast was good." {
		t.Errorf("line after finishing %+v", line)
	}
	e := h.entity(1)
	if n := e.items.Count(c.Items.Get("bones")); n != 1 {
		t.Errorf("%d bones left, want 1 (2 taken)", n)
	}
	if n := e.items.Count(c.Items.Get("lungfish")); n != 1 {
		t.Errorf("%d lungfish, want the reward's 1", n)
	}
	if h.r.Stats.QuestsStarted != 1 || h.r.Stats.QuestsCompleted != 1 {
		t.Errorf("stats %+v", h.r.Stats)
	}
}

func TestDialogueThatCantStartAQuestSaysWhy(t *testing.T) {
	h, c, grug := grugHarness(t)
	h.joinQuester(1, c, false, nil, 0)
	me := h.ids[1]
	line := h.talk(1, grug)
	for _, tc := range []struct {
		option uint8
		quest  string
		want   proto.QuestMessage
	}{
		{2, "test_premium", proto.QuestMessage{Note: proto.QuestNoteNeedsPremium, QuestID: "test_premium"}},
		{3, "test_errand", proto.QuestMessage{Note: proto.QuestNoteNeedsLevel, QuestID: "test_errand", Skill: "lumberjacking", Level: 5}},
	} {
		msgs := h.reply(1, line, tc.option)
		m, ok := first[*proto.QuestMessage](msgs)
		if !ok || *m != tc.want {
			t.Errorf("option %d: quest message %+v, want %+v", tc.option, m, tc.want)
		}
		// Nothing happened, and the line is shown again (a new step) with what can be picked now.
		again, ok := first[*proto.Dialogue](msgs)
		if !ok || again.Text != line.Text || again.Step == line.Step || h.r.QuestStage(me, tc.quest) != 0 {
			t.Fatalf("option %d: %+v", tc.option, msgs)
		}
		line = again
	}
}

func TestQuestHooksAreOnlyRegisteredWithQuests(t *testing.T) {
	h, _, _ := grugHarness(t)
	if _, ok := h.r.hooks.Quests.(questDialogue); !ok || len(h.r.hooks.Listeners) != 1 {
		t.Errorf("hooks %+v", h.r.hooks)
	}
	// A config that brings its own quest hooks (dialogue_test.go's fake) keeps them.
	th, q, _ := talkHarness(t)
	if th.r.hooks.Quests != QuestHooks(q) || len(th.r.hooks.Listeners) != 1 {
		t.Errorf("own hooks replaced: %+v", th.r.hooks)
	}
}

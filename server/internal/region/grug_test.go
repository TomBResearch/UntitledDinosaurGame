package region

import (
	"fmt"
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/content"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/navmesh"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/persist"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/quest"
)

// Grug's Cave Problem (data/quests/grugs_cave_problem.json, docs/design/quests.md), played on the
// real greybox with the real data: Grug at the cave mouth (an NpcMarker), his dialogue, the 3 small
// raptors in his cave (a SpawnPoint) and the cave's QuestTrigger, grugs_cave. Nothing is faked: the
// player walks, fights with the bone club, picks up the bones and talks to Grug through intents.

const grugsQuest = "grugs_cave_problem"

// grugQuestHarness is the whole greybox, as the world runs it, with a saver; and Grug.
func grugQuestHarness(t *testing.T) (*harness, *content.Content, *fakeSaver, *entity) {
	t.Helper()
	c, rf := testData(t)
	h := harnessFor(t, c, rf)
	f := &fakeSaver{}
	h.r.cfg.Saver = f
	for i := range h.r.ents {
		if n := &h.r.ents[i]; n.npc != nil && n.npc.def.ID == "grug" {
			return h, c, f, n
		}
	}
	t.Fatal("no Grug in the greybox")
	return nil, nil, nil, nil
}

// joinGrugPlayer joins a saved character with the starting kit, these combat levels (so the fights
// are short), a bank and these quests, standing 1.5 m in front of Grug.
func (h *harness) joinGrugPlayer(s SessionID, c *content.Content, grug *entity, level int, quests []persist.Quest, bank *item.Bank) *fakeClient {
	h.t.Helper()
	items := c.Items.Start()
	if bank == nil {
		bank = c.Items.NewBank()
	}
	cl := &fakeClient{t: h.t, r: h.r}
	h.clients[s] = cl
	h.send(Input{Kind: InputJoin, Session: s, Client: cl, Name: "Ugg", Character: fmt.Sprintf("char-g%d", s), Lease: fmt.Sprintf("lease-g%d", s),
		HP: persist.HPFull, Items: &items, Bank: bank, XP: combatXP(c, level), AutoRetaliate: true, Quests: quests})
	h.r.Step()
	w, ok := first[*proto.Welcome](cl.take())
	if !ok {
		h.t.Fatal("no welcome")
	}
	h.ids[s] = EntityID(w.Entity)
	h.place(s, h.inFrontOf(grug))
	return cl
}

// inFrontOf is the ground 1.5 m south of Grug (his front), at his height: h.ground would find the
// plateau above the cave.
func (h *harness) inFrontOf(grug *entity) navmesh.Vec3 {
	h.t.Helper()
	loc, ok := h.mesh.ClosestPoint(navmesh.Vec3{X: grug.pos.X, Y: grug.pos.Y, Z: grug.pos.Z + 1.5}, 2)
	if !ok {
		h.t.Fatal("no ground in front of Grug")
	}
	return loc.Pos
}

// caveRaptors are the live small raptors inside Grug's cave.
func (h *harness) caveRaptors() []*entity {
	var out []*entity
	for _, r := range h.raptors() {
		if h.r.inArea("grugs_cave", r.pos) {
			out = append(out, r)
		}
	}
	return out
}

// lineOf is a line and its answers, for failure messages.
func lineOf(l *proto.Dialogue) string { return fmt.Sprintf("%q %q", l.Text, l.Options) }

func TestGrugsCaveProblemFromStartToFinish(t *testing.T) {
	h, c, saves, grug := grugQuestHarness(t)
	h.r.cfg.IdleTicks = 0
	cl := h.joinGrugPlayer(1, c, grug, 20, nil, nil)
	e := h.entity(1)
	me := e.id
	stage := func() int { return h.r.QuestStage(me, grugsQuest) }
	lungfish, bones, cape := c.Items.Get("lungfish"), c.Items.Get("bones"), c.Items.Get("fur_cape")
	if grug.name != "Grug" || grug.npc.yaw != 128 {
		t.Fatalf("Grug %q facing %d, want south (128)", grug.name, grug.npc.yaw)
	}
	if n := len(h.caveRaptors()); n != 3 {
		t.Fatalf("%d raptors in the cave, want 3", n)
	}

	// 1. Talk to Grug. Offering to help starts the quest, and he has fish for you.
	line := h.talk(1, grug)
	if line.Text != "Raptors in Grug's cave! Grug no sleep!" || len(line.Options) != 3 {
		t.Fatalf("opening line %s", lineOf(line))
	}
	msgs := h.reply(1, line, 1)
	if ch := questChanges(msgs); len(ch) != 1 || ch[0] != (proto.QuestState{QuestID: grugsQuest, Stage: 1}) {
		t.Fatalf("starting sent %+v", ch)
	}
	line, _ = first[*proto.Dialogue](msgs)
	line, _ = first[*proto.Dialogue](h.reply(1, line, 0))
	if line == nil || line.Text != "Take fish. Two fish. In case they bite." || len(line.Options) != 1 {
		t.Fatalf("the fish line: %+v", line)
	}
	// Walking off before taking them leaves stage 1, and talking again goes straight to the fish.
	h.intent(1, &proto.DialogueReply{Step: line.Step, Close: true})
	h.r.Step()
	if line = h.talk(1, grug); line.Text != "Take fish. Two fish. In case they bite." || stage() != 1 || e.items.Count(lungfish) != 0 {
		t.Fatalf("stage %d, line %s", stage(), lineOf(line))
	}
	msgs = h.reply(1, line, 1)
	if ch := questChanges(msgs); len(ch) != 1 || ch[0] != (proto.QuestState{QuestID: grugsQuest, Stage: 2}) || e.items.Count(lungfish) != 2 {
		t.Fatalf("taking the fish: changes %+v, %d lungfish", ch, e.items.Count(lungfish))
	}
	line, _ = first[*proto.Dialogue](msgs)
	if _, ok := first[*proto.DialogueClosed](h.reply(1, line, 0)); !ok {
		t.Fatal("the conversation should end after the eating tip")
	}

	// 2. A raptor killed outside the cave doesn't count.
	for _, r := range h.raptors() {
		if !h.r.inArea("grugs_cave", r.pos) {
			if r.moving {
				h.r.stop(r, true)
			}
			r.creature.hurtBy(e.key, 1)
			r.hp = 0
			h.r.die(r)
			break
		}
	}
	h.r.Step()
	if p := e.quests.Progress(grugsQuest); p != 0 || stage() != 2 {
		t.Fatalf("progress %d (stage %d) after a kill outside the cave", p, stage())
	}

	// The 3 in the cave do: walk in, club each one, and pick up its bones.
	h.wieldClub(1)
	for i := range 3 {
		raps := h.caveRaptors()
		if len(raps) == 0 {
			t.Fatalf("kill %d: no raptor left in the cave", i+1)
		}
		rid := raps[0].id
		cl.take()
		h.attack(1, rid)
		var drop *proto.GroundItem
		var got []proto.Message
		h.stepUntil(120*h.hz, "the cave raptor dying", func() bool {
			for _, m := range cl.take() {
				got = append(got, m)
				if g, ok := m.(*proto.GroundItem); ok && g.ItemID == "bones" {
					drop = g
				}
			}
			return drop != nil
		})
		if e.dead {
			t.Fatal("the raptors won")
		}
		want := proto.QuestState{QuestID: grugsQuest, Stage: 2, Progress: uint16(i + 1)}
		if i == 2 {
			want = proto.QuestState{QuestID: grugsQuest, Stage: 3}
		}
		if ch := questChanges(got); len(ch) != 1 || ch[0] != want {
			t.Fatalf("kill %d sent %+v, want %+v", i+1, ch, want)
		}
		h.intent(1, &proto.GroundTake{Entity: drop.Entity})
		h.stepUntil(30*h.hz, "picking up the bones", func() bool { return e.items.Count(bones) == int64(i+1) })
	}

	// 3. Bring Grug the 3 bones: he takes them as the conversation starts. 4. Talk to him to finish.
	h.moveTo(1, h.inFrontOf(grug))
	h.stepUntil(60*h.hz, "the walk back to Grug", func() bool { return !e.moving })
	cl.take()
	saves.take()
	crafting, _ := c.SkillSet.Index("crafting")
	before := e.skills.XP(crafting)
	line, msgs = h.talkFully(1, grug)
	if ch := questChanges(msgs); len(ch) != 1 || ch[0].Stage != 4 || e.items.Count(bones) != 0 {
		t.Fatalf("bringing the bones: changes %+v, %d bones left", ch, e.items.Count(bones))
	}
	if line.Text != "Bones! Raptors gone, and soup tonight!" || len(line.Options) != 1 {
		t.Fatalf("thanks line %s", lineOf(line))
	}
	msgs = h.reply(1, line, 1)
	done, ok := first[*proto.QuestComplete](msgs)
	if !ok || done.QuestID != grugsQuest || done.QuestPoints != 1 || done.Bank || done.Ground || stage() != quest.Done {
		t.Fatalf("quest_complete %+v, stage %d", done, stage())
	}
	if xp := e.skills.XP(crafting) - before; xp != 200 || e.items.Count(cape) != 1 || e.quests.Points() != 1 {
		t.Fatalf("rewards: %d Crafting XP, %d capes, %d quest points", xp, e.items.Count(cape), e.quests.Points())
	}
	if sv := saves.take(); len(sv) != 1 || len(sv[0].Quests) != 1 || sv[0].Quests[0].Stage != quest.Done {
		t.Fatalf("finishing should save at once: %+v", sv)
	}
	line, _ = first[*proto.Dialogue](msgs)
	if line == nil || line.Text != "Grug make cape from old fur. You take. Keep you warm. Now Grug sleep." {
		t.Fatalf("reward line %+v", line)
	}
	h.reply(1, line, 0)

	// Wear the cape: it's in the back slot, worth 1 defence, and everyone sees it.
	h.itemAction(1, proto.ItemContainerInventory, h.slotOf(1, "fur_cape"), "fur_cape", proto.ItemOptionEquip)
	h.r.Step()
	if s := e.items.Equipped(item.Back); s.Def != cape {
		t.Fatalf("back slot %+v", s)
	}
	worn := false
	for _, w := range all[*proto.WornChanged](cl.take()) {
		for _, id := range w.Worn {
			worn = worn || id == "fur_cape"
		}
	}
	if !worn {
		t.Fatal("no worn_changed with the cape")
	}

	// Done is done: talking again doesn't change the quest, and while he has his cape Grug offers no
	// other.
	line = h.talk(1, grug)
	if line.Text != "Cave quiet. Grug sleep like rock." || len(line.Options) != 1 || stage() != quest.Done || e.quests.Points() != 1 {
		t.Fatalf("after the quest: %s, stage %d", lineOf(line), stage())
	}
}

// Lose the Fur cape and Grug gives you another, but only once the quest is done and only if it's
// nowhere: not carried, worn or banked.
func TestGrugReplacesALostCape(t *testing.T) {
	h, c, _, grug := grugQuestHarness(t)
	cape := c.Items.Get("fur_cape")
	done := []persist.Quest{{Quest: grugsQuest, Stage: quest.Done}}
	banked := c.Items.NewBank()
	if err := banked.Add(cape, 1, item.ReasonTest, nil); err != nil {
		t.Fatal(err)
	}
	h.joinGrugPlayer(1, c, grug, 1, done, nil)    // lost it
	h.joinGrugPlayer(2, c, grug, 1, done, banked) // it's in the bank
	h.joinGrugPlayer(3, c, grug, 1, nil, nil)     // never did the quest

	if line := h.talk(2, grug); len(line.Options) != 1 {
		t.Errorf("a banked cape: %s", lineOf(line))
	}
	if line := h.talk(3, grug); line.Text != "Raptors in Grug's cave! Grug no sleep!" {
		t.Errorf("before the quest: %s", lineOf(line))
	}
	line := h.talk(1, grug)
	if len(line.Options) != 2 || line.Options[0] != "I lost my fur cape." {
		t.Fatalf("a lost cape: %s", lineOf(line))
	}
	msgs := h.reply(1, line, 1)
	e := h.entity(1)
	next, _ := first[*proto.Dialogue](msgs)
	if e.items.Count(cape) != 1 || next == nil || next.Text != "Lost? Grug have lots of old fur. Here. No lose this one!" {
		t.Fatalf("%d capes, then %+v", e.items.Count(cape), next)
	}
	h.reply(1, next, 0)
	if line = h.talk(1, grug); len(line.Options) != 1 {
		t.Errorf("a second cape offered: %s", lineOf(line))
	}
}

// The cave's raptors stay in the cave as they wander, so its kills are the quest's.
func TestGrugsRaptorsStayInTheCave(t *testing.T) {
	h, _, _, _ := grugQuestHarness(t)
	for range 10 * 60 * h.hz {
		h.r.Step()
		for _, r := range h.raptors() {
			home := h.home(r)
			if h.r.inArea("grugs_cave", home) && !h.r.inArea("grugs_cave", r.pos) {
				t.Fatalf("tick %d: a cave raptor wandered out to %v", h.r.tick, r.pos)
			}
		}
	}
}

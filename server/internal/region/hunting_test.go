package region

import (
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/content"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/hunting"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/persist"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// Hunting tasks through Region.Step on the greybox's real creatures (docs/architecture/world-server.md,
// "Hunting"; the numbers are data/hunting.json's). The catalog's own rules are tested in the hunting
// package.

// huntSkill is the Hunting skill's index.
func (h *harness) huntSkill() int { return h.r.cfg.Hunting.Skill }

// huntXP is player s's Hunting XP.
func (h *harness) huntXP(s SessionID) int64 { return h.entity(s).skills.XP(h.huntSkill()) }

// killOf kills a live creature of this type, s1 doing dmg1 damage and s2 (if not 0) dmg2, then steps
// once. The one who did the most gets the drops.
func (h *harness) killOf(typeID string, s1 SessionID, dmg1 int, s2 SessionID, dmg2 int) {
	h.t.Helper()
	cs := h.creatures(typeID)
	if len(cs) == 0 {
		h.t.Fatalf("no live %s", typeID)
	}
	c := cs[0]
	c.creature.hurtBy(h.entity(s1).key, dmg1)
	if s2 != 0 {
		c.creature.hurtBy(h.entity(s2).key, dmg2)
	}
	c.hp = 0
	h.r.die(c)
	h.r.Step()
	if len(h.creatures(typeID)) == 0 {
		h.steps(int(h.r.cfg.Creatures.Get(typeID).RespawnTicks)) // so the next kill has one
	}
}

// combatXP is XP for a combat level of about 3*level: level in Strength, Defence and Hitpoints.
func combatXP(c *content.Content, level int) map[string]int64 {
	xp := c.XP.XPForLevel(level)
	return map[string]int64{"strength": xp, "defence": xp, "hitpoints": xp}
}

// A task is picked from the creatures your Hunting and combat levels qualify for, with a kill count
// in the creature's range, and you're told (hunt_state). You get one task at a time.
func TestAHuntingTaskIsPickedByLevel(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	cl := h.joinFighter(1, c, nil)
	cl.take()
	e := h.entity(1)
	assign := func() huntResult {
		e.hunt.Creature, e.hunt.KillsLeft = "", 0
		return h.r.huntAssign(e)
	}

	// A new player: never the matriarch (Hunting 30, combat 60).
	seen := map[string]int{}
	for range 200 {
		res := assign()
		o := h.r.cfg.Hunting.Get(res.Creature)
		if res.Note != proto.HuntNoteAssigned || o == nil || res.Amount < o.MinKills || res.Amount > o.MaxKills {
			t.Fatalf("assigned %+v", res)
		}
		seen[res.Creature]++
	}
	if seen["raptor_matriarch"] != 0 || seen["small_raptor"] == 0 || seen["protoceratops"] == 0 {
		t.Fatalf("a new player's tasks: %v", seen)
	}
	h.r.Step()
	if st, ok := first[*proto.HuntState](cl.take()); !ok || st.Creature == "" || st.KillsLeft == 0 {
		t.Fatalf("hunt_state %+v (%v)", st, ok)
	}

	// One task at a time: asking again just says what it is.
	before := e.hunt
	if res := h.r.huntAssign(e); res.Note != proto.HuntNoteHasTask || res.Creature != before.Creature ||
		res.Amount != before.KillsLeft || e.hunt != before {
		t.Fatalf("a second task: %+v, task now %+v", res, e.hunt)
	}

	// Hunting 30 alone isn't enough for the matriarch; with combat 60 too she comes up.
	h.setLevel(c, 1, "hunting", 30)
	e.combatLevel = h.r.cfg.Combat.PlayerLevel(&e.skills)
	for range 100 {
		if res := assign(); res.Creature == "raptor_matriarch" {
			t.Fatalf("the matriarch at combat level %d", e.combatLevel)
		}
	}
	e.skills.Load(combatXP(c, 20))
	h.setLevel(c, 1, "hunting", 30)
	e.combatLevel = h.r.cfg.Combat.PlayerLevel(&e.skills)
	if e.combatLevel < 60 {
		t.Fatalf("combat level %d", e.combatLevel)
	}
	seen = map[string]int{}
	for range 300 {
		res := assign()
		seen[res.Creature]++
		if res.Creature == "raptor_matriarch" && (res.Amount < 3 || res.Amount > 5) {
			t.Fatalf("the matriarch %d times", res.Amount)
		}
	}
	if seen["raptor_matriarch"] == 0 || seen["small_raptor"] == 0 || seen["protoceratops"] == 0 {
		t.Fatalf("a qualified player's tasks: %v", seen)
	}
	if h.r.Stats.HuntTasksGiven != 600 {
		t.Fatalf("%d tasks given", h.r.Stats.HuntTasksGiven)
	}
}

// Each kill of your task's creature gives Hunting XP equal to its max HP, on top of combat XP, and
// counts down the task. Other creatures give none, and a kill counts only for whoever gets the drops.
func TestHuntingXPIsForTheTaskCreatureAndTheDropOwner(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.joinFighter(1, c, nil)
	other := &fakeClient{t: h.t, r: h.r}
	h.clients[2] = other
	h.send(Input{Kind: InputJoin, Session: 2, Client: other, Name: "Ugg", Character: "char-2", Lease: "lease-2",
		HP: persist.HPFull, XP: map[string]int64{"hitpoints": 1805}, AutoRetaliate: true})
	h.r.Step()
	w, _ := first[*proto.Welcome](other.take())
	h.ids[2] = EntityID(w.Entity)
	cl := h.clients[1]
	cl.take()
	// Entities are fetched afresh after each kill: respawns can move them.
	h.entity(1).hunt = hunting.Task{Creature: "small_raptor", KillsLeft: 20}
	h.entity(2).hunt = hunting.Task{Creature: "small_raptor", KillsLeft: 20}

	h.killOf("small_raptor", 1, 5, 0, 0)
	msgs := cl.take()
	if got := h.huntXP(1); got != 30 {
		t.Fatalf("Hunting XP %d after a raptor, want its 30 HP", got)
	}
	if st, ok := first[*proto.HuntState](msgs); !ok || st.Creature != "small_raptor" || st.KillsLeft != 19 {
		t.Fatalf("hunt_state %+v (%v)", st, ok)
	}
	if xp := all[*proto.XPGained](msgs); len(xp) != 1 || int(xp[0].Skill) != h.huntSkill() || xp[0].Amount != 30 {
		t.Fatalf("xp_gained %+v", xp)
	}

	// Not the task's creature: nothing.
	h.killOf("protoceratops", 1, 5, 0, 0)
	if h.huntXP(1) != 30 || h.entity(1).hunt.KillsLeft != 19 {
		t.Fatalf("a Protoceratops counted: XP %d, task %+v", h.huntXP(1), h.entity(1).hunt)
	}

	// Both hit it: only the one who did the most (and gets the drops) counts it.
	h.killOf("small_raptor", 1, 2, 2, 9)
	if h.huntXP(1) != 30 || h.entity(1).hunt.KillsLeft != 19 {
		t.Fatalf("the helper counted it: XP %d, task %+v", h.huntXP(1), h.entity(1).hunt)
	}
	if h.huntXP(2) != 30 || h.entity(2).hunt.KillsLeft != 19 {
		t.Fatalf("the drop owner didn't: XP %d, task %+v", h.huntXP(2), h.entity(2).hunt)
	}

	// No task: no Hunting XP.
	h.entity(1).hunt = hunting.Task{}
	h.killOf("small_raptor", 1, 5, 0, 0)
	if h.huntXP(1) != 30 {
		t.Fatalf("Hunting XP %d without a task", h.huntXP(1))
	}
	if h.r.Stats.HuntKills != 2 {
		t.Fatalf("%d task kills", h.r.Stats.HuntKills)
	}
}

// The last kill finishes the task: 10 Hunt points and one more on the streak, and 50 for every 10th
// task in a row.
func TestFinishingAHuntingTaskGivesPoints(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	cl := h.joinFighter(1, c, nil)
	cl.take()
	e := h.entity(1)
	e.hunt = hunting.Task{Creature: "protoceratops", KillsLeft: 1, Points: 5, Streak: 8}

	h.killOf("protoceratops", 1, 5, 0, 0)
	e = h.entity(1) // a respawn can move the entities
	msgs := cl.take()
	if want := (hunting.Task{Points: 15, Streak: 9}); e.hunt != want {
		t.Fatalf("after the 9th task: %+v, want %+v", e.hunt, want)
	}
	if m, ok := first[*proto.HuntMessage](msgs); !ok || m.Note != proto.HuntNoteCompleted || m.Amount != 10 {
		t.Fatalf("hunt_message %+v (%v)", m, ok)
	}
	if st, ok := first[*proto.HuntState](msgs); !ok || st.Creature != "" || st.KillsLeft != 0 || st.Points != 15 || st.Streak != 9 {
		t.Fatalf("hunt_state %+v (%v)", st, ok)
	}
	if h.huntXP(1) != 40 {
		t.Fatalf("Hunting XP %d for the last kill, want 40", h.huntXP(1))
	}

	// The 10th in a row.
	e.hunt.Creature, e.hunt.KillsLeft = "protoceratops", 1
	h.killOf("protoceratops", 1, 5, 0, 0)
	e = h.entity(1) // a respawn can move the entities
	if want := (hunting.Task{Points: 65, Streak: 10}); e.hunt != want {
		t.Fatalf("after the 10th task: %+v, want %+v", e.hunt, want)
	}
	if m, _ := first[*proto.HuntMessage](cl.take()); m.Amount != 50 {
		t.Fatalf("the 10th task gave %d points, want 50", m.Amount)
	}
	// The 11th is back to 10.
	e.hunt.Creature, e.hunt.KillsLeft = "protoceratops", 1
	h.killOf("protoceratops", 1, 5, 0, 0)
	e = h.entity(1) // a respawn can move the entities
	if e.hunt.Points != 75 || e.hunt.Streak != 11 || h.r.Stats.HuntTasksDone != 3 {
		t.Fatalf("after the 11th task: %+v", e.hunt)
	}
}

// A skip costs 30 points and resets the streak. It's refused with too few points, and without a task.
func TestSkippingAHuntingTask(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	cl := h.joinFighter(1, c, nil)
	cl.take()
	e := h.entity(1)

	if res := h.r.huntSkip(e); res.Note != proto.HuntNoteNoTask {
		t.Fatalf("skipping no task: %+v", res)
	}
	if res := h.r.huntCheck(e); res.Note != proto.HuntNoteNoTask {
		t.Fatalf("checking no task: %+v", res)
	}
	task := hunting.Task{Creature: "small_raptor", KillsLeft: 12, Points: 29, Streak: 4}
	e.hunt = task
	if res := h.r.huntCheck(e); res.Note != proto.HuntNoteHasTask || res.Creature != "small_raptor" || res.Amount != 12 {
		t.Fatalf("checking: %+v", res)
	}
	if res := h.r.huntSkip(e); res.Note != proto.HuntNoteSkipTooFewPoints || res.Amount != 30 || e.hunt != task {
		t.Fatalf("skipping with 29 points: %+v, task now %+v", res, e.hunt)
	}
	h.r.Step()
	if _, ok := first[*proto.HuntState](cl.take()); ok {
		t.Fatal("a refused skip sent hunt_state")
	}
	e.hunt.Points = 31
	if res := h.r.huntSkip(e); res.Note != proto.HuntNoteSkipped || res.Creature != "small_raptor" || res.Amount != 30 {
		t.Fatalf("skipping with 31 points: %+v", res)
	}
	if want := (hunting.Task{Points: 1}); e.hunt != want {
		t.Fatalf("after the skip: %+v, want %+v", e.hunt, want)
	}
	h.r.Step()
	if st, ok := first[*proto.HuntState](cl.take()); !ok || st.Creature != "" || st.Points != 1 || st.Streak != 0 {
		t.Fatalf("hunt_state %+v (%v)", st, ok)
	}
	if h.r.Stats.HuntTasksSkipped != 1 {
		t.Fatalf("%d skips", h.r.Stats.HuntTasksSkipped)
	}
}

// gate makes creature e need a Hunting level, with a copy of its type: test data only, since no
// real creature needs one yet.
func gate(e *entity, level int) {
	d := *e.creature.def
	d.HuntingLevel = level
	e.creature.def = &d
}

// A creature that needs a Hunting level can't be attacked (clicked, leapt at or struck with key 2) or
// damaged below it, and you're told the level. At the level it's an ordinary fight.
func TestACreatureCanNeedAHuntingLevel(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.r.cfg.IdleTicks = 0
	cl := h.joinFighter(1, c, nil)
	id := h.besideRaptor(1)
	rap := h.r.get(id)
	gate(rap, 40)
	h.setLevel(c, 1, "hunting", 39)
	cl.take()

	h.attack(1, id)
	h.r.Step()
	msgs := cl.take()
	if m, ok := first[*proto.HuntMessage](msgs); !ok || m.Note != proto.HuntNoteLevelTooLow || m.Creature != "small_raptor" || m.Amount != 40 {
		t.Fatalf("hunt_message %+v (%v)", m, ok)
	}
	if h.entity(1).target != 0 {
		t.Fatal("the attack started")
	}
	// Leap (key 2 with bare hands) is refused the same way.
	h.place(1, h.ground(rap.pos.X+5, rap.pos.Z))
	h.useAbility(1, 2, id, rap.pos)
	h.r.Step()
	if m, ok := first[*proto.HuntMessage](cl.take()); !ok || m.Note != proto.HuntNoteLevelTooLow || h.entity(1).target != 0 {
		t.Fatalf("leap: hunt_message %+v (%v), target %d", m, ok, h.entity(1).target)
	}
	// Damage from anywhere else (a splash, a bleed) does nothing.
	hp := rap.hp
	h.r.damage(rap, h.entity(1), 5)
	if rap.hp != hp {
		t.Fatalf("HP %d after a hit, want %d", rap.hp, hp)
	}
	// It attacks you: you don't fight back on your own.
	h.r.damage(h.entity(1), rap, 1)
	if h.entity(1).target != 0 {
		t.Fatal("auto-retaliate attacked it")
	}
	if h.r.Stats.HuntGated != 2 {
		t.Fatalf("%d refused attacks", h.r.Stats.HuntGated)
	}

	// At the level, it's an ordinary fight.
	h.setLevel(c, 1, "hunting", 40)
	h.r.damage(rap, h.entity(1), 5)
	if rap.hp != hp-5 {
		t.Fatalf("HP %d after a hit at the level, want %d", rap.hp, hp-5)
	}
	h.attack(1, id)
	h.r.Step()
	if h.entity(1).target != id {
		t.Fatal("the attack didn't start at the level")
	}
}

// The task, points and streak are loaded on join (and sent), saved when they change, and left out of
// saves when they didn't. A task whose creature tasks no longer name is dropped.
func TestTheHuntingTaskIsSavedAndLoaded(t *testing.T) {
	h, saver := saverHarness(t)
	join := func(s SessionID, character string, saved *persist.Hunting) []proto.Message {
		cl := &fakeClient{t: h.t, r: h.r}
		h.clients[s] = cl
		h.send(Input{Kind: InputJoin, Session: s, Client: cl, Name: "Grug", Character: character, Lease: "lease-" + character,
			HP: persist.HPFull, XP: map[string]int64{"hitpoints": 1805}, Hunting: saved})
		h.r.Step()
		msgs := cl.take()
		w, _ := first[*proto.Welcome](msgs)
		h.ids[s] = EntityID(w.Entity)
		return msgs
	}
	saved := &persist.Hunting{Creature: "protoceratops", KillsLeft: 7, Points: 120, Streak: 3}
	if st, ok := first[*proto.HuntState](join(1, "c1", saved)); !ok || st.Creature != "protoceratops" || st.KillsLeft != 7 ||
		st.Points != 120 || st.Streak != 3 {
		t.Fatalf("hunt_state on join %+v (%v)", st, ok)
	}
	e := h.entity(1)
	h.r.save(e, false) // put at a spawn point: saved at the first chance
	if sv := saver.take(); len(sv) != 1 || sv[0].Hunting != nil {
		t.Fatalf("first save %+v, want one without Hunting (unchanged since it was loaded)", sv)
	}
	h.r.save(e, false)
	if sv := saver.take(); len(sv) != 0 {
		t.Fatalf("saved %+v with nothing changed", sv)
	}
	e.hunt.KillsLeft--
	h.r.save(e, false)
	sv := saver.take()
	if len(sv) != 1 || sv[0].Hunting == nil || *sv[0].Hunting != (persist.Hunting{Creature: "protoceratops", KillsLeft: 6, Points: 120, Streak: 3}) {
		t.Fatalf("saves %+v", sv)
	}
	e.pos.X++ // something else changes: the Hunting state isn't in the save
	h.r.save(e, false)
	if sv = saver.take(); len(sv) != 1 || sv[0].Hunting != nil {
		t.Fatalf("saves %+v", sv)
	}

	// A creature tasks no longer name: no task, the points and streak kept.
	msgs := join(2, "c2", &persist.Hunting{Creature: "giant_snail", KillsLeft: 4, Points: 50, Streak: 2})
	if st, ok := first[*proto.HuntState](msgs); !ok || st.Creature != "" || st.KillsLeft != 0 || st.Points != 50 {
		t.Fatalf("hunt_state %+v (%v)", st, ok)
	}

	// Dev players are never saved, and start with nothing.
	dev := h.join(3, "Ugg")
	if st, ok := first[*proto.HuntState](dev.take()); !ok || *st != (proto.HuntState{}) {
		t.Fatalf("a dev player's hunt_state %+v (%v)", st, ok)
	}
}

// The "::task" dev command gives a dev player a task and "::task skip" skips it; a saved character's
// is just chat.
func TestTheTaskDevCommand(t *testing.T) {
	h, _ := saverHarness(t)
	h.r.cfg.DevCommands = true
	dev := h.join(1, "Ugg")
	dev.take()
	say := func(s SessionID, text string) {
		h.send(Input{Kind: InputIntent, Session: s, Msg: &proto.ChatSay{Text: text}})
		h.r.Step()
	}
	say(1, "::task")
	if m, ok := first[*proto.HuntMessage](dev.take()); !ok || m.Note != proto.HuntNoteAssigned || m.Amount < 15 {
		t.Fatalf("::task: %+v (%v)", m, ok)
	}
	say(1, "::task")
	if m, _ := first[*proto.HuntMessage](dev.take()); m.Note != proto.HuntNoteHasTask {
		t.Fatalf("::task again: %+v", m)
	}
	say(1, "::task skip")
	if m, _ := first[*proto.HuntMessage](dev.take()); m.Note != proto.HuntNoteSkipTooFewPoints || m.Amount != 30 {
		t.Fatalf("::task skip: %+v", m)
	}
	h.entity(1).hunt.Points = 30
	h.steps(int(h.r.cfg.ChatLimit.Burst) * h.hz)
	dev.take()
	say(1, "::task skip")
	if m, _ := first[*proto.HuntMessage](dev.take()); m.Note != proto.HuntNoteSkipped {
		t.Fatalf("::task skip with 30 points: %+v", m)
	}

	saved := quantise(h.ground(-6, 14))
	char := h.joinSaved(2, "c2", &saved, persist.HPFull)
	char.take()
	say(2, "::task")
	msgs := char.take()
	if _, ok := first[*proto.HuntMessage](msgs); ok || h.entity(2).hunt.Active() {
		t.Fatal("a saved character gave itself a task")
	}
}

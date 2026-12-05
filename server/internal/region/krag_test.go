package region

import (
	"fmt"
	"math"
	"slices"
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/content"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/hunting"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// Hunt Master Krag through real conversations: the greybox as exported (Krag placed at the spawn
// camp), his dialogue from data/dialogue/krag.json and Hunting's hooks as New registers them, with no
// fakes. The task rules themselves are tested in hunting_test.go.

// Krag's lines that don't name the task (data/dialogue/krag.json).
const (
	kragHello    = "Krag. Hunt Master. You want to hunt?"
	kragMore     = "What else?"
	kragNoTask   = "Left? You have no task. Ask for one."
	kragGo       = "Good. Go."
	kragSkipped  = "Done. Want another?"
	kragNoneLeft = "Nothing out there for you. Get stronger, then come back."
	kragAbout    = "Krag gives you prey and a count. Every kill of it teaches you Hunting. " +
		"Finish the count, earn Hunt points. Finish many in a row, earn more."
)

// kragMenu is his menu, with or without a task.
var kragMenu = []string{"Give me a task.", "How many are left?", "What is Hunting?", "Goodbye."}

// kragHarness is the greybox with its creatures and NPCs and a fighter (session 1) at the spawn, and
// Krag's entity id.
func kragHarness(t *testing.T) (*harness, *content.Content, EntityID) {
	t.Helper()
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.joinFighter(1, c, nil)
	return h, c, kragIn(t, h)
}

// kragIn finds Krag in the region.
func kragIn(t *testing.T, h *harness) EntityID {
	t.Helper()
	for i := range h.r.ents {
		if e := &h.r.ents[i]; e.id != 0 && e.npc != nil && e.npc.def.ID == "krag" {
			return e.id
		}
	}
	t.Fatal("no Krag in the greybox")
	return 0
}

// talkToKrag starts a conversation with Krag (looked up afresh: kills and respawns can move the
// entities in memory).
func (h *harness) talkToKrag(s SessionID, krag EntityID) *proto.Dialogue {
	h.t.Helper()
	h.steps(h.hz) // let the rate limits refill between conversations
	h.clients[s].take()
	return h.talk(s, h.r.get(krag))
}

// line expects a dialogue line in msgs, with this text (and these options, if any are given).
func expectLine(t *testing.T, msgs []proto.Message, text string, options ...string) *proto.Dialogue {
	t.Helper()
	line, ok := first[*proto.Dialogue](msgs)
	if !ok {
		t.Fatalf("no line, want %q: %+v", text, msgs)
	}
	if line.Text != text || (options != nil && !slices.Equal(line.Options, options)) {
		t.Fatalf("line %q %q, want %q %q", line.Text, line.Options, text, options)
	}
	return line
}

// taskLine is how Krag names player e's task in a line: format gets the creature's name and the
// kills left.
func (h *harness) taskLine(e *entity, format string) string {
	return fmt.Sprintf(format, h.r.cfg.Creatures.Get(e.hunt.Creature).Name, e.hunt.KillsLeft)
}

func TestKragStandsAtTheSpawnCamp(t *testing.T) {
	h, _, id := kragHarness(t)
	krag := h.r.get(id)
	if krag.kind != proto.EntityKindNPC || krag.name != "Hunt Master Krag" || krag.npc.def.Dialogue.ID != "krag" {
		t.Fatalf("Krag %+v", krag)
	}
	if d := krag.pos.DistXZ(h.r.spawns[0]); d > 15 {
		t.Errorf("Krag is %.1f m from the player spawn", d)
	}
	if _, ok := h.mesh.ClosestPoint(krag.pos, 0.5); !ok {
		t.Errorf("Krag at %v isn't on the ground", krag.pos)
	}
}

// Ask for a task: he gives one and says it; ask again and he reminds you; kill towards it and he
// counts down; finish it and you get the points, and he has a new one for you.
func TestAHuntingTaskFromKrag(t *testing.T) {
	h, c, krag := kragHarness(t)
	cl := h.clients[1]

	// No task: his menu, and "how many" says to ask for one.
	line := h.talkToKrag(1, krag)
	expectLine(t, []proto.Message{line}, kragHello, kragMenu...)
	line = expectLine(t, h.reply(1, line, 2), kragNoTask)
	line = expectLine(t, h.reply(1, line, 0), kragMore, kragMenu...)

	// Give me a task.
	msgs := h.reply(1, line, 1)
	e := h.entity(1)
	if !e.hunt.Active() || h.r.Stats.HuntTasksGiven != 1 {
		t.Fatalf("no task: %+v", e.hunt)
	}
	if st, ok := first[*proto.HuntState](msgs); !ok || st.Creature != e.hunt.Creature || int(st.KillsLeft) != e.hunt.KillsLeft {
		t.Fatalf("hunt_state %+v (%v)", st, ok)
	}
	if _, ok := first[*proto.HuntMessage](msgs); ok {
		t.Error("Krag says the task: no chat line too")
	}
	line = expectLine(t, msgs, h.taskLine(e, "%s. Kill %d. Then come back for more."))
	if len(line.Options) != 0 {
		t.Fatalf("options %q", line.Options)
	}
	if _, ok := first[*proto.DialogueClosed](h.reply(1, line, 0)); !ok {
		t.Fatal("the conversation should end")
	}
	task := e.hunt

	// Asking again reminds you, and changes nothing.
	line = h.talkToKrag(1, krag)
	expectLine(t, []proto.Message{line}, h.taskLine(e, "%s: %d left. Why aren't you hunting?"), kragMenu...)
	msgs = h.reply(1, line, 1)
	line = expectLine(t, msgs, h.taskLine(e, "You have one. %s, %d more. Finish it, or skip it."), "Skip it.", "I'll finish it.")
	if _, ok := first[*proto.HuntState](msgs); ok || h.entity(1).hunt != task || h.r.Stats.HuntTasksGiven != 1 {
		t.Fatalf("asking again changed the task: %+v", h.entity(1).hunt)
	}
	expectLine(t, h.reply(1, line, 2), kragGo)

	// Kill one: he counts it down.
	h.killOf(task.Creature, 1, 5, 0, 0)
	e = h.entity(1)
	if e.hunt.KillsLeft != task.KillsLeft-1 || h.huntXP(1) != hunting.XPFor(c.Creatures.Get(task.Creature)) {
		t.Fatalf("after a kill: %+v, Hunting XP %d", e.hunt, h.huntXP(1))
	}
	line = h.talkToKrag(1, krag)
	expectLine(t, h.reply(1, line, 2), h.taskLine(e, "%s: %d more to kill."), "Skip it.", "I'll finish it.")

	// Finish it (down to the last kill, then the kill): 10 Hunt points, and he's back to his menu.
	e.hunt.KillsLeft = 1
	cl.take()
	h.killOf(task.Creature, 1, 5, 0, 0)
	e = h.entity(1)
	m, ok := first[*proto.HuntMessage](cl.take())
	if !ok || m.Note != proto.HuntNoteCompleted || m.Amount != 10 || e.hunt != (hunting.Task{Points: 10, Streak: 1}) {
		t.Fatalf("finishing: %+v (%v), task %+v", m, ok, e.hunt)
	}
	line = h.talkToKrag(1, krag)
	expectLine(t, []proto.Message{line}, kragHello, kragMenu...)
	expectLine(t, h.reply(1, line, 1), h.taskLine(h.entity(1), "%s. Kill %d. Then come back for more."))
	if h.r.Stats.HuntTasksGiven != 2 || h.entity(1).hunt.Points != 10 {
		t.Fatalf("the second task: %+v", h.entity(1).hunt)
	}
}

// A skip costs 30 Hunt points and the streak, after a confirmation that says so. With too few points
// he refuses, and nothing changes.
func TestSkippingATaskAtKrag(t *testing.T) {
	h, _, krag := kragHarness(t)
	line := h.talkToKrag(1, krag)
	h.reply(1, line, 1) // Give me a task.
	e := h.entity(1)
	task := e.hunt

	// No points: the confirmation offers the skip, and he refuses it.
	line = h.talkToKrag(1, krag)
	line = expectLine(t, h.reply(1, line, 1), h.taskLine(e, "You have one. %s, %d more. Finish it, or skip it."))
	line = expectLine(t, h.reply(1, line, 1),
		"A skip costs 30 Hunt points, and your streak. You have 0. Skip it?", "Yes, skip it.", "No.")
	msgs := h.reply(1, line, 1)
	expectLine(t, msgs, "You have 0 Hunt points. A skip costs 30. Hunt more first.")
	if _, ok := first[*proto.HuntState](msgs); ok || h.entity(1).hunt != task || h.r.Stats.HuntTasksSkipped != 0 {
		t.Fatalf("a refused skip changed the task: %+v", h.entity(1).hunt)
	}

	// "No." changes nothing either.
	e.hunt.Points, e.hunt.Streak = 40, 3
	task = e.hunt
	line = h.talkToKrag(1, krag)
	line = expectLine(t, h.reply(1, line, 2), h.taskLine(e, "%s: %d more to kill."))
	line = expectLine(t, h.reply(1, line, 1),
		"A skip costs 30 Hunt points, and your streak. You have 40. Skip it?", "Yes, skip it.", "No.")
	expectLine(t, h.reply(1, line, 2), kragGo)
	if h.entity(1).hunt != task {
		t.Fatalf("\"No.\" changed the task: %+v", h.entity(1).hunt)
	}

	// With 40 points: skipped for 30, the streak reset, and he offers another.
	line = h.talkToKrag(1, krag)
	line = expectLine(t, h.reply(1, line, 2), h.taskLine(e, "%s: %d more to kill."))
	line = expectLine(t, h.reply(1, line, 1), "A skip costs 30 Hunt points, and your streak. You have 40. Skip it?")
	msgs = h.reply(1, line, 1)
	line = expectLine(t, msgs, kragSkipped, "Give me a task.", "Not now.")
	if e = h.entity(1); e.hunt != (hunting.Task{Points: 10}) || h.r.Stats.HuntTasksSkipped != 1 {
		t.Fatalf("after the skip: %+v", e.hunt)
	}
	if st, ok := first[*proto.HuntState](msgs); !ok || st.Creature != "" || st.Points != 10 || st.Streak != 0 {
		t.Fatalf("hunt_state %+v (%v)", st, ok)
	}
	expectLine(t, h.reply(1, line, 1), h.taskLine(h.entity(1), "%s. Kill %d. Then come back for more."))
	if !h.entity(1).hunt.Active() || h.r.Stats.HuntTasksGiven != 2 {
		t.Fatalf("no new task: %+v", h.entity(1).hunt)
	}
}

// The skip action refuses (saying why) unless hunting_can_skip holds, if something gets past the
// dialogue's own condition.
func TestKragsSkipActionRefusesWithoutThePoints(t *testing.T) {
	h, _, _ := kragHarness(t)
	e := h.entity(1)
	e.hunt = hunting.Task{Creature: "small_raptor", KillsLeft: 9, Points: 29}
	skip := h.r.hooks.Actions[huntActSkip]
	h.clients[1].take()
	if skip.CanDo(e.id) {
		t.Fatal("a skip with 29 points")
	}
	h.r.Step()
	if m, ok := first[*proto.HuntMessage](h.clients[1].take()); !ok || m.Note != proto.HuntNoteSkipTooFewPoints || m.Amount != 30 {
		t.Fatalf("hunt_message %+v (%v)", m, ok)
	}
	if e.hunt.Points = 30; !skip.CanDo(e.id) {
		t.Fatal("no skip with 30 points")
	}
	skip.Do(e.id)
	if e.hunt != (hunting.Task{}) {
		t.Fatalf("after the skip: %+v", e.hunt)
	}
}

// "What is Hunting?" explains, then he asks what else.
func TestKragExplainsHunting(t *testing.T) {
	h, _, krag := kragHarness(t)
	line := h.talkToKrag(1, krag)
	line = expectLine(t, h.reply(1, line, 3), kragAbout)
	expectLine(t, h.reply(1, line, 0), kragMore, kragMenu...)
	// With a task, it's the same, and back to the menu for a task.
	h.entity(1).hunt = hunting.Task{Creature: "protoceratops", KillsLeft: 7}
	line = h.talkToKrag(1, krag)
	line = expectLine(t, h.reply(1, line, 3), kragAbout)
	line = expectLine(t, h.reply(1, line, 0), kragMore, kragMenu...)
	// Goodbye.
	if _, ok := first[*proto.DialogueClosed](h.reply(1, line, 4)); !ok || h.entity(1).talk.npc != 0 {
		t.Fatal("goodbye should end the conversation")
	}
}

// With nothing you qualify for, he says so and gives nothing.
func TestKragWithNothingToGive(t *testing.T) {
	c, rf := testData(t)
	cfg := ConfigFor(c)
	only := *c.Hunting
	only.Options = slices.DeleteFunc(slices.Clone(only.Options), func(o hunting.Option) bool {
		return o.Creature.ID != "raptor_matriarch" // Hunting 30, combat 60
	})
	cfg.Hunting = &only
	cfg.Seed = 1
	bare := *rf
	bare.ResourceNodes, bare.CreatureSpawns = nil, nil
	r, err := New(&bare, cfg)
	if err != nil {
		t.Fatal(err)
	}
	h := &harness{t: t, r: r, mesh: rf.Mesh, hz: c.Progression.Server.TickHz,
		speed: uint32(math.Round(c.Progression.Movement.WalkSpeed * 100)), clients: map[SessionID]*fakeClient{}, ids: map[SessionID]EntityID{}}
	h.joinFighter(1, c, nil)
	line := h.talkToKrag(1, kragIn(t, h))
	expectLine(t, h.reply(1, line, 1), kragNoneLeft)
	if h.entity(1).hunt.Active() || r.Stats.HuntTasksGiven != 0 {
		t.Fatalf("a task: %+v", h.entity(1).hunt)
	}
}

// Hunting adds its hooks to copies of the config's maps, and keeps a name the config registered.
func TestHuntingKeepsTheConfigsHooks(t *testing.T) {
	c, rf := testData(t)
	cfg := ConfigFor(c)
	mine := func(EntityID) bool { return true }
	cfg.Hooks.Checks = map[string]func(EntityID) bool{huntHasTask: mine}
	r, err := New(rf, cfg)
	if err != nil {
		t.Fatal(err)
	}
	// Hunting's own hunting_has_task would say no for entity 0 (nobody); the config's says yes.
	if len(cfg.Hooks.Checks) != 1 || len(r.hooks.Checks) != 2 || r.hooks.Checks[huntCanSkip] == nil ||
		!r.hooks.Checks[huntHasTask](0) {
		t.Fatalf("config's %v, region's %v", cfg.Hooks.Checks, r.hooks.Checks)
	}
}

package region

import (
	"maps"
	"strconv"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/hunting"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/persist"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// Hunting tasks (docs/architecture/world-server.md, "Hunting"; the rules are docs/design/skills.md,
// "Hunting", and data/hunting.json). A player has at most one task: a creature and the kills left.
// Each kill of it, counted for the player who gets the drops, gives Hunting XP equal to its max HP;
// the last one gives Hunt points and adds to the streak. Skipping costs points and resets the streak.
// A creature can need a Hunting level to be damaged at all (combat.Creature.HuntingLevel).
//
// A Hunt Master (Krag, data/npcs/krag.json) gives, checks and skips tasks through dialogue, with the
// hooks registerHuntingHooks adds: huntAssign and huntSkip are its actions, and its checks and texts
// read the task. Each action returns a huntResult, which Krag's lines word; huntTell sends one as
// hunt_message instead, for what happens outside a conversation (a finished task, a gated creature).
// Any change to the task or points is sent to the player as hunt_state at once.

// huntResult is what a Hunting action did: Note says which, Creature is the task's creature id and
// Amount the kills (assigned, has_task) or points (completed, skipped, skip_too_few_points).
type huntResult struct {
	Note     proto.HuntNote
	Creature string
	Amount   int
}

// huntAssign gives player e a task, if they have none, picked at random from the ones their Hunting
// and combat levels qualify for. A player with a task gets has_task, and changes nothing.
func (r *Region) huntAssign(e *entity) huntResult {
	h := r.cfg.Hunting
	if h == nil {
		return huntResult{Note: proto.HuntNoteNoneEligible}
	}
	if e.hunt.Active() {
		return huntResult{Note: proto.HuntNoteHasTask, Creature: e.hunt.Creature, Amount: e.hunt.KillsLeft}
	}
	var o *hunting.Option
	o, r.huntScratch = h.Assign(&e.hunt, e.skills.Level(h.Skill), e.combatLevel, r.rng, r.huntScratch)
	if o == nil {
		return huntResult{Note: proto.HuntNoteNoneEligible}
	}
	r.Stats.HuntTasksGiven++
	r.sendHunt(e)
	return huntResult{Note: proto.HuntNoteAssigned, Creature: e.hunt.Creature, Amount: e.hunt.KillsLeft}
}

// huntCheck is player e's task: has_task with the kills left, or no_task.
func (r *Region) huntCheck(e *entity) huntResult {
	if !e.hunt.Active() {
		return huntResult{Note: proto.HuntNoteNoTask}
	}
	return huntResult{Note: proto.HuntNoteHasTask, Creature: e.hunt.Creature, Amount: e.hunt.KillsLeft}
}

// huntSkip ends player e's task for the skip cost in Hunt points, resetting their streak. It's
// refused (no_task, or skip_too_few_points with the cost) if they have no task or too few points.
func (r *Region) huntSkip(e *entity) huntResult {
	h := r.cfg.Hunting
	if h == nil || !e.hunt.Active() {
		return huntResult{Note: proto.HuntNoteNoTask}
	}
	creature := e.hunt.Creature
	if !h.Skip(&e.hunt) {
		return huntResult{Note: proto.HuntNoteSkipTooFewPoints, Creature: creature, Amount: h.SkipCost}
	}
	r.Stats.HuntTasksSkipped++
	r.sendHunt(e)
	return huntResult{Note: proto.HuntNoteSkipped, Creature: creature, Amount: h.SkipCost}
}

// The names Hunting registers for dialogue (data/dialogue/krag.json).
const (
	// Checks.
	huntHasTask = "hunting_has_task" // the player has a task
	huntCanSkip = "hunting_can_skip" // the player has a task and the points to skip it
	// Actions. Assign never refuses: it does nothing for a player with a task or with nothing they
	// qualify for, and the dialogue says which by checking hunting_has_task after it. Skip refuses,
	// with a hunt_message saying why, unless hunting_can_skip holds.
	huntActAssign = "hunting_assign"
	huntActSkip   = "hunting_skip"
	// Texts. Without a task the creature is "" and the kills 0.
	huntTextCreature  = "hunting_creature"   // the task's creature's name ("Small raptor")
	huntTextKillsLeft = "hunting_kills_left" // the kills left
	huntTextPoints    = "hunting_points"     // the player's Hunt points
	huntTextStreak    = "hunting_streak"     // tasks finished in a row
	huntTextSkipCost  = "hunting_skip_cost"  // the points a skip costs (data/hunting.json)
)

// registerHuntingHooks gives dialogue Hunting's checks, actions and texts, if the region has Hunting
// data. A name the config already registered (a test's) is kept. The maps are copied, so a config's
// hooks are never changed.
func (r *Region) registerHuntingHooks() {
	h := r.cfg.Hunting
	if h == nil {
		return
	}
	// player is p's entity, if p is a player still here (the hooks only run for one).
	player := func(p EntityID) *entity {
		if e := r.get(p); e != nil && e.kind == proto.EntityKindPlayer {
			return e
		}
		return nil
	}
	canSkip := func(e *entity) bool { return e.hunt.Active() && e.hunt.Points >= h.SkipCost }
	checks := map[string]func(EntityID) bool{
		huntHasTask: func(p EntityID) bool { e := player(p); return e != nil && e.hunt.Active() },
		huntCanSkip: func(p EntityID) bool { e := player(p); return e != nil && canSkip(e) },
	}
	actions := map[string]DialogueAction{
		huntActAssign: {
			CanDo: func(p EntityID) bool { return player(p) != nil },
			Do:    func(p EntityID) { r.huntAssign(player(p)) },
		},
		huntActSkip: {
			CanDo: func(p EntityID) bool {
				e := player(p)
				if e == nil {
					return false
				}
				if !canSkip(e) {
					res := r.huntSkip(e) // refused: changes nothing, and says why
					r.huntTell(e, res)
					return false
				}
				return true
			},
			Do: func(p EntityID) { r.huntSkip(player(p)) },
		},
	}
	texts := map[string]func(EntityID) string{
		huntTextCreature: func(p EntityID) string {
			if e := player(p); e != nil && e.hunt.Active() {
				if o := h.Get(e.hunt.Creature); o != nil {
					return o.Creature.Name
				}
			}
			return ""
		},
		huntTextKillsLeft: func(p EntityID) string {
			return huntNumber(player(p), func(t *hunting.Task) int { return t.KillsLeft })
		},
		huntTextPoints:   func(p EntityID) string { return huntNumber(player(p), func(t *hunting.Task) int { return t.Points }) },
		huntTextStreak:   func(p EntityID) string { return huntNumber(player(p), func(t *hunting.Task) int { return t.Streak }) },
		huntTextSkipCost: func(EntityID) string { return strconv.Itoa(h.SkipCost) },
	}
	r.hooks.Checks = addHooks(r.hooks.Checks, checks)
	r.hooks.Actions = addHooks(r.hooks.Actions, actions)
	r.hooks.Texts = addHooks(r.hooks.Texts, texts)
}

// huntNumber is a number from player e's Hunting state as text: 0 if e is nil, and kills left are 0
// without a task.
func huntNumber(e *entity, f func(*hunting.Task) int) string {
	if e == nil {
		return "0"
	}
	t := e.hunt
	if !t.Active() {
		t.Creature, t.KillsLeft = "", 0
	}
	return strconv.Itoa(f(&t))
}

// addHooks is a copy of have with add's names that have doesn't already have.
func addHooks[V any](have, add map[string]V) map[string]V {
	out := maps.Clone(have)
	if out == nil {
		out = make(map[string]V, len(add))
	}
	for name, v := range add {
		if _, ok := out[name]; !ok {
			out[name] = v
		}
	}
	return out
}

// huntTell sends player e a Hunting result for the chat box.
func (r *Region) huntTell(e *entity, res huntResult) {
	r.mHuntMsg = proto.HuntMessage{Note: res.Note, Creature: res.Creature, Amount: uint32(max(res.Amount, 0))}
	e.out = mustAppend(e.out, &r.mHuntMsg)
}

// huntKill counts a dead creature for the player who gets its drops (owner, an ownerKey), if they're
// still here and it's their task's creature: Hunting XP for the kill, and the points if it was the
// last one. It runs where the drops are awarded (die).
func (r *Region) huntKill(owner string, dead *entity) {
	h := r.cfg.Hunting
	if h == nil {
		return
	}
	p := r.playerByKey(owner)
	if p == nil {
		return
	}
	cr := dead.creature.def
	counted, points := h.Kill(&p.hunt, cr.ID)
	if !counted {
		return
	}
	r.Stats.HuntKills++
	r.grantXP(p, h.Skill, hunting.XPFor(cr))
	r.sendHunt(p)
	if points > 0 {
		r.Stats.HuntTasksDone++
		r.huntTell(p, huntResult{Note: proto.HuntNoteCompleted, Creature: cr.ID, Amount: points})
	}
}

// huntGated reports whether player e is below the Hunting level creature t needs to be damaged.
// Anything else (a player, an ungated creature, no Hunting data) isn't gated.
func (r *Region) huntGated(e, t *entity) bool {
	if e.kind != proto.EntityKindPlayer || t.creature == nil || t.creature.def.HuntingLevel == 0 {
		return false
	}
	h := r.cfg.Hunting
	if h == nil {
		return false
	}
	return e.skills.Level(h.Skill) < t.creature.def.HuntingLevel
}

// refuseGated tells player e, and reports true, if they can't attack creature t for their Hunting
// level. Attacking it (a click, a leap, key 2) is refused before anything starts.
func (r *Region) refuseGated(e, t *entity) bool {
	if !r.huntGated(e, t) {
		return false
	}
	r.Stats.HuntGated++
	d := t.creature.def
	r.huntTell(e, huntResult{Note: proto.HuntNoteLevelTooLow, Creature: d.ID, Amount: d.HuntingLevel})
	return true
}

// sendHunt tells player e their task and points (hunt_state).
func (r *Region) sendHunt(e *entity) {
	t := &e.hunt
	r.mHunt = proto.HuntState{Creature: t.Creature, KillsLeft: uint16(min(t.KillsLeft, 0xffff)),
		Points: uint32(max(t.Points, 0)), Streak: uint16(min(t.Streak, 0xffff))}
	e.out = mustAppend(e.out, &r.mHunt)
}

// joinHunt sets a joining player's Hunting state from the save: a task whose creature tasks no
// longer name (data changed) is dropped, keeping the points and streak.
func (r *Region) joinHunt(e *entity, in Input) {
	if in.Hunting != nil {
		e.hunt = hunting.Task{Creature: in.Hunting.Creature, KillsLeft: int(in.Hunting.KillsLeft),
			Points: int(in.Hunting.Points), Streak: int(in.Hunting.Streak)}
	}
	if !e.hunt.Active() || r.cfg.Hunting.Get(e.hunt.Creature) == nil {
		e.hunt.Creature, e.hunt.KillsLeft = "", 0
	}
	e.savedHunt = e.hunt
}

// huntSave is e's Hunting state as it's saved.
func huntSave(t hunting.Task) *persist.Hunting {
	return &persist.Hunting{Creature: t.Creature, KillsLeft: int32(t.KillsLeft), Points: int32(t.Points), Streak: int32(t.Streak)}
}

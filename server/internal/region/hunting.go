package region

import (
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
// The actions a Hunt Master's dialogue runs are huntAssign, huntCheck and huntSkip. Each returns a
// huntResult, which the caller words (Krag's lines) or sends as hunt_message (huntTell: the "::task"
// dev command). Any change to the task or points is sent to the player as hunt_state at once.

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

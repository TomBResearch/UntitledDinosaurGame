// Package hunting is the Hunting skill's tasks (docs/design/skills.md, "Hunting"; data/hunting.json):
// which creatures a Hunt Master can set, who qualifies for each, how many kills a task asks for,
// and the Hunt points rules.
//
// The package holds the rules and a player's task state (Task), and has no randomness of its own:
// Assign takes the region's seeded random numbers, so tests are repeatable. The region calls it on
// the tick (region/hunting.go) and saves Task with the character.
package hunting

import (
	"fmt"
	"math/rand/v2"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/combat"
)

// File is data/hunting.json.
type File struct {
	About  string `json:"about"`
	Points struct {
		// PerTask is the Hunt points for finishing a task.
		PerTask int `json:"per_task"`
		// Every StreakEvery-th task in a row gives StreakTask points instead of PerTask.
		StreakEvery int `json:"streak_every"`
		StreakTask  int `json:"streak_task"`
		// SkipCost is what skipping a task costs. It resets the streak.
		SkipCost int `json:"skip_cost"`
	} `json:"points"`
	Tasks []TaskFile `json:"tasks"`
}

// TaskFile is one creature a task can name.
type TaskFile struct {
	Creature     string `json:"creature"`
	HuntingLevel int    `json:"hunting_level"`
	CombatLevel  int    `json:"combat_level"`
	MinKills     int    `json:"min_kills"`
	MaxKills     int    `json:"max_kills"`
}

// SkillID is the Hunting skill's id in data/skills.json.
const SkillID = "hunting"

// Limits on the file's numbers. Kills and points travel as u16 and u32 (hunt_state).
const (
	MaxKills  = 1000
	MaxPoints = 1_000_000_000
	MaxTasks  = 64
)

// Option is one creature a task can name, with who qualifies and how many kills it asks for.
type Option struct {
	Creature           *combat.Creature
	HuntingLevel       int
	CombatLevel        int
	MinKills, MaxKills int
}

// Catalog is data/hunting.json, checked.
type Catalog struct {
	// Skill is the Hunting skill's index in data/skills.json (SkillID): what task kills give XP in.
	Skill       int
	Options     []Option
	PerTask     int
	StreakEvery int
	StreakTask  int
	SkipCost    int
	byCreature  map[string]*Option
}

// NewCatalog checks the file against the creatures and the level cap.
func NewCatalog(f File, creatures *combat.CreatureCatalog, maxLevel int) (*Catalog, []error) {
	var problems []error
	bad := func(format string, args ...any) {
		problems = append(problems, fmt.Errorf("hunting.json: "+format, args...))
	}
	p := f.Points
	c := &Catalog{PerTask: p.PerTask, StreakEvery: p.StreakEvery, StreakTask: p.StreakTask, SkipCost: p.SkipCost,
		byCreature: map[string]*Option{}}
	for _, v := range []struct {
		name string
		n    int
	}{{"points.per_task", p.PerTask}, {"points.streak_task", p.StreakTask}, {"points.skip_cost", p.SkipCost}} {
		if v.n < 0 || v.n > 10_000 {
			bad("%s must be 0..10000, got %d", v.name, v.n)
		}
	}
	if p.StreakEvery < 1 || p.StreakEvery > 1000 {
		bad("points.streak_every must be 1..1000, got %d", p.StreakEvery)
	}
	if len(f.Tasks) == 0 || len(f.Tasks) > MaxTasks {
		bad("needs 1..%d tasks, got %d", MaxTasks, len(f.Tasks))
	}
	maxCombat := combat.Level(maxLevel, 0, 0, maxLevel, maxLevel)
	seen := map[string]bool{}
	for i, t := range f.Tasks {
		cr := creatures.Get(t.Creature)
		switch {
		case cr == nil:
			bad("tasks[%d] is unknown creature %q", i, t.Creature)
			continue
		case seen[t.Creature]:
			bad("tasks[%d]: %q is listed twice", i, t.Creature)
			continue
		}
		if t.HuntingLevel < 1 || t.HuntingLevel > maxLevel {
			bad("tasks[%d] (%s): hunting_level must be 1..%d, got %d", i, t.Creature, maxLevel, t.HuntingLevel)
		}
		if cr.HuntingLevel > t.HuntingLevel {
			bad("tasks[%d] (%s): hunting_level %d is below the %d it needs to be damaged", i, t.Creature, t.HuntingLevel, cr.HuntingLevel)
		}
		if t.CombatLevel < 1 || t.CombatLevel > maxCombat {
			bad("tasks[%d] (%s): combat_level must be 1..%d, got %d", i, t.Creature, maxCombat, t.CombatLevel)
		}
		if t.MinKills < 1 || t.MaxKills < t.MinKills || t.MaxKills > MaxKills {
			bad("tasks[%d] (%s): needs 1 <= min_kills <= max_kills <= %d, got %d..%d", i, t.Creature, MaxKills, t.MinKills, t.MaxKills)
		}
		c.Options = append(c.Options, Option{Creature: cr, HuntingLevel: t.HuntingLevel, CombatLevel: t.CombatLevel,
			MinKills: t.MinKills, MaxKills: t.MaxKills})
		seen[t.Creature] = true
	}
	for i := range c.Options {
		c.byCreature[c.Options[i].Creature.ID] = &c.Options[i]
	}
	return c, problems
}

// Get is the task option for a creature, or nil if tasks never name it.
func (c *Catalog) Get(creature string) *Option {
	if c == nil {
		return nil
	}
	return c.byCreature[creature]
}

// Task is a player's Hunting state, as saved: the current task (Creature "" for none, with the kills
// still to do), their Hunt points, and how many tasks in a row they've finished without skipping.
type Task struct {
	Creature  string
	KillsLeft int
	Points    int
	Streak    int
}

// Active reports whether there's a task to do.
func (t *Task) Active() bool { return t.Creature != "" && t.KillsLeft > 0 }

// Eligible appends the options a player with these levels qualifies for.
func (c *Catalog) Eligible(huntingLevel, combatLevel int, into []*Option) []*Option {
	for i := range c.Options {
		if o := &c.Options[i]; huntingLevel >= o.HuntingLevel && combatLevel >= o.CombatLevel {
			into = append(into, o)
		}
	}
	return into
}

// Assign gives t a new task, picked evenly from the options the levels qualify for, with a kill
// count picked evenly from the option's range. It returns the option, or nil (changing nothing) if
// t already has a task or nothing qualifies. scratch is reused for the list of options.
func (c *Catalog) Assign(t *Task, huntingLevel, combatLevel int, rng *rand.Rand, scratch []*Option) (*Option, []*Option) {
	scratch = c.Eligible(huntingLevel, combatLevel, scratch[:0])
	if t.Active() || len(scratch) == 0 {
		return nil, scratch
	}
	o := scratch[rng.IntN(len(scratch))]
	t.Creature = o.Creature.ID
	t.KillsLeft = o.MinKills + rng.IntN(o.MaxKills-o.MinKills+1)
	return o, scratch
}

// Kill counts a kill of creature towards t. It reports whether it was the task's creature (so
// it earns Hunting XP), and the points the task gave if that kill finished it (0 if it didn't).
func (c *Catalog) Kill(t *Task, creature string) (counted bool, points int) {
	if !t.Active() || t.Creature != creature {
		return false, 0
	}
	t.KillsLeft--
	if t.KillsLeft > 0 {
		return true, 0
	}
	t.Creature, t.KillsLeft = "", 0
	t.Streak++
	points = c.PerTask
	if t.Streak%c.StreakEvery == 0 {
		points = c.StreakTask
	}
	t.Points = min(t.Points+points, MaxPoints)
	return true, points
}

// Skip ends t's task for SkipCost points, resetting the streak. It reports false (changing nothing)
// if there's no task or not enough points.
func (c *Catalog) Skip(t *Task) bool {
	if !t.Active() || t.Points < c.SkipCost {
		return false
	}
	t.Points -= c.SkipCost
	t.Creature, t.KillsLeft, t.Streak = "", 0, 0
	return true
}

// XPFor is the Hunting XP for one task kill of the creature: its max HP.
func XPFor(cr *combat.Creature) int64 { return int64(cr.MaxHP) }

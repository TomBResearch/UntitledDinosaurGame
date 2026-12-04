package combat

import (
	"fmt"
	"math"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/shape"
)

// Bosses (docs/design/combat.md, "The Raptor matriarch"). A creature file's optional boss block gives
// it attacks it shows on the ground before they land (ground shapes, at least the abilities file's
// ground_shapes.min_warn_ms: content checks that, since this package doesn't see that file) and a
// call that brings other creatures to help it, once a fight.

// BossFile is a creature file's boss block.
type BossFile struct {
	Attacks []BossAttackFile `json:"attacks"`
	// Call, if set, brings creatures to help once a fight.
	Call *BossCallFile `json:"call,omitempty"`
}

// BossAttackFile is one ground attack.
type BossAttackFile struct {
	ID string `json:"id"`
	// At is where the shape goes: "target" (where its target stands when it's cast) or "self" (round
	// the boss; a cone or line faces its target).
	At string `json:"at"`
	// Leap: the boss jumps to the shape's middle, landing as it lands (only with at "target").
	Leap bool `json:"leap,omitempty"`
	// RangeM: it's only cast while the target is at most this far away (3D).
	RangeM float64 `json:"range_m"`
	Shape  struct {
		Kind     string  `json:"kind"`
		RadiusM  float64 `json:"radius_m,omitempty"`
		InnerM   float64 `json:"inner_m,omitempty"`
		AngleDeg float64 `json:"angle_deg,omitempty"`
		LengthM  float64 `json:"length_m,omitempty"`
		WidthM   float64 `json:"width_m,omitempty"`
	} `json:"shape"`
	// WarnMs is how long the shape shows before it lands.
	WarnMs int `json:"warn_ms"`
	// Damage is what it does to each player in it when it lands: fixed, with no roll.
	Damage int `json:"damage"`
	// EveryMs is the time from one cast to the next; FirstMs the time from the start of a fight to
	// the first.
	EveryMs int `json:"every_ms"`
	FirstMs int `json:"first_ms"`
	// Repeat, if set: at or below BelowHPPct of its HP it's cast Times times in a row, GapMs apart.
	Repeat *struct {
		BelowHPPct int `json:"below_hp_pct"`
		Times      int `json:"times"`
		GapMs      int `json:"gap_ms"`
	} `json:"repeat,omitempty"`
}

// BossCallFile is a boss's call for help.
type BossCallFile struct {
	// BelowHPPct: it calls once a fight, when its HP first falls to this percentage or below.
	BelowHPPct int `json:"below_hp_pct"`
	// Creature is who comes, Count how many.
	Creature string `json:"creature"`
	Count    int    `json:"count"`
}

// Boss is a boss's attacks and call, with times in ticks.
type Boss struct {
	Attacks []BossAttack
	// Call is nil for a boss with no call.
	Call *BossCall
}

// BossAttack is one ground attack. Shape's Origin and Facing are set when it's cast.
type BossAttack struct {
	ID       string
	AtTarget bool
	Leap     bool
	Range    float64
	Shape    shape.Shape
	// WarnMs is kept so content can check it against the minimum warning.
	WarnMs                 int
	WarnTicks              uint32
	Damage                 int
	EveryTicks, FirstTicks uint32
	// RepeatBelowPct is 0 for an attack that never repeats.
	RepeatBelowPct, RepeatTimes int
	RepeatGapTicks              uint32
}

// BossCall is a boss's call for help.
type BossCall struct {
	BelowHPPct int
	Creature   *Creature
	Count      int
}

// Limits on a boss.
const (
	MaxBossAttacks = 8
	MaxCallCount   = 8
	maxBossMs      = 120_000
	maxBossDamage  = 10_000
)

// newBoss checks a boss block. The call's creature is resolved later (resolveCalls), once every
// creature is known.
func newBoss(f *BossFile, r *Rules, bad func(string, ...any)) *Boss {
	b := &Boss{}
	if len(f.Attacks) == 0 || len(f.Attacks) > MaxBossAttacks {
		bad("boss.attacks must have 1..%d attacks", MaxBossAttacks)
	}
	seen := map[string]bool{}
	for i, af := range f.Attacks {
		where := fmt.Sprintf("boss.attacks[%d]", i)
		if !idPattern.MatchString(af.ID) || seen[af.ID] {
			bad("%s: bad or duplicate id %q", where, af.ID)
		}
		seen[af.ID] = true
		a := BossAttack{ID: af.ID, Leap: af.Leap, Range: af.RangeM, WarnMs: af.WarnMs, Damage: af.Damage}
		switch af.At {
		case "target":
			a.AtTarget = true
		case "self":
			if af.Leap {
				bad("%s: only an attack at the target can leap", where)
			}
		default:
			bad("%s: at must be target or self, got %q", where, af.At)
		}
		kind, ok := shape.Parse(af.Shape.Kind)
		if !ok {
			bad("%s: unknown shape.kind %q", where, af.Shape.Kind)
		}
		a.Shape = shape.Shape{Kind: kind, Radius: af.Shape.RadiusM, Inner: af.Shape.InnerM,
			AngleDeg: af.Shape.AngleDeg, Length: af.Shape.LengthM, Width: af.Shape.WidthM}
		if ok && !a.Shape.Valid() {
			bad("%s: the shape's sizes don't fit its kind (each above 0 and at most %v m)", where, shape.MaxSize)
		}
		if !(af.RangeM > 0 && af.RangeM <= shape.MaxSize) {
			bad("%s: range_m must be above 0 and at most %v, got %v", where, shape.MaxSize, af.RangeM)
		}
		if af.Damage < 1 || af.Damage > maxBossDamage {
			bad("%s: damage must be 1..%d, got %d", where, maxBossDamage, af.Damage)
		}
		for _, t := range []struct {
			name string
			ms   int
		}{{"warn_ms", af.WarnMs}, {"every_ms", af.EveryMs}} {
			if t.ms < 1 || t.ms > maxBossMs {
				bad("%s: %s must be 1..%d, got %d", where, t.name, maxBossMs, t.ms)
			}
		}
		if af.FirstMs < 0 || af.FirstMs > maxBossMs {
			bad("%s: first_ms must be 0..%d, got %d", where, maxBossMs, af.FirstMs)
		}
		if af.EveryMs <= af.WarnMs {
			bad("%s: every_ms must be longer than warn_ms", where)
		}
		if rp := af.Repeat; rp != nil {
			switch {
			case rp.BelowHPPct < 1 || rp.BelowHPPct > 100:
				bad("%s: repeat.below_hp_pct must be 1..100, got %d", where, rp.BelowHPPct)
			case rp.Times < 2 || rp.Times > 5:
				bad("%s: repeat.times must be 2..5, got %d", where, rp.Times)
			case rp.GapMs < 1 || rp.GapMs*(rp.Times-1) >= af.EveryMs:
				bad("%s: repeat.gap_ms must be above 0, with every repeat cast before the next every_ms", where)
			}
			a.RepeatBelowPct, a.RepeatTimes = rp.BelowHPPct, rp.Times
		}
		if r != nil {
			// Warnings round up, so a shape never shows for less than its warn_ms.
			a.WarnTicks = uint32(math.Ceil(float64(af.WarnMs) * float64(r.TickHz) / 1000))
			a.EveryTicks, a.FirstTicks = Ticks(af.EveryMs, r.TickHz), Ticks(af.FirstMs, r.TickHz)
			if rp := af.Repeat; rp != nil {
				a.RepeatGapTicks = Ticks(rp.GapMs, r.TickHz)
			}
		}
		b.Attacks = append(b.Attacks, a)
	}
	if c := f.Call; c != nil {
		switch {
		case c.BelowHPPct < 1 || c.BelowHPPct > 100:
			bad("boss.call.below_hp_pct must be 1..100, got %d", c.BelowHPPct)
		case c.Count < 1 || c.Count > MaxCallCount:
			bad("boss.call.count must be 1..%d, got %d", MaxCallCount, c.Count)
		}
		b.Call = &BossCall{BelowHPPct: c.BelowHPPct, Count: c.Count}
	}
	return b
}

// resolveCalls points each boss's call at the creature it calls, which must be an ordinary
// creature (no boss of its own).
func (c *CreatureCatalog) resolveCalls(files []NamedCreatureFile) []error {
	var problems []error
	for _, nf := range files {
		f := nf.File
		cr := c.byID[f.ID]
		if cr == nil || cr.Boss == nil || cr.Boss.Call == nil || f.Boss == nil || f.Boss.Call == nil {
			continue
		}
		called := c.byID[f.Boss.Call.Creature]
		switch {
		case called == nil:
			problems = append(problems, fmt.Errorf("%s: boss.call.creature: unknown creature %q", nf.Name, f.Boss.Call.Creature))
		case called.Boss != nil:
			problems = append(problems, fmt.Errorf("%s: boss.call.creature %q is a boss itself", nf.Name, called.ID))
		default:
			cr.Boss.Call.Creature = called
		}
	}
	return problems
}

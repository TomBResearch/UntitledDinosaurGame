// Package ability is the ability keys 1-4 from data/abilities.json (docs/design/combat.md,
// "Abilities (keys 1-4)"): what each key does, its cooldown and its numbers, with times in ticks.
// Like combat, it holds no state: the region keeps every cooldown and effect, and checks and applies
// all of their timing.
//
// Key 1 (dash) and key 3 (brace) are the same for everyone. Key 2 is the utility for the class of
// the weapon in your main hand: leap for melee (bare hands are melee), the knockback shot for ranged
// and bind (a root) for Voodoo. Key 4 is the main-hand weapon's special, which its item names
// (weapon.special); a weapon that names none has no key 4. Worn items can change an ability's numbers
// with modifiers (item.Modifier).
package ability

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"unicode/utf8"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
)

// Kind is what an ability does. Each has its own block in data/abilities.json.
type Kind uint8

const (
	// Dash moves you a short way at once, and you can't be hit for a moment (key 1).
	Dash Kind = iota + 1
	// Leap jumps you to a creature, landing in melee range and attacking it (key 2, melee).
	Leap
	// Brace cuts the damage you take for a while (key 3).
	Brace
	// Bleed is a special: an attack at once that leaves the target bleeding (key 4).
	Bleed
	// Knockback is a shot at once that pushes the creature away from you, hit or miss (key 2, ranged).
	Knockback
	// Bind is a cast at once that roots the creature where it is, hit or miss (key 2, voodoo).
	Bind
	// Blast is a special: an attack at once that hits harder, and splashes every other creature near
	// the target (key 4).
	Blast
)

// Ability is one ability, with its times in ticks.
type Ability struct {
	ID, Name, Description string
	// Key is 1-4.
	Key  int
	Kind Kind
	// Class is the weapon class a key-2 ability is for.
	Class         item.Class
	CooldownTicks uint32

	// Dash: how far (metres), how long the move takes, and how long you can't be hit, from the tick
	// you use it.
	DistanceM         float64
	MoveTicks         uint32
	InvulnerableTicks uint32
	// Leap: how far away the creature can be (metres, 3D), and how far from it you land (MoveTicks is
	// how long the leap takes).
	RangeM, LandM float64
	// Knockback: how far the creature is pushed (DistanceM, metres) and how long the push takes
	// (MoveTicks).
	// Brace and bind: how long it lasts (DurationTicks); brace: the percentage of damage you still
	// take.
	DamageTakenPct int
	DurationTicks  uint32
	// Bleed: how many times it bleeds, how often (the first one EveryTicks after the strike), and how
	// much each time, as a percentage of the striker's max hit (at least 1).
	Hits       int
	EveryTicks uint32
	MaxHitPct  int
	// Blast: the target takes TargetPct% of a normal hit's damage, and every other creature within
	// RadiusM (metres, 3D) of it SplashPct%, each rolled like a normal attack.
	TargetPct, SplashPct int
	RadiusM              float64
}

// Keys is how many ability keys there are.
const Keys = 4

// File is data/abilities.json.
type File struct {
	About        string `json:"about"`
	GroundShapes struct {
		// MinWarnMs is the shortest time an attack's ground shape is shown before it lands.
		MinWarnMs int `json:"min_warn_ms"`
	} `json:"ground_shapes"`
	Abilities []AbilityFile `json:"abilities"`
}

// AbilityFile is one ability in data/abilities.json: exactly one of its kind blocks is set.
type AbilityFile struct {
	ID          string `json:"id"`
	Key         int    `json:"key"`
	Class       string `json:"class,omitempty"`
	Name        string `json:"name"`
	Description string `json:"description"`
	CooldownMs  int    `json:"cooldown_ms"`
	Dash        *struct {
		DistanceM      float64 `json:"distance_m"`
		DurationMs     int     `json:"duration_ms"`
		InvulnerableMs int     `json:"invulnerable_ms"`
	} `json:"dash,omitempty"`
	Leap *struct {
		RangeM     float64 `json:"range_m"`
		DurationMs int     `json:"duration_ms"`
		LandM      float64 `json:"land_m"`
	} `json:"leap,omitempty"`
	Brace *struct {
		DamageTakenPct int `json:"damage_taken_pct"`
		DurationMs     int `json:"duration_ms"`
	} `json:"brace,omitempty"`
	Bleed *struct {
		Hits      int `json:"hits"`
		EveryMs   int `json:"every_ms"`
		MaxHitPct int `json:"max_hit_pct"`
	} `json:"bleed,omitempty"`
	Knockback *struct {
		DistanceM  float64 `json:"distance_m"`
		DurationMs int     `json:"duration_ms"`
	} `json:"knockback,omitempty"`
	Bind *struct {
		DurationMs int `json:"duration_ms"`
	} `json:"bind,omitempty"`
	Blast *struct {
		TargetPct int     `json:"target_pct"`
		SplashPct int     `json:"splash_pct"`
		RadiusM   float64 `json:"radius_m"`
	} `json:"blast,omitempty"`
}

// Catalog is every ability.
type Catalog struct {
	// Dash is key 1 and Brace key 3.
	Dash, Brace *Ability
	// Utility is key 2 by weapon class (nil: none for that class yet).
	Utility [item.NumClasses]*Ability
	// MinWarnTicks is the shortest time a ground shape is shown (ground_shapes.min_warn_ms, rounded
	// up).
	MinWarnTicks uint32
	all          []*Ability
	byID         map[string]*Ability
}

// Get is the ability with this id, or nil.
func (c *Catalog) Get(id string) *Ability { return c.byID[id] }

// All is every ability, in file order.
func (c *Catalog) All() []*Ability { return c.all }

// Special is the key-4 special of a weapon (nil: bare hands, or a weapon without one).
func (c *Catalog) Special(w *item.Weapon) *Ability {
	if w == nil || w.Special == "" {
		return nil
	}
	return c.byID[w.Special]
}

// Limits on ability numbers.
const (
	MaxIDLen          = 32
	MaxNameChars      = 24
	MaxDescription    = 200
	MinCooldownMs     = 1000
	MaxCooldownMs     = 600_000
	MinMoveMs         = 50
	MaxMoveMs         = 2000
	MaxDashM          = 20
	MaxLeapM          = 30
	MaxKnockbackM     = 10
	MaxBlastPct       = 500
	MaxBlastRadiusM   = 10
	MaxEffectMs       = 30_000
	MaxBleedHits      = 20
	MinBleedEveryMs   = 250
	MaxBleedMaxHitPct = 200
	MinWarnMsFloor    = 600 // docs/design/combat.md: every ground shape shows for at least 600 ms
)

var idPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,31}$`)

var classIDs = [item.NumClasses]string{"melee", "ranged", "voodoo"}

// stats says which modifier stats apply to which kinds. cooldown_pct applies to them all.
var stats = map[string][]Kind{
	"cooldown_pct": {Dash, Leap, Brace, Bleed, Knockback, Bind, Blast},
	"distance_pct": {Dash, Leap, Knockback},
	"duration_pct": {Brace, Bind},
	"damage_pct":   {Bleed, Blast},
	"radius_pct":   {Blast},
}

// NewCatalog checks data/abilities.json, and every item's special and modifiers against it, and
// works out the abilities. meleeRange is combat.json's: a leap lands inside it and reaches past it.
func NewCatalog(f File, items *item.Catalog, tickHz int, meleeRange float64) (*Catalog, []error) {
	var problems []error
	bad := func(format string, args ...any) {
		problems = append(problems, fmt.Errorf("abilities.json: "+format, args...))
	}
	c := &Catalog{byID: map[string]*Ability{}}
	if f.GroundShapes.MinWarnMs < MinWarnMsFloor || f.GroundShapes.MinWarnMs > MaxEffectMs {
		bad("ground_shapes.min_warn_ms must be %d..%d, got %d", MinWarnMsFloor, MaxEffectMs, f.GroundShapes.MinWarnMs)
	}
	c.MinWarnTicks = ceilTicks(f.GroundShapes.MinWarnMs, tickHz)
	ms := func(id, what string, v, lo, hi int) uint32 {
		if v < lo || v > hi {
			bad("%q: %s must be %d..%d, got %d", id, what, lo, hi, v)
		}
		return ticks(v, tickHz)
	}
	for i, af := range f.Abilities {
		if !idPattern.MatchString(af.ID) {
			bad("ability %d has a bad id %q (lower-case letters, digits, underscores, up to %d)", i, af.ID, MaxIDLen)
			continue
		}
		if c.byID[af.ID] != nil {
			bad("duplicate id %q", af.ID)
			continue
		}
		a := &Ability{ID: af.ID, Name: af.Name, Description: af.Description, Key: af.Key}
		if n := utf8.RuneCountInString(af.Name); n == 0 || n > MaxNameChars {
			bad("%q: name must be 1..%d characters", af.ID, MaxNameChars)
		}
		if n := len(af.Description); n == 0 || n > MaxDescription {
			bad("%q: description must be 1..%d bytes", af.ID, MaxDescription)
		}
		a.CooldownTicks = ms(af.ID, "cooldown_ms", af.CooldownMs, MinCooldownMs, MaxCooldownMs)
		blocks := 0
		if d := af.Dash; d != nil {
			blocks++
			a.Kind = Dash
			if !(d.DistanceM >= 0.5 && d.DistanceM <= MaxDashM) {
				bad("%q: dash.distance_m must be 0.5..%d, got %v", af.ID, MaxDashM, d.DistanceM)
			}
			a.DistanceM = d.DistanceM
			a.MoveTicks = ms(af.ID, "dash.duration_ms", d.DurationMs, MinMoveMs, MaxMoveMs)
			a.InvulnerableTicks = ms(af.ID, "dash.invulnerable_ms", d.InvulnerableMs, 0, MaxMoveMs)
			if d.InvulnerableMs == 0 {
				a.InvulnerableTicks = 0
			}
		}
		if l := af.Leap; l != nil {
			blocks++
			a.Kind = Leap
			if !(l.RangeM > meleeRange && l.RangeM <= MaxLeapM) {
				bad("%q: leap.range_m must be over the melee range (%v) and at most %d, got %v", af.ID, meleeRange, MaxLeapM, l.RangeM)
			}
			if !(l.LandM >= 0.3 && l.LandM < meleeRange) {
				bad("%q: leap.land_m must be 0.3 m up to the melee range (%v), got %v", af.ID, meleeRange, l.LandM)
			}
			a.RangeM, a.LandM = l.RangeM, l.LandM
			a.MoveTicks = ms(af.ID, "leap.duration_ms", l.DurationMs, MinMoveMs, MaxMoveMs)
		}
		if b := af.Brace; b != nil {
			blocks++
			a.Kind = Brace
			if b.DamageTakenPct < 0 || b.DamageTakenPct > 99 {
				bad("%q: brace.damage_taken_pct must be 0..99, got %d", af.ID, b.DamageTakenPct)
			}
			a.DamageTakenPct = b.DamageTakenPct
			a.DurationTicks = ms(af.ID, "brace.duration_ms", b.DurationMs, MinMoveMs, MaxEffectMs)
		}
		if b := af.Bleed; b != nil {
			blocks++
			a.Kind = Bleed
			if b.Hits < 1 || b.Hits > MaxBleedHits {
				bad("%q: bleed.hits must be 1..%d, got %d", af.ID, MaxBleedHits, b.Hits)
			}
			if b.MaxHitPct < 1 || b.MaxHitPct > MaxBleedMaxHitPct {
				bad("%q: bleed.max_hit_pct must be 1..%d, got %d", af.ID, MaxBleedMaxHitPct, b.MaxHitPct)
			}
			a.Hits, a.MaxHitPct = b.Hits, b.MaxHitPct
			a.EveryTicks = ms(af.ID, "bleed.every_ms", b.EveryMs, MinBleedEveryMs, MaxEffectMs)
		}
		if k := af.Knockback; k != nil {
			blocks++
			a.Kind = Knockback
			if !(k.DistanceM >= 0.5 && k.DistanceM <= MaxKnockbackM) {
				bad("%q: knockback.distance_m must be 0.5..%d, got %v", af.ID, MaxKnockbackM, k.DistanceM)
			}
			a.DistanceM = k.DistanceM
			a.MoveTicks = ms(af.ID, "knockback.duration_ms", k.DurationMs, MinMoveMs, MaxMoveMs)
		}
		if b := af.Bind; b != nil {
			blocks++
			a.Kind = Bind
			a.DurationTicks = ms(af.ID, "bind.duration_ms", b.DurationMs, MinMoveMs, MaxEffectMs)
		}
		if b := af.Blast; b != nil {
			blocks++
			a.Kind = Blast
			if b.TargetPct < 1 || b.TargetPct > MaxBlastPct || b.SplashPct < 1 || b.SplashPct > MaxBlastPct {
				bad("%q: blast.target_pct and blast.splash_pct must be 1..%d, got %d and %d", af.ID, MaxBlastPct, b.TargetPct, b.SplashPct)
			}
			if !(b.RadiusM >= 0.5 && b.RadiusM <= MaxBlastRadiusM) {
				bad("%q: blast.radius_m must be 0.5..%d, got %v", af.ID, MaxBlastRadiusM, b.RadiusM)
			}
			a.TargetPct, a.SplashPct, a.RadiusM = b.TargetPct, b.SplashPct, b.RadiusM
		}
		if blocks != 1 {
			bad("%q needs exactly one of dash, leap, brace, bleed, knockback, bind and blast", af.ID)
			continue
		}
		c.place(a, af, bad)
		c.all = append(c.all, a)
		c.byID[a.ID] = a
	}
	if c.Dash == nil || c.Brace == nil {
		bad("needs a dash on key 1 and a brace on key 3")
	}
	if items != nil {
		problems = append(problems, c.checkItems(items)...)
	}
	return c, problems
}

// place checks an ability's key against its kind, and files it.
func (c *Catalog) place(a *Ability, af AbilityFile, bad func(string, ...any)) {
	wantKey := map[Kind]int{Dash: 1, Leap: 2, Brace: 3, Bleed: 4, Knockback: 2, Bind: 2, Blast: 4}[a.Kind]
	if a.Key != wantKey {
		bad("%q: a %s goes on key %d, not %d", a.ID, a.Kind, wantKey, a.Key)
		return
	}
	if (af.Class != "") != (a.Key == 2) {
		bad("%q: key-2 abilities, and only they, name the weapon class they're for", a.ID)
		return
	}
	switch a.Key {
	case 1, 3:
		dst := &c.Dash
		if a.Key == 3 {
			dst = &c.Brace
		}
		if *dst != nil {
			bad("%q: there's already a key-%d ability (%q)", a.ID, a.Key, (*dst).ID)
		}
		*dst = a
	case 2:
		cl := slices.Index(classIDs[:], af.Class)
		if cl < 0 {
			bad("%q: unknown class %q (one of %v)", a.ID, af.Class, classIDs)
			return
		}
		a.Class = item.Class(cl)
		if want := map[Kind]item.Class{Leap: item.Melee, Knockback: item.Ranged, Bind: item.Voodoo}[a.Kind]; a.Class != want {
			bad("%q: a %s is for %s weapons, not %s", a.ID, a.Kind, want, a.Class)
			return
		}
		if c.Utility[cl] != nil {
			bad("%q: %s already has a key-2 ability (%q)", a.ID, af.Class, c.Utility[cl].ID)
		}
		c.Utility[cl] = a
	}
}

// checkItems checks every weapon's special and every modifier against the abilities.
func (c *Catalog) checkItems(items *item.Catalog) []error {
	var problems []error
	bad := func(format string, args ...any) {
		problems = append(problems, fmt.Errorf("items.json: "+format, args...))
	}
	for _, d := range items.All() {
		if d.Equip == nil {
			continue
		}
		if w := d.Equip.Weapon; w != nil && w.Special != "" {
			if a := c.byID[w.Special]; a == nil || a.Key != 4 {
				bad("%q: weapon.special %q isn't a key-4 ability in abilities.json", d.ID, w.Special)
			}
		}
		for _, m := range d.Equip.Modifiers {
			a := c.byID[m.Ability]
			switch {
			case a == nil:
				bad("%q: modifies unknown ability %q", d.ID, m.Ability)
			case !slices.Contains(stats[m.Stat], a.Kind):
				bad("%q: %s doesn't apply to %q (a %s)", d.ID, m.Stat, a.ID, a.Kind)
			}
		}
	}
	return problems
}

func (k Kind) String() string {
	switch k {
	case Dash:
		return "dash"
	case Leap:
		return "leap"
	case Brace:
		return "brace"
	case Bleed:
		return "bleed"
	case Knockback:
		return "knockback"
	case Bind:
		return "bind"
	case Blast:
		return "blast"
	}
	return fmt.Sprintf("Kind(%d)", uint8(k))
}

// ticks turns milliseconds into whole ticks, rounded, and at least one.
func ticks(ms, tickHz int) uint32 {
	return uint32(max(1, int(math.Round(float64(ms)*float64(tickHz)/1000))))
}

// ceilTicks turns milliseconds into whole ticks, rounded up, so a minimum is never cut short.
func ceilTicks(ms, tickHz int) uint32 {
	return uint32(max(1, (ms*tickHz+999)/1000))
}

// ScaleTicks is t changed by pct percent (a modifier), rounded, and at least one tick.
func ScaleTicks(t uint32, pct int) uint32 {
	if pct == 0 {
		return t
	}
	return uint32(max(1, int(math.Round(float64(t)*float64(100+pct)/100))))
}

// Scale is v changed by pct percent (a modifier).
func Scale(v float64, pct int) float64 { return v * float64(100+pct) / 100 }

// ScaleInt is v changed by pct percent (a modifier), rounded down, and never below 0.
func ScaleInt(v, pct int) int { return max(0, v*(100+pct)/100) }

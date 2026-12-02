// Package recipe is the processing recipes from data/recipes/ and the stations they're made at from
// data/stations.json, with the rules worked out from them (docs/design/skills.md, "Shared rules for
// gathering and processing"): which recipes a player could make at a station, how many ticks an action
// takes, and the chance it fails (burnt food). Cooking is the first user; Crafting and
// Weapon-Crafting (M4) use the same format, with more inputs and no fail block. The region keeps each
// player's making; this package holds no state and uses no randomness of its own, so its numbers are
// tested directly.
package recipe

import (
	"fmt"
	"math"
	"regexp"
	"unicode/utf8"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/skills"
)

// StationsFile is data/stations.json.
type StationsFile struct {
	About    string        `json:"about"`
	Stations []StationFile `json:"stations"`
}

// StationFile is one kind of station.
type StationFile struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Examine string `json:"examine"`
	// Action is its right-click option ("Cook").
	Action string    `json:"action"`
	Model  ModelFile `json:"model"`
}

// ModelFile is a station's greybox look on the client. The server only checks it.
type ModelFile struct {
	Shape  string `json:"shape"`
	Colour string `json:"colour"`
}

// File is one data/recipes/<skill>.json: every recipe of one processing skill.
type File struct {
	About string `json:"about"`
	// Skill is the processing skill (data/skills.json id).
	Skill string `json:"skill"`
	// Action is the verb on the make-X buttons and in messages ("Cook").
	Action  string       `json:"action"`
	Recipes []RecipeFile `json:"recipes"`
}

// RecipeFile is one recipe in a recipes file.
type RecipeFile struct {
	ID string `json:"id"`
	// Station is where it's made (a data/stations.json id).
	Station string `json:"station"`
	// Level is the level in the file's skill needed to make it.
	Level int `json:"level"`
	// XP is given for each success (none for a failure).
	XP int64 `json:"xp"`
	// ActionMs is how long one action takes.
	ActionMs int         `json:"action_ms"`
	Inputs   []StackFile `json:"inputs"`
	Outputs  []StackFile `json:"outputs"`
	// Fail, if set, is the chance an action fails and what a failure gives instead.
	Fail *FailFile `json:"fail,omitempty"`
}

// StackFile is an amount of an item.
type StackFile struct {
	Item string `json:"item"`
	Qty  int32  `json:"qty"`
}

// FailFile is a recipe's chance to fail: base_pct at the recipe's level, per_level_pct less for each
// level above it, and never less than min_pct. Percentages have up to two decimals.
type FailFile struct {
	Chance struct {
		BasePct     float64 `json:"base_pct"`
		PerLevelPct float64 `json:"per_level_pct"`
		MinPct      float64 `json:"min_pct"`
	} `json:"chance"`
	Outputs []StackFile `json:"outputs"`
}

// Station is one kind of station. Index is its place in data/stations.json, which is also its
// protocol StationKind.
type Station struct {
	ID    string
	Index int
}

// Recipe is one recipe.
type Recipe struct {
	ID string
	// Station is where it's made.
	Station *Station
	// SkillID and Skill (its index in data/skills.json) say which skill it trains.
	SkillID  string
	Skill    int
	Level    int
	XP       int64
	ActionMs int
	Inputs   []item.Stack
	Outputs  []item.Stack
	// CanFail: the recipe has a fail block. The fail chance, in basis points (1/100 of a percent).
	CanFail                    bool
	FailBaseBP, FailPerLevelBP int
	FailMinBP                  int
	FailOutputs                []item.Stack
}

// FailBP is the chance an action fails at level, in basis points (out of 10,000). Below the recipe's
// level it's 10,000 (the region never lets that happen); for a recipe that can't fail it's 0.
func (r *Recipe) FailBP(level int) int {
	switch {
	case !r.CanFail:
		return 0
	case level < r.Level:
		return 10_000
	}
	return max(r.FailMinBP, r.FailBaseBP-r.FailPerLevelBP*(level-r.Level))
}

// NoFailLevel is the lowest level at which the recipe never fails, or 0 if it always can.
func (r *Recipe) NoFailLevel() int {
	if !r.CanFail {
		return r.Level
	}
	if r.FailMinBP > 0 || r.FailPerLevelBP == 0 {
		return 0
	}
	return r.Level + (r.FailBaseBP+r.FailPerLevelBP-1)/r.FailPerLevelBP
}

// Uses reports whether d is one of the recipe's inputs.
func (r *Recipe) Uses(d *item.Def) bool {
	for _, in := range r.Inputs {
		if in.Def == d {
			return true
		}
	}
	return false
}

// ActionTicks is how many ticks one action takes, rounded to the nearest tick and at least one.
func (r *Recipe) ActionTicks(tickHz int) uint32 {
	return uint32(max(1, math.Round(float64(r.ActionMs)*float64(tickHz)/1000)))
}

// Catalog is every station and recipe, by id.
type Catalog struct {
	stations  []*Station
	stationBy map[string]*Station
	recipes   []*Recipe
	byID      map[string]*Recipe
}

// Get returns the recipe with this id, or nil.
func (c *Catalog) Get(id string) *Recipe { return c.byID[id] }

// All is every recipe, in file order (files sorted by name).
func (c *Catalog) All() []*Recipe { return c.recipes }

// Station returns the station kind with this id, or nil.
func (c *Catalog) Station(id string) *Station { return c.stationBy[id] }

// Stations is every station kind, in data/stations.json order.
func (c *Catalog) Stations() []*Station { return c.stations }

// Limits on recipe data.
const (
	// MaxIDLen: recipe ids travel in make and make_menu (string<48>).
	MaxIDLen = 48
	// MaxPerStation is the most recipes one station can offer: make_menu lists them.
	MaxPerStation = 32
	MaxItems      = 8
	MinActionMs   = 600
	MaxActionMs   = 60_000
	maxXP         = 100_000
	MaxNameChars  = 40
	MaxExamineLen = 200
)

var idPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,47}$`)
var colourPattern = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// Station shapes the client knows how to draw.
var shapes = map[string]bool{"camp_fire": true}

// NamedFile is a recipes file with its name, for error messages.
type NamedFile struct {
	Name string
	File File
}

// NewCatalog checks the stations and the recipes files (by file name, in order) against the items,
// the skills (only those in processing may have recipes) and the level cap, and builds the catalog.
// Every problem is returned, not just the first.
func NewCatalog(sf StationsFile, files []NamedFile, items *item.Catalog, sk *skills.Catalog, processing map[string]bool, maxLevel int) (*Catalog, []error) {
	var problems []error
	c := &Catalog{stationBy: map[string]*Station{}, byID: map[string]*Recipe{}}
	for i, s := range sf.Stations {
		bad := func(format string, args ...any) {
			problems = append(problems, fmt.Errorf("stations.json: station %d (%q): "+format, append([]any{i, s.ID}, args...)...))
		}
		if !idPattern.MatchString(s.ID) || c.stationBy[s.ID] != nil {
			bad("bad or duplicate id")
			continue
		}
		if k := utf8.RuneCountInString(s.Name); k == 0 || k > MaxNameChars {
			bad("name must be 1..%d characters", MaxNameChars)
		}
		if k := len(s.Examine); k == 0 || k > MaxExamineLen {
			bad("examine text must be 1..%d bytes", MaxExamineLen)
		}
		if s.Action == "" || utf8.RuneCountInString(s.Action) > 16 {
			bad("action must be 1..16 characters")
		}
		if !shapes[s.Model.Shape] || !colourPattern.MatchString(s.Model.Colour) {
			bad("model needs a known shape and a #rrggbb colour in lower case")
		}
		st := &Station{ID: s.ID, Index: i}
		c.stations = append(c.stations, st)
		c.stationBy[s.ID] = st
	}
	if len(c.stations) > 256 {
		problems = append(problems, fmt.Errorf("stations.json: at most 256 stations (StationKind is a u8)"))
	}
	perStation := map[*Station]int{}
	for _, nf := range files {
		bad := func(format string, args ...any) {
			problems = append(problems, fmt.Errorf("%s: "+format, append([]any{nf.Name}, args...)...))
		}
		f := nf.File
		if nf.Name != "recipes/"+f.Skill+".json" {
			bad("a recipes file is named after its skill: recipes/%s.json", f.Skill)
		}
		skill, ok := sk.Index(f.Skill)
		if !ok || !processing[f.Skill] {
			bad("%q isn't a processing skill", f.Skill)
		}
		if f.Action == "" || utf8.RuneCountInString(f.Action) > 16 {
			bad("action must be 1..16 characters")
		}
		if len(f.Recipes) == 0 {
			bad("no recipes")
		}
		for i, rf := range f.Recipes {
			if !idPattern.MatchString(rf.ID) {
				bad("recipe %d has a bad id %q (lower-case letters, digits, underscores, up to %d)", i, rf.ID, MaxIDLen)
				continue
			}
			if c.byID[rf.ID] != nil {
				bad("duplicate recipe id %q (ids are unique across every recipes file)", rf.ID)
				continue
			}
			r := c.build(rf, skill, f.Skill, items, maxLevel, func(format string, args ...any) {
				bad("%q: "+format, append([]any{rf.ID}, args...)...)
			})
			if r.Station != nil {
				if perStation[r.Station]++; perStation[r.Station] > MaxPerStation {
					bad("more than %d recipes at %s", MaxPerStation, r.Station.ID)
				}
			}
			c.recipes = append(c.recipes, r)
			c.byID[r.ID] = r
		}
	}
	return c, problems
}

func (c *Catalog) build(rf RecipeFile, skill int, skillID string, items *item.Catalog, maxLevel int, bad func(string, ...any)) *Recipe {
	r := &Recipe{ID: rf.ID, SkillID: skillID, Skill: skill, Level: rf.Level, XP: rf.XP, ActionMs: rf.ActionMs}
	if r.Station = c.stationBy[rf.Station]; r.Station == nil {
		bad("unknown station %q", rf.Station)
	}
	if r.Level < 1 || r.Level > maxLevel {
		bad("level must be 1..%d, got %d", maxLevel, r.Level)
	}
	if r.XP < 1 || r.XP > maxXP {
		bad("xp must be 1..%d, got %d", maxXP, r.XP)
	}
	if r.ActionMs < MinActionMs || r.ActionMs > MaxActionMs {
		bad("action_ms must be %d..%d, got %d", MinActionMs, MaxActionMs, r.ActionMs)
	}
	r.Inputs = stacks("inputs", rf.Inputs, items, bad)
	r.Outputs = stacks("outputs", rf.Outputs, items, bad)
	if len(rf.Inputs) == 0 || len(rf.Outputs) == 0 {
		bad("needs at least one input and one output")
	}
	if f := rf.Fail; f != nil {
		ch := f.Chance
		for _, p := range []float64{ch.BasePct, ch.PerLevelPct, ch.MinPct} {
			if math.Abs(p*100-math.Round(p*100)) > 1e-6 {
				bad("fail percentages have at most two decimals, got %v", p)
			}
		}
		if !(ch.MinPct >= 0 && ch.MinPct <= ch.BasePct && ch.BasePct <= 100 && ch.PerLevelPct >= 0 && ch.BasePct > 0) {
			bad("fail chance must have 0 <= min_pct <= base_pct <= 100, base_pct > 0 and per_level_pct >= 0")
		}
		r.CanFail = true
		r.FailBaseBP, r.FailPerLevelBP, r.FailMinBP = bp(ch.BasePct), bp(ch.PerLevelPct), bp(ch.MinPct)
		// A failure may give nothing at all (fail.outputs empty).
		r.FailOutputs = stacks("fail outputs", f.Outputs, items, bad)
	}
	return r
}

func stacks(what string, in []StackFile, items *item.Catalog, bad func(string, ...any)) []item.Stack {
	if len(in) > MaxItems {
		bad("at most %d %s", MaxItems, what)
	}
	seen := map[string]bool{}
	var out []item.Stack
	for _, s := range in {
		d := items.Get(s.Item)
		switch {
		case d == nil:
			bad("%s: unknown item %q", what, s.Item)
			continue
		case seen[s.Item]:
			bad("%s: %q listed twice", what, s.Item)
		case s.Qty < 1 || !d.Stackable && s.Qty > item.InventorySize:
			bad("%s: %d of %q (at least one; at most %d of an unstackable item)", what, s.Qty, s.Item, item.InventorySize)
		}
		seen[s.Item] = true
		out = append(out, item.Stack{Def: d, Qty: s.Qty})
	}
	return out
}

func bp(pct float64) int { return int(math.Round(pct * 100)) }

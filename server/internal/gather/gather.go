// Package gather is the resource node definitions from data/nodes/ and the gathering rules worked
// out from them (docs/design/skills.md, "Shared rules for gathering and processing"): the success
// chance at a level, how many ticks an attempt takes with a tool, which of a player's tools is used,
// and what a success gives. The region keeps each node's state and each player's gathering; this
// package holds no state and uses no randomness of its own, so its numbers are tested directly.
package gather

import (
	"fmt"
	"math"
	"regexp"
	"slices"
	"unicode/utf8"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/skills"
)

// File is one data/nodes/<skill>.json: every node of one skill (a gathering skill, or Herbology).
type File struct {
	About string `json:"about"`
	// Skill is the skill its nodes train (data/skills.json id).
	Skill string `json:"skill"`
	// Action is the right-click option on its nodes ("Chop"), and the verb in messages.
	Action string `json:"action"`
	// Tool is what the skill's tools are called in messages ("axe": "You need an axe"). Empty: its
	// nodes need no tool (herb patches are picked by hand), and gather at attempt_ms.
	Tool  string     `json:"tool,omitempty"`
	Nodes []NodeFile `json:"nodes"`
}

// NodeFile is one node type in a nodes file.
type NodeFile struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Examine string `json:"examine"`
	// Level is the level in the file's skill needed to gather from it.
	Level int `json:"level"`
	// XP is given for each success.
	XP int64 `json:"xp"`
	// AttemptMs is how long one attempt takes with a tool of speed 100.
	AttemptMs int        `json:"attempt_ms"`
	Chance    ChanceFile `json:"chance"`
	// MinToolTier is the lowest tool tier that works on it (0 or 1: any tool).
	MinToolTier int `json:"min_tool_tier,omitempty"`
	// Gives is what a success gives: one entry, picked by weight.
	Gives []GiveFile `json:"gives"`
	// Yield is how many successes it gives before it runs out, picked evenly from min to max each
	// time it (re)appears.
	Yield struct {
		Min int `json:"min"`
		Max int `json:"max"`
	} `json:"yield"`
	// RespawnMs is how long it stays used up.
	RespawnMs int `json:"respawn_ms"`
	// Model is how the client draws it. The server only checks it.
	Model ModelFile `json:"model"`
}

// ChanceFile is a node's success chance: base_pct at the node's level, per_level_pct more for each
// level above it, and never more than max_pct. Percentages have up to two decimals.
type ChanceFile struct {
	BasePct     float64 `json:"base_pct"`
	PerLevelPct float64 `json:"per_level_pct"`
	MaxPct      float64 `json:"max_pct"`
}

// GiveFile is one thing a success can give.
type GiveFile struct {
	Item   string `json:"item"`
	Qty    int32  `json:"qty"`
	Weight int    `json:"weight"`
}

// ModelFile is a node's greybox look on the client: a shape, its colour, and its colour while used up.
type ModelFile struct {
	Shape          string `json:"shape"`
	Colour         string `json:"colour"`
	DepletedColour string `json:"depleted_colour"`
}

// Shapes the client knows how to draw.
var shapes = map[string]bool{"tree": true, "rock": true, "dig_site": true, "fishing_spot": true, "herb_patch": true}

// Node is one node type.
type Node struct {
	ID   string
	Name string
	// SkillID and Skill (its index in data/skills.json) say which skill it trains.
	SkillID string
	Skill   int
	Level   int
	XP      int64
	// AttemptMs is the attempt time with a tool of speed 100.
	AttemptMs int
	// The chance, in basis points (1/100 of a percent).
	BaseBP, PerLevelBP, MaxBP int
	MinToolTier               int
	// NoTool: it's gathered by hand (its file names no tool).
	NoTool bool
	Gives                     []Give
	TotalWeight               int
	YieldMin, YieldMax        int
	RespawnMs                 int
}

// Give is one thing a success can give.
type Give struct {
	Def    *item.Def
	Qty    int32
	Weight int
}

// ChanceBP is the chance an attempt succeeds at level, in basis points (out of 10,000). Below the
// node's level it's 0.
func (n *Node) ChanceBP(level int) int {
	if level < n.Level {
		return 0
	}
	return min(n.MaxBP, n.BaseBP+n.PerLevelBP*(level-n.Level))
}

// Pick is what a success gives, for a roll in [0, TotalWeight).
func (n *Node) Pick(roll int) Give {
	for _, g := range n.Gives {
		if roll < g.Weight {
			return g
		}
		roll -= g.Weight
	}
	return n.Gives[len(n.Gives)-1]
}

// AttemptTicks is how many ticks one attempt takes with a tool of this speed, rounded to the nearest
// tick and at least one.
func (n *Node) AttemptTicks(speedPct, tickHz int) uint32 {
	return msToTicks(float64(n.AttemptMs)*100/float64(speedPct), tickHz)
}

// RespawnTicks is how many ticks the node stays used up.
func (n *Node) RespawnTicks(tickHz int) uint32 {
	return msToTicks(float64(n.RespawnMs), tickHz)
}

func msToTicks(ms float64, tickHz int) uint32 {
	return uint32(max(1, math.Round(ms*float64(tickHz)/1000)))
}

// Catalog is every node type, by id.
type Catalog struct {
	nodes []*Node
	byID  map[string]*Node
}

// Get returns the node type with this id, or nil.
func (c *Catalog) Get(id string) *Node { return c.byID[id] }

// All is every node type, in file order (files sorted by name).
func (c *Catalog) All() []*Node { return c.nodes }

// Limits on node data.
const (
	// MaxIDLen: node ids travel as entity_enter.type_id (string<32>).
	MaxIDLen      = 32
	MaxNameChars  = 40
	MaxExamineLen = 200
	MinAttemptMs  = 600
	MaxAttemptMs  = 60_000
	MinRespawnMs  = 1_000
	MaxRespawnMs  = 3_600_000
	MaxYield      = 1_000
	maxXP         = 100_000
)

var idPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,31}$`)
var colourPattern = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// NewCatalog checks the nodes files (by file name, in order) against the items, the skills (only
// those in gatherable may have nodes: the gathering and processing skills, so Herbology can have herb
// patches) and the level cap, and builds the catalog. Every problem is returned, not just the first.
func NewCatalog(files []NamedFile, items *item.Catalog, sk *skills.Catalog, gatherable map[string]bool, maxLevel int) (*Catalog, []error) {
	var problems []error
	c := &Catalog{byID: map[string]*Node{}}
	for _, nf := range files {
		bad := func(format string, args ...any) {
			problems = append(problems, fmt.Errorf("%s: "+format, append([]any{nf.Name}, args...)...))
		}
		f := nf.File
		if nf.Name != "nodes/"+f.Skill+".json" {
			bad("a nodes file is named after its skill: nodes/%s.json", f.Skill)
		}
		skill, ok := sk.Index(f.Skill)
		if !ok || !gatherable[f.Skill] {
			bad("%q isn't a skill with nodes (gathering, or processing)", f.Skill)
		}
		if f.Action == "" || utf8.RuneCountInString(f.Action) > 16 {
			bad("action must be 1..16 characters")
		}
		if utf8.RuneCountInString(f.Tool) > 16 {
			bad("tool must be at most 16 characters")
		}
		if len(f.Nodes) == 0 {
			bad("no nodes")
		}
		bestTier := 0
		for _, d := range items.All() {
			if d.Tool != nil && d.Tool.Skill == f.Skill {
				bestTier = max(bestTier, d.Tool.Tier)
			}
		}
		for i, df := range f.Nodes {
			if !idPattern.MatchString(df.ID) {
				bad("node %d has a bad id %q (lower-case letters, digits, underscores, up to %d)", i, df.ID, MaxIDLen)
				continue
			}
			if c.byID[df.ID] != nil {
				bad("duplicate node id %q", df.ID)
				continue
			}
			n := buildNode(df, skill, f.Skill, items, maxLevel, func(format string, args ...any) {
				bad("%q: "+format, append([]any{df.ID}, args...)...)
			})
			n.NoTool = f.Tool == ""
			switch {
			case n.NoTool && n.MinToolTier != 0:
				bad("%q: a node gathered by hand can't need a tool tier", df.ID)
			case !n.NoTool && bestTier < max(1, n.MinToolTier):
				bad("%q: no %s tool of tier %d or better in items.json", df.ID, f.Skill, max(1, n.MinToolTier))
			}
			c.nodes = append(c.nodes, n)
			c.byID[n.ID] = n
		}
	}
	return c, problems
}

// NamedFile is a nodes file with its name, for error messages.
type NamedFile struct {
	Name string
	File File
}

func buildNode(df NodeFile, skill int, skillID string, items *item.Catalog, maxLevel int, bad func(string, ...any)) *Node {
	n := &Node{
		ID: df.ID, Name: df.Name, SkillID: skillID, Skill: skill, Level: df.Level, XP: df.XP,
		AttemptMs: df.AttemptMs, MinToolTier: df.MinToolTier,
		BaseBP: bp(df.Chance.BasePct), PerLevelBP: bp(df.Chance.PerLevelPct), MaxBP: bp(df.Chance.MaxPct),
		YieldMin: df.Yield.Min, YieldMax: df.Yield.Max, RespawnMs: df.RespawnMs,
	}
	if k := utf8.RuneCountInString(df.Name); k == 0 || k > MaxNameChars {
		bad("name must be 1..%d characters", MaxNameChars)
	}
	if k := len(df.Examine); k == 0 || k > MaxExamineLen {
		bad("examine text must be 1..%d bytes", MaxExamineLen)
	}
	if n.Level < 1 || n.Level > maxLevel {
		bad("level must be 1..%d, got %d", maxLevel, n.Level)
	}
	if n.XP < 1 || n.XP > maxXP {
		bad("xp must be 1..%d, got %d", maxXP, n.XP)
	}
	if n.AttemptMs < MinAttemptMs || n.AttemptMs > MaxAttemptMs {
		bad("attempt_ms must be %d..%d, got %d", MinAttemptMs, MaxAttemptMs, n.AttemptMs)
	}
	ch := df.Chance
	for _, p := range []float64{ch.BasePct, ch.PerLevelPct, ch.MaxPct} {
		if math.Abs(p*100-math.Round(p*100)) > 1e-6 {
			bad("chance percentages have at most two decimals, got %v", p)
		}
	}
	if !(ch.BasePct > 0 && ch.BasePct <= ch.MaxPct && ch.MaxPct <= 100 && ch.PerLevelPct >= 0) {
		bad("chance must have 0 < base_pct <= max_pct <= 100 and per_level_pct >= 0")
	}
	if n.MinToolTier < 0 {
		bad("min_tool_tier must be at least 1 if set")
	}
	if len(df.Gives) == 0 {
		bad("gives nothing")
	}
	for _, g := range df.Gives {
		d := items.Get(g.Item)
		switch {
		case d == nil:
			bad("gives unknown item %q", g.Item)
			continue
		case g.Qty < 1 || !d.Stackable && g.Qty != 1:
			bad("gives %d of %q: one of an unstackable item, at least one of a stackable one", g.Qty, g.Item)
		case g.Weight < 1:
			bad("%q has weight %d; weights are at least 1", g.Item, g.Weight)
		}
		n.Gives = append(n.Gives, Give{Def: d, Qty: g.Qty, Weight: g.Weight})
		n.TotalWeight += max(0, g.Weight)
	}
	if n.YieldMin < 1 || n.YieldMin > n.YieldMax || n.YieldMax > MaxYield {
		bad("yield must have 1 <= min <= max <= %d", MaxYield)
	}
	if n.RespawnMs < MinRespawnMs || n.RespawnMs > MaxRespawnMs {
		bad("respawn_ms must be %d..%d, got %d", MinRespawnMs, MaxRespawnMs, n.RespawnMs)
	}
	m := df.Model
	if !shapes[m.Shape] {
		bad("unknown model shape %q", m.Shape)
	}
	if !colourPattern.MatchString(m.Colour) || !colourPattern.MatchString(m.DepletedColour) {
		bad("model colours must be #rrggbb in lower case")
	}
	return n
}

func bp(pct float64) int { return int(math.Round(pct * 100)) }

// Tools is what a player has for a node: the tool they'd use, or why none works.
type Tools struct {
	// Use is the best tool they can use on it, or nil.
	Use *item.Def
	// When Use is nil: TooHigh is a tool for the skill whose level they don't have yet (the one
	// needing the lowest level), and TooWeak a usable one below the node's minimum tier. Both nil:
	// they have no tool for the skill.
	TooHigh, TooWeak *item.Def
}

// BestTool picks the tool a player with this level in the node's skill uses on it, from what they
// hold in the main hand and carry in the inventory: the highest tier they can use, then the fastest,
// then the main hand, then the first inventory slot.
func BestTool(n *Node, h *item.Holder, level int) Tools {
	var t Tools
	consider := func(d *item.Def) {
		if d == nil || d.Tool == nil || d.Tool.Skill != n.SkillID {
			return
		}
		tl := d.Tool
		switch {
		case tl.Level > level:
			if t.TooHigh == nil || tl.Level < t.TooHigh.Tool.Level {
				t.TooHigh = d
			}
		case tl.Tier < max(1, n.MinToolTier):
			if t.TooWeak == nil || better(tl, t.TooWeak.Tool) {
				t.TooWeak = d
			}
		case t.Use == nil || better(tl, t.Use.Tool):
			t.Use = d
		}
	}
	consider(h.Equipped(item.MainHand).Def)
	for i := range item.InventorySize {
		consider(h.Inventory(i).Def)
	}
	return t
}

func better(a, b *item.Tool) bool {
	return a.Tier > b.Tier || a.Tier == b.Tier && a.SpeedPct > b.SpeedPct
}

// Fits reports whether at least one thing the node gives would fit in the holder.
func Fits(n *Node, h *item.Holder) bool {
	return slices.ContainsFunc(n.Gives, func(g Give) bool { return h.Fits(g.Def, g.Qty) })
}

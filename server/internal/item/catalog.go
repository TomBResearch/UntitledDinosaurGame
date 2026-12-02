// Package item is the only way items move (docs/architecture/world-server.md, "Item safety"): the
// item definitions from data/items.json, a player's inventory and equipment (Holder), and every
// operation on them. Items are moved between slots and containers, or created and destroyed by named
// sources and sinks, each with a Reason. Nothing else changes a container.
//
// Every operation checks everything first and then changes everything at once: it works on a copy
// of the containers and commits the copy only if the whole operation succeeds, so a refused or
// invalid operation changes nothing. That's also what will let a trade between two holders become
// one transaction later.
package item

import (
	"cmp"
	"fmt"
	"regexp"
	"slices"
	"unicode/utf8"
)

// Slot is an equipment slot. The values match the protocol's EquipSlot enum (a test checks).
type Slot uint8

// The equipment slots (docs/design/items-and-bank.md). A two-handed weapon goes in MainHand and
// keeps OffHand empty.
const (
	Head Slot = iota
	Neck
	Back
	Body
	Legs
	Hands
	Feet
	Ring
	MainHand
	OffHand
	Ammo
	// NumSlots is how many equipment slots there are.
	NumSlots
)

var slotIDs = [NumSlots]string{"head", "neck", "back", "body", "legs", "hands", "feet", "ring", "main_hand", "off_hand", "ammo"}

// String is the slot's id in data/items.json and in saves.
func (s Slot) String() string {
	if s < NumSlots {
		return slotIDs[s]
	}
	return fmt.Sprintf("Slot(%d)", uint8(s))
}

// ParseSlot reads a slot id.
func ParseSlot(id string) (Slot, bool) {
	for i, s := range slotIDs {
		if s == id {
			return Slot(i), true
		}
	}
	return 0, false
}

// The right-click options an item can have in data/items.json. Use picks the item to use on
// something (a station, such as a camp fire): it never reaches the server on its own. Eat needs a
// food block.
const (
	OptionEquip   = "equip"
	OptionDrop    = "drop"
	OptionExamine = "examine"
	OptionUse     = "use"
	OptionEat     = "eat"
)

var knownOptions = map[string]bool{OptionEquip: true, OptionDrop: true, OptionExamine: true, OptionUse: true, OptionEat: true}

// Def is one item type.
type Def struct {
	ID      string
	Name    string
	Examine string
	// Stackable items share one slot however many there are (up to MaxStack).
	Stackable bool
	// Tradeable: whether the item can be traded, once trading exists.
	Tradeable bool
	// Options are the right-click options, in menu order.
	Options []string
	// Equip is set for items that can be worn or wielded.
	Equip *Equip
	// Tool is set for gathering tools (axes, picks, shovels).
	Tool *Tool
	// Food is set for items that can be eaten.
	Food *Food
}

// Food makes an item edible (docs/design/combat.md, "Healing"): eating it uses it up and gives back
// Heal HP.
type Food struct {
	Heal int
}

// MaxHeal is the most HP one item can heal.
const MaxHeal = 10_000

// Has reports whether the item has a right-click option.
func (d *Def) Has(option string) bool { return slices.Contains(d.Options, option) }

// Equip says where an item is worn and what it takes to wear it.
type Equip struct {
	Slot Slot
	// TwoHanded weapons (MainHand only) need the off hand empty.
	TwoHanded bool
	// Requirements are the skill levels needed to equip it, sorted by skill.
	Requirements []Requirement
}

// Tool makes an item a gathering tool (docs/design/skills.md, "Tools"): it works on the nodes of
// one skill, carried in the inventory or held in the main hand.
type Tool struct {
	// Skill is the gathering skill it's for (data/skills.json id).
	Skill string
	// Tier is the tool's material tier (1 is the first). A node can need a minimum tier.
	Tier int
	// Level is the level in Skill needed to use it. A tool that can be wielded needs the same level to
	// equip it.
	Level int
	// SpeedPct is how fast it works: 100 is a node's attempt time, 150 makes each attempt take two
	// thirds as long.
	SpeedPct int
}

// Limits on a tool's speed, in percent of a node's attempt time.
const (
	MinToolSpeedPct = 50
	MaxToolSpeedPct = 500
)

// Requirement is a skill level needed to equip an item.
type Requirement struct {
	Skill string
	Level int
}

// File is data/items.json.
type File struct {
	About string    `json:"about"`
	Start StartFile `json:"start"`
	Items []DefFile `json:"items"`
}

// StartFile is what a new character has: equipment by slot id, and inventory stacks in order.
type StartFile struct {
	Equipment map[string]string `json:"equipment"`
	Inventory []StackFile       `json:"inventory"`
}

// StackFile is an amount of an item.
type StackFile struct {
	Item string `json:"item"`
	Qty  int32  `json:"qty"`
}

// DefFile is one item in data/items.json.
type DefFile struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	Examine   string     `json:"examine"`
	Stackable bool       `json:"stackable"`
	Tradeable bool       `json:"tradeable"`
	Options   []string   `json:"options"`
	Equip     *EquipFile `json:"equip,omitempty"`
	Tool      *ToolFile  `json:"tool,omitempty"`
	Food      *FoodFile  `json:"food,omitempty"`
}

// FoodFile is an item's food block.
type FoodFile struct {
	Heal int `json:"heal"`
}

// ToolFile is an item's tool block.
type ToolFile struct {
	Skill    string `json:"skill"`
	Tier     int    `json:"tier"`
	Level    int    `json:"level"`
	SpeedPct int    `json:"speed_pct"`
}

// EquipFile is an item's equip block.
type EquipFile struct {
	Slot         string         `json:"slot"`
	TwoHanded    bool           `json:"two_handed,omitempty"`
	Requirements map[string]int `json:"requirements,omitempty"`
}

// Catalog is every item type, by id.
type Catalog struct {
	defs  []*Def
	byID  map[string]*Def
	start Holder
}

// Limits on item text: names are shown in menus and the chat box, examine text in the chat box. An id
// is at most 48 bytes, like every content id, which is what the protocol carries.
const (
	MaxIDLen      = 48
	MaxNameChars  = 40
	MaxExamineLen = 200
)

var idPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,47}$`)

// NewCatalog checks data/items.json against the skills (by id) and the level cap, and builds the
// catalog. Every problem is returned, not just the first.
func NewCatalog(f File, skills map[string]bool, maxLevel int) (*Catalog, []error) {
	var problems []error
	bad := func(format string, args ...any) {
		problems = append(problems, fmt.Errorf("items.json: "+format, args...))
	}
	c := &Catalog{byID: map[string]*Def{}}
	for i, df := range f.Items {
		if !idPattern.MatchString(df.ID) {
			bad("item %d has a bad id %q (lower-case letters, digits, underscores, up to %d)", i, df.ID, MaxIDLen)
			continue
		}
		if c.byID[df.ID] != nil {
			bad("duplicate id %q", df.ID)
			continue
		}
		d := &Def{ID: df.ID, Name: df.Name, Examine: df.Examine, Stackable: df.Stackable, Tradeable: df.Tradeable, Options: df.Options}
		if n := utf8.RuneCountInString(df.Name); n == 0 || n > MaxNameChars {
			bad("%q: name must be 1..%d characters", df.ID, MaxNameChars)
		}
		if n := len(df.Examine); n == 0 || n > MaxExamineLen {
			bad("%q: examine text must be 1..%d bytes", df.ID, MaxExamineLen)
		}
		seen := map[string]bool{}
		for _, o := range df.Options {
			switch {
			case !knownOptions[o]:
				bad("%q: unknown option %q", df.ID, o)
			case seen[o]:
				bad("%q: option %q listed twice", df.ID, o)
			}
			seen[o] = true
		}
		if len(df.Options) == 0 {
			bad("%q has no options", df.ID)
		}
		if seen[OptionEquip] != (df.Equip != nil) {
			bad("%q: the equip option and the equip block go together", df.ID)
		}
		if df.Equip != nil {
			d.Equip = buildEquip(df, skills, maxLevel, bad)
		}
		if df.Tool != nil {
			d.Tool = buildTool(df, skills, maxLevel, bad)
		}
		if seen[OptionEat] != (df.Food != nil) {
			bad("%q: the eat option and the food block go together", df.ID)
		}
		if df.Food != nil {
			if df.Food.Heal < 1 || df.Food.Heal > MaxHeal {
				bad("%q: food heal must be 1..%d, got %d", df.ID, MaxHeal, df.Food.Heal)
			}
			if df.Stackable {
				bad("%q: food can't be stackable (one is eaten at a time, from its slot)", df.ID)
			}
			d.Food = &Food{Heal: df.Food.Heal}
		}
		c.defs = append(c.defs, d)
		c.byID[d.ID] = d
	}
	if len(problems) == 0 {
		c.start, problems = c.buildStart(f.Start)
	}
	return c, problems
}

func buildEquip(df DefFile, skills map[string]bool, maxLevel int, bad func(string, ...any)) *Equip {
	e := &Equip{TwoHanded: df.Equip.TwoHanded}
	s, ok := ParseSlot(df.Equip.Slot)
	if !ok {
		bad("%q: unknown equipment slot %q", df.ID, df.Equip.Slot)
	}
	e.Slot = s
	if e.TwoHanded && s != MainHand {
		bad("%q: only a main_hand item can be two-handed", df.ID)
	}
	// One stack per slot: only ammo stacks when worn, and ammo always stacks.
	if df.Stackable != (s == Ammo) && ok {
		bad("%q: stackable items go in the ammo slot, and only they do", df.ID)
	}
	for skill, level := range df.Equip.Requirements {
		if !skills[skill] {
			bad("%q: requirement for unknown skill %q", df.ID, skill)
		}
		if level < 1 || level > maxLevel {
			bad("%q: %s requirement must be 1..%d, got %d", df.ID, skill, maxLevel, level)
		}
		e.Requirements = append(e.Requirements, Requirement{Skill: skill, Level: level})
	}
	slices.SortFunc(e.Requirements, func(a, b Requirement) int { return cmp.Compare(a.Skill, b.Skill) })
	return e
}

func buildTool(df DefFile, skills map[string]bool, maxLevel int, bad func(string, ...any)) *Tool {
	t := &Tool{Skill: df.Tool.Skill, Tier: df.Tool.Tier, Level: df.Tool.Level, SpeedPct: df.Tool.SpeedPct}
	if !skills[t.Skill] {
		bad("%q: tool for unknown skill %q", df.ID, t.Skill)
	}
	if t.Tier < 1 {
		bad("%q: tool tier must be at least 1, got %d", df.ID, t.Tier)
	}
	if t.Level < 1 || t.Level > maxLevel {
		bad("%q: tool level must be 1..%d, got %d", df.ID, maxLevel, t.Level)
	}
	if t.SpeedPct < MinToolSpeedPct || t.SpeedPct > MaxToolSpeedPct {
		bad("%q: tool speed_pct must be %d..%d, got %d", df.ID, MinToolSpeedPct, MaxToolSpeedPct, t.SpeedPct)
	}
	if df.Stackable {
		bad("%q: a tool can't be stackable", df.ID)
	}
	if df.Equip != nil {
		// A wielded tool goes in the main hand and needs the same level to hold as to use.
		if df.Equip.Slot != MainHand.String() {
			bad("%q: a tool is wielded in main_hand, not %s", df.ID, df.Equip.Slot)
		}
		need := df.Equip.Requirements[t.Skill]
		if need == 0 {
			need = 1
		}
		if need != t.Level {
			bad("%q: equipping it must need level %d %s like using it does, not %d", df.ID, t.Level, t.Skill, need)
		}
	}
	return t
}

// buildStart checks the starting kit. It must fit, and a new character must be able to wear it.
func (c *Catalog) buildStart(f StartFile) (Holder, []error) {
	var problems []error
	var h Holder
	keys := make([]string, 0, len(f.Equipment))
	for k := range f.Equipment {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, slotID := range keys {
		id := f.Equipment[slotID]
		s, ok := ParseSlot(slotID)
		d := c.byID[id]
		switch {
		case !ok:
			problems = append(problems, fmt.Errorf("items.json: start: unknown equipment slot %q", slotID))
		case d == nil:
			problems = append(problems, fmt.Errorf("items.json: start: unknown item %q", id))
		case d.Equip == nil || d.Equip.Slot != s || d.Equip.TwoHanded && !h.equip[OffHand].Empty():
			problems = append(problems, fmt.Errorf("items.json: start: %q can't be worn in %s", id, slotID))
		case d.Stackable:
			problems = append(problems, fmt.Errorf("items.json: start: %q is stackable; start with it in the inventory", id))
		default:
			for _, r := range d.Equip.Requirements {
				if r.Level > 1 {
					problems = append(problems, fmt.Errorf("items.json: start: %q needs level %d %s", id, r.Level, r.Skill))
				}
			}
			h.equip[s] = Stack{Def: d, Qty: 1}
		}
	}
	if !h.equip[OffHand].Empty() && !h.equip[MainHand].Empty() && h.equip[MainHand].Def.Equip.TwoHanded {
		problems = append(problems, fmt.Errorf("items.json: start: a two-handed weapon and an off-hand item"))
	}
	for _, st := range f.Inventory {
		d := c.byID[st.Item]
		if d == nil {
			problems = append(problems, fmt.Errorf("items.json: start: unknown item %q", st.Item))
			continue
		}
		if err := h.Add(d, st.Qty, ReasonStart, nil); err != nil {
			problems = append(problems, fmt.Errorf("items.json: start: %d × %q: %w", st.Qty, st.Item, err))
		}
	}
	h.dirtyInv, h.dirtyEquip = 0, 0
	return h, problems
}

// Get returns the item with this id, or nil.
func (c *Catalog) Get(id string) *Def { return c.byID[id] }

// All is every item, in file order.
func (c *Catalog) All() []*Def { return c.defs }

// Start is a new character's inventory and equipment (data/items.json start).
func (c *Catalog) Start() Holder {
	h := c.start
	return h
}

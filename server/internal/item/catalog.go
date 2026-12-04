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
// food block, and drink a potion block.
const (
	OptionEquip   = "equip"
	OptionDrop    = "drop"
	OptionExamine = "examine"
	OptionUse     = "use"
	OptionEat     = "eat"
	OptionDrink   = "drink"
)

var knownOptions = map[string]bool{OptionEquip: true, OptionDrop: true, OptionExamine: true, OptionUse: true, OptionEat: true, OptionDrink: true}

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
	// Potion is set for items that can be drunk.
	Potion *Potion
	// Ammo is set for ammunition (shot and charm stones): it's worn in the ammo slot and used up by
	// the weapons of its class.
	Ammo *Ammunition
}

// Ammunition makes an item ammunition (docs/design/combat.md, "Ranged" and "Voodoo"): worn in the ammo
// slot, one is used up by each attack of a weapon of its class (shot by slingshots, charm stones by
// staffs). A weapon uses ammo of its own class up to its AmmoTier.
type Ammunition struct {
	// Class is the weapons that use it: Ranged (shot) or Voodoo (charm stones).
	Class Class
	// Tier is the ammo's tier within its class: for shot 1 is stone, 2 flint and so on up the rock
	// ladder; for charm stones 1 is bone, 2 shell and 3 tooth.
	Tier int
}

// Food makes an item edible (docs/design/combat.md, "Healing"): eating it uses it up and gives back
// Heal HP.
type Food struct {
	Heal int
}

// Potion makes an item drinkable (docs/design/herbology.md): drinking it uses it up and boosts
// skills for DurationMs.
type Potion struct {
	DurationMs int
	// Boosts are the skills it raises, in file order, each at most once.
	Boosts []PotionBoost
}

// PotionBoost is one skill a potion raises: by Levels plus Pct% of the player's level in it
// (rounded down), worked out when it's drunk.
type PotionBoost struct {
	// Skill is the skill's id (data/skills.json).
	Skill  string
	Levels int
	Pct    int
}

// Amount is how many levels the boost adds for a player at this level.
func (b PotionBoost) Amount(level int) int { return b.Levels + level*b.Pct/100 }

// Limits on potions: a boost is at most MaxBoostLevels plus MaxBoostPct% (so it fits the protocol's
// u8 even at the level cap), and lasts at most MaxPotionMs.
const (
	MaxBoostLevels = 50
	MaxBoostPct    = 50
	MinPotionMs    = 1_000
	MaxPotionMs    = 3_600_000
	MaxBoosts      = 4
)

// MaxHeal is the most HP one item can heal.
const MaxHeal = 10_000

// Has reports whether the item has a right-click option.
func (d *Def) Has(option string) bool { return slices.Contains(d.Options, option) }

// Equip says where an item is worn, what it takes to wear it, and what it does in combat.
type Equip struct {
	Slot Slot
	// TwoHanded weapons (MainHand only) need the off hand empty.
	TwoHanded bool
	// Requirements are the skill levels needed to equip it, sorted by skill.
	Requirements []Requirement
	// Weapon is set for a main-hand item that's a weapon: its style and attack speed. A main-hand item
	// without one (a wielded axe) fights like bare hands, with its bonuses.
	Weapon *Weapon
	// Bonuses are its combat bonuses (docs/design/combat.md). Every worn item's add up.
	Bonuses Bonuses
	// Modifiers change abilities while it's worn (docs/design/combat.md, "Abilities"). Every worn
	// item's add up. The abilities they name are checked against data/abilities.json by the ability
	// package.
	Modifiers []Modifier
}

// Modifier changes one number of one ability by Value percent while the item is worn, for example
// dash distance_pct 100 doubles the dash.
type Modifier struct {
	// Ability is the ability's id in data/abilities.json.
	Ability string
	// Stat is what it changes: one of ModifierStats.
	Stat string
	// Value is the change in percent: negative is less (a shorter cooldown).
	Value int
}

// ModifierStats are the stats a modifier can change. Which abilities each applies to is the ability
// package's to check.
var ModifierStats = []string{"cooldown_pct", "distance_pct", "duration_pct", "damage_pct"}

// Limits on one modifier's value, in percent.
const (
	MinModifierPct = -75
	MaxModifierPct = 300
	MaxModifiers   = 4
)

// Style is how a weapon attacks: crush, stab or slash (melee), ranged or voodoo.
type Style uint8

const (
	Crush Style = iota
	Stab
	Slash
	// Shoot is the ranged style: a slingshot firing shot.
	Shoot
	// Cast is the voodoo style: a staff casting charm stones.
	Cast
	// NumStyles is how many styles there are.
	NumStyles
)

var styleIDs = [NumStyles]string{"crush", "stab", "slash", "ranged", "voodoo"}

// String is the style's id in data/.
func (s Style) String() string {
	if s < NumStyles {
		return styleIDs[s]
	}
	return fmt.Sprintf("Style(%d)", uint8(s))
}

// ParseStyle reads a style id.
func ParseStyle(id string) (Style, bool) {
	for i, s := range styleIDs {
		if s == id {
			return Style(i), true
		}
	}
	return 0, false
}

// Class is the combat class a style belongs to, which is what bonuses are given for: melee (crush,
// stab, slash), ranged or voodoo.
type Class uint8

const (
	Melee Class = iota
	Ranged
	Voodoo
	// NumClasses is how many classes there are.
	NumClasses
)

// Class is the style's combat class.
func (s Style) Class() Class {
	switch s {
	case Shoot:
		return Ranged
	case Cast:
		return Voodoo
	}
	return Melee
}

var classIDs = [NumClasses]string{"melee", "ranged", "voodoo"}

// String is the class's id in data/.
func (c Class) String() string {
	if c < NumClasses {
		return classIDs[c]
	}
	return fmt.Sprintf("Class(%d)", uint8(c))
}

// ParseClass reads a class id.
func ParseClass(id string) (Class, bool) {
	for i, s := range classIDs {
		if s == id {
			return Class(i), true
		}
	}
	return 0, false
}

// Weapon is a weapon's part of an item.
type Weapon struct {
	Style Style
	// AttackSpeedMs is the time between attacks (rounded to ticks by the region).
	AttackSpeedMs int
	// Special is the id of its key-4 special in data/abilities.json, or "" for none (every craftable
	// weapon: the owner, 2026-12-03).
	Special string
	// RangeM is how far a ranged or voodoo weapon reaches, in metres (3D), with line of sight. 0 for
	// melee, whose reach is data/combat.json melee_range_m.
	RangeM float64
	// AmmoTier is the best ammo of its class a ranged or voodoo weapon uses (Ammo.Tier); 0 for melee.
	AmmoTier int
}

// FiresAmmo reports whether the weapon attacks from a distance, using up ammo of its class: a
// slingshot (ranged) or a staff (voodoo).
func (w *Weapon) FiresAmmo() bool { return w.Style.Class() != Melee }

// Uses reports whether the weapon can use some ammo: ammo of its class, up to its tier.
func (w *Weapon) Uses(a *Ammunition) bool {
	return a != nil && a.Class == w.Style.Class() && a.Tier <= w.AmmoTier
}

// Limits on a weapon's attack speed and a ranged weapon's range.
const (
	MinAttackSpeedMs = 600
	MaxAttackSpeedMs = 10_000
	MinRangeM        = 2
	MaxRangeM        = 20
)

// Bonuses are combat bonuses by class: accuracy (chance to hit), strength (max hit) and defence
// (against attacks of that class). The zero value is no bonuses.
type Bonuses struct {
	Accuracy, Strength, Defence [NumClasses]int
}

// Add adds b's bonuses to these.
func (a *Bonuses) Add(b *Bonuses) {
	for c := range NumClasses {
		a.Accuracy[c] += b.Accuracy[c]
		a.Strength[c] += b.Strength[c]
		a.Defence[c] += b.Defence[c]
	}
}

// Limits on one bonus of one item.
const (
	MinBonus = -64
	MaxBonus = 500
)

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
	About string `json:"about"`
	// Renames move saved items to new ids, by version (ADR 0021).
	Renames []RenameFile `json:"renames,omitempty"`
	Start   StartFile    `json:"start"`
	Items   []DefFile    `json:"items"`
}

// StartFile is what a new character has: equipment by slot id, and inventory stacks in order, plus
// every top-up.
type StartFile struct {
	Equipment map[string]string `json:"equipment"`
	Inventory []StackFile       `json:"inventory"`
	// TopUps are items added to the starting kit after characters were already being made, in
	// version order (1, 2, 3, …). A new character gets all of them; a character made before one gets
	// it once, when it next joins with room for it (Catalog.TopUp).
	TopUps []TopUpFile `json:"top_ups,omitempty"`
}

// TopUpFile is one versioned addition to the starting kit.
type TopUpFile struct {
	Version   int         `json:"version"`
	Inventory []StackFile `json:"inventory"`
}

// StackFile is an amount of an item.
type StackFile struct {
	Item string `json:"item"`
	Qty  int32  `json:"qty"`
}

// DefFile is one item in data/items.json.
type DefFile struct {
	ID        string      `json:"id"`
	Name      string      `json:"name"`
	Examine   string      `json:"examine"`
	Stackable bool        `json:"stackable"`
	Tradeable bool        `json:"tradeable"`
	Options   []string    `json:"options"`
	Equip     *EquipFile  `json:"equip,omitempty"`
	Tool      *ToolFile   `json:"tool,omitempty"`
	Food      *FoodFile   `json:"food,omitempty"`
	Potion    *PotionFile `json:"potion,omitempty"`
	Ammo      *AmmoFile   `json:"ammo,omitempty"`
}

// AmmoFile is an item's ammo block.
type AmmoFile struct {
	// Class is "ranged" (shot) or "voodoo" (charm stones).
	Class string `json:"class"`
	Tier  int    `json:"tier"`
}

// PotionFile is an item's potion block.
type PotionFile struct {
	DurationMs int               `json:"duration_ms"`
	Boosts     []PotionBoostFile `json:"boosts"`
}

// PotionBoostFile is one boost in a potion block.
type PotionBoostFile struct {
	Skill  string `json:"skill"`
	Levels int    `json:"levels"`
	Pct    int    `json:"pct"`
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
	// Weapon makes a main-hand item a weapon.
	Weapon *WeaponFile `json:"weapon,omitempty"`
	// Bonuses are its combat bonuses, by kind and then by class.
	Bonuses *BonusesFile `json:"bonuses,omitempty"`
	// Modifiers change abilities while it's worn.
	Modifiers []ModifierFile `json:"modifiers,omitempty"`
}

// WeaponFile is an equip block's weapon block.
type WeaponFile struct {
	Style         string `json:"style"`
	AttackSpeedMs int    `json:"attack_speed_ms"`
	// Special names its key-4 special in data/abilities.json (most weapons have none).
	Special string `json:"special,omitempty"`
	// RangeM and AmmoTier are for ranged weapons only.
	RangeM   float64 `json:"range_m,omitempty"`
	AmmoTier int     `json:"ammo_tier,omitempty"`
}

// ModifierFile is one of an equip block's ability modifiers.
type ModifierFile struct {
	Ability string `json:"ability"`
	Stat    string `json:"stat"`
	Value   int    `json:"value"`
}

// BonusesFile is an equip block's bonuses: each kind by class, leaving out the zeros.
type BonusesFile struct {
	Accuracy ClassBonusFile `json:"accuracy"`
	Strength ClassBonusFile `json:"strength"`
	Defence  ClassBonusFile `json:"defence"`
}

// ClassBonusFile is one kind of bonus for each class.
type ClassBonusFile struct {
	Melee  int `json:"melee,omitempty"`
	Ranged int `json:"ranged,omitempty"`
	Voodoo int `json:"voodoo,omitempty"`
}

func (f ClassBonusFile) array() [NumClasses]int { return [NumClasses]int{f.Melee, f.Ranged, f.Voodoo} }

// Catalog is every item type, by id.
type Catalog struct {
	defs   []*Def
	byID   map[string]*Def
	start  Holder
	topUps []topUp
	// renames are data/items.json renames by version: renames[v-1] is version v's, old id to new.
	renames []map[string]string
}

// topUp is one versioned addition to the starting kit.
type topUp struct {
	version int
	stacks  []Stack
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
		if seen[OptionDrink] != (df.Potion != nil) {
			bad("%q: the drink option and the potion block go together", df.ID)
		}
		if df.Potion != nil {
			d.Potion = buildPotion(df, skills, bad)
		}
		// Ammo is worn in the ammo slot, and only ammo is.
		inAmmoSlot := df.Equip != nil && df.Equip.Slot == Ammo.String()
		if (df.Ammo != nil) != inAmmoSlot {
			bad("%q: an ammo block and the ammo slot go together", df.ID)
		}
		if df.Ammo != nil {
			if df.Ammo.Tier < 1 || df.Ammo.Tier > MaxAmmoTier {
				bad("%q: ammo tier must be 1..%d, got %d", df.ID, MaxAmmoTier, df.Ammo.Tier)
			}
			cl, ok := ParseClass(df.Ammo.Class)
			if !ok || cl == Melee {
				bad("%q: ammo class must be ranged or voodoo, got %q", df.ID, df.Ammo.Class)
			}
			d.Ammo = &Ammunition{Class: cl, Tier: df.Ammo.Tier}
		}
		c.defs = append(c.defs, d)
		c.byID[d.ID] = d
	}
	problems = append(problems, c.checkAmmoTiers()...)
	if len(problems) == 0 {
		problems = c.buildRenames(f.Renames)
	}
	if len(problems) == 0 {
		c.start, problems = c.buildStart(f.Start)
		c.start.ids = len(c.renames)
	}
	return c, problems
}

// MaxAmmoTier is the highest ammo tier.
const MaxAmmoTier = 20

// checkAmmoTiers checks that every ranged and voodoo weapon has ammo it can use.
func (c *Catalog) checkAmmoTiers() []error {
	var problems []error
	for _, d := range c.defs {
		if d.Equip == nil || d.Equip.Weapon == nil || !d.Equip.Weapon.FiresAmmo() {
			continue
		}
		if c.BestAmmo(d.Equip.Weapon) == nil {
			problems = append(problems, fmt.Errorf("items.json: %q: there's no %s ammo of tier %d or below for it to use", d.ID, d.Equip.Weapon.Style.Class(), d.Equip.Weapon.AmmoTier))
		}
	}
	return problems
}

// BestAmmo is the highest-tier ammo a ranged or voodoo weapon can use (the first in file order of
// that tier), or nil: what its examine text and the wiki call "fires up to" or "casts up to".
func (c *Catalog) BestAmmo(w *Weapon) *Def {
	var best *Def
	for _, d := range c.defs {
		if w.Uses(d.Ammo) && (best == nil || d.Ammo.Tier > best.Ammo.Tier) {
			best = d
		}
	}
	return best
}

func buildPotion(df DefFile, skills map[string]bool, bad func(string, ...any)) *Potion {
	pf := df.Potion
	p := &Potion{DurationMs: pf.DurationMs}
	if df.Stackable {
		bad("%q: potions can't be stackable (one dose is drunk at a time, from its slot)", df.ID)
	}
	if df.Food != nil {
		bad("%q: an item is food or a potion, not both", df.ID)
	}
	if pf.DurationMs < MinPotionMs || pf.DurationMs > MaxPotionMs {
		bad("%q: potion duration_ms must be %d..%d, got %d", df.ID, MinPotionMs, MaxPotionMs, pf.DurationMs)
	}
	if len(pf.Boosts) == 0 || len(pf.Boosts) > MaxBoosts {
		bad("%q: a potion has 1..%d boosts", df.ID, MaxBoosts)
	}
	seen := map[string]bool{}
	for _, b := range pf.Boosts {
		switch {
		case !skills[b.Skill]:
			bad("%q: boosts unknown skill %q", df.ID, b.Skill)
		case seen[b.Skill]:
			bad("%q: boosts %q twice", df.ID, b.Skill)
		case b.Levels < 0 || b.Levels > MaxBoostLevels || b.Pct < 0 || b.Pct > MaxBoostPct || b.Levels+b.Pct == 0:
			bad("%q: a boost to %q needs levels 0..%d and pct 0..%d, not both 0", df.ID, b.Skill, MaxBoostLevels, MaxBoostPct)
		}
		seen[b.Skill] = true
		p.Boosts = append(p.Boosts, PotionBoost(b))
	}
	return p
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
	if w := df.Equip.Weapon; w != nil {
		style, ok := ParseStyle(w.Style)
		switch {
		case s != MainHand:
			bad("%q: only a main_hand item can be a weapon", df.ID)
		case !ok:
			bad("%q: unknown weapon style %q (crush, stab, slash, ranged or voodoo)", df.ID, w.Style)
		case w.AttackSpeedMs < MinAttackSpeedMs || w.AttackSpeedMs > MaxAttackSpeedMs:
			bad("%q: attack_speed_ms must be %d..%d, got %d", df.ID, MinAttackSpeedMs, MaxAttackSpeedMs, w.AttackSpeedMs)
		case style.Class() != Melee && !(w.RangeM >= MinRangeM && w.RangeM <= MaxRangeM):
			bad("%q: a ranged or voodoo weapon's range_m must be %d..%d, got %v", df.ID, MinRangeM, MaxRangeM, w.RangeM)
		case style.Class() != Melee && (w.AmmoTier < 1 || w.AmmoTier > MaxAmmoTier):
			bad("%q: a ranged or voodoo weapon's ammo_tier must be 1..%d, got %d", df.ID, MaxAmmoTier, w.AmmoTier)
		case style.Class() == Melee && (w.RangeM != 0 || w.AmmoTier != 0):
			bad("%q: only a ranged or voodoo weapon has range_m and ammo_tier", df.ID)
		}
		e.Weapon = &Weapon{Style: style, AttackSpeedMs: w.AttackSpeedMs, Special: w.Special, RangeM: w.RangeM, AmmoTier: w.AmmoTier}
	}
	if len(df.Equip.Modifiers) > MaxModifiers {
		bad("%q: at most %d modifiers", df.ID, MaxModifiers)
	}
	seenMod := map[[2]string]bool{}
	for _, m := range df.Equip.Modifiers {
		k := [2]string{m.Ability, m.Stat}
		switch {
		case !slices.Contains(ModifierStats, m.Stat):
			bad("%q: unknown modifier stat %q (one of %v)", df.ID, m.Stat, ModifierStats)
		case m.Value == 0 || m.Value < MinModifierPct || m.Value > MaxModifierPct:
			bad("%q: a modifier's value must be %d..%d and not 0, got %d", df.ID, MinModifierPct, MaxModifierPct, m.Value)
		case seenMod[k]:
			bad("%q: modifies %s %s twice", df.ID, m.Ability, m.Stat)
		}
		seenMod[k] = true
		e.Modifiers = append(e.Modifiers, Modifier(m))
	}
	if b := df.Equip.Bonuses; b != nil {
		e.Bonuses = Bonuses{Accuracy: b.Accuracy.array(), Strength: b.Strength.array(), Defence: b.Defence.array()}
		for _, kind := range [][NumClasses]int{e.Bonuses.Accuracy, e.Bonuses.Strength, e.Bonuses.Defence} {
			for _, v := range kind {
				if v < MinBonus || v > MaxBonus {
					bad("%q: a bonus must be %d..%d, got %d", df.ID, MinBonus, MaxBonus, v)
				}
			}
		}
	}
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
	for i, tf := range f.TopUps {
		if tf.Version != i+1 {
			problems = append(problems, fmt.Errorf("items.json: start: top_ups[%d] has version %d; versions count up from 1 with no gaps", i, tf.Version))
		}
		if len(tf.Inventory) == 0 {
			problems = append(problems, fmt.Errorf("items.json: start: top-up %d adds nothing", tf.Version))
		}
		t := topUp{version: tf.Version}
		for _, st := range tf.Inventory {
			d := c.byID[st.Item]
			if d == nil {
				problems = append(problems, fmt.Errorf("items.json: start: top-up %d: unknown item %q", tf.Version, st.Item))
				continue
			}
			// A new character gets every top-up, so the whole kit must fit.
			if err := h.Add(d, st.Qty, ReasonStart, nil); err != nil {
				problems = append(problems, fmt.Errorf("items.json: start: top-up %d: %d × %q: %w", tf.Version, st.Qty, st.Item, err))
			}
			t.stacks = append(t.stacks, Stack{Def: d, Qty: st.Qty})
		}
		c.topUps = append(c.topUps, t)
	}
	h.kit = len(f.TopUps)
	h.dirtyInv, h.dirtyEquip = 0, 0
	return h, problems
}

// Get returns the item with this id, or nil.
func (c *Catalog) Get(id string) *Def { return c.byID[id] }

// All is every item, in file order.
func (c *Catalog) All() []*Def { return c.defs }

// Start is a new character's inventory and equipment (data/items.json start), with every top-up.
func (c *Catalog) Start() Holder {
	h := c.start
	return h
}

// KitVersion is the latest starting-kit top-up's version (0 if there are none): what a new
// character's kit is.
func (c *Catalog) KitVersion() int { return len(c.topUps) }

// TopUp gives a holder the starting-kit top-ups it hasn't had (data/items.json start.top_ups), in
// version order, each one all or nothing. It stops at the first that doesn't fit, which is tried
// again next time (the next join). It returns what it added, one entry per stack, in order.
func (c *Catalog) TopUp(h *Holder, l Ledger) []Stack {
	var added []Stack
	for _, t := range c.topUps {
		if t.version <= h.kit {
			continue
		}
		n := *h
		ok := true
		for _, st := range t.stacks {
			if err := n.Add(st.Def, st.Qty, ReasonStart, nil); err != nil {
				ok = false
				break
			}
		}
		if !ok {
			break
		}
		n.kit = t.version
		*h = n
		if l != nil {
			for _, st := range t.stacks {
				l.Record(ReasonStart, st.Def, int64(st.Qty))
			}
		}
		added = append(added, t.stacks...)
	}
	return added
}

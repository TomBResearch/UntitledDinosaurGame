// Package quest is the quests in data/quests/ (docs/design/quests.md, "How a quest is built"): who
// can start one, its numbered stages and what moves each on, and its rewards. It also holds a
// player's progress in their quests (Log), which the region changes and the world saves in
// character_quests.
//
// The package has no state of its own beyond a player's Log, and no clock: the region decides when a
// trigger has happened (a kill, a talk, an area reached) and asks the quest what that means.
package quest

import (
	"fmt"
	"maps"
	"regexp"
	"slices"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
)

// Done is the stage of a completed quest (and what quest_state sends for one).
const Done = 255

// Limits on a quest.
const (
	MaxStages      = 50
	MaxRewardItems = 10
	MaxJournal     = 600 // characters of journal text in one stage
	MaxQuestPoints = 50  // one quest's reward
	MaxCount       = 1000
	MaxFlags       = 32  // flags one quest keeps for a player
	MaxQuests      = 400 // quests in all: the quests message lists at most this many
)

// File is one data/quests/<id>.json.
type File struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	// Premium quests can't be started without Premium (staff count as Premium).
	Premium bool `json:"premium"`
	// Start is the journal text before the quest is started: where to begin.
	Start        string           `json:"start"`
	Requirements RequirementsFile `json:"requirements"`
	// Stages are 1..N in order. Each has its journal text and what moves it on.
	Stages []StageFile `json:"stages"`
	// Complete is the journal text once it's done.
	Complete string      `json:"complete"`
	Rewards  RewardsFile `json:"rewards"`
}

// RequirementsFile is what a player needs to start a quest (besides Premium for a premium one).
type RequirementsFile struct {
	// Skills are levels needed (base levels: boosts don't count).
	Skills []SkillLevelFile `json:"skills"`
	// Quests must be complete first.
	Quests []string `json:"quests"`
}

// SkillLevelFile is a level in a skill.
type SkillLevelFile struct {
	Skill string `json:"skill"`
	Level int    `json:"level"`
}

// StageFile is one stage.
type StageFile struct {
	// Journal is what the journal says while this stage is the current one (and after, as the story so far).
	Journal string `json:"journal"`
	// Until is what moves the stage on, or nil if only dialogue does (a set_stage effect).
	Until *TriggerFile `json:"until,omitempty"`
}

// TriggerFile is one trigger: exactly one field is set.
type TriggerFile struct {
	Talk  *TalkFile  `json:"talk,omitempty"`
	Kill  *KillFile  `json:"kill,omitempty"`
	Bring *BringFile `json:"bring,omitempty"`
	Have  *HaveFile  `json:"have,omitempty"`
	Reach *ReachFile `json:"reach,omitempty"`
	Use   *UseFile   `json:"use,omitempty"`
}

// TalkFile: talk to an NPC (and pick one of its dialogue options, if Option is set).
type TalkFile struct {
	NPC    string `json:"npc"`
	Option string `json:"option,omitempty"`
}

// KillFile: kill Count of a creature, optionally only inside a QuestTrigger area. A kill counts for
// whoever gets its drops (the most damage), and is inside the area if the creature died there.
type KillFile struct {
	Creature string `json:"creature"`
	Count    int    `json:"count"`
	Area     string `json:"area,omitempty"`
}

// BringFile: talk to an NPC while holding the items, which are taken.
type BringFile struct {
	NPC   string          `json:"npc"`
	Items []ItemStackFile `json:"items"`
}

// HaveFile: hold the items in the inventory (they aren't taken).
type HaveFile struct {
	Items []ItemStackFile `json:"items"`
}

// ReachFile: walk into a QuestTrigger area.
type ReachFile struct {
	Area string `json:"area"`
}

// UseFile: use an inventory item on something: exactly one of an NPC, a creature, a resource node
// (by type id), or the ground inside an area. The item isn't used up unless Consume is set.
type UseFile struct {
	Item     string `json:"item"`
	NPC      string `json:"npc,omitempty"`
	Creature string `json:"creature,omitempty"`
	Node     string `json:"node,omitempty"`
	Area     string `json:"area,omitempty"`
	Consume  bool   `json:"consume,omitempty"`
}

// ItemStackFile is an item and how many.
type ItemStackFile struct {
	Item string `json:"item"`
	Qty  int32  `json:"qty"`
}

// RewardsFile is what finishing gives.
type RewardsFile struct {
	XP          []SkillXPFile   `json:"xp"`
	Items       []ItemStackFile `json:"items"`
	QuestPoints int             `json:"quest_points"`
}

// SkillXPFile is XP in a skill.
type SkillXPFile struct {
	Skill string `json:"skill"`
	XP    int64  `json:"xp"`
}

// TriggerKind says what a stage waits for.
type TriggerKind uint8

const (
	// Dialogue: only a dialogue effect moves it on.
	Dialogue TriggerKind = iota
	Talk
	Kill
	Bring
	Have
	Reach
	Use
)

// Trigger is a checked TriggerFile. Which fields mean anything depends on Kind.
type Trigger struct {
	Kind TriggerKind
	// NPC: Talk, Bring, Use (on an NPC). Option: Talk.
	NPC, Option string
	// Creature: Kill, Use (on a creature). Count: Kill.
	Creature string
	Count    int
	// Area: Kill (optional), Reach, Use (on the ground there).
	Area string
	// Node: Use (on a resource node of this type).
	Node string
	// Items: Bring, Have. Item (and Consume): Use.
	Items   []item.Stack
	Item    *item.Def
	Consume bool
}

// Stage is a checked stage.
type Stage struct {
	Journal string
	Until   Trigger
}

// Quest is a checked quest.
type Quest struct {
	ID       string
	Name     string
	Premium  bool
	Skills   []SkillLevel
	Requires []*Quest
	Stages   []Stage
	XP       []SkillXP
	Items    []item.Stack
	Points   int
}

// SkillLevel is a level needed in a skill.
type SkillLevel struct {
	Skill string
	Level int
}

// SkillXP is XP given in a skill.
type SkillXP struct {
	Skill string
	XP    int64
}

// Refs is how a catalog checks the ids a quest names against the rest of the content.
type Refs struct {
	Items     *item.Catalog
	Skill     func(id string) bool
	Creature  func(id string) bool
	Node      func(id string) bool
	Area      func(id string) bool
	MaxLevel  int
	MaxXP     int64
	MaxPoints int
}

// NamedFile is a quest file and its name relative to data/.
type NamedFile struct {
	Name string
	File File
}

// Catalog is every quest.
type Catalog struct {
	quests []*Quest
	byID   map[string]*Quest
}

var (
	idPattern   = regexp.MustCompile(`^[a-z][a-z0-9_]{1,47}$`)
	flagPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,31}$`)
)

// ValidFlag reports whether name can be a quest flag's name.
func ValidFlag(name string) bool { return flagPattern.MatchString(name) }

// NewCatalog checks the quest files. Every problem is returned together.
func NewCatalog(files []NamedFile, refs Refs) (*Catalog, []error) {
	c := &Catalog{byID: map[string]*Quest{}}
	var problems []error
	for _, nf := range files {
		bad := func(format string, args ...any) {
			problems = append(problems, fmt.Errorf("%s: "+format, append([]any{nf.Name}, args...)...))
		}
		f := nf.File
		if want := "quests/" + f.ID + ".json"; nf.Name != want {
			bad("id %q doesn't match the file name", f.ID)
		}
		if !idPattern.MatchString(f.ID) {
			bad("bad id %q", f.ID)
		}
		if c.byID[f.ID] != nil {
			bad("duplicate id %q", f.ID)
			continue
		}
		q := &Quest{ID: f.ID, Name: f.Name, Premium: f.Premium}
		if f.Name == "" || len([]rune(f.Name)) > 40 {
			bad("name must be 1..40 characters")
		}
		if f.Start == "" || len([]rune(f.Start)) > MaxJournal {
			bad("start text must be 1..%d characters", MaxJournal)
		}
		if f.Complete == "" || len([]rune(f.Complete)) > MaxJournal {
			bad("complete text must be 1..%d characters", MaxJournal)
		}
		for _, s := range f.Requirements.Skills {
			if !refs.Skill(s.Skill) {
				bad("requirements: unknown skill %q", s.Skill)
			}
			if s.Level < 1 || s.Level > refs.MaxLevel {
				bad("requirements: %s level must be 1..%d", s.Skill, refs.MaxLevel)
			}
			q.Skills = append(q.Skills, SkillLevel(s))
		}
		if len(f.Stages) == 0 || len(f.Stages) > MaxStages {
			bad("must have 1..%d stages", MaxStages)
		}
		for i, sf := range f.Stages {
			if sf.Journal == "" || len([]rune(sf.Journal)) > MaxJournal {
				bad("stage %d: journal text must be 1..%d characters", i+1, MaxJournal)
			}
			t, err := buildTrigger(sf.Until, refs)
			if err != nil {
				bad("stage %d: %v", i+1, err)
			}
			q.Stages = append(q.Stages, Stage{Journal: sf.Journal, Until: t})
		}
		for _, x := range f.Rewards.XP {
			if !refs.Skill(x.Skill) {
				bad("rewards: unknown skill %q", x.Skill)
			}
			if x.XP < 1 || x.XP > refs.MaxXP {
				bad("rewards: %s XP must be 1..%d", x.Skill, refs.MaxXP)
			}
			q.XP = append(q.XP, SkillXP(x))
		}
		if len(f.Rewards.Items) > MaxRewardItems {
			bad("rewards: at most %d items", MaxRewardItems)
		}
		items, err := stacks(f.Rewards.Items, refs.Items)
		if err != nil {
			bad("rewards: %v", err)
		}
		q.Items = items
		if p := f.Rewards.QuestPoints; p < 0 || p > MaxQuestPoints {
			bad("rewards: quest_points must be 0..%d", MaxQuestPoints)
		}
		q.Points = f.Rewards.QuestPoints
		c.quests = append(c.quests, q)
		c.byID[q.ID] = q
	}
	// Earlier quests, once every quest is known.
	total := 0
	for i, nf := range files {
		if i >= len(c.quests) || c.quests[i].ID != nf.File.ID {
			continue // a duplicate was skipped: the problem is already reported
		}
		q := c.quests[i]
		total += q.Points
		for _, id := range nf.File.Requirements.Quests {
			r := c.byID[id]
			if r == nil {
				problems = append(problems, fmt.Errorf("%s: requirements: unknown quest %q", nf.Name, id))
				continue
			}
			if r.Premium && !q.Premium {
				problems = append(problems, fmt.Errorf("%s: a free quest can't need the premium quest %q", nf.Name, id))
			}
			q.Requires = append(q.Requires, r)
		}
	}
	for _, q := range c.quests {
		if c.needs(q, q, map[*Quest]bool{}) {
			problems = append(problems, fmt.Errorf("quests/%s.json: requirements: it needs itself (through earlier quests)", q.ID))
		}
	}
	if len(c.quests) > MaxQuests {
		problems = append(problems, fmt.Errorf("quests: %d quests, more than %d", len(c.quests), MaxQuests))
	}
	if refs.MaxPoints > 0 && total > refs.MaxPoints {
		problems = append(problems, fmt.Errorf("quests: %d quest points in all, more than %d", total, refs.MaxPoints))
	}
	return c, problems
}

// needs reports whether q needs target, through its earlier quests.
func (c *Catalog) needs(q, target *Quest, seen map[*Quest]bool) bool {
	for _, r := range q.Requires {
		if r == target {
			return true
		}
		if !seen[r] {
			seen[r] = true
			if c.needs(r, target, seen) {
				return true
			}
		}
	}
	return false
}

func buildTrigger(f *TriggerFile, refs Refs) (Trigger, error) {
	if f == nil {
		return Trigger{Kind: Dialogue}, nil
	}
	n := 0
	for _, set := range []bool{f.Talk != nil, f.Kill != nil, f.Bring != nil, f.Have != nil, f.Reach != nil, f.Use != nil} {
		if set {
			n++
		}
	}
	if n != 1 {
		return Trigger{}, fmt.Errorf("until must have exactly one of talk, kill, bring, have, reach or use")
	}
	area := func(id string) error {
		if !refs.Area(id) {
			return fmt.Errorf("unknown quest area %q (a QuestTrigger in a region scene)", id)
		}
		return nil
	}
	switch {
	case f.Talk != nil:
		if !idPattern.MatchString(f.Talk.NPC) {
			return Trigger{}, fmt.Errorf("talk: bad npc id %q", f.Talk.NPC)
		}
		if f.Talk.Option != "" && !idPattern.MatchString(f.Talk.Option) {
			return Trigger{}, fmt.Errorf("talk: bad option id %q", f.Talk.Option)
		}
		return Trigger{Kind: Talk, NPC: f.Talk.NPC, Option: f.Talk.Option}, nil
	case f.Kill != nil:
		k := f.Kill
		if !refs.Creature(k.Creature) {
			return Trigger{}, fmt.Errorf("kill: unknown creature %q", k.Creature)
		}
		if k.Count < 1 || k.Count > MaxCount {
			return Trigger{}, fmt.Errorf("kill: count must be 1..%d", MaxCount)
		}
		if k.Area != "" {
			if err := area(k.Area); err != nil {
				return Trigger{}, fmt.Errorf("kill: %w", err)
			}
		}
		return Trigger{Kind: Kill, Creature: k.Creature, Count: k.Count, Area: k.Area}, nil
	case f.Bring != nil:
		if !idPattern.MatchString(f.Bring.NPC) {
			return Trigger{}, fmt.Errorf("bring: bad npc id %q", f.Bring.NPC)
		}
		items, err := stacks(f.Bring.Items, refs.Items)
		if err == nil && len(items) == 0 {
			err = fmt.Errorf("no items")
		}
		if err != nil {
			return Trigger{}, fmt.Errorf("bring: %w", err)
		}
		return Trigger{Kind: Bring, NPC: f.Bring.NPC, Items: items}, nil
	case f.Have != nil:
		items, err := stacks(f.Have.Items, refs.Items)
		if err == nil && len(items) == 0 {
			err = fmt.Errorf("no items")
		}
		if err != nil {
			return Trigger{}, fmt.Errorf("have: %w", err)
		}
		return Trigger{Kind: Have, Items: items}, nil
	case f.Reach != nil:
		if err := area(f.Reach.Area); err != nil {
			return Trigger{}, fmt.Errorf("reach: %w", err)
		}
		return Trigger{Kind: Reach, Area: f.Reach.Area}, nil
	}
	u := f.Use
	d := refs.Items.Get(u.Item)
	if d == nil {
		return Trigger{}, fmt.Errorf("use: unknown item %q", u.Item)
	}
	t := Trigger{Kind: Use, Item: d, Consume: u.Consume, NPC: u.NPC, Creature: u.Creature, Node: u.Node, Area: u.Area}
	targets := 0
	for _, s := range []string{u.NPC, u.Creature, u.Node, u.Area} {
		if s != "" {
			targets++
		}
	}
	switch {
	case targets != 1:
		return Trigger{}, fmt.Errorf("use: needs exactly one of npc, creature, node or area")
	case u.NPC != "" && !idPattern.MatchString(u.NPC):
		return Trigger{}, fmt.Errorf("use: bad npc id %q", u.NPC)
	case u.Creature != "" && !refs.Creature(u.Creature):
		return Trigger{}, fmt.Errorf("use: unknown creature %q", u.Creature)
	case u.Node != "" && !refs.Node(u.Node):
		return Trigger{}, fmt.Errorf("use: unknown node %q", u.Node)
	case u.Area != "":
		if err := area(u.Area); err != nil {
			return Trigger{}, fmt.Errorf("use: %w", err)
		}
	}
	return t, nil
}

// stacks checks a list of items: known, at least 1 each, no item twice, and a quantity that fits in an
// inventory for an item that doesn't stack.
func stacks(in []ItemStackFile, cat *item.Catalog) ([]item.Stack, error) {
	var out []item.Stack
	seen := map[string]bool{}
	for _, s := range in {
		d := cat.Get(s.Item)
		switch {
		case d == nil:
			return nil, fmt.Errorf("unknown item %q", s.Item)
		case seen[s.Item]:
			return nil, fmt.Errorf("item %q listed twice", s.Item)
		case s.Qty < 1:
			return nil, fmt.Errorf("%s: qty must be at least 1", s.Item)
		case !d.Stackable && s.Qty > item.InventorySize:
			return nil, fmt.Errorf("%s doesn't stack: qty must be 1..%d", s.Item, item.InventorySize)
		}
		seen[s.Item] = true
		out = append(out, item.Stack{Def: d, Qty: s.Qty})
	}
	return out, nil
}

// Get is a quest by id, or nil.
func (c *Catalog) Get(id string) *Quest {
	if c == nil {
		return nil
	}
	return c.byID[id]
}

// All is every quest, in file order.
func (c *Catalog) All() []*Quest {
	if c == nil {
		return nil
	}
	return c.quests
}

// Areas is every quest area id the quests name.
func (c *Catalog) Areas() []string {
	seen := map[string]bool{}
	for _, q := range c.All() {
		for _, s := range q.Stages {
			if s.Until.Area != "" {
				seen[s.Until.Area] = true
			}
		}
	}
	return slices.Sorted(maps.Keys(seen))
}

// Levels is a player's base skill levels, for requirements.
type Levels interface {
	Level(skill string) int
}

// CanStart reports whether a player with these levels, Premium or not, and this log can start q now:
// it isn't started, they have the levels, every earlier quest is done, and Premium for a premium quest.
func (q *Quest) CanStart(l *Log, lv Levels, premium bool) bool {
	return q.WhyNot(l, lv, premium).Reason == CanStart
}

// Reason is why a quest can or can't be started.
type Reason uint8

const (
	CanStart Reason = iota
	// AlreadyStarted: it's in progress or complete.
	AlreadyStarted
	// NeedsPremium: it's a premium quest and the player hasn't Premium.
	NeedsPremium
	// NeedsLevel: Skill is below Level.
	NeedsLevel
	// NeedsQuest: Quest isn't complete.
	NeedsQuest
)

// Refusal says whether a quest can be started, and if not, the first thing in the way.
type Refusal struct {
	Reason Reason
	// NeedsLevel: the skill and the base level it needs.
	Skill string
	Level int
	// NeedsQuest: the quest to finish first.
	Quest string
}

// WhyNot is CanStart with the reason: the first of already started, Premium, the skill levels (in
// data order) and the earlier quests (in data order) that stops it.
func (q *Quest) WhyNot(l *Log, lv Levels, premium bool) Refusal {
	switch {
	case l.Stage(q.ID) != 0:
		return Refusal{Reason: AlreadyStarted}
	case q.Premium && !premium:
		return Refusal{Reason: NeedsPremium}
	}
	for _, s := range q.Skills {
		if lv.Level(s.Skill) < s.Level {
			return Refusal{Reason: NeedsLevel, Skill: s.Skill, Level: s.Level}
		}
	}
	for _, r := range q.Requires {
		if l.Stage(r.ID) != Done {
			return Refusal{Reason: NeedsQuest, Quest: r.ID}
		}
	}
	return Refusal{}
}

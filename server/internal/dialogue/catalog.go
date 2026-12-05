package dialogue

import (
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"unicode/utf8"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
)

// idPattern is the shape of NPC, dialogue, node, option, quest and hook ids. NPC ids travel as
// entity_enter.type_id (string<32>), so they're kept to 32 bytes.
var (
	idPattern    = regexp.MustCompile(`^[a-z][a-z0-9_]{1,47}$`)
	npcIDPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,31}$`)
	hookPattern  = regexp.MustCompile(`^[a-z][a-z0-9_]{0,47}$`)
)

// NPCFile is one data/npcs/<id>.json.
type NPCFile struct {
	About    string       `json:"about"`
	ID       string       `json:"id"`
	Name     string       `json:"name"`
	Examine  string       `json:"examine"`
	Dialogue string       `json:"dialogue"`
	Model    NPCModelFile `json:"model"`
}

// NPCModelFile is an NPC's placeholder look on the client: a caveman with a look from
// data/appearance.json (the content package checks it) and the items he wears.
type NPCModelFile struct {
	Shape string            `json:"shape"`
	Look  map[string]string `json:"look"`
	Worn  []string          `json:"worn"`
}

// NPCShapes are the placeholder shapes the client can draw.
var NPCShapes = []string{"caveman"}

// NPC is one NPC type.
type NPC struct {
	ID, Name, Examine string
	Dialogue          *Dialogue
}

// NamedFile is a dialogue file with its path relative to data/.
type NamedFile struct {
	Name string
	File File
}

// NamedNPCFile is an NPC file with its path relative to data/.
type NamedNPCFile struct {
	Name string
	File NPCFile
}

// Catalog is every dialogue and NPC type.
type Catalog struct {
	dialogues map[string]*Dialogue
	npcs      map[string]*NPC
	npcList   []*NPC
}

// NPC returns an NPC type, or nil.
func (c *Catalog) NPC(id string) *NPC {
	if c == nil {
		return nil
	}
	return c.npcs[id]
}

// NPCs is every NPC type, sorted by id.
func (c *Catalog) NPCs() []*NPC { return c.npcList }

// Dialogue returns a dialogue, or nil.
func (c *Catalog) Dialogue(id string) *Dialogue {
	if c == nil {
		return nil
	}
	return c.dialogues[id]
}

// Dialogues is every dialogue, sorted by id.
func (c *Catalog) Dialogues() []*Dialogue {
	out := make([]*Dialogue, 0, len(c.dialogues))
	for _, d := range c.dialogues {
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// Content is what dialogue checks its ids against.
type Content struct {
	Items *item.Catalog
	// Skill says whether a skill id exists.
	Skill    func(id string) bool
	MaxLevel int
}

// NewCatalog builds and checks the dialogues and NPC types. Every problem is returned together.
func NewCatalog(dfiles []NamedFile, nfiles []NamedNPCFile, ct Content) (*Catalog, []error) {
	c := &Catalog{dialogues: map[string]*Dialogue{}, npcs: map[string]*NPC{}}
	var problems []error
	for _, nf := range dfiles {
		d, more := build(nf, ct)
		problems = append(problems, more...)
		if d == nil {
			continue
		}
		if c.dialogues[d.ID] != nil {
			problems = append(problems, fmt.Errorf("%s: duplicate id %q", nf.Name, d.ID))
			continue
		}
		c.dialogues[d.ID] = d
	}
	used := map[string]bool{}
	for _, nf := range nfiles {
		f := nf.File
		bad := func(format string, args ...any) {
			problems = append(problems, fmt.Errorf("%s: "+format, append([]any{nf.Name}, args...)...))
		}
		switch {
		case !npcIDPattern.MatchString(f.ID):
			bad("bad id %q (lower-case letters, digits, underscores, up to 32)", f.ID)
			continue
		case nf.Name != "npcs/"+f.ID+".json":
			bad("id %q doesn't match the file name", f.ID)
		case c.npcs[f.ID] != nil:
			bad("duplicate id %q", f.ID)
			continue
		}
		if n := utf8.RuneCountInString(f.Name); n == 0 || n > item.MaxNameChars {
			bad("name must be 1..%d characters", item.MaxNameChars)
		}
		if n := len(f.Examine); n == 0 || n > item.MaxExamineLen {
			bad("examine text must be 1..%d bytes", item.MaxExamineLen)
		}
		d := c.dialogues[f.Dialogue]
		if d == nil {
			bad("unknown dialogue %q (data/dialogue/)", f.Dialogue)
		}
		used[f.Dialogue] = true
		if !slices.Contains(NPCShapes, f.Model.Shape) {
			bad("model.shape must be one of %v, got %q", NPCShapes, f.Model.Shape)
		}
		for _, id := range f.Model.Worn {
			if ct.Items.Get(id) == nil {
				bad("model.worn has unknown item %q", id)
			}
		}
		n := &NPC{ID: f.ID, Name: f.Name, Examine: f.Examine, Dialogue: d}
		c.npcs[f.ID] = n
		c.npcList = append(c.npcList, n)
	}
	sort.Slice(c.npcList, func(i, j int) bool { return c.npcList[i].ID < c.npcList[j].ID })
	for _, d := range c.Dialogues() {
		if !used[d.ID] {
			problems = append(problems, fmt.Errorf("dialogue/%s.json: no NPC uses it", d.ID))
		}
	}
	return c, problems
}

// build loads and checks one dialogue file.
func build(nf NamedFile, ct Content) (*Dialogue, []error) {
	f := nf.File
	var problems []error
	bad := func(format string, args ...any) {
		problems = append(problems, fmt.Errorf("%s: "+format, append([]any{nf.Name}, args...)...))
	}
	switch {
	case !idPattern.MatchString(f.ID):
		bad("bad id %q (lower-case letters, digits, underscores)", f.ID)
		return nil, problems
	case nf.Name != "dialogue/"+f.ID+".json":
		bad("id %q doesn't match the file name", f.ID)
	case len(f.Nodes) == 0 || len(f.Nodes) > MaxNodes:
		bad("must have 1..%d nodes, has %d", MaxNodes, len(f.Nodes))
		return nil, problems
	}
	d := &Dialogue{ID: f.ID, Nodes: map[string]*Node{}}
	ids := make([]string, 0, len(f.Nodes))
	for id := range f.Nodes {
		ids = append(ids, id)
		if !idPattern.MatchString(id) {
			bad("bad node id %q", id)
		}
		d.Nodes[id] = &Node{ID: id, Dialogue: d}
	}
	sort.Strings(ids)
	node := func(where, id string, optional bool) *Node {
		if id == "" {
			if !optional {
				bad("%s: no node", where)
			}
			return nil
		}
		n := d.Nodes[id]
		if n == nil {
			bad("%s: unknown node %q", where, id)
		}
		return n
	}
	d.Start = node("start", f.Start, false)
	for _, id := range ids {
		nd, n := f.Nodes[id], d.Nodes[id]
		where := "nodes." + id
		if len(nd.Branch) > 0 {
			if nd.Text != "" || len(nd.Options) > 0 || nd.Next != "" {
				bad("%s: a branch node has no text, options or next", where)
			}
			for i, b := range nd.Branch {
				bw := fmt.Sprintf("%s.branch[%d]", where, i)
				conds, more := buildConds(nf.Name+": "+bw, b.If, ct)
				problems = append(problems, more...)
				last := i == len(nd.Branch)-1
				if last && len(conds) > 0 {
					bad("%s: the last target must have no conditions, so a branch always goes somewhere", bw)
				}
				if !last && len(conds) == 0 {
					bad("%s: only the last target can have no conditions (the ones after it could never be reached)", bw)
				}
				n.Branch = append(n.Branch, Branch{If: conds, Node: node(bw, b.Node, false)})
			}
			continue
		}
		n.Text = nd.Text
		if c := utf8.RuneCountInString(nd.Text); c == 0 || c > MaxLineChars {
			bad("%s: text must be 1..%d characters, has %d", where, MaxLineChars, c)
		}
		for _, name := range Placeholders(nd.Text) {
			if !hookPattern.MatchString(name) {
				bad("%s: bad placeholder {%s} (lower-case letters, digits, underscores)", where, name)
			}
		}
		if len(nd.Options) > MaxOptions {
			bad("%s: at most %d options, has %d", where, MaxOptions, len(nd.Options))
		}
		if len(nd.Options) > 0 && nd.Next != "" {
			bad("%s: a line has options or next, not both", where)
		}
		n.Next = node(where+".next", nd.Next, true)
		labels := map[string]bool{}
		for i, of := range nd.Options {
			ow := fmt.Sprintf("%s.options[%d]", where, i)
			o := &Option{Num: i + 1, Label: strconv.Itoa(i + 1), Text: of.Text}
			if of.ID != "" {
				if !idPattern.MatchString(of.ID) {
					bad("%s: bad id %q", ow, of.ID)
				}
				o.Label = of.ID
			}
			if labels[o.Label] {
				bad("%s: duplicate option id %q in the node", ow, o.Label)
			}
			labels[o.Label] = true
			if c := utf8.RuneCountInString(of.Text); c == 0 || c > MaxOptionChars {
				bad("%s: text must be 1..%d characters, has %d", ow, MaxOptionChars, c)
			}
			var more []error
			o.If, more = buildConds(nf.Name+": "+ow, of.If, ct)
			problems = append(problems, more...)
			o.Do, more = buildEffects(nf.Name+": "+ow, of.Do, ct)
			problems = append(problems, more...)
			o.Next = node(ow+".next", of.Next, true)
			n.Options = append(n.Options, o)
		}
	}
	if len(problems) > 0 {
		return nil, problems
	}
	problems = append(problems, d.checkGraph(nf.Name)...)
	if len(problems) > 0 {
		return nil, problems
	}
	return d, nil
}

// checkGraph refuses nodes the start can't reach (usually a typo) and loops of branch nodes (which
// would never say anything).
func (d *Dialogue) checkGraph(name string) []error {
	var problems []error
	reached := map[*Node]bool{}
	var walk func(n *Node)
	walk = func(n *Node) {
		if n == nil || reached[n] {
			return
		}
		reached[n] = true
		walk(n.Next)
		for _, b := range n.Branch {
			walk(b.Node)
		}
		for _, o := range n.Options {
			walk(o.Next)
		}
	}
	walk(d.Start)
	for _, n := range sortedNodes(d) {
		if !reached[n] {
			problems = append(problems, fmt.Errorf("%s: node %q can't be reached from start", name, n.ID))
		}
	}
	// Depth-first through branch edges only: a grey node met again is a loop.
	const (
		white = iota
		grey
		black
	)
	colour := map[*Node]int{}
	var loop func(n *Node) bool
	loop = func(n *Node) bool {
		if n == nil || !n.IsBranch() {
			return false
		}
		switch colour[n] {
		case grey:
			return true
		case black:
			return false
		}
		colour[n] = grey
		for _, b := range n.Branch {
			if loop(b.Node) {
				return true
			}
		}
		colour[n] = black
		return false
	}
	for _, n := range sortedNodes(d) {
		if loop(n) {
			problems = append(problems, fmt.Errorf("%s: branch nodes loop through %q without saying anything", name, n.ID))
			break
		}
	}
	return problems
}

func sortedNodes(d *Dialogue) []*Node {
	out := make([]*Node, 0, len(d.Nodes))
	for _, n := range d.Nodes {
		out = append(out, n)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

func buildConds(where string, files []CondFile, ct Content) ([]Cond, []error) {
	var out []Cond
	var problems []error
	for i, cf := range files {
		cw := fmt.Sprintf("%s.if[%d]", where, i)
		bad := func(format string, args ...any) {
			problems = append(problems, fmt.Errorf("%s: "+format, append([]any{cw}, args...)...))
		}
		kinds := 0
		for _, s := range []string{cf.Quest, cf.Item, cf.Skill, cf.Check} {
			if s != "" {
				kinds++
			}
		}
		if kinds != 1 {
			bad("needs exactly one of quest, item, skill or check")
			continue
		}
		c := Cond{Not: cf.Not}
		switch {
		case cf.Quest != "":
			c.Kind, c.Quest = CondQuest, cf.Quest
			if !idPattern.MatchString(cf.Quest) {
				bad("bad quest id %q", cf.Quest)
			}
			c.Min, c.Max = cf.Min, cf.Max
			if cf.Max == 0 {
				c.Max = -1
			}
			if cf.Stage != nil {
				if cf.Min != 0 || cf.Max != 0 {
					bad("stage, or min and max, not both")
				}
				c.Min, c.Max = *cf.Stage, *cf.Stage
			}
			if c.Min < 0 || c.Min > MaxStage || c.Max > MaxStage || c.Max >= 0 && c.Max < c.Min {
				bad("quest stages must be 0..%d, with min <= max", MaxStage)
			}
		case cf.Item != "":
			c.Kind, c.Qty, c.Anywhere = CondItem, cf.Qty, cf.Anywhere
			if c.Qty == 0 {
				c.Qty = 1
			}
			if c.Item = ct.Items.Get(cf.Item); c.Item == nil {
				bad("unknown item %q", cf.Item)
			}
			if c.Qty < 1 || c.Qty > item.MaxStack {
				bad("qty must be 1..%d", item.MaxStack)
			}
		case cf.Skill != "":
			c.Kind, c.Skill, c.Level = CondSkill, cf.Skill, cf.Level
			if !ct.Skill(cf.Skill) {
				bad("unknown skill %q", cf.Skill)
			}
			if cf.Level < 1 || cf.Level > ct.MaxLevel {
				bad("level must be 1..%d", ct.MaxLevel)
			}
		default:
			c.Kind, c.Check = CondCheck, cf.Check
			if !hookPattern.MatchString(cf.Check) {
				bad("bad check name %q", cf.Check)
			}
		}
		if c.Kind != CondQuest && (cf.Stage != nil || cf.Min != 0 || cf.Max != 0) {
			bad("stage, min and max are for quest conditions")
		}
		if c.Kind != CondItem && (cf.Qty != 0 || cf.Anywhere) {
			bad("qty and anywhere are for item conditions")
		}
		if c.Kind != CondSkill && cf.Level != 0 {
			bad("level is for skill conditions")
		}
		out = append(out, c)
	}
	return out, problems
}

func buildEffects(where string, files []EffectFile, ct Content) ([]Effect, []error) {
	var out []Effect
	var problems []error
	for i, ef := range files {
		ew := fmt.Sprintf("%s.do[%d]", where, i)
		bad := func(format string, args ...any) {
			problems = append(problems, fmt.Errorf("%s: "+format, append([]any{ew}, args...)...))
		}
		kinds := 0
		for _, s := range []string{ef.Give, ef.Take, ef.StartQuest, ef.SetStage, ef.Action} {
			if s != "" {
				kinds++
			}
		}
		if kinds != 1 {
			bad("needs exactly one of give, take, start_quest, set_stage or action")
			continue
		}
		e := Effect{Qty: ef.Qty}
		switch {
		case ef.Give != "" || ef.Take != "":
			e.Kind = EffectGive
			id := ef.Give
			if ef.Take != "" {
				e.Kind, id = EffectTake, ef.Take
			}
			if e.Qty == 0 {
				e.Qty = 1
			}
			if e.Item = ct.Items.Get(id); e.Item == nil {
				bad("unknown item %q", id)
			} else if e.Qty < 1 || e.Qty > item.MaxStack || !e.Item.Stackable && e.Qty > item.InventorySize {
				bad("qty must be 1..%d (%d for an item that doesn't stack)", item.MaxStack, item.InventorySize)
			}
		case ef.StartQuest != "":
			e.Kind, e.Quest = EffectStartQuest, ef.StartQuest
			if !idPattern.MatchString(e.Quest) {
				bad("bad quest id %q", e.Quest)
			}
		case ef.SetStage != "":
			e.Kind, e.Quest, e.Stage = EffectSetStage, ef.SetStage, ef.Stage
			if !idPattern.MatchString(e.Quest) {
				bad("bad quest id %q", e.Quest)
			}
			if ef.Stage < 1 || ef.Stage > MaxStage {
				bad("stage must be 1..%d", MaxStage)
			}
		default:
			e.Kind, e.Action = EffectAction, ef.Action
			if !hookPattern.MatchString(ef.Action) {
				bad("bad action name %q", ef.Action)
			}
		}
		if e.Kind != EffectGive && e.Kind != EffectTake && ef.Qty != 0 {
			bad("qty is for give and take")
		}
		if e.Kind != EffectSetStage && ef.Stage != 0 {
			bad("stage is for set_stage")
		}
		out = append(out, e)
	}
	return out, problems
}

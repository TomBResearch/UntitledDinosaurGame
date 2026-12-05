// Package dialogue is NPC types and the conversations they hold (docs/design/quests.md, "Dialogue";
// docs/architecture/world-server.md, "NPCs and dialogue").
//
// NPC types are data/npcs/<id>.json: a name, examine text, a placeholder look and a dialogue.
// Dialogues are data/dialogue/<id>.json: a small graph of nodes. A line node is something the NPC
// says, with up to four options for the player to pick (or none: the player continues). A branch
// node says nothing: it goes to the first of its targets whose conditions hold, so a conversation
// can open or carry on differently by quest stage, items or levels. Options can have conditions
// too (an option whose conditions fail isn't offered, and can't be picked) and effects (give or
// take items, start a quest or set its stage, or a named action another engine registers).
//
// This package only holds the content and decides what holds. The region runs conversations: it
// walks the player up, sends the lines, checks every answer and does the effects through the item
// package and the hooks the other engines fill in.
package dialogue

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
)

// Limits on dialogue content. The wire sizes in protocol/messages.schema (dialogue) hold the longest
// line and option at 4 bytes a character.
const (
	// MaxLineChars is the longest NPC line, in characters, after placeholders are filled in.
	MaxLineChars = 400
	// MaxOptionChars is the longest option.
	MaxOptionChars = 80
	// MaxOptions is how many options a line can have: they're picked with keys 1-4.
	MaxOptions = 4
	// MaxNodes is the most nodes one dialogue can have.
	MaxNodes = 500
	// MaxStage is the highest quest stage a condition or effect can name.
	MaxStage = 1000
	// MaxBranchDepth is how many branch nodes in a row the region follows before giving up (the
	// validator refuses loops of branch nodes, so this is only a guard).
	MaxBranchDepth = 32
)

// File is one data/dialogue/<id>.json.
type File struct {
	About string `json:"about"`
	ID    string `json:"id"`
	// Start is the node a conversation opens on (often a branch node, to open by quest stage).
	Start string              `json:"start"`
	Nodes map[string]NodeFile `json:"nodes"`
}

// NodeFile is one node: a line (text, and options or next) or a branch.
type NodeFile struct {
	// Text is what the NPC says. Placeholders: {player} is the player's name, and {<name>} is a text
	// another engine registers (the region refuses a name nobody registered).
	Text string `json:"text"`
	// Options are the player's answers, in the order they're offered. Empty: the player continues to
	// Next, or the conversation ends if there's no Next.
	Options []OptionFile `json:"options"`
	Next    string       `json:"next"`
	// Branch makes this a branch node (no text, options or next): the conversation goes to the first
	// target whose conditions all hold. The last target must have no conditions.
	Branch []BranchFile `json:"branch"`
}

// OptionFile is one answer the player can pick.
type OptionFile struct {
	// ID names it for the quest engine's "chose option" events (optional; its number if not set).
	ID   string `json:"id"`
	Text string `json:"text"`
	// If: it's only offered while all of these hold.
	If []CondFile `json:"if"`
	// Do happens when it's picked: all of it or none (docs/architecture/world-server.md).
	Do []EffectFile `json:"do"`
	// Next is the node it leads to. Empty: picking it ends the conversation.
	Next string `json:"next"`
}

// BranchFile is one target of a branch node.
type BranchFile struct {
	If   []CondFile `json:"if"`
	Node string     `json:"node"`
}

// CondFile is one condition: exactly one of quest, item, skill or check, and not to turn it around.
type CondFile struct {
	// Quest: the player's stage in this quest is between Min and Max (inclusive; Max 0 means no
	// limit), or exactly Stage if that's set. Stage 0 is not started.
	Quest string `json:"quest"`
	Stage *int   `json:"stage"`
	Min   int    `json:"min"`
	Max   int    `json:"max"`
	// Item: the player has at least Qty (default 1) of it in their inventory, or anywhere (inventory,
	// equipment or bank) if Anywhere is set.
	Item     string `json:"item"`
	Qty      int32  `json:"qty"`
	Anywhere bool   `json:"anywhere"`
	// Skill: the player's level in it (not boosted) is at least Level.
	Skill string `json:"skill"`
	Level int    `json:"level"`
	// Check: a named condition another engine registers ("hunting_has_task").
	Check string `json:"check"`
	// Not: the condition holds when the above doesn't.
	Not bool `json:"not"`
}

// EffectFile is one effect: exactly one of give, take, start_quest, set_stage or action.
type EffectFile struct {
	// Give or Take Qty (default 1) of an item: into the inventory, or out of it.
	Give string `json:"give"`
	Take string `json:"take"`
	Qty  int32  `json:"qty"`
	// StartQuest starts a quest.
	StartQuest string `json:"start_quest"`
	// SetStage moves a quest to Stage.
	SetStage string `json:"set_stage"`
	Stage    int    `json:"stage"`
	// Action is a named effect another engine registers ("hunting_assign").
	Action string `json:"action"`
}

// Dialogue is one loaded dialogue.
type Dialogue struct {
	ID    string
	Start *Node
	// Nodes by id.
	Nodes map[string]*Node
}

// Node is one node of a dialogue: a line (Text set) or a branch (Branch set).
type Node struct {
	ID       string
	Dialogue *Dialogue
	Text     string
	Options  []*Option
	// Next is where continuing a line with no options goes (nil: it ends the conversation).
	Next   *Node
	Branch []Branch
}

// IsBranch says whether the node is a branch node.
func (n *Node) IsBranch() bool { return len(n.Branch) > 0 }

// Option is one answer.
type Option struct {
	// Num is its place in the node's options, from 1. Label is its id, or Num if it has none.
	Num   int
	Label string
	Text  string
	If    []Cond
	Do    []Effect
	// Next is nil if picking it ends the conversation.
	Next *Node
}

// Branch is one target of a branch node.
type Branch struct {
	If   []Cond
	Node *Node
}

// CondKind is what a condition looks at.
type CondKind uint8

const (
	CondQuest CondKind = iota + 1
	CondItem
	CondSkill
	CondCheck
)

// Cond is one loaded condition.
type Cond struct {
	Kind CondKind
	Not  bool
	// CondQuest: Quest's stage is in [Min, Max] (Max < 0: no limit).
	Quest    string
	Min, Max int
	// CondItem.
	Item     *item.Def
	Qty      int32
	Anywhere bool
	// CondSkill.
	Skill string
	Level int
	// CondCheck.
	Check string
}

// EffectKind is what an effect does.
type EffectKind uint8

const (
	EffectGive EffectKind = iota + 1
	EffectTake
	EffectStartQuest
	EffectSetStage
	EffectAction
)

// Effect is one loaded effect.
type Effect struct {
	Kind   EffectKind
	Item   *item.Def
	Qty    int32
	Quest  string
	Stage  int
	Action string
}

// Player is what conditions are checked against: the region gives one for the player talking.
type Player interface {
	// QuestStage is the player's stage in a quest (0: not started).
	QuestStage(quest string) int
	// ItemCount is how many of an item the player has: in their inventory, or anywhere (inventory,
	// equipment and bank).
	ItemCount(d *item.Def, anywhere bool) int64
	// Level is the player's level in a skill, not boosted.
	Level(skill string) int
	// Check is a named condition another engine registered.
	Check(name string) bool
}

// Holds says whether the condition holds for p.
func (c *Cond) Holds(p Player) bool {
	var ok bool
	switch c.Kind {
	case CondQuest:
		s := p.QuestStage(c.Quest)
		ok = s >= c.Min && (c.Max < 0 || s <= c.Max)
	case CondItem:
		ok = p.ItemCount(c.Item, c.Anywhere) >= int64(c.Qty)
	case CondSkill:
		ok = p.Level(c.Skill) >= c.Level
	case CondCheck:
		ok = p.Check(c.Check)
	}
	return ok != c.Not
}

// AllHold says whether every condition holds for p (true for none).
func AllHold(cs []Cond, p Player) bool {
	for i := range cs {
		if !cs[i].Holds(p) {
			return false
		}
	}
	return true
}

// Resolve follows branch nodes from n to the line node p ends up on. The validator makes sure every
// branch ends in a target with no conditions and that branches don't loop, so it always finds one;
// nil only if a broken dialogue got past it.
func (n *Node) Resolve(p Player) *Node {
	for range MaxBranchDepth {
		if n == nil || !n.IsBranch() {
			return n
		}
		var next *Node
		for i := range n.Branch {
			if AllHold(n.Branch[i].If, p) {
				next = n.Branch[i].Node
				break
			}
		}
		n = next
	}
	return nil
}

var placeholderPattern = regexp.MustCompile(`\{([^{}]*)\}`)

// PlaceholderPlayer is the placeholder for the player's name.
const PlaceholderPlayer = "player"

// Placeholders lists the {name} placeholders in a line, in order (with repeats).
func Placeholders(text string) []string {
	var out []string
	for _, m := range placeholderPattern.FindAllStringSubmatch(text, -1) {
		out = append(out, m[1])
	}
	return out
}

// Expand fills in a line's placeholders with fill's answers, and cuts the result to MaxLineChars.
func Expand(text string, fill func(name string) string) string {
	if strings.IndexByte(text, '{') >= 0 {
		text = placeholderPattern.ReplaceAllStringFunc(text, func(m string) string { return fill(m[1 : len(m)-1]) })
	}
	if utf8.RuneCountInString(text) > MaxLineChars {
		r := []rune(text)
		text = string(r[:MaxLineChars])
	}
	return text
}

// Hooks lists every named hook a dialogue uses, so the region can refuse to start if one isn't
// registered, and whether it uses quests at all.
type Hooks struct {
	Quests                 bool
	Checks, Actions, Texts []string
}

// Uses lists the hooks d uses.
func (d *Dialogue) Uses() Hooks {
	var h Hooks
	seen := map[string]bool{}
	add := func(list *[]string, kind, name string) {
		if !seen[kind+name] {
			seen[kind+name] = true
			*list = append(*list, name)
		}
	}
	conds := func(cs []Cond) {
		for _, c := range cs {
			switch c.Kind {
			case CondQuest:
				h.Quests = true
			case CondCheck:
				add(&h.Checks, "c", c.Check)
			}
		}
	}
	for _, n := range sortedNodes(d) {
		for _, name := range Placeholders(n.Text) {
			if name != PlaceholderPlayer {
				add(&h.Texts, "t", name)
			}
		}
		for _, b := range n.Branch {
			conds(b.If)
		}
		for _, o := range n.Options {
			conds(o.If)
			for _, e := range o.Do {
				switch e.Kind {
				case EffectStartQuest, EffectSetStage:
					h.Quests = true
				case EffectAction:
					add(&h.Actions, "a", e.Action)
				}
			}
		}
	}
	return h
}

func (k CondKind) String() string {
	switch k {
	case CondQuest:
		return "quest"
	case CondItem:
		return "item"
	case CondSkill:
		return "skill"
	case CondCheck:
		return "check"
	}
	return fmt.Sprintf("CondKind(%d)", uint8(k))
}

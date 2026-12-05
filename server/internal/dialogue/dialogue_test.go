package dialogue

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
)

// The dialogue rules on their own: what the validator refuses, how branches and conditions
// resolve, and placeholders. The region's tests run whole conversations.

func testItems(t *testing.T) *item.Catalog {
	t.Helper()
	c, problems := item.NewCatalog(item.File{Items: []item.DefFile{
		{ID: "bones", Name: "Bones", Examine: "x", Options: []string{"drop", "examine"}},
		{ID: "shells", Name: "Shells", Examine: "x", Stackable: true, Options: []string{"drop", "examine"}},
	}}, map[string]bool{"lumberjacking": true}, 100)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	return c
}

const good = `{
  "id": "elder",
  "start": "start",
  "nodes": {
    "start": {"branch": [
      {"if": [{"quest": "quest_a", "stage": 1}], "node": "busy"},
      {"if": [{"item": "bones", "qty": 3}, {"skill": "lumberjacking", "level": 5}], "node": "rich"},
      {"node": "hello"}
    ]},
    "hello": {"text": "Hi, {player}.", "options": [
      {"id": "ask", "text": "Who?", "next": "who"},
      {"text": "Shells?", "if": [{"check": "lucky", "not": true}], "do": [{"give": "shells", "qty": 50}, {"action": "cheer"}]},
      {"text": "Quest?", "do": [{"start_quest": "quest_a"}, {"set_stage": "quest_a", "stage": 2}]}
    ]},
    "who": {"text": "Me {name}.", "next": "hello"},
    "busy": {"text": "Busy."},
    "rich": {"text": "Rich."}
  }
}`

func load(t *testing.T, src string) (*Catalog, []error) {
	t.Helper()
	var f File
	if err := json.Unmarshal([]byte(src), &f); err != nil {
		t.Fatal(err)
	}
	npc := NPCFile{ID: "elder", Name: "Elder", Examine: "Old.", Dialogue: "elder", Model: NPCModelFile{Shape: "caveman"}}
	return NewCatalog([]NamedFile{{Name: "dialogue/elder.json", File: f}}, []NamedNPCFile{{Name: "npcs/elder.json", File: npc}},
		Content{Items: testItems(t), Skill: func(id string) bool { return id == "lumberjacking" }, MaxLevel: 100})
}

func mustLoad(t *testing.T, src string) *Dialogue {
	t.Helper()
	c, problems := load(t, src)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	return c.Dialogue("elder")
}

// player is a fake Player.
type player struct {
	stage  int
	bones  int64
	level  int
	checks map[string]bool
}

func (p player) QuestStage(string) int { return p.stage }
func (p player) ItemCount(d *item.Def, anywhere bool) int64 {
	if d.ID == "bones" {
		return p.bones
	}
	return 0
}
func (p player) Level(string) int       { return p.level }
func (p player) Check(name string) bool { return p.checks[name] }

func TestBranchesResolveByCondition(t *testing.T) {
	d := mustLoad(t, good)
	for _, tc := range []struct {
		p    player
		want string
	}{
		{player{level: 1}, "hello"},
		{player{stage: 1}, "busy"},
		{player{bones: 3, level: 5}, "rich"},
		{player{bones: 3, level: 4}, "hello"}, // every condition of a target must hold
		{player{bones: 2, level: 5}, "hello"},
	} {
		if got := d.Start.Resolve(tc.p); got == nil || got.ID != tc.want {
			t.Errorf("%+v: resolved to %v, want %s", tc.p, got, tc.want)
		}
	}
	hello := d.Nodes["hello"]
	if hello.Options[0].Label != "ask" || hello.Options[1].Label != "2" || hello.Options[1].Next != nil {
		t.Errorf("options %+v %+v", hello.Options[0], hello.Options[1])
	}
	// not turns a condition round.
	if !AllHold(hello.Options[1].If, player{}) || AllHold(hello.Options[1].If, player{checks: map[string]bool{"lucky": true}}) {
		t.Error("not")
	}
	if do := hello.Options[1].Do; len(do) != 2 || do[0].Kind != EffectGive || do[0].Qty != 50 || do[1].Kind != EffectAction {
		t.Errorf("effects %+v", do)
	}
}

func TestUsesListsTheHooks(t *testing.T) {
	u := mustLoad(t, good).Uses()
	if !u.Quests || strings.Join(u.Checks, ",") != "lucky" || strings.Join(u.Actions, ",") != "cheer" || strings.Join(u.Texts, ",") != "name" {
		t.Errorf("uses %+v", u)
	}
}

func TestExpandFillsPlaceholdersAndCuts(t *testing.T) {
	fill := func(name string) string { return "<" + name + ">" }
	if got := Expand("Hi {player}, {task}!", fill); got != "Hi <player>, <task>!" {
		t.Errorf("got %q", got)
	}
	long := Expand("{x}", func(string) string { return strings.Repeat("é", MaxLineChars+10) })
	if n := len([]rune(long)); n != MaxLineChars {
		t.Errorf("cut to %d characters", n)
	}
}

func TestRejectsBadDialogue(t *testing.T) {
	cases := map[string]struct{ from, to, want string }{
		"unknown start":       {`"start": "start"`, `"start": "nowhere"`, `start: unknown node "nowhere"`},
		"unknown next":        {`"next": "who"`, `"next": "whom"`, `unknown node "whom"`},
		"unreachable node":    {`"next": "who"`, `"next": "hello"`, `node "who" can't be reached`},
		"conditional last":    {`{"node": "hello"}`, `{"if": [{"quest": "quest_a"}], "node": "hello"}`, "the last target must have no conditions"},
		"unconditional early": {`{"if": [{"quest": "quest_a", "stage": 1}], "node": "busy"}`, `{"node": "busy"}`, "only the last target"},
		"branch with text":    {`"start": {"branch"`, `"start": {"text": "x", "branch"`, "a branch node has no text"},
		"branch loop":         {`{"node": "hello"}`, `{"node": "start"}`, "branch nodes loop"},
		"no text":             {`"Busy."`, `""`, "text must be 1..400"},
		"options and next":    {`"text": "Busy."`, `"text": "Busy.", "next": "hello", "options": [{"text": "x"}]`, "options or next, not both"},
		"two condition kinds": {`{"quest": "quest_a", "stage": 1}`, `{"quest": "quest_a", "item": "bones"}`, "exactly one of quest"},
		"unknown item":        {`"item": "bones"`, `"item": "gold"`, `unknown item "gold"`},
		"unknown skill":       {`"skill": "lumberjacking"`, `"skill": "flying"`, `unknown skill "flying"`},
		"level too high":      {`"level": 5`, `"level": 101`, "level must be 1..100"},
		"stage and min":       {`"stage": 1}`, `"stage": 1, "min": 1}`, "stage, or min and max"},
		"min above max":       {`"stage": 1}`, `"min": 3, "max": 2}`, "min <= max"},
		"qty on a quest":      {`"stage": 1}`, `"stage": 1, "qty": 2}`, "qty and anywhere are for item"},
		"two effect kinds":    {`{"start_quest": "quest_a"}`, `{"start_quest": "quest_a", "give": "bones"}`, "exactly one of give"},
		"stage 0":             {`"stage": 2}`, `"stage": 0}`, "stage must be 1.."},
		"too many unstacked":  {`"give": "shells", "qty": 50`, `"give": "bones", "qty": 50`, "qty must be"},
		"bad placeholder":     {`"Me {name}."`, `"Me {Name Here}."`, "bad placeholder"},
		"duplicate option id": {`{"text": "Shells?"`, `{"id": "ask", "text": "Shells?"`, `duplicate option id "ask"`},
		"long option":         {`"Who?"`, `"` + strings.Repeat("a", MaxOptionChars+1) + `"`, "text must be 1..80"},
		"five options":        {`{"id": "ask"`, `{"text": "a"}, {"text": "b"}, {"id": "ask"`, "at most 4 options"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			src := strings.Replace(good, tc.from, tc.to, 1)
			if src == good {
				t.Fatalf("replacement %q didn't apply", tc.from)
			}
			_, problems := load(t, src)
			var all []string
			for _, p := range problems {
				all = append(all, p.Error())
			}
			if !strings.Contains(strings.Join(all, "\n"), tc.want) {
				t.Errorf("got %v, want an error containing %q", all, tc.want)
			}
		})
	}
}

func TestADialogueNoNPCUsesIsRefused(t *testing.T) {
	var f File
	if err := json.Unmarshal([]byte(good), &f); err != nil {
		t.Fatal(err)
	}
	_, problems := NewCatalog([]NamedFile{{Name: "dialogue/elder.json", File: f}}, nil,
		Content{Items: testItems(t), Skill: func(string) bool { return true }, MaxLevel: 100})
	if len(problems) != 1 || !strings.Contains(problems[0].Error(), "no NPC uses it") {
		t.Errorf("got %v", problems)
	}
}

package quest_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/content"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/quest"
)

var loadData = sync.OnceValues(func() (*content.Content, error) { return content.Load("../../../data") })

// TestAreas are the quest areas the test quests use. Region tests add them to the greybox.
var testAreas = map[string]bool{"test_den": true, "test_glade": true}

func refs(t *testing.T) quest.Refs {
	t.Helper()
	c, err := loadData()
	if err != nil {
		t.Fatal(err)
	}
	return quest.Refs{
		Items:    c.Items,
		Skill:    func(id string) bool { _, ok := c.SkillSet.Index(id); return ok },
		Creature: func(id string) bool { return c.Creatures.Get(id) != nil },
		Node:     func(id string) bool { return c.Nodes.Get(id) != nil },
		Area:     func(id string) bool { return testAreas[id] },
		MaxLevel: c.Progression.MaxLevel,
		MaxXP:    c.Progression.MaxXP,
	}
}

// testFiles reads testdata/quests.
func testFiles(t *testing.T) []quest.NamedFile {
	t.Helper()
	paths, _ := filepath.Glob("testdata/quests/*.json")
	var out []quest.NamedFile
	for _, p := range paths {
		raw, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		var f quest.File
		dec := json.NewDecoder(strings.NewReader(string(raw)))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&f); err != nil {
			t.Fatalf("%s: %v", p, err)
		}
		out = append(out, quest.NamedFile{Name: "quests/" + filepath.Base(p), File: f})
	}
	return out
}

func TestTestQuestsLoad(t *testing.T) {
	c, problems := quest.NewCatalog(testFiles(t), refs(t))
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	den, errand := c.Get("test_den"), c.Get("test_errand")
	if den == nil || errand == nil || c.Get("test_premium") == nil || c.Get("test_talks") == nil || len(c.All()) != 4 {
		t.Fatalf("quests %v", c.All())
	}
	if k := den.Stages[0].Until; k.Kind != quest.Kill || k.Creature != "small_raptor" || k.Count != 3 || k.Area != "test_den" {
		t.Errorf("den stage 1 %+v", k)
	}
	if b := den.Stages[1].Until; b.Kind != quest.Bring || b.NPC != "test_grug" || len(b.Items) != 1 || b.Items[0].Qty != 3 {
		t.Errorf("den stage 2 %+v", b)
	}
	kinds := []quest.TriggerKind{quest.Talk, quest.Reach, quest.Have, quest.Use, quest.Use, quest.Use, quest.Use, quest.Dialogue}
	for i, k := range kinds {
		if errand.Stages[i].Until.Kind != k {
			t.Errorf("errand stage %d is %v, want %v", i+1, errand.Stages[i].Until.Kind, k)
		}
	}
	if len(errand.Requires) != 1 || errand.Requires[0] != den || errand.Skills[0] != (quest.SkillLevel{Skill: "lumberjacking", Level: 5}) {
		t.Errorf("errand needs %v and %v", errand.Requires, errand.Skills)
	}
	if got := c.Areas(); strings.Join(got, ",") != "test_den,test_glade" {
		t.Errorf("areas %v", got)
	}
}

func TestRejectsBadQuests(t *testing.T) {
	cases := []struct{ name, from, to, want string }{
		{"id and file differ", `"id": "test_den"`, `"id": "test_lair"`, "doesn't match the file name"},
		{"no name", `"name": "Test den"`, `"name": ""`, "name must be"},
		{"no start text", `"start": "A test quest shaped like Grug's Cave Problem: someone at the test camp wants raptors cleared out."`, `"start": ""`, "start text must be"},
		{"unknown skill", `"skill": "crafting"`, `"skill": "knitting"`, `unknown skill "knitting"`},
		{"misspelt field", `"stages": [`, `"stages": [], "stage": [`, "unknown field"},
		{"no journal text", `"journal": "Kill the 3 small raptors in the test den."`, `"journal": ""`, "stage 1: journal text must be"},
		{"two triggers", `"kill": {`, `"reach": {"area": "test_den"}, "kill": {`, "exactly one of"},
		{"unknown creature", `"creature": "small_raptor"`, `"creature": "t_rex"`, `unknown creature "t_rex"`},
		{"zero kills", `"count": 3`, `"count": 0`, "count must be"},
		{"unknown area", `"area": "test_den"`, `"area": "nowhere"`, `unknown quest area "nowhere"`},
		{"unknown item", `"item": "bones"`, `"item": "dino_egg"`, `unknown item "dino_egg"`},
		{"no qty", `"qty": 3`, `"qty": 0`, "qty must be at least 1"},
		{"too many to carry", `"qty": 3`, `"qty": 31`, "doesn't stack"},
		{"bad npc", `"npc": "test_grug"`, `"npc": "Test Grug"`, `bad npc id`},
		{"no reward xp", `"xp": 200`, `"xp": 0`, "XP must be"},
		{"too many points", `"quest_points": 1`, `"quest_points": 99`, "quest_points must be"},
		{"unknown reward item", `"item": "shell_necklace"`, `"item": "fur_hat"`, `unknown item "fur_hat"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			files := testFiles(t)
			for i, f := range files {
				if f.File.ID != "test_den" {
					continue
				}
				raw, _ := json.Marshal(f.File)
				src := strings.Replace(string(indent(t, raw)), tc.from, tc.to, 1)
				if src == string(indent(t, raw)) {
					t.Fatalf("replacement %q didn't apply", tc.from)
				}
				var nf quest.File
				dec := json.NewDecoder(strings.NewReader(src))
				dec.DisallowUnknownFields()
				if err := dec.Decode(&nf); err != nil {
					if strings.Contains(err.Error(), tc.want) {
						return
					}
					t.Fatalf("decode: %v", err)
				}
				files[i].File = nf
			}
			_, problems := quest.NewCatalog(files, refs(t))
			var all []string
			for _, p := range problems {
				all = append(all, p.Error())
			}
			if !strings.Contains(strings.Join(all, "\n"), tc.want) {
				t.Errorf("got %v, want a problem containing %q", all, tc.want)
			}
		})
	}
}

// indent writes JSON the way the test files are written, so replacements can name fields as they
// appear there.
func indent(t *testing.T, raw []byte) []byte {
	t.Helper()
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	b, _ := json.MarshalIndent(v, "", "  ")
	return b
}

func TestRejectsRequirementLoops(t *testing.T) {
	files := testFiles(t)
	for i := range files {
		if files[i].File.ID == "test_den" {
			files[i].File.Requirements.Quests = []string{"test_errand"}
		}
		if files[i].File.ID == "test_errand" {
			files[i].File.Premium = false
		}
	}
	_, problems := quest.NewCatalog(files, refs(t))
	if len(problems) == 0 || !strings.Contains(errorsText(problems), "needs itself") {
		t.Errorf("got %v", problems)
	}
	files = testFiles(t)
	for i := range files {
		if files[i].File.ID == "test_errand" {
			files[i].File.Requirements.Quests = []string{"test_premium"}
		}
	}
	_, problems = quest.NewCatalog(files, refs(t))
	if !strings.Contains(errorsText(problems), "a free quest can't need the premium quest") {
		t.Errorf("got %v", problems)
	}
	files = testFiles(t)
	files[0].File.Requirements.Quests = []string{"test_nothing"}
	_, problems = quest.NewCatalog(files, refs(t))
	if !strings.Contains(errorsText(problems), `unknown quest "test_nothing"`) {
		t.Errorf("got %v", problems)
	}
}

func errorsText(errs []error) string {
	var s []string
	for _, e := range errs {
		s = append(s, e.Error())
	}
	return strings.Join(s, "\n")
}

type levels map[string]int

func (l levels) Level(s string) int { return l[s] }

func TestCanStart(t *testing.T) {
	c, problems := quest.NewCatalog(testFiles(t), refs(t))
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	den, errand, premium := c.Get("test_den"), c.Get("test_errand"), c.Get("test_premium")
	var l quest.Log
	if !den.CanStart(&l, levels{}, false) {
		t.Error("test_den has no requirements")
	}
	if premium.CanStart(&l, levels{}, false) || !premium.CanStart(&l, levels{}, true) {
		t.Error("test_premium needs Premium, and only that")
	}
	if errand.CanStart(&l, levels{"lumberjacking": 99}, true) {
		t.Error("test_errand needs test_den done first")
	}
	// WhyNot names the first thing in the way: Premium, then levels, then earlier quests.
	for _, tc := range []struct {
		q       *quest.Quest
		lv      levels
		premium bool
		want    quest.Refusal
	}{
		{den, levels{}, false, quest.Refusal{}},
		{premium, levels{}, false, quest.Refusal{Reason: quest.NeedsPremium}},
		{errand, levels{}, false, quest.Refusal{Reason: quest.NeedsLevel, Skill: "lumberjacking", Level: 5}},
		{errand, levels{"lumberjacking": 5}, false, quest.Refusal{Reason: quest.NeedsQuest, Quest: "test_den"}},
	} {
		if got := tc.q.WhyNot(&l, tc.lv, tc.premium); got != tc.want {
			t.Errorf("%s: WhyNot %+v, want %+v", tc.q.ID, got, tc.want)
		}
	}
	l.Start("test_den")
	if den.CanStart(&l, levels{}, false) || den.WhyNot(&l, levels{}, false).Reason != quest.AlreadyStarted {
		t.Error("a started quest can't start again")
	}
	l.SetStage("test_den", quest.Done)
	if errand.CanStart(&l, levels{"lumberjacking": 4}, false) || !errand.CanStart(&l, levels{"lumberjacking": 5}, false) {
		t.Error("test_errand needs level 5 Lumberjacking")
	}
}

func TestLog(t *testing.T) {
	c, _ := quest.NewCatalog(testFiles(t), refs(t))
	var l quest.Log
	v := l.Version()
	l.Start("test_den")
	if l.Stage("test_den") != 1 || l.Version() == v {
		t.Fatal("start")
	}
	if l.AddProgress("test_den") != 1 || l.AddProgress("test_den") != 2 || l.Progress("test_den") != 2 {
		t.Error("progress")
	}
	l.SetStage("test_den", 2)
	if l.Progress("test_den") != 0 {
		t.Error("a new stage starts with no progress")
	}
	if !l.SetFlag("test_den", "gave_fish", 1) || l.Flag("test_den", "gave_fish") != 1 {
		t.Error("flag")
	}
	if l.SetFlag("test_den", "Bad Flag", 1) || l.SetFlag("test_errand", "gave_fish", 1) {
		t.Error("a bad flag name, or a flag on a quest not started, is refused")
	}
	for i := range quest.MaxFlags - 1 {
		if !l.SetFlag("test_den", "f"+string(rune('a'+i/26))+string(rune('a'+i%26)), 1) {
			t.Fatal("room for more flags")
		}
	}
	if l.SetFlag("test_den", "one_too_many", 1) || !l.SetFlag("test_den", "gave_fish", 0) || l.Flag("test_den", "gave_fish") != 0 {
		t.Error("flag limit, or clearing a flag")
	}
	l.AddPoints(2)
	saved := l.Saved()

	// Loading leaves out unknown quests and clamps stages past the end.
	var m quest.Log
	m.Load(c, append(saved, quest.Entry{Quest: "gone_quest", Stage: 1}, quest.Entry{Quest: "test_premium", Stage: 7}), l.Points())
	if m.Stage("test_den") != 2 || m.Stage("gone_quest") != 0 || m.Stage("test_premium") != 1 || m.Points() != 2 {
		t.Errorf("loaded %+v", m.Entries())
	}
	saved[0].Flags["fab"] = 9 // a save is a copy
	if l.Flag("test_den", "fab") == 9 {
		t.Error("Saved shares its flags with the log")
	}
}

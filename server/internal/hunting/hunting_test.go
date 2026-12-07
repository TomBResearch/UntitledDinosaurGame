package hunting

import (
	"math/rand/v2"
	"strings"
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/combat"
)

// testCreatures is a catalog with three creatures, built by hand: a, b and boss (400 HP).
func testCreatures(t *testing.T) *combat.CreatureCatalog {
	t.Helper()
	var files []combat.NamedCreatureFile
	for _, c := range []struct {
		id string
		hp int
	}{{"crit_a", 30}, {"crit_b", 40}, {"crit_boss", 400}} {
		f := combat.CreatureFile{ID: c.id, Name: c.id, Examine: "x", Hitpoints: c.hp, WalkSpeed: 1, RunSpeed: 2,
			LeashM: 10, RespawnMs: 1000, XPPct: 100}
		f.Attack.Level, f.Attack.Style, f.Attack.SpeedMs, f.Defence.Level = 1, "crush", 2400, 1
		f.Wander.MinMs, f.Wander.MaxMs = 1000, 2000
		f.Model.Shape, f.Model.Colour, f.Model.Scale = "small_raptor", "#000000", 1
		files = append(files, combat.NamedCreatureFile{Name: "creatures/" + c.id + ".json", File: f})
	}
	cat, problems := combat.NewCreatureCatalog(files, nil, nil)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	return cat
}

func testFile() File {
	var f File
	f.Points.PerTask, f.Points.StreakEvery, f.Points.StreakTask, f.Points.SkipCost = 10, 10, 50, 30
	f.Tasks = []TaskFile{
		{Creature: "crit_a", HuntingLevel: 1, CombatLevel: 1, MinKills: 15, MaxKills: 30},
		{Creature: "crit_b", HuntingLevel: 1, CombatLevel: 1, MinKills: 15, MaxKills: 30},
		{Creature: "crit_boss", HuntingLevel: 30, CombatLevel: 60, MinKills: 3, MaxKills: 5},
	}
	return f
}

func testCatalog(t *testing.T) *Catalog {
	t.Helper()
	c, problems := NewCatalog(testFile(), testCreatures(t), 100)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	return c
}

func TestAssignPicksEvenlyFromWhatYouQualifyFor(t *testing.T) {
	c := testCatalog(t)
	rng := rand.New(rand.NewPCG(1, 2))
	var scratch []*Option
	count := func(hl, cl int) map[string]int {
		seen := map[string]int{}
		for range 3000 {
			var task Task
			var o *Option
			o, scratch = c.Assign(&task, hl, cl, rng, scratch)
			if o == nil || task.Creature != o.Creature.ID || task.KillsLeft < o.MinKills || task.KillsLeft > o.MaxKills {
				t.Fatalf("assigned %+v from %+v", task, o)
			}
			seen[task.Creature]++
		}
		return seen
	}
	if seen := count(1, 1); seen["crit_boss"] != 0 || seen["crit_a"] < 1300 || seen["crit_b"] < 1300 {
		t.Fatalf("level 1: %v", seen)
	}
	if seen := count(30, 59); seen["crit_boss"] != 0 {
		t.Fatalf("combat 59: %v", seen)
	}
	if seen := count(29, 60); seen["crit_boss"] != 0 {
		t.Fatalf("Hunting 29: %v", seen)
	}
	if seen := count(30, 60); seen["crit_boss"] < 850 || seen["crit_a"] < 850 {
		t.Fatalf("Hunting 30, combat 60: %v", seen)
	}
	// Kill counts cover the whole range.
	kills := map[int]bool{}
	for range 500 {
		task := Task{}
		_, scratch = c.Assign(&task, 30, 60, rng, scratch)
		if task.Creature == "crit_boss" {
			kills[task.KillsLeft] = true
		}
	}
	if len(kills) != 3 {
		t.Fatalf("boss kill counts %v, want 3..5", kills)
	}
	// One at a time.
	task := Task{Creature: "crit_a", KillsLeft: 3}
	if o, _ := c.Assign(&task, 1, 1, rng, scratch); o != nil || task.KillsLeft != 3 {
		t.Fatal("a second task")
	}
	// Nothing qualifies (level 0 can't happen in play, but the rule holds).
	task = Task{}
	if o, _ := c.Assign(&task, 0, 0, rng, scratch); o != nil || task.Active() {
		t.Fatal("a task for nobody")
	}
}

func TestKillsPointsAndStreak(t *testing.T) {
	c := testCatalog(t)
	task := Task{Creature: "crit_a", KillsLeft: 2}
	if counted, pts := c.Kill(&task, "crit_b"); counted || pts != 0 || task.KillsLeft != 2 {
		t.Fatal("another creature counted")
	}
	if counted, pts := c.Kill(&task, "crit_a"); !counted || pts != 0 || task.KillsLeft != 1 {
		t.Fatalf("first kill: %v %d %+v", counted, pts, task)
	}
	if counted, pts := c.Kill(&task, "crit_a"); !counted || pts != 10 || task != (Task{Points: 10, Streak: 1}) {
		t.Fatalf("last kill: %v %d %+v", counted, pts, task)
	}
	if counted, _ := c.Kill(&task, "crit_a"); counted {
		t.Fatal("a kill counted with no task")
	}
	// Tasks 2 to 20: every 10th gives 50.
	for n := 2; n <= 20; n++ {
		task.Creature, task.KillsLeft = "crit_a", 1
		_, pts := c.Kill(&task, "crit_a")
		want := 10
		if n%10 == 0 {
			want = 50
		}
		if pts != want || task.Streak != n {
			t.Fatalf("task %d gave %d points (streak %d), want %d", n, pts, task.Streak, want)
		}
	}
	if task.Points != 18*10+2*50 {
		t.Fatalf("points %d", task.Points)
	}
	if XPFor(c.Get("crit_boss").Creature) != 400 {
		t.Fatal("the boss's XP isn't its max HP")
	}
}

func TestSkip(t *testing.T) {
	c := testCatalog(t)
	task := Task{Points: 100, Streak: 5}
	if c.Skip(&task) {
		t.Fatal("skipped no task")
	}
	task.Creature, task.KillsLeft, task.Points = "crit_a", 4, 29
	if c.Skip(&task) || task.KillsLeft != 4 || task.Points != 29 || task.Streak != 5 {
		t.Fatalf("skipped with 29 points: %+v", task)
	}
	task.Points = 30
	if !c.Skip(&task) || task != (Task{}) {
		t.Fatalf("after a skip: %+v", task)
	}
}

func TestRejectsBadFiles(t *testing.T) {
	creatures := testCreatures(t)
	f := testFile()
	f.Points.StreakEvery, f.Points.SkipCost = 0, -1
	f.Tasks = append(f.Tasks,
		TaskFile{Creature: "nope", HuntingLevel: 1, CombatLevel: 1, MinKills: 1, MaxKills: 1},
		TaskFile{Creature: "crit_a", HuntingLevel: 1, CombatLevel: 1, MinKills: 1, MaxKills: 1})
	f.Tasks[0].HuntingLevel, f.Tasks[1].CombatLevel, f.Tasks[2].MinKills = 101, 0, 6
	_, problems := NewCatalog(f, creatures, 100)
	var all []string
	for _, p := range problems {
		all = append(all, p.Error())
	}
	text := strings.Join(all, "\n")
	for _, want := range []string{"streak_every", "skip_cost", "unknown creature", "listed twice", "hunting_level must be",
		"combat_level must be", "min_kills"} {
		if !strings.Contains(text, want) {
			t.Errorf("no problem mentions %q:\n%s", want, text)
		}
	}
}

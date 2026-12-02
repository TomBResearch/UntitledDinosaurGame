package recipe_test

import (
	"sync"
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/content"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/recipe"
)

var loadData = sync.OnceValues(func() (*content.Content, error) { return content.Load("../../../data") })

func data(t *testing.T) *content.Content {
	t.Helper()
	c, err := loadData()
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestFailChanceFallsWithLevelToTheMin(t *testing.T) {
	for _, r := range data(t).Recipes.All() {
		if got := r.FailBP(r.Level - 1); r.CanFail && got != 10_000 {
			t.Errorf("%s: %d below its level", r.ID, got)
		}
		if got := r.FailBP(r.Level); got != r.FailBaseBP {
			t.Errorf("%s: %d at its level, want the base %d", r.ID, got, r.FailBaseBP)
		}
		prev := 10_000
		for l := r.Level; l <= 100; l++ {
			c := r.FailBP(l)
			if c > prev || c < r.FailMinBP {
				t.Errorf("%s: fail chance %d at level %d (previous %d, min %d)", r.ID, c, l, prev, r.FailMinBP)
			}
			prev = c
		}
		if nf := r.NoFailLevel(); nf != 0 && (r.FailBP(nf) != 0 || nf > r.Level && r.FailBP(nf-1) == 0) {
			t.Errorf("%s: never fails from %d, but the chance there is %d and one level lower %d", r.ID, nf, r.FailBP(nf), r.FailBP(nf-1))
		}
	}
}

// The numbers in data/recipes/cooking.json, worked out by hand.
func TestCookingNumbers(t *testing.T) {
	c := data(t)
	lung := c.Recipes.Get("lungfish")
	if lung == nil || lung.Station != c.Recipes.Station("camp_fire") || lung.Station.Index != 0 {
		t.Fatal("no lungfish recipe at the camp fire (station kind 0)")
	}
	for level, want := range map[int]int{1: 5000, 2: 4750, 11: 2500, 20: 250, 21: 0, 99: 0} {
		if got := lung.FailBP(level); got != want {
			t.Errorf("lungfish at level %d: burn %d bp, want %d", level, got, want)
		}
	}
	if lung.NoFailLevel() != 21 || lung.ActionTicks(20) != 48 {
		t.Errorf("lungfish: never burns from %d, %d ticks an action", lung.NoFailLevel(), lung.ActionTicks(20))
	}
	if !lung.Uses(c.Items.Get("raw_lungfish")) || lung.Uses(c.Items.Get("raw_coelacanth")) {
		t.Error("Uses")
	}
	if co := c.Recipes.Get("coelacanth"); co.FailBP(20) != 4500 || co.FailBP(35) != 2250 || co.NoFailLevel() != 50 {
		t.Errorf("coelacanth: %d at 20, %d at 35, never from %d", co.FailBP(20), co.FailBP(35), co.NoFailLevel())
	}
}

func TestARecipeWithoutFailNeverFails(t *testing.T) {
	r := &recipe.Recipe{Level: 5}
	if r.FailBP(1) != 0 || r.FailBP(50) != 0 || r.NoFailLevel() != 5 {
		t.Error("a recipe with no fail block failed")
	}
}

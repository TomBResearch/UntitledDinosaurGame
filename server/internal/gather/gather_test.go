package gather_test

import (
	"sync"
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/content"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/gather"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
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

func node(t *testing.T, id string) *gather.Node {
	t.Helper()
	n := data(t).Nodes.Get(id)
	if n == nil {
		t.Fatalf("no node %q in data/nodes", id)
	}
	return n
}

func TestChanceRisesWithLevelUpToTheMax(t *testing.T) {
	for _, n := range data(t).Nodes.All() {
		if got := n.ChanceBP(n.Level - 1); got != 0 {
			t.Errorf("%s: %d below its level", n.ID, got)
		}
		if got := n.ChanceBP(n.Level); got != n.BaseBP {
			t.Errorf("%s: %d at its level, want the base %d", n.ID, got, n.BaseBP)
		}
		prev := 0
		for l := n.Level; l <= 100; l++ {
			c := n.ChanceBP(l)
			if c < prev || c > n.MaxBP {
				t.Errorf("%s: chance %d at level %d (previous %d, max %d)", n.ID, c, l, prev, n.MaxBP)
			}
			prev = c
		}
		if prev != n.MaxBP && n.PerLevelBP > 0 && n.BaseBP+n.PerLevelBP*(100-n.Level) >= n.MaxBP {
			t.Errorf("%s: never reaches its max", n.ID)
		}
	}
	// The fern tree from the data, worked by hand: 45% at level 1, 2% a level, at most 95%.
	f := node(t, "fern_tree")
	for level, want := range map[int]int{1: 4500, 2: 4700, 11: 6500, 26: 9500, 99: 9500} {
		if got := f.ChanceBP(level); got != want {
			t.Errorf("fern tree at level %d: %d, want %d", level, got, want)
		}
	}
}

func TestAttemptTicksFollowToolSpeed(t *testing.T) {
	f := node(t, "fern_tree") // 2400 ms
	cases := []struct {
		speed, hz int
		want      uint32
	}{
		{100, 20, 48}, {150, 20, 32}, {200, 20, 24}, {100, 10, 24}, {300, 20, 16}, {500, 1, 1},
	}
	for _, c := range cases {
		if got := f.AttemptTicks(c.speed, c.hz); got != c.want {
			t.Errorf("speed %d at %d Hz: %d ticks, want %d", c.speed, c.hz, got, c.want)
		}
	}
	if got := f.RespawnTicks(20); got != uint32(f.RespawnMs*20/1000) {
		t.Errorf("respawn: %d ticks", got)
	}
}

func TestPickFollowsWeights(t *testing.T) {
	n := node(t, "bone_pit") // bones 9, small tooth 1
	counts := map[string]int{}
	for roll := range n.TotalWeight {
		counts[n.Pick(roll).Def.ID]++
	}
	if n.TotalWeight != 10 || counts["bones"] != 9 || counts["small_tooth"] != 1 {
		t.Fatalf("picks over every roll: %v (total weight %d)", counts, n.TotalWeight)
	}
}

func TestBestTool(t *testing.T) {
	c := data(t)
	tree := node(t, "fern_tree")
	flint, obsidian, pick := c.Items.Get("flint_axe"), c.Items.Get("obsidian_axe"), c.Items.Get("antler_pick")
	add := func(h *item.Holder, d *item.Def) {
		if err := h.Add(d, 1, item.ReasonTest, nil); err != nil {
			t.Fatal(err)
		}
	}

	var h item.Holder
	if got := gather.BestTool(tree, &h, 99); got != (gather.Tools{}) {
		t.Fatalf("no tools: %+v", got)
	}
	add(&h, pick) // a tool for another skill doesn't count
	if got := gather.BestTool(tree, &h, 99); got != (gather.Tools{}) {
		t.Fatalf("only a pick: %+v", got)
	}
	add(&h, obsidian)
	if got := gather.BestTool(tree, &h, 49); got.Use != nil || got.TooHigh != obsidian {
		t.Fatalf("an obsidian axe at level 49: %+v", got)
	}
	add(&h, flint)
	if got := gather.BestTool(tree, &h, 49); got.Use != flint {
		t.Fatalf("both axes at level 49 should use flint: %+v", got)
	}
	if got := gather.BestTool(tree, &h, 50); got.Use != obsidian {
		t.Fatalf("both axes at level 50 should use obsidian: %+v", got)
	}

	// Wielded counts the same as carried.
	var w item.Holder
	add(&w, obsidian)
	if err := w.Equip(0, item.FixedLevels(50)); err != nil {
		t.Fatal(err)
	}
	if got := gather.BestTool(tree, &w, 50); got.Use != obsidian {
		t.Fatalf("a wielded axe: %+v", got)
	}

	// A node that needs a better tier refuses the flint axe as too weak.
	strict := *tree
	strict.MinToolTier = 2
	var f item.Holder
	add(&f, flint)
	if got := gather.BestTool(&strict, &f, 99); got.Use != nil || got.TooWeak != flint {
		t.Fatalf("min tier 2 with a flint axe: %+v", got)
	}
}

func TestFits(t *testing.T) {
	c := data(t)
	tree := node(t, "fern_tree")
	var h item.Holder
	for range item.InventorySize - 1 {
		if err := h.Add(c.Items.Get("stone"), 1, item.ReasonTest, nil); err != nil {
			t.Fatal(err)
		}
	}
	if !gather.Fits(tree, &h) {
		t.Fatal("one free slot fits a log")
	}
	_ = h.Add(c.Items.Get("stone"), 1, item.ReasonTest, nil)
	if gather.Fits(tree, &h) {
		t.Fatal("a full inventory fits a log")
	}
}

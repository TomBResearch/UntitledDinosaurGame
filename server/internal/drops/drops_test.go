package drops_test

import (
	"math"
	"math/rand/v2"
	"sync"
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/content"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/drops"
)

var loadData = sync.OnceValues(func() (*content.Content, error) { return content.Load("../../../data") })

func raptorTable(t *testing.T) *drops.Table {
	t.Helper()
	c, err := loadData()
	if err != nil {
		t.Fatal(err)
	}
	tab := c.Drops.Get("small_raptor")
	if tab == nil {
		t.Fatal("no small_raptor drop table in data/drops")
	}
	return tab
}

// The milestone's rare drop: the small raptor's razor-sharp tooth is 1 in 100, and the only rare
// entry in its table.
func TestTheRaptorsRareToothIsOneInAHundred(t *testing.T) {
	tab := raptorTable(t)
	var rare []string
	for _, e := range tab.Table {
		if e.Rare {
			rare = append(rare, e.Def.ID)
			if got := tab.Chance(e); got != 100 {
				t.Errorf("%s: 1 in %v, want 1 in 100", e.Def.ID, got)
			}
		}
	}
	if len(rare) != 1 || rare[0] != "razor_sharp_tooth" {
		t.Fatalf("rare entries %v, want just razor_sharp_tooth", rare)
	}
	if len(tab.Always) != 1 || tab.Always[0].Def.ID != "bones" {
		t.Fatal("a raptor should always drop bones")
	}
}

func TestPickFollowsTheWeights(t *testing.T) {
	tab := raptorTable(t)
	counts := map[string]int{}
	for roll := range tab.OutOf {
		e := tab.Pick(roll)
		id := "nothing"
		if e.Def != nil {
			id = e.Def.ID
		}
		counts[id]++
	}
	for _, e := range tab.Table {
		id := "nothing"
		if e.Def != nil {
			id = e.Def.ID
		}
		if counts[id] != e.Weight {
			t.Errorf("%s picked on %d of %d rolls, want its weight %d", id, counts[id], tab.OutOf, e.Weight)
		}
	}
}

// 100,000 seeded kills: every entry lands within tolerance of its weight, the rare tooth within
// tolerance of 1 in 100, and quantities stay in range and cover it.
func TestOneHundredThousandKills(t *testing.T) {
	const kills = 100_000
	tab := raptorTable(t)
	rng := rand.New(rand.NewPCG(1, 2))
	got := map[string]int{}
	qtySeen := map[string]map[int32]bool{}
	rare := 0
	var buf []drops.Drop
	for range kills {
		buf = tab.Roll(rng, buf[:0])
		for _, d := range buf {
			got[d.Def.ID]++
			if qtySeen[d.Def.ID] == nil {
				qtySeen[d.Def.ID] = map[int32]bool{}
			}
			qtySeen[d.Def.ID][d.Qty] = true
			if d.Rare {
				rare++
			}
		}
	}
	if got["bones"] != kills {
		t.Fatalf("bones on %d of %d kills", got["bones"], kills)
	}
	for _, e := range tab.Table {
		if e.Def == nil {
			continue
		}
		p := float64(e.Weight) / float64(tab.OutOf)
		want := kills * p
		// Five standard deviations: a correct table fails about once in 1.7 million seeds.
		tol := 5 * math.Sqrt(kills*p*(1-p))
		if n := float64(got[e.Def.ID]); math.Abs(n-want) > tol {
			t.Errorf("%s on %v kills, want %v ± %.0f", e.Def.ID, n, want, tol)
		}
		for q := e.Min; q <= e.Max; q++ {
			if !qtySeen[e.Def.ID][q] {
				t.Errorf("%s never dropped %d", e.Def.ID, q)
			}
		}
		for q := range qtySeen[e.Def.ID] {
			if q < e.Min || q > e.Max {
				t.Errorf("%s dropped %d, outside %d..%d", e.Def.ID, q, e.Min, e.Max)
			}
		}
	}
	// The rare rate itself: 1,000 expected, ± 5 sigma (about 157).
	if want, tol := kills/100.0, 5*math.Sqrt(kills*0.01*0.99); math.Abs(float64(rare)-want) > tol {
		t.Fatalf("%d rare drops in %d kills, want %v ± %.0f", rare, kills, want, tol)
	}
	if rare != got["razor_sharp_tooth"] {
		t.Fatalf("%d rare drops but %d razor-sharp teeth", rare, got["razor_sharp_tooth"])
	}
}

// The same seed gives the same drops: kills are repeatable in tests.
func TestRollsAreRepeatable(t *testing.T) {
	tab := raptorTable(t)
	roll := func() []drops.Drop {
		rng := rand.New(rand.NewPCG(7, 7))
		var out []drops.Drop
		for range 500 {
			out = tab.Roll(rng, out)
		}
		return out
	}
	a, b := roll(), roll()
	if len(a) != len(b) {
		t.Fatalf("%d drops, then %d", len(a), len(b))
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("drop %d: %+v, then %+v", i, a[i], b[i])
		}
	}
}

func TestRollRareLandsOnTheRarestEntry(t *testing.T) {
	tab := raptorTable(t)
	out := tab.RollRare(rand.New(rand.NewPCG(3, 4)), nil)
	if len(out) != 2 || out[0].Def.ID != "bones" || out[1].Def.ID != "razor_sharp_tooth" || !out[1].Rare {
		t.Fatalf("RollRare gave %+v", out)
	}
	var none *drops.Table
	if got := none.Roll(rand.New(rand.NewPCG(1, 1)), nil); len(got) != 0 {
		t.Fatal("a nil table dropped something")
	}
}

// Rare is 1 in 100 per kill or rarer, counting every roll.
func TestRareCountsRolls(t *testing.T) {
	c, err := loadData()
	if err != nil {
		t.Fatal(err)
	}
	f := drops.File{ID: "test_table", Rolls: 2, OutOf: 200, Table: []drops.EntryFile{
		{Item: "shells", Qty: drops.Qty{Min: 1, Max: 1}, Weight: 1}, // 1 in 100 a kill: rare
		{Item: "flint", Qty: drops.Qty{Min: 1, Max: 1}, Weight: 2},  // 1 in 50: not rare
		{Item: "bones", Qty: drops.Qty{Min: 1, Max: 1}, Weight: 1},  // rare
		{Nothing: true, Weight: 196},
	}}
	cat, problems := drops.NewCatalog([]drops.NamedFile{{Name: "drops/test_table.json", File: f}}, c.Items)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	tab := cat.Get("test_table")
	for i, want := range []bool{true, false, true, false} {
		if tab.Table[i].Rare != want {
			t.Errorf("entry %d rare = %v, want %v", i, tab.Table[i].Rare, want)
		}
	}
	if got := tab.Chance(tab.Table[0]); got != 100 {
		t.Errorf("1 in %v, want 1 in 100", got)
	}
}

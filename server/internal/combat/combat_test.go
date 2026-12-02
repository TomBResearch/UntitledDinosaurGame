package combat_test

import (
	"math"
	"math/rand/v2"
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/combat"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/content"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
)

// The real rules and raptor from data/ (content imports this package, so load through it).
func rules(t *testing.T) *content.Content {
	t.Helper()
	c, err := content.Load("../../../data")
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestHitChance(t *testing.T) {
	cases := []struct {
		a, d int64
		want float64
	}{
		{0, 100, 0},
		{100, 100, 100.0 / 202},
		{648, 576, 1 - 578.0/1298},    // a level 1 player with a bone club against a level 1 defence
		{100, 0, 1 - 2.0/202},         // never quite certain
		{1, 1_000_000, 1.0 / 2000002}, // never quite impossible
	}
	for _, c := range cases {
		if got := combat.HitChance(c.a, c.d); math.Abs(got-c.want) > 1e-12 {
			t.Errorf("combat.HitChance(%d, %d) = %v, want %v", c.a, c.d, got, c.want)
		}
	}
	// It rises with the attack roll and falls with the defence roll.
	for a := int64(1); a < 2000; a += 37 {
		if combat.HitChance(a+1, 900) < combat.HitChance(a, 900) || combat.HitChance(900, a+1) > combat.HitChance(900, a) {
			t.Fatalf("not monotonic at %d", a)
		}
	}
}

func TestRollsAndMaxHits(t *testing.T) {
	r := rules(t).Combat
	if got := r.Roll(1, 8); got != 9*72 {
		t.Errorf("Roll(1, +8) = %d, want %d", got, 9*72)
	}
	if got := r.Roll(1, -500); got != 9 {
		t.Errorf("a roll never drops below the level part: %d", got)
	}
	for _, c := range []struct{ level, bonus, want int }{
		{1, 0, 9},  // bare hands at level 1
		{1, 8, 10}, // the bone club
		{10, 8, 20},
		{50, 8, 65},
		{100, 8, 122},
		{100, 0, 108},
	} {
		if got := r.MaxHit(c.level, c.bonus); got != c.want {
			t.Errorf("MaxHit(%d, %+d) = %d, want %d", c.level, c.bonus, got, c.want)
		}
	}
}

// With a seeded generator, rolls land at the rate HitChance says, and damage covers 0 to the max
// hit evenly: the same way the region rolls them.
func TestSeededRollsMatchTheChance(t *testing.T) {
	r := rules(t).Combat
	rng := rand.New(rand.NewPCG(1, 2))
	chance := combat.HitChance(r.Roll(1, 8), r.Roll(1, 0))
	maxHit := r.MaxHit(1, 8)
	const n = 200_000
	hits, total := 0, 0
	seen := make([]int, maxHit+1)
	for range n {
		if rng.Float64() < chance {
			hits++
			d := rng.IntN(maxHit + 1)
			seen[d]++
			total += d
		}
	}
	if got := float64(hits) / n; math.Abs(got-chance) > 0.005 {
		t.Fatalf("hit rate %.4f, want %.4f", got, chance)
	}
	if mean := float64(total) / float64(hits); math.Abs(mean-float64(maxHit)/2) > 0.05 {
		t.Fatalf("mean damage %.3f, want %.1f", mean, float64(maxHit)/2)
	}
	for d, k := range seen {
		if k == 0 {
			t.Fatalf("never hit %d", d)
		}
	}
	// The same seed gives the same fight.
	a, b := rand.New(rand.NewPCG(7, 7)), rand.New(rand.NewPCG(7, 7))
	for range 100 {
		if a.Float64() != b.Float64() {
			t.Fatal("seeded rolls differ")
		}
	}
}

func TestXPSplit(t *testing.T) {
	r := rules(t).Combat
	var rem int64
	var base, hp int64
	for _, dmg := range []int{1, 1, 1, 5, 0, 7} {
		b, h := r.XPFor(dmg, &rem)
		base += b
		hp += h
	}
	// 15 damage: 60 to the stance's skill, and exactly a third of that to Hitpoints, with nothing
	// lost to rounding along the way.
	if base != 60 || hp != 20 || rem != 0 {
		t.Fatalf("base %d, hitpoints %d, remainder %d", base, hp, rem)
	}
	if b, h := r.XPFor(1, &rem); b != 4 || h != 1 || rem != 1 {
		t.Fatalf("one damage: %d and %d, remainder %d", b, h, rem)
	}
}

func TestCombatLevelAndMaxHP(t *testing.T) {
	c := rules(t)
	r := c.Combat
	if combat.Level(1, 1, 1, 1, 10) != 12 || combat.Level(100, 100, 100, 100, 100) != 300 || combat.Level(20, 60, 35, 40, 50) != 150 {
		t.Fatal("combat level")
	}
	if r.MaxHP(10) != 100 || r.MaxHP(100) != 1000 || r.StartXP != 1805 {
		t.Fatalf("max HP %d at 10, start XP %d", r.MaxHP(10), r.StartXP)
	}
	raptor := c.Creatures.Get("small_raptor")
	// attack 2 + defence 1 + 30 HP (Hitpoints 3).
	if raptor.Level != 6 || raptor.MaxHP != 30 || raptor.AttackTicks != 48 || raptor.Style != item.Slash {
		t.Fatalf("raptor %+v", raptor)
	}
}

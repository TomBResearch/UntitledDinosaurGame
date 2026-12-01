package skills

import (
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/progression"
)

func catalog(t *testing.T) *Catalog {
	t.Helper()
	tab, err := progression.NewTable(progression.Curve{Base: 50, Growth: 1.1, Linear: 25}, 100, 200_000_000)
	if err != nil {
		t.Fatal(err)
	}
	c, err := NewCatalog([]string{"strength", "digging", "cooking"}, tab)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestANewSetIsLevelOneEverywhere(t *testing.T) {
	s := NewSet(catalog(t))
	for i := range 3 {
		if s.XP(i) != 0 || s.Level(i) != 1 {
			t.Fatalf("skill %d: %d XP, level %d", i, s.XP(i), s.Level(i))
		}
	}
	if s.Total() != 3 {
		t.Fatalf("total %d", s.Total())
	}
}

func TestGrantCapsXPAndLevels(t *testing.T) {
	s := NewSet(catalog(t))
	g := s.Grant(1, 74)
	if g.Amount != 74 || g.XP != 74 || g.From != 1 || g.To != 1 || g.LevelledUp() {
		t.Fatalf("74 XP: %+v", g)
	}
	if g = s.Grant(1, 1); !g.LevelledUp() || g.To != 2 {
		t.Fatalf("the 75th XP: %+v", g)
	}
	// 6,387,165 XP is level 100; XP keeps counting to 200M but the level stays at 100.
	if g = s.Grant(1, 6_387_165-75); g.To != 100 || g.From != 2 {
		t.Fatalf("to level 100: %+v", g)
	}
	if g = s.Grant(1, 150_000_000); g.To != 100 || g.LevelledUp() || g.XP != 6_387_165+150_000_000 {
		t.Fatalf("past level 100: %+v", g)
	}
	g = s.Grant(1, 1<<40)
	if g.XP != 200_000_000 || g.Amount != 200_000_000-(6_387_165+150_000_000) || s.Level(1) != 100 {
		t.Fatalf("over the cap: %+v", g)
	}
	if g = s.Grant(1, 5); g.Amount != 0 || g.XP != 200_000_000 {
		t.Fatalf("at the cap: %+v", g)
	}
	if g = s.Grant(0, -10); g.Amount != 0 || s.XP(0) != 0 {
		t.Fatalf("a negative grant: %+v", g)
	}
	if s.Total() != 1+100+1 {
		t.Fatalf("total %d", s.Total())
	}
}

func TestLoadClampsAndIgnoresUnknownSkills(t *testing.T) {
	s := NewSet(catalog(t))
	s.Load(map[string]int64{"strength": 1805, "cooking": 5_000_000_000, "digging": -1, "sorcery": 99})
	if s.XP(0) != 1805 || s.Level(0) != 10 {
		t.Fatalf("strength %d XP, level %d", s.XP(0), s.Level(0))
	}
	if s.XP(2) != 200_000_000 || s.Level(2) != 100 {
		t.Fatalf("cooking %d XP, level %d", s.XP(2), s.Level(2))
	}
	if s.XP(1) != 0 || s.Level(1) != 1 {
		t.Fatalf("digging %d XP, level %d", s.XP(1), s.Level(1))
	}
	if l, ok := s.LevelOf("strength"); !ok || l != 10 {
		t.Fatalf("LevelOf(strength) = %d, %v", l, ok)
	}
	if _, ok := s.LevelOf("sorcery"); ok {
		t.Fatal("LevelOf found a skill that isn't in the catalog")
	}
	saved := s.Saved()
	if len(saved) != 3 || saved["strength"] != 1805 || saved["digging"] != 0 {
		t.Fatalf("Saved() = %v", saved)
	}
	if xp := s.AppendXP(nil); len(xp) != 3 || xp[0] != 1805 || xp[2] != 200_000_000 {
		t.Fatalf("AppendXP = %v", xp)
	}
}

func TestNewCatalogRejectsBadLists(t *testing.T) {
	tab := catalog(t).Table()
	if _, err := NewCatalog([]string{"a", "a"}, tab); err == nil {
		t.Error("duplicate ids accepted")
	}
	if _, err := NewCatalog(nil, tab); err == nil {
		t.Error("no skills accepted")
	}
	if _, err := NewCatalog([]string{"a"}, nil); err == nil {
		t.Error("no table accepted")
	}
	big, err := progression.NewTable(progression.Curve{Base: 50, Growth: 1.1, Linear: 25}, 100, 1<<33)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := NewCatalog([]string{"a"}, big); err == nil {
		t.Error("a max XP over u32 accepted")
	}
}

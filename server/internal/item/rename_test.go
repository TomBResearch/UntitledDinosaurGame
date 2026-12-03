package item

import (
	"strings"
	"testing"
)

// renameFile is the test data with two rename versions, like the real starters' move (ADR 0021):
// version 1 moves the old "pebble" starter to "stone", and reuses the freed id "club" for a better
// item after moving the old one to "twig_club"; version 2 moves "stone" on to "flat_stone".
func renameFile() File {
	f := testFile()
	f.Items = append(f.Items,
		DefFile{ID: "stone", Name: "Stone", Examine: "x", Options: []string{"drop", "examine"}},
		DefFile{ID: "flat_stone", Name: "Flat stone", Examine: "x", Options: []string{"drop", "examine"}},
		DefFile{ID: "twig_club", Name: "Twig club", Examine: "x", Options: []string{"equip", "examine"}, Equip: &EquipFile{Slot: "main_hand"}},
	)
	f.Renames = []RenameFile{
		{Version: 1, Items: map[string]string{"pebble": "stone", "club": "twig_club"}},
		{Version: 2, Items: map[string]string{"stone": "flat_stone"}},
	}
	return f
}

func renameCatalog(t *testing.T) *Catalog {
	t.Helper()
	c, problems := NewCatalog(renameFile(), testSkills, 100)
	if len(problems) > 0 {
		t.Fatalf("catalog: %v", problems)
	}
	return c
}

func TestCatalogRefusesBadRenames(t *testing.T) {
	cases := []struct {
		name    string
		renames []RenameFile
		want    string
	}{
		{"gap", []RenameFile{{Version: 2, Items: map[string]string{"pebble": "stone"}}}, "count up from 1"},
		{"empty", []RenameFile{{Version: 1}}, "renames nothing"},
		{"unknown target", []RenameFile{{Version: 1, Items: map[string]string{"pebble": "boulder"}}}, "isn't an item"},
		{"itself", []RenameFile{{Version: 1, Items: map[string]string{"stone": "stone"}}}, "becomes itself"},
		{"chain", []RenameFile{{Version: 1, Items: map[string]string{"pebble": "stone", "stone": "flat_stone"}}}, "renames too"},
		{"bad id", []RenameFile{{Version: 1, Items: map[string]string{"Pebble": "stone"}}}, "bad id"},
	}
	for _, tc := range cases {
		f := renameFile()
		f.Renames = tc.renames
		_, problems := NewCatalog(f, testSkills, 100)
		if len(problems) == 0 || !strings.Contains(problems[0].Error(), tc.want) {
			t.Errorf("%s: problems %v, want %q", tc.name, problems, tc.want)
		}
	}
}

func TestOldSavesAreRenamedOnLoadAndNewSavesAreNot(t *testing.T) {
	c := renameCatalog(t)
	if c.RenameVersion() != 2 {
		t.Fatalf("rename version %d", c.RenameVersion())
	}
	// Saved before any renames: the pebble becomes a stone and then a flat stone, and the club worn and
	// carried becomes the twig club, not the new item that took its id.
	h, err := c.Load([]byte(`{"inventory":[{"slot":3,"item":"pebble","qty":1},{"slot":5,"item":"club","qty":1},{"slot":6,"item":"shells","qty":9}],
		"equipment":[{"slot":"main_hand","item":"club","qty":1}],"kit":0}`))
	if err != nil {
		t.Fatal(err)
	}
	if h.Inventory(3).Def.ID != "flat_stone" || h.Inventory(5).Def.ID != "twig_club" || h.Inventory(6).Def.ID != "shells" ||
		h.Inventory(6).Qty != 9 || h.Equipped(MainHand).Def.ID != "twig_club" {
		t.Fatalf("renamed %v %v %v %v", h.Inventory(3), h.Inventory(5), h.Inventory(6), h.Equipped(MainHand))
	}
	// Saved again, it's at the latest version, so a club picked up since stays a club.
	mustAdd(t, &h, c.Get("club"), 1)
	raw := h.Marshal()
	if !strings.Contains(string(raw), `"ids":2`) {
		t.Fatalf("saved %s", raw)
	}
	again, err := c.Load(raw)
	if err != nil {
		t.Fatal(err)
	}
	if again.Count(c.Get("club")) != 1 || again.Count(c.Get("twig_club")) != 2 || again.Count(c.Get("flat_stone")) != 1 {
		t.Fatalf("reloaded %s", again.Marshal())
	}
	// Saved at version 1: only version 2's renames are left.
	h1, err := c.Load([]byte(`{"inventory":[{"slot":0,"item":"stone","qty":1},{"slot":1,"item":"club","qty":1}],"equipment":[],"ids":1}`))
	if err != nil {
		t.Fatal(err)
	}
	if h1.Inventory(0).Def.ID != "flat_stone" || h1.Inventory(1).Def.ID != "club" {
		t.Fatalf("from version 1: %s", h1.Marshal())
	}
	// A version the data doesn't have yet is refused, rather than guessed at.
	if _, err := c.Load([]byte(`{"inventory":[],"equipment":[],"ids":3}`)); err == nil || !strings.Contains(err.Error(), "rename version 3") {
		t.Fatalf("ids 3: %v", err)
	}
	if _, err := c.Load([]byte(`{"inventory":[],"equipment":[],"ids":-1}`)); err == nil {
		t.Fatal("ids -1 loaded")
	}
	// A new character's kit is at the latest version.
	start := c.Start()
	if !strings.Contains(string(start.Marshal()), `"ids":2`) {
		t.Fatalf("start %s", start.Marshal())
	}
}

func TestOldBanksAreRenamedOnLoad(t *testing.T) {
	c := renameCatalog(t)
	b, err := c.LoadBank([]byte(`{"slots":[{"item":"club","qty":3},{"item":"pebble","qty":2},{"item":"shells","qty":40}]}`))
	if err != nil {
		t.Fatal(err)
	}
	if b.Slot(0).Def.ID != "twig_club" || b.Slot(0).Qty != 3 || b.Slot(1).Def.ID != "flat_stone" || b.Slot(2).Def.ID != "shells" {
		t.Fatalf("renamed %v %v %v", b.Slot(0), b.Slot(1), b.Slot(2))
	}
	raw := b.Marshal()
	if !strings.Contains(string(raw), `"ids":2`) {
		t.Fatalf("saved %s", raw)
	}
	if again, err := c.LoadBank(raw); err != nil || again.Slot(0).Def.ID != "twig_club" {
		t.Fatalf("reloaded %v %v", again, err)
	}
	// A bank that was never saved starts at the latest version: a club put in it stays a club.
	nb := c.NewBank()
	if !strings.Contains(string(nb.Marshal()), `"ids":2`) {
		t.Fatalf("new bank %s", nb.Marshal())
	}
	if _, err := c.LoadBank([]byte(`{"slots":[],"ids":3}`)); err == nil {
		t.Fatal("ids 3 loaded")
	}
	// A rename onto an id the bank already holds would make two stacks: refused, never merged or lost.
	if _, err := c.LoadBank([]byte(`{"slots":[{"item":"club","qty":1},{"item":"twig_club","qty":1}]}`)); err == nil {
		t.Fatal("two twig club stacks loaded")
	}
}

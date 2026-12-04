package item

import "testing"

var testSkills = map[string]bool{"strength": true, "defence": true, "ranged": true, "lumberjacking": true}

// testFile has one of every kind of item the module handles.
func testFile() File {
	return File{
		Start: StartFile{Equipment: map[string]string{"legs": "loincloth"}},
		Items: []DefFile{
			{ID: "loincloth", Name: "Loincloth", Examine: "x", Options: []string{"equip", "drop", "examine"}, Equip: &EquipFile{Slot: "legs"}},
			{ID: "shells", Name: "Shells", Examine: "x", Stackable: true, Options: []string{"drop", "examine"}},
			{ID: "pebble", Name: "Pebble", Examine: "x", Options: []string{"drop", "examine"}},
			{ID: "club", Name: "Club", Examine: "x", Options: []string{"equip", "examine"}, Equip: &EquipFile{Slot: "main_hand"}},
			{ID: "big_club", Name: "Big club", Examine: "x", Options: []string{"equip", "examine"},
				Equip: &EquipFile{Slot: "main_hand", TwoHanded: true, Requirements: map[string]int{"strength": 10}}},
			{ID: "shield", Name: "Shield", Examine: "x", Options: []string{"equip", "examine"}, Equip: &EquipFile{Slot: "off_hand"}},
			{ID: "skull_helm", Name: "Skull helm", Examine: "x", Options: []string{"equip", "examine"},
				Equip: &EquipFile{Slot: "head", Requirements: map[string]int{"defence": 5, "strength": 3}}},
			{ID: "darts", Name: "Darts", Examine: "x", Stackable: true, Options: []string{"equip", "examine"}, Equip: &EquipFile{Slot: "ammo"}, Ammo: &AmmoFile{Class: "ranged", Tier: 1}},
			{ID: "arrows", Name: "Arrows", Examine: "x", Stackable: true, Options: []string{"equip", "examine"}, Equip: &EquipFile{Slot: "ammo"}, Ammo: &AmmoFile{Class: "ranged", Tier: 1}},
			{ID: "stone_axe", Name: "Stone axe", Examine: "x", Options: []string{"equip", "examine"},
				Equip: &EquipFile{Slot: "main_hand", Requirements: map[string]int{"lumberjacking": 20}},
				Tool:  &ToolFile{Skill: "lumberjacking", Tier: 2, Level: 20, SpeedPct: 150}},
			{ID: "twig_axe", Name: "Twig axe", Examine: "x", Options: []string{"drop", "examine"},
				Tool: &ToolFile{Skill: "lumberjacking", Tier: 1, Level: 1, SpeedPct: 100}},
			{ID: "raw_fish", Name: "Raw fish", Examine: "x", Options: []string{"use", "drop", "examine"}},
			{ID: "fish", Name: "Fish", Examine: "x", Options: []string{"eat", "drop", "examine"}, Food: &FoodFile{Heal: 3}},
		},
	}
}

func testCatalog(t testing.TB) *Catalog {
	t.Helper()
	c, problems := NewCatalog(testFile(), testSkills, 100)
	if len(problems) > 0 {
		t.Fatalf("test catalog: %v", problems)
	}
	return c
}

func mustAdd(t testing.TB, h *Holder, d *Def, qty int32) {
	t.Helper()
	if err := h.Add(d, qty, ReasonTest, nil); err != nil {
		t.Fatalf("add %d %s: %v", qty, d.ID, err)
	}
}

package item

import (
	"fmt"
	"strings"
	"testing"
)

func TestSlotNames(t *testing.T) {
	for s := range NumSlots {
		got, ok := ParseSlot(s.String())
		if !ok || got != s {
			t.Errorf("%v doesn't parse back", s)
		}
	}
	if _, ok := ParseSlot("weapon"); ok {
		t.Error("parsed an unknown slot")
	}
}

func TestCatalogRefusesBadItems(t *testing.T) {
	cases := map[string]func(f *File){
		"bad id":                 func(f *File) { f.Items[0].ID = "Bad Id" },
		"duplicate id":           func(f *File) { f.Items[1].ID = "loincloth" },
		"no name":                func(f *File) { f.Items[1].Name = "" },
		"long name":              func(f *File) { f.Items[1].Name = strings.Repeat("a", MaxNameChars+1) },
		"no examine":             func(f *File) { f.Items[1].Examine = "" },
		"unknown option":         func(f *File) { f.Items[1].Options = []string{"eat"} },
		"option twice":           func(f *File) { f.Items[1].Options = []string{"drop", "drop"} },
		"no options":             func(f *File) { f.Items[1].Options = nil },
		"equip option, no block": func(f *File) { f.Items[2].Options = []string{"equip"} },
		"block, no equip option": func(f *File) { f.Items[3].Options = []string{"examine"} },
		"unknown slot":           func(f *File) { f.Items[3].Equip.Slot = "weapon" },
		"two-handed shield":      func(f *File) { f.Items[5].Equip.TwoHanded = true },
		"stackable helmet":       func(f *File) { f.Items[6].Stackable = true },
		"unstackable ammo":       func(f *File) { f.Items[7].Stackable = false },
		"unknown skill":          func(f *File) { f.Items[6].Equip.Requirements = map[string]int{"juggling": 2} },
		"level too high":         func(f *File) { f.Items[6].Equip.Requirements = map[string]int{"defence": 101} },
		"level zero":             func(f *File) { f.Items[6].Equip.Requirements = map[string]int{"defence": 0} },
		"start: unknown item":    func(f *File) { f.Start.Equipment["legs"] = "nothing" },
		"start: wrong slot":      func(f *File) { f.Start.Equipment["head"] = "loincloth" },
		"start: unknown slot":    func(f *File) { f.Start.Equipment["tail"] = "loincloth" },
		"start: needs levels":    func(f *File) { f.Start.Equipment["head"] = "skull_helm" },
		"start: stackable worn":  func(f *File) { f.Start.Equipment["ammo"] = "darts" },
		"start: doesn't fit":     func(f *File) { f.Start.Inventory = []StackFile{{Item: "pebble", Qty: InventorySize + 1}} },
		"start: unknown in pack": func(f *File) { f.Start.Inventory = []StackFile{{Item: "nothing", Qty: 1}} },
		"start: none of an item": func(f *File) { f.Start.Inventory = []StackFile{{Item: "shells", Qty: 0}} },
		"start: 2h and a shield": func(f *File) { f.Start.Equipment["main_hand"], f.Start.Equipment["off_hand"] = "big_club", "shield" },
	}
	for name, change := range cases {
		t.Run(name, func(t *testing.T) {
			f := testFile()
			change(&f)
			if _, problems := NewCatalog(f, testSkills, 100); len(problems) == 0 {
				t.Fatal("accepted")
			}
		})
	}
}

func TestCatalog(t *testing.T) {
	c := testCatalog(t)
	if len(c.All()) != 9 || c.Get("club").Name != "Club" || c.Get("nope") != nil {
		t.Fatal("lookup")
	}
	helm := c.Get("skull_helm").Equip
	if fmt.Sprint(helm.Requirements) != "[{defence 5} {strength 3}]" {
		t.Fatalf("requirements not sorted: %v", helm.Requirements)
	}
	if !c.Get("loincloth").Has(OptionEquip) || c.Get("shells").Has(OptionEquip) {
		t.Fatal("Has")
	}
	start := c.Start()
	if start.Equipped(Legs).Def != c.Get("loincloth") || start.Count(c.Get("loincloth")) != 1 || start.Version() != 0 {
		t.Fatalf("start kit: %+v", start)
	}
	if inv, eq := start.TakeDirty(); inv != 0 || eq != 0 {
		t.Fatal("the start kit is dirty")
	}
	// Start returns a copy each time.
	start.Unequip(Legs)
	if again := c.Start(); again.Equipped(Legs).Empty() {
		t.Fatal("changing a start kit changed the catalog's")
	}
}

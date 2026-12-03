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
		"unknown option":         func(f *File) { f.Items[1].Options = []string{"juggle"} },
		"eat option, no food":    func(f *File) { f.Items[2].Options = []string{"eat"} },
		"food, no eat option":    func(f *File) { f.Items[12].Options = []string{"drop"} },
		"food heals nothing":     func(f *File) { f.Items[12].Food.Heal = 0 },
		"food heals too much":    func(f *File) { f.Items[12].Food.Heal = MaxHeal + 1 },
		"stackable food":         func(f *File) { f.Items[12].Stackable = true },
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
		"tool: unknown skill":    func(f *File) { f.Items[10].Tool.Skill = "juggling" },
		"tool: tier zero":        func(f *File) { f.Items[10].Tool.Tier = 0 },
		"tool: level zero":       func(f *File) { f.Items[10].Tool.Level = 0 },
		"tool: level too high":   func(f *File) { f.Items[10].Tool.Level = 101 },
		"tool: too slow":         func(f *File) { f.Items[10].Tool.SpeedPct = MinToolSpeedPct - 1 },
		"tool: too fast":         func(f *File) { f.Items[10].Tool.SpeedPct = MaxToolSpeedPct + 1 },
		"tool: stackable":        func(f *File) { f.Items[10].Stackable = true },
		"tool: worn on the head": func(f *File) { f.Items[9].Equip.Slot = "head" },
		"tool: wield level":      func(f *File) { f.Items[9].Equip.Requirements = map[string]int{"lumberjacking": 19} },
		"tool: no wield level":   func(f *File) { f.Items[9].Equip.Requirements = nil },
		"start: unknown item":    func(f *File) { f.Start.Equipment["legs"] = "nothing" },
		"start: wrong slot":      func(f *File) { f.Start.Equipment["head"] = "loincloth" },
		"start: unknown slot":    func(f *File) { f.Start.Equipment["tail"] = "loincloth" },
		"start: needs levels":    func(f *File) { f.Start.Equipment["head"] = "skull_helm" },
		"start: stackable worn":  func(f *File) { f.Start.Equipment["ammo"] = "darts" },
		"start: doesn't fit":     func(f *File) { f.Start.Inventory = []StackFile{{Item: "pebble", Qty: InventorySize + 1}} },
		"start: unknown in pack": func(f *File) { f.Start.Inventory = []StackFile{{Item: "nothing", Qty: 1}} },
		"start: none of an item": func(f *File) { f.Start.Inventory = []StackFile{{Item: "shells", Qty: 0}} },
		"start: 2h and a shield": func(f *File) { f.Start.Equipment["main_hand"], f.Start.Equipment["off_hand"] = "big_club", "shield" },
		"weapon: off hand":       func(f *File) { f.Items[5].Equip.Weapon = &WeaponFile{Style: "crush", AttackSpeedMs: 2400} },
		"weapon: unknown style":  func(f *File) { f.Items[3].Equip.Weapon = &WeaponFile{Style: "tickle", AttackSpeedMs: 2400} },
		"weapon: too fast":       func(f *File) { f.Items[3].Equip.Weapon = &WeaponFile{Style: "crush", AttackSpeedMs: 50} },
		"ammo: no ammo block":    func(f *File) { f.Items[7].Ammo = nil },
		"ammo: not worn as ammo": func(f *File) { f.Items[2].Ammo = &AmmoFile{Tier: 1} },
		"ammo: tier zero":        func(f *File) { f.Items[7].Ammo.Tier = 0 },
		"ranged: no range": func(f *File) {
			f.Items[4].Equip.Weapon = &WeaponFile{Style: "ranged", AttackSpeedMs: 2400, AmmoTier: 1}
		},
		"ranged: too far": func(f *File) {
			f.Items[4].Equip.Weapon = &WeaponFile{Style: "ranged", AttackSpeedMs: 2400, RangeM: MaxRangeM + 1, AmmoTier: 1}
		},
		"ranged: no ammo tier": func(f *File) {
			f.Items[4].Equip.Weapon = &WeaponFile{Style: "ranged", AttackSpeedMs: 2400, RangeM: 10}
		},
		"ranged: nothing to fire": func(f *File) {
			f.Items[4].Equip.Weapon = &WeaponFile{Style: "ranged", AttackSpeedMs: 2400, RangeM: 10, AmmoTier: 1}
			f.Items[7].Ammo.Tier, f.Items[8].Ammo.Tier = 2, 3
		},
		"melee: a range": func(f *File) { f.Items[3].Equip.Weapon = &WeaponFile{Style: "crush", AttackSpeedMs: 2400, RangeM: 2} },
		"bonus: too big":         func(f *File) { f.Items[3].Equip.Bonuses = &BonusesFile{Strength: ClassBonusFile{Melee: MaxBonus + 1}} },
		"bonus: too small":       func(f *File) { f.Items[3].Equip.Bonuses = &BonusesFile{Defence: ClassBonusFile{Voodoo: MinBonus - 1}} },
		"top-up: from 2": func(f *File) {
			f.Start.TopUps = []TopUpFile{{Version: 2, Inventory: []StackFile{{Item: "club", Qty: 1}}}}
		},
		"top-up: empty": func(f *File) { f.Start.TopUps = []TopUpFile{{Version: 1}} },
		"top-up: unknown item": func(f *File) {
			f.Start.TopUps = []TopUpFile{{Version: 1, Inventory: []StackFile{{Item: "nope", Qty: 1}}}}
		},
		"top-up: doesn't fit": func(f *File) {
			f.Start.TopUps = []TopUpFile{{Version: 1, Inventory: []StackFile{{Item: "pebble", Qty: InventorySize + 1}}}}
		},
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
	if len(c.All()) != 13 || c.Get("club").Name != "Club" || c.Get("nope") != nil {
		t.Fatal("lookup")
	}
	if f := c.Get("fish").Food; f == nil || f.Heal != 3 || c.Get("raw_fish").Food != nil {
		t.Error("food")
	}
	helm := c.Get("skull_helm").Equip
	if fmt.Sprint(helm.Requirements) != "[{defence 5} {strength 3}]" {
		t.Fatalf("requirements not sorted: %v", helm.Requirements)
	}
	if !c.Get("loincloth").Has(OptionEquip) || c.Get("shells").Has(OptionEquip) {
		t.Fatal("Has")
	}
	if tool := c.Get("stone_axe").Tool; tool == nil || *tool != (Tool{Skill: "lumberjacking", Tier: 2, Level: 20, SpeedPct: 150}) {
		t.Fatalf("tool: %+v", tool)
	}
	if c.Get("club").Tool != nil {
		t.Fatal("a club is a tool")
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

func TestStartingKitTopUps(t *testing.T) {
	f := testFile()
	f.Start.Inventory = []StackFile{{Item: "pebble", Qty: 1}}
	f.Start.TopUps = []TopUpFile{
		{Version: 1, Inventory: []StackFile{{Item: "club", Qty: 1}}},
		{Version: 2, Inventory: []StackFile{{Item: "shells", Qty: 5}, {Item: "twig_axe", Qty: 1}}},
	}
	c, problems := NewCatalog(f, testSkills, 100)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	// A new character has everything, and the latest kit version.
	start := c.Start()
	if c.KitVersion() != 2 || start.Kit() != 2 || start.Count(c.Get("club")) != 1 || start.Count(c.Get("shells")) != 5 {
		t.Fatalf("start kit %+v", start)
	}
	if added := c.TopUp(&start, nil); len(added) != 0 {
		t.Fatalf("a new character was topped up with %v", added)
	}

	// A character from before the top-ups gets each one once, in order.
	var old Holder
	mustAdd(t, &old, c.Get("pebble"), 1)
	l := &countLedger{}
	added := c.TopUp(&old, l)
	if len(added) != 3 || added[0].Def.ID != "club" || old.Kit() != 2 || old.Count(c.Get("club")) != 1 || old.Count(c.Get("twig_axe")) != 1 {
		t.Fatalf("topped up with %v, kit %d", added, old.Kit())
	}
	if l.created["club"] != 1 || l.created["shells"] != 5 {
		t.Fatalf("the ledger saw %v", l.created)
	}
	if added := c.TopUp(&old, nil); len(added) != 0 {
		t.Fatalf("topped up twice: %v", added)
	}
	// The kit version is saved with the items.
	back, err := c.Load(old.Marshal())
	if err != nil || back.Kit() != 2 {
		t.Fatalf("loaded kit %d, %v", back.Kit(), err)
	}

	// Without room for a top-up, nothing is added and it waits for next time; one that fits before
	// it is still given.
	var full Holder
	for range InventorySize - 1 {
		mustAdd(t, &full, c.Get("pebble"), 1)
	}
	if added := c.TopUp(&full, nil); len(added) != 1 || full.Kit() != 1 {
		t.Fatalf("with one slot: added %v, kit %d", added, full.Kit())
	}
	if added := c.TopUp(&full, nil); len(added) != 0 || full.Kit() != 1 {
		t.Fatal("a top-up without room was given")
	}
	if err := full.Remove(0, 1, ReasonTest, nil); err != nil {
		t.Fatal(err)
	}
	if err := full.Remove(1, 1, ReasonTest, nil); err != nil {
		t.Fatal(err)
	}
	if added := c.TopUp(&full, nil); len(added) != 2 || full.Kit() != 2 {
		t.Fatalf("with room again: added %v, kit %d", added, full.Kit())
	}

	// A save from the future can't be loaded.
	if _, err := c.Load([]byte(`{"inventory":[],"equipment":[],"kit":3}`)); err == nil {
		t.Fatal("loaded kit version 3")
	}
}

type countLedger struct{ created map[string]int64 }

func (l *countLedger) Record(_ Reason, d *Def, delta int64) {
	if l.created == nil {
		l.created = map[string]int64{}
	}
	l.created[d.ID] += delta
}

func TestWeaponsAndBonuses(t *testing.T) {
	f := testFile()
	f.Items[3].Equip.Weapon = &WeaponFile{Style: "crush", AttackSpeedMs: 2400}
	f.Items[3].Equip.Bonuses = &BonusesFile{Accuracy: ClassBonusFile{Melee: 8}, Strength: ClassBonusFile{Melee: 6}}
	f.Items[6].Equip.Bonuses = &BonusesFile{Defence: ClassBonusFile{Melee: 4, Ranged: 2}}
	c, problems := NewCatalog(f, testSkills, 100)
	if len(problems) > 0 {
		t.Fatal(problems)
	}
	var h Holder
	if h.Weapon() != nil {
		t.Fatal("bare hands are a weapon")
	}
	mustAdd(t, &h, c.Get("club"), 1)
	mustAdd(t, &h, c.Get("skull_helm"), 1)
	if err := h.Equip(0, FixedLevels(10)); err != nil {
		t.Fatal(err)
	}
	if err := h.Equip(1, FixedLevels(10)); err != nil {
		t.Fatal(err)
	}
	if w := h.Weapon(); w == nil || w.Style != Crush || w.AttackSpeedMs != 2400 {
		t.Fatalf("weapon %+v", w)
	}
	b := h.Bonuses()
	if b.Accuracy[Melee] != 8 || b.Strength[Melee] != 6 || b.Defence[Melee] != 4 || b.Defence[Ranged] != 2 {
		t.Fatalf("bonuses %+v", b)
	}
	if s, ok := ParseStyle("slash"); !ok || s != Slash || s.String() != "slash" || s.Class() != Melee {
		t.Fatal("styles")
	}
}

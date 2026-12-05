package content

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// The anchors in docs/design/progression.md's "How it feels" table, from the real data/: total XP for
// each level and the step to the next.
func TestTheCurveMatchesTheDesignTable(t *testing.T) {
	c := mustLoad(t, repoData)
	doc, err := os.ReadFile("../../../docs/design/progression.md")
	if err != nil {
		t.Fatal(err)
	}
	// | 2 | 75 | 0.0% | 105 |
	row := regexp.MustCompile(`(?m)^\| (\d+) \| ([\d,]+) \| [^|]+ \| ([\d,]+|–) \|$`)
	num := func(s string) int64 {
		n, err := strconv.ParseInt(strings.ReplaceAll(s, ",", ""), 10, 64)
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	levels := map[int]bool{}
	for _, m := range row.FindAllStringSubmatch(string(doc), -1) {
		level := int(num(m[1]))
		levels[level] = true
		if got, want := c.XP.XPForLevel(level), num(m[2]); got != want {
			t.Errorf("level %d needs %d XP, the design table says %d", level, got, want)
		}
		if m[3] != "–" {
			if got, want := c.XP.XPForLevel(level+1)-c.XP.XPForLevel(level), num(m[3]); got != want {
				t.Errorf("level %d's step is %d XP, the design table says %d", level, got, want)
			}
		}
	}
	for _, l := range []int{2, 10, 30, 50, 70, 80, 92, 99, 100} {
		if !levels[l] {
			t.Errorf("the design table has no row for level %d", l)
		}
	}
	if c.XP.MaxLevel != 100 || c.XP.MaxXP != 200_000_000 {
		t.Errorf("max level %d, max XP %d: want 100 and 200,000,000", c.XP.MaxLevel, c.XP.MaxXP)
	}
}

func TestTheWikiXPTableIsCurrent(t *testing.T) {
	c := mustLoad(t, repoData)
	stale, err := c.StaleWiki("../../../wiki")
	if err != nil {
		t.Fatal(err)
	}
	if len(stale) > 0 {
		t.Fatalf("stale: %v (run tools/emit-wiki.sh)", stale)
	}
	table := XPTableMarkdown(c.XP)
	for _, want := range []string{"| 1 | 0 | 51 | 90,072 |\n", "| 50 | 83,486 | 100 | 6,387,165 |\n"} {
		if !strings.Contains(table, want) {
			t.Errorf("the table has no row %q", want)
		}
	}
}

func TestEmitWikiRewritesOnlyTheTable(t *testing.T) {
	c := mustLoad(t, repoData)
	dir := t.TempDir()
	page := "---\ntitle: X\n---\n\nIntro.\n\n" + xpTableStart + "\n| old |\n" + xpTableEnd + "\n\nOutro.\n"
	path := filepath.Join(dir, WikiXPPage)
	if err := os.WriteFile(path, []byte(page), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, skill := range append(c.gatheringSkills(), c.processingSkills()...) { // the skill pages, already current
		write(t, dir, c.SkillPage(skill), read(t, "../../../wiki", c.SkillPage(skill)))
	}
	for _, cr := range c.Creatures.All() { // the creature pages, already current
		write(t, dir, CreaturePage(cr.ID), read(t, "../../../wiki", CreaturePage(cr.ID)))
	}
	for _, page := range []string{WikiRangedPage, WikiVoodooPage, WikiHuntingPage} {
		write(t, dir, page, read(t, "../../../wiki", page))
	}
	if stale, err := c.StaleWiki(dir); err != nil || len(stale) != 1 {
		t.Fatalf("stale %v, %v", stale, err)
	}
	if changed, err := c.EmitWiki(dir); err != nil || len(changed) != 1 {
		t.Fatalf("changed %v, %v", changed, err)
	}
	got, _ := os.ReadFile(path)
	want := "---\ntitle: X\n---\n\nIntro.\n\n" + xpTableStart + "\n" + XPTableMarkdown(c.XP) + xpTableEnd + "\n\nOutro.\n"
	if string(got) != want {
		t.Fatalf("rewrote the page as:\n%s", got)
	}
	if changed, err := c.EmitWiki(dir); err != nil || len(changed) != 0 {
		t.Fatalf("a second emit changed %v, %v", changed, err)
	}
	if err := os.WriteFile(path, []byte("no markers\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := c.StaleWiki(dir); err == nil {
		t.Fatal("a page without the markers was accepted")
	}
}

func TestThousands(t *testing.T) {
	for n, want := range map[int64]string{0: "0", 75: "75", 1805: "1,805", 418851: "418,851", 6387165: "6,387,165", 200000000: "200,000,000"} {
		if got := thousands(n); got != want {
			t.Errorf("thousands(%d) = %q, want %q", n, got, want)
		}
	}
}

func TestGatheringTablesComeFromTheData(t *testing.T) {
	c := mustLoad(t, repoData)
	if got := c.gatheringSkills(); strings.Join(got, ",") != "digging,lumberjacking,excavating,angling,herbology" {
		t.Fatalf("gathering skills with nodes: %v", got)
	}
	md := c.GatheringMarkdown("lumberjacking")
	for _, want := range []string{"| Fern tree | 1 | 25 | Logs |\n", "| Hardwood tree | 10 | 40 | Hardwood logs |\n", "| Redwood tree | 50 | 150 | Redwood logs |\n",
		"| Stone axe | 1 | Normal |\n", "| Obsidian axe | 50 | 1.5× as fast |\n"} {
		if !strings.Contains(md, want) {
			t.Errorf("the lumberjacking tables have no row %q:\n%s", want, md)
		}
	}
	if md := c.GatheringMarkdown("digging"); !strings.Contains(md, "| Bone pit | 1 | 22 | Bones, Small tooth (uncommon) |") {
		t.Errorf("the bone pit's finds:\n%s", md)
	}
}

// The small raptor's page shows its drop table from the data, rare drops as "Rare", not their odds.
func TestDropTablesComeFromTheData(t *testing.T) {
	c := mustLoad(t, repoData)
	tab := c.Drops.Get("small_raptor")
	md := DropsMarkdown(tab)
	for _, want := range []string{"| Bones | 1 | Always |\n", "| Shells | 3–12 | Common |\n",
		"| Small tooth | 1–2 | Common |\n", "| Razor-sharp tooth | 1 | Rare |\n"} {
		if !strings.Contains(md, want) {
			t.Errorf("the small raptor's drops have no row %q:\n%s", want, md)
		}
	}
	if strings.Contains(md, "100") || strings.Contains(md, "%") {
		t.Errorf("the drop table shows exact odds:\n%s", md)
	}
	if CreaturePage("small_raptor") != "small-raptor.md" {
		t.Fatal(CreaturePage("small_raptor"))
	}
	// The words' boundaries: 1 in 10 is common, 1 in 11 to 1 in 99 uncommon, 1 in 100 rare.
	for _, tc := range []struct {
		weight int
		want   string
	}{{100, "Common"}, {99, "Uncommon"}, {11, "Uncommon"}, {10, "Rare"}, {1, "Rare"}} {
		e := tab.Table[0]
		e.Weight = tc.weight
		e.Rare = tc.weight*100 <= 1000
		t1 := *tab
		t1.OutOf = 1000
		if got := Rarity(&t1, e); got != tc.want {
			t.Errorf("weight %d of 1000: %s, want %s", tc.weight, got, tc.want)
		}
	}
}

func TestRecipeAndFoodTablesComeFromTheData(t *testing.T) {
	c := mustLoad(t, repoData)
	if got := c.processingSkills(); strings.Join(got, ",") != "crafting,weaponcrafting,herbology,cooking" {
		t.Fatalf("processing skills with recipes: %v", got)
	}
	md := c.RecipeMarkdown("cooking")
	for _, want := range []string{"| Lungfish | Raw lungfish | 1 | 30 | 21 |\n", "| Coelacanth | Raw coelacanth | 20 | 70 | 50 |\n"} {
		if !strings.Contains(md, want) {
			t.Errorf("the cooking table has no row %q:\n%s", want, md)
		}
	}
	if md := c.FoodMarkdown(); !strings.Contains(md, "| Lungfish | 30 |\n") || strings.Contains(md, "Raw") {
		t.Errorf("the food table:\n%s", md)
	}
}

// A skill's wiki page comes from its display name; a skill that makes no weapons has no weapons table.
func TestSkillPagesAndTheWeaponsTable(t *testing.T) {
	c := mustLoad(t, repoData)
	for skill, want := range map[string]string{"weaponcrafting": "weapon-crafting.md", "cooking": "cooking.md", "lumberjacking": "lumberjacking.md"} {
		if got := c.SkillPage(skill); got != want {
			t.Errorf("SkillPage(%q) = %q, want %q", skill, got, want)
		}
	}
	if md := c.WeaponsMarkdown("cooking"); md != "" {
		t.Errorf("cooking makes no weapons, but got:\n%s", md)
	}
	weapons := c.WeaponsMarkdown("weaponcrafting")
	for _, want := range []string{"| Wooden spear | Stab | 2.4 s | +6 | +3 | Nothing |\n",
		"| Sharp-tooth dagger | Slash | 1.8 s | +24 | +16 | Strength 25 |\n", "| Obsidian club | Crush | 2.4 s | +34 | +48 | Strength 50 |\n"} {
		if !strings.Contains(weapons, want) {
			t.Errorf("the weapons table has no row %q:\n%s", want, weapons)
		}
	}
	recipes := c.RecipeMarkdown("weaponcrafting")
	for _, want := range []string{"| Hardwood bone spear | 2 × Hardwood logs, Bones | 10 | 60 |\n", "| Obsidian club | Redwood logs, Obsidian | 55 | 195 |\n"} {
		if !strings.Contains(recipes, want) {
			t.Errorf("the recipe table has no row %q:\n%s", want, recipes)
		}
	}
	if strings.Contains(recipes, "fails") {
		t.Errorf("nothing in Weapon-Crafting fails, but the table has a fail column:\n%s", recipes)
	}
}

// Crafting's page has its tool and gear tables, from the recipes and the items; skills that make
// no tools or gear have neither.
func TestCraftingToolAndGearTables(t *testing.T) {
	c := mustLoad(t, repoData)
	if got := c.SkillPage("crafting"); got != "crafting.md" {
		t.Errorf("SkillPage(crafting) = %q", got)
	}
	tools, gear := c.ToolsMarkdown("crafting"), c.GearMarkdown("crafting")
	for _, want := range []string{"| Stone axe | Lumberjacking | 1 | Normal |\n", "| Bone fishing spear | Angling | 10 | 1.05× as fast |\n",
		"| Obsidian pick | Excavating | 50 | 1.5× as fast |\n"} {
		if !strings.Contains(tools, want) {
			t.Errorf("the tool table has no row %q:\n%s", want, tools)
		}
	}
	for _, want := range []string{"| Shell ring | Ring | +1 accuracy | Nothing |\n", "| Shell necklace | Neck | +1 accuracy, +1 defence | Nothing |\n",
		"| Hide tunic | Body | +9 melee and ranged defence | Defence 10 |\n", "| Tooth necklace | Neck | +2 accuracy, +4 melee strength | Nothing |\n"} {
		if !strings.Contains(gear, want) {
			t.Errorf("the gear table has no row %q:\n%s", want, gear)
		}
	}
	if strings.Contains(gear, "axe") || strings.Contains(tools, "Hide") {
		t.Errorf("tools and gear mixed up:\n%s\n%s", tools, gear)
	}
	for _, skill := range []string{"weaponcrafting", "herbology", "cooking"} {
		if c.ToolsMarkdown(skill) != "" || c.GearMarkdown(skill) != "" {
			t.Errorf("%s has a tool or gear table", skill)
		}
	}
}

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
		write(t, dir, skill+".md", read(t, "../../../wiki", skill+".md"))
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
	if got := c.gatheringSkills(); strings.Join(got, ",") != "digging,lumberjacking,excavating,angling" {
		t.Fatalf("gathering skills with nodes: %v", got)
	}
	md := c.GatheringMarkdown("lumberjacking")
	for _, want := range []string{"| Fern tree | 1 | 25 | Logs |\n", "| Hardwood tree | 15 | 50 | Hardwood logs |\n",
		"| Flint axe | 1 | Normal |\n", "| Obsidian axe | 30 | 1.5× as fast |\n"} {
		if !strings.Contains(md, want) {
			t.Errorf("the lumberjacking tables have no row %q:\n%s", want, md)
		}
	}
	if md := c.GatheringMarkdown("digging"); !strings.Contains(md, "| Bone pit | 1 | 22 | Bones, Small tooth (uncommon) |") {
		t.Errorf("the bone pit's finds:\n%s", md)
	}
}

func TestRecipeAndFoodTablesComeFromTheData(t *testing.T) {
	c := mustLoad(t, repoData)
	if got := c.processingSkills(); strings.Join(got, ",") != "cooking" {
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

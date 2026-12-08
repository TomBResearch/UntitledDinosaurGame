package content

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const repoData = "../../../data"

func TestRepoDataIsValid(t *testing.T) {
	c, err := Load(repoData)
	if err != nil {
		t.Fatal(err)
	}
	if len(c.Skills) != 14 {
		t.Errorf("expected 14 skills (docs/design/skills.md), got %d", len(c.Skills))
	}
	if got := c.XP.XPForLevel(100); got != 6387165 {
		t.Errorf("level 100 needs %d XP, want 6387165", got)
	}
	if len(c.Hash) != 64 {
		t.Errorf("bad hash %q", c.Hash)
	}
}

func TestHashIgnoresFormattingButNotValues(t *testing.T) {
	dir := copyData(t)
	base := mustLoad(t, dir).Hash

	reformatted := strings.ReplaceAll(read(t, dir, "skills.json"), "\n", "\n\n  ")
	write(t, dir, "skills.json", reformatted)
	if got := mustLoad(t, dir).Hash; got != base {
		t.Error("whitespace changed the hash")
	}

	write(t, dir, "progression.json", strings.Replace(read(t, dir, "progression.json"), `"linear": 25`, `"linear": 26`, 1))
	if got := mustLoad(t, dir).Hash; got == base {
		t.Error("a value change didn't change the hash")
	}
}

func TestRejectsBadSkills(t *testing.T) {
	dir := copyData(t)
	write(t, dir, "skills.json", `{"skills": [
		{"id": "strength", "name": "Strength", "group": "combat"},
		{"id": "strength", "name": "Again", "group": "combat"},
		{"id": "Bad Id", "name": "", "group": "nonsense"}
	]}`)
	_, err := Load(dir)
	if err == nil {
		t.Fatal("expected errors")
	}
	for _, want := range []string{"duplicate id", "bad id", "no name", "unknown group"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error should mention %q, got: %v", want, err)
		}
	}
}

func TestRejectsUnknownFields(t *testing.T) {
	dir := copyData(t)
	write(t, dir, "progression.json", strings.Replace(read(t, dir, "progression.json"), `"max_level"`, `"max_levle": 1, "max_level"`, 1))
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "max_levle") {
		t.Fatalf("expected an unknown-field error, got %v", err)
	}
}

func TestRejectsBadWalkSpeed(t *testing.T) {
	for _, speed := range []string{"0", "-1", "100"} {
		dir := copyData(t)
		write(t, dir, "progression.json", strings.Replace(read(t, dir, "progression.json"), `"walk_speed_m_s": 4.0`, `"walk_speed_m_s": `+speed, 1))
		if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "walk_speed_m_s") {
			t.Errorf("walk speed %s: expected an error, got %v", speed, err)
		}
	}
}

func TestValidatesRegions(t *testing.T) {
	dir := copyData(t)
	if err := os.Mkdir(filepath.Join(dir, "regions"), 0o755); err != nil {
		t.Fatal(err)
	}
	fixture := read(t, "../navmesh/testdata", "corridor.region.json")
	write(t, dir, "regions/corridor.region.json", fixture)
	c := mustLoad(t, dir)
	if len(c.Regions) != 1 || c.Regions[0].ID != "corridor" || c.Regions[0].Mesh.PolygonCount() != 4 {
		t.Fatalf("regions not loaded: %+v", c.Regions)
	}

	write(t, dir, "regions/misnamed.region.json", fixture)
	write(t, dir, "regions/broken.region.json", strings.Replace(fixture, `"format": 2`, `"format": 9`, 1))
	_, err := Load(dir)
	for _, want := range []string{"regions/misnamed.region.json: region_id \"corridor\" doesn't match", "regions/broken.region.json: region file: format 9"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("error should mention %q, got: %v", want, err)
		}
	}
}

func TestEmitClientWritesOnlyClientFiles(t *testing.T) {
	c := mustLoad(t, repoData)
	out := t.TempDir()
	if err := c.EmitClient(out); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(out)
	var names []string
	for _, e := range entries {
		names = append(names, e.Name())
	}
	if strings.Join(names, ",") != "abilities.json,appearance.json,content_hash.txt,creatures.json,items.json,nodes,npcs.json,progression.json,quests.json,recipes,skills.json,stations.json" {
		t.Errorf("unexpected client files: %v", names)
	}
	// The client knows a creature's name, look and level, never its stats (ADR 0008).
	creatures := read(t, out, "creatures.json")
	for _, want := range []string{`"small_raptor"`, `"Small raptor"`, `"level": 6`, `"shape": "small_raptor"`} {
		if !strings.Contains(creatures, want) {
			t.Errorf("creatures.json should have %s:\n%s", want, creatures)
		}
	}
	for _, secret := range []string{"max_hit", "hitpoints", "accuracy", "leash", "drops"} {
		if strings.Contains(creatures, secret) {
			t.Errorf("creatures.json gives away %s", secret)
		}
	}
	nodes, _ := filepath.Glob(filepath.Join(out, "nodes", "*.json"))
	if len(nodes) != 5 {
		t.Errorf("expected the five nodes files, got %v", nodes)
	}
	if recipes, _ := filepath.Glob(filepath.Join(out, "recipes", "*.json")); len(recipes) != 4 {
		t.Errorf("expected the crafting, weaponcrafting, herbology and cooking recipes, got %v", recipes)
	}
	// A nodes file that's gone from data/ goes from the client's copy too.
	write(t, out, "nodes/old.json", "{}")
	if err := c.EmitClient(out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "nodes", "old.json")); !os.IsNotExist(err) {
		t.Error("a stale nodes file was left in the client data")
	}
	if strings.TrimSpace(read(t, out, "content_hash.txt")) != c.Hash {
		t.Error("content_hash.txt doesn't match")
	}
}

// questData is a copy of data/ with the test quests (server/internal/quest/testdata) and the quest
// areas they name, added to the greybox.
func questData(t *testing.T) string {
	t.Helper()
	dir := copyData(t)
	for _, sub := range []string{"quests", "regions", "npcs", "dialogue"} {
		if err := os.Mkdir(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// Test Grug, whom the test quests talk to, and the real quests, NPCs and dialogue, which the
	// real region needs.
	for _, n := range []string{"npcs/test_grug.json", "dialogue/test_grug.json"} {
		write(t, dir, n, read(t, "../quest/testdata", n))
	}
	for _, sub := range []string{"quests", "npcs", "dialogue"} {
		files, err := filepath.Glob(filepath.Join(repoData, sub, "*.json"))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range files {
			write(t, dir, sub+"/"+filepath.Base(f), read(t, repoData, sub+"/"+filepath.Base(f)))
		}
	}
	for _, n := range []string{"creatures/protoceratops.json", "drops/protoceratops.json", "recipes/crafting.json", "recipes/weaponcrafting.json"} {
		write(t, dir, n, read(t, repoData, n))
	}
	for _, n := range []string{"test_den.json", "test_errand.json", "test_premium.json", "test_talks.json"} {
		write(t, dir, "quests/"+n, read(t, "../quest/testdata/quests", n))
	}
	real := read(t, repoData, "regions/test_greybox.region.json")
	region := strings.Replace(real, `"quest_areas": [`,
		`"quest_areas": [{"id": "test_den", "shape": "box", "pos": [-18, 2.3, 40], "size": [12, 6, 12], "yaw": 0}, `+
			`{"id": "test_glade", "shape": "cylinder", "pos": [-2, 1.3, 10], "radius": 3, "height": 4}, `, 1)
	if region == real {
		t.Fatal("the greybox has no quest_areas")
	}
	region = strings.Replace(region, `}, ]`, `}]`, 1) // when the greybox has none
	write(t, dir, "regions/test_greybox.region.json", region)
	return dir
}

func TestQuestsLoadAndEmitJournalTextOnly(t *testing.T) {
	c := mustLoad(t, questData(t))
	real, err := filepath.Glob(filepath.Join(repoData, "quests", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Quests.Get("test_den") == nil || len(c.Quests.All()) != 4+len(real) {
		t.Fatalf("quests %v", c.Quests.All())
	}
	out := t.TempDir()
	if err := c.EmitClient(out); err != nil {
		t.Fatal(err)
	}
	quests := read(t, out, "quests.json")
	for _, want := range []string{`"test_den"`, `"Kill the 3 small raptors in the test den."`, `"count": 3`, `"quest_points": 1`,
		`"skill": "lumberjacking"`, `"premium": true`} {
		if !strings.Contains(quests, want) {
			t.Errorf("quests.json should have %s:\n%s", want, quests)
		}
	}
	// What moves a stage on stays on the server (rule 2).
	for _, secret := range []string{"until", "small_raptor", "test_grug", "bone_pit", "test_glade", "ask_glade"} {
		if strings.Contains(quests, secret) {
			t.Errorf("quests.json gives away %s", secret)
		}
	}
}

func TestQuestsNeedKnownAreasAndUniqueOnes(t *testing.T) {
	dir := questData(t)
	write(t, dir, "quests/test_den.json", strings.Replace(read(t, dir, "quests/test_den.json"), `"area": "test_den"`, `"area": "test_cave"`, 1))
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), `unknown quest area "test_cave"`) {
		t.Errorf("got %v", err)
	}
	dir = questData(t)
	region := read(t, dir, "regions/test_greybox.region.json")
	other := strings.Replace(region, `"region_id": "test_greybox"`, `"region_id": "test_other"`, 1)
	write(t, dir, "regions/test_other.region.json", other)
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), `quest area "test_den" is also in test_greybox`) {
		t.Errorf("got %v", err)
	}
}

func TestQuestsAndDialogueMustNameEachOther(t *testing.T) {
	cases := map[string]struct{ file, from, to, want string }{
		"dialogue names an unknown quest": {"dialogue/test_grug.json", `"start_quest": "test_talks"`, `"start_quest": "test_talk"`,
			`dialogue/test_grug.json: node "hello" option help: unknown quest "test_talk"`},
		"a condition names one": {"dialogue/test_grug.json", `{ "quest": "test_errand", "stage": 1 }`, `{ "quest": "test_errands", "stage": 1 }`,
			`node "start": unknown quest "test_errands"`},
		"a quest names an unknown NPC": {"quests/test_talks.json", `"bring": {"npc": "test_grug"`, `"bring": {"npc": "test_grub"`,
			`quests/test_talks.json: stages[1]: unknown NPC "test_grub"`},
		"a talk stage names an option the NPC hasn't": {"quests/test_talks.json", `"option": "ask_feast"`, `"option": "ask_fest"`,
			`stages[0]: test_grug's dialogue (test_grug) has no option "ask_fest"`},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			dir := questData(t)
			src := read(t, dir, tc.file)
			bad := strings.Replace(src, tc.from, tc.to, 1)
			if bad == src {
				t.Fatalf("replacement %q didn't apply", tc.from)
			}
			write(t, dir, tc.file, bad)
			if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("got %v, want an error containing %q", err, tc.want)
			}
		})
	}
}

func copyData(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, sub := range []string{"nodes", "recipes", "creatures", "drops"} {
		if err := os.Mkdir(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, n := range []string{"appearance.json", "items.json", "progression.json", "skills.json", "chat_filter.json", "name_filter.json",
		"stations.json", "nodes/lumberjacking.json", "nodes/excavating.json", "nodes/digging.json", "nodes/angling.json", "nodes/herbology.json",
		"recipes/cooking.json", "recipes/herbology.json", "combat.json", "abilities.json", "creatures/small_raptor.json",
		"drops/small_raptor.json", "creatures/raptor_matriarch.json", "drops/raptor_matriarch.json",
		"creatures/protoceratops.json", "drops/protoceratops.json", "hunting.json"} {
		write(t, dir, n, read(t, repoData, n))
	}
	return dir
}

func mustLoad(t *testing.T, dir string) *Content {
	t.Helper()
	c, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func read(t *testing.T, dir, name string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func write(t *testing.T, dir, name, text string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestRejectsBadChatSettings(t *testing.T) {
	for _, c := range []struct{ from, to, want string }{
		{`"radius_m": 40.0`, `"radius_m": 0`, "chat.radius_m"},
		{`"radius_m": 40.0`, `"radius_m": 500`, "chat.radius_m"},
		{`"max_chars": 120`, `"max_chars": 0`, "chat.max_chars"},
		{`"max_chars": 120`, `"max_chars": 121`, "chat.max_chars"},
		{`"idle_logout_s": 900`, `"idle_logout_s": 10`, "session.idle_logout_s"},
		{`"idle_warning_s": 60`, `"idle_warning_s": 900`, "session.idle_warning_s"},
		{`"idle_warning_s": 60`, `"idle_warning_s": 0`, "session.idle_warning_s"},
	} {
		dir := copyData(t)
		write(t, dir, "progression.json", strings.Replace(read(t, dir, "progression.json"), c.from, c.to, 1))
		if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: expected an error mentioning %s, got %v", c.to, c.want, err)
		}
	}
}

func TestRejectsBadChatFilter(t *testing.T) {
	dir := copyData(t)
	write(t, dir, "chat_filter.json", `{"about": "", "substitutions": {"$": "s"}, "words": ["Rude"]}`)
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "chat_filter.json") {
		t.Fatalf("expected a chat_filter.json error, got %v", err)
	}
	dir = copyData(t)
	write(t, dir, "chat_filter.json", `{"words": [], "substitutions": {}, "extra": 1}`)
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "extra") {
		t.Fatalf("expected an unknown-field error, got %v", err)
	}
}

func TestChatFilterIsServerOnly(t *testing.T) {
	c := mustLoad(t, repoData)
	out := t.TempDir()
	if err := c.EmitClient(out); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(out, "chat_filter.json")); err == nil {
		t.Error("chat_filter.json was copied to the client")
	}
	text := []rune("oh sh1t")
	if n, _ := c.ChatFilter.Mask(text, nil); n != 1 {
		t.Errorf("the repo filter didn't mask %q", "oh sh1t")
	}
}

func TestAppearanceChecksLooks(t *testing.T) {
	c := mustLoad(t, repoData)
	a := c.Appearance
	if !a.Valid(a.Default) {
		t.Fatal("the default look isn't valid")
	}
	look := a.Default
	look.SkinTone = "tone_6"
	look.Beard = "none"
	if !a.Valid(look) {
		t.Errorf("%+v should be valid", look)
	}
	for _, bad := range []Look{
		{},
		{BodyType: "sturdy", SkinTone: "tone_3", HairStyle: "shaggy", HairColour: "brown", Beard: "purple"},
		{BodyType: "sturdy", SkinTone: "tone_3", HairStyle: "brown", HairColour: "shaggy", Beard: "none"}, // swapped parts
		{BodyType: "Sturdy", SkinTone: "tone_3", HairStyle: "shaggy", HairColour: "brown", Beard: "none"},
	} {
		if a.Valid(bad) {
			t.Errorf("%+v should be refused", bad)
		}
	}
}

func TestRejectsBadAppearance(t *testing.T) {
	dir := copyData(t)
	write(t, dir, "appearance.json", `{
		"about": "",
		"default": {"bodyType": "sturdy", "skinTone": "pale", "hairStyle": "shaggy", "hairColour": "brown", "beard": "none"},
		"body_types": [{"id": "sturdy", "name": "Sturdy", "width": 3, "height": 1}],
		"skin_tones": [{"id": "tone_1", "name": "", "colour": "#FFF"}],
		"hair_styles": [{"id": "shaggy", "name": "Shaggy"}, {"id": "shaggy", "name": "Again"}],
		"hair_colours": [{"id": "Brown", "name": "Brown", "colour": "#6b4226"}],
		"beards": []
	}`)
	_, err := Load(dir)
	if err == nil {
		t.Fatal("expected errors")
	}
	for _, want := range []string{"width must be", "skin_tones: \"tone_1\" has no name", "bad colour", "duplicate id \"shaggy\"",
		"bad id \"Brown\"", "beards must have 1..", "default"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error should mention %q, got: %v", want, err)
		}
	}
}

func TestItemsLoad(t *testing.T) {
	c := mustLoad(t, repoData)
	loin := c.Items.Get("pelt_loincloth")
	if loin == nil || loin.Equip == nil || c.Items.Get("shells") == nil || !c.Items.Get("shells").Stackable {
		t.Fatal("the starter items are missing")
	}
	start := c.Items.Start()
	if start.Count(loin) != 1 {
		t.Fatal("a new character should start wearing the pelt loincloth")
	}
	// The owner's answer of 2026-12-02: a tier 1 tool for each gathering skill (docs/design/items-and-bank.md).
	for _, id := range []string{"stone_axe", "stone_pick", "stone_shovel"} {
		if d := c.Items.Get(id); d == nil || start.Count(d) != 1 || d.Tool == nil || d.Tool.Tier != 1 {
			t.Errorf("a new character should start with a tier 1 %s", id)
		}
	}
}

func TestRejectsBadItems(t *testing.T) {
	dir := copyData(t)
	write(t, dir, "items.json", `{
		"about": "",
		"start": {"equipment": {}, "inventory": []},
		"items": [
			{"id": "hat", "name": "Hat", "examine": "A hat.", "stackable": false, "tradeable": true,
			 "options": ["equip", "examine"], "equip": {"slot": "head", "requirements": {"juggling": 3}}}
		]
	}`)
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), `unknown skill "juggling"`) {
		t.Fatalf("expected an unknown skill error, got %v", err)
	}
}

func TestNodesLoad(t *testing.T) {
	c := mustLoad(t, repoData)
	if len(c.Nodes.All()) < 6 {
		t.Fatalf("expected the gathering nodes, got %d", len(c.Nodes.All()))
	}
	for _, skill := range []string{"lumberjacking", "excavating", "digging"} {
		tiers := map[int]bool{}
		for _, d := range c.Items.All() {
			if d.Tool != nil && d.Tool.Skill == skill {
				tiers[d.Tool.Tier] = true
			}
		}
		if !tiers[1] || len(tiers) < 2 {
			t.Errorf("%s needs a tier 1 tool and a better one, got tiers %v", skill, tiers)
		}
	}
}

func TestRejectsBadNodes(t *testing.T) {
	cases := map[string][2]string{
		"unknown item":       {`"item": "logs"`, `"item": "twigs"`},
		"a combat skill":     {`"skill": "lumberjacking"`, `"skill": "strength"`},
		"level 0":            {`"level": 1,`, `"level": 0,`},
		"too quick":          {`"attempt_ms": 2400`, `"attempt_ms": 100`},
		"chance over max":    {`"base_pct": 45`, `"base_pct": 99`},
		"three decimals":     {`"per_level_pct": 2,`, `"per_level_pct": 2.125,`},
		"yield backwards":    {`"min": 3, "max": 6`, `"min": 6, "max": 3`},
		"no respawn":         {`"respawn_ms": 12000`, `"respawn_ms": 0`},
		"unknown shape":      {`"shape": "tree"`, `"shape": "bush"`},
		"bad colour":         {`"colour": "#3f7d33"`, `"colour": "green"`},
		"tier nobody has":    {`"level": 10,`, `"level": 10, "min_tool_tier": 9,`},
		"unknown field":      {`"xp": 25`, `"xp": 25, "xpp": 1`},
		"two logs at a time": {`"qty": 1`, `"qty": 2`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			dir := copyData(t)
			text := read(t, dir, "nodes/lumberjacking.json")
			if !strings.Contains(text, c[0]) {
				t.Fatalf("the test's anchor %q isn't in the file", c[0])
			}
			write(t, dir, "nodes/lumberjacking.json", strings.Replace(text, c[0], c[1], 1))
			if _, err := Load(dir); err == nil {
				t.Fatal("accepted")
			}
		})
	}
}

// Herb patches are picked by hand: their file names no tool, and none may ask for a tool tier.
func TestHerbPatchesNeedNoTool(t *testing.T) {
	c := mustLoad(t, repoData)
	for _, id := range []string{"horsetail_patch", "ginkgo_sapling", "magnolia_bush"} {
		if n := c.Nodes.Get(id); n == nil || !n.NoTool || n.SkillID != "herbology" {
			t.Errorf("%s should be a Herbology node picked by hand: %+v", id, n)
		}
	}
	if n := c.Nodes.Get("fern_tree"); n == nil || n.NoTool {
		t.Error("trees still need an axe")
	}
	dir := copyData(t)
	text := read(t, dir, "nodes/herbology.json")
	write(t, dir, "nodes/herbology.json", strings.Replace(text, `"level": 1,`, `"level": 1, "min_tool_tier": 1,`, 1))
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "gathered by hand") {
		t.Fatalf("a hand-picked node needing a tool tier: %v", err)
	}
}

func TestPotionsLoad(t *testing.T) {
	c := mustLoad(t, repoData)
	for id, skills := range map[string]string{"strength_tonic": "strength", "defence_tonic": "defence", "battle_tonic": "strength,defence"} {
		d := c.Items.Get(id)
		if d == nil || d.Potion == nil || !d.Has("drink") || d.Stackable {
			t.Fatalf("%s should be a one-dose potion", id)
		}
		var got []string
		for _, b := range d.Potion.Boosts {
			got = append(got, b.Skill)
		}
		if strings.Join(got, ",") != skills || d.Potion.DurationMs != 300_000 {
			t.Errorf("%s boosts %v for %d ms", id, got, d.Potion.DurationMs)
		}
	}
}

func TestRejectsBadPotions(t *testing.T) {
	cases := map[string][2]string{
		"unknown skill":   {`"skill": "strength", "levels": 2`, `"skill": "juggling", "levels": 2`},
		"boosts nothing":  {`"levels": 2, "pct": 10 }] }`, `"levels": 0, "pct": 0 }] }`},
		"too big":         {`"levels": 2, "pct": 10 }] }`, `"levels": 2, "pct": 90 }] }`},
		"no time":         {`"duration_ms": 300000, "boosts": [{ "skill": "strength"`, `"duration_ms": 0, "boosts": [{ "skill": "strength"`},
		"no drink option": {`"options": ["drink", "drop", "examine"],`, `"options": ["drop", "examine"],`},
		"stackable": {`"examine": "Gritty and bitter. It makes your arms feel thicker.",
      "stackable": false,`, `"examine": "Gritty and bitter. It makes your arms feel thicker.",
      "stackable": true,`},
		"a skill twice": {`{ "skill": "defence", "levels": 3`, `{ "skill": "strength", "levels": 3`},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			dir := copyData(t)
			text := read(t, dir, "items.json")
			if !strings.Contains(text, c[0]) {
				t.Fatalf("the test's anchor %q isn't in the file", c[0])
			}
			write(t, dir, "items.json", strings.Replace(text, c[0], c[1], 1))
			if _, err := Load(dir); err == nil {
				t.Fatal("accepted")
			}
		})
	}
}

func TestRejectsBadRecipes(t *testing.T) {
	cases := map[string]struct{ from, to, want string }{
		"unknown station":    {`"station": "camp_fire"`, `"station": "oven"`, `unknown station "oven"`},
		"unknown input":      {`"item": "raw_lungfish"`, `"item": "raw_shark"`, `unknown item "raw_shark"`},
		"level too high":     {`"level": 20`, `"level": 101`, "level must be 1..100"},
		"too fast":           {`"action_ms": 2400`, `"action_ms": 100`, "action_ms must be"},
		"min above base":     {`"min_pct": 0`, `"min_pct": 60`, "fail chance must have"},
		"not a process":      {`"skill": "cooking"`, `"skill": "angling"`, `isn't a processing skill`},
		"duplicate id":       {`"id": "coelacanth"`, `"id": "lungfish"`, "duplicate recipe id"},
		"three-decimal fail": {`"per_level_pct": 2.5`, `"per_level_pct": 2.505`, "at most two decimals"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			dir := copyData(t)
			old := read(t, dir, "recipes/cooking.json")
			changed := strings.Replace(old, tc.from, tc.to, 1)
			if changed == old {
				t.Fatalf("no %s in recipes/cooking.json", tc.from)
			}
			write(t, dir, "recipes/cooking.json", changed)
			if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("want an error with %q, got %v", tc.want, err)
			}
		})
	}
	dir := copyData(t)
	write(t, dir, "stations.json", strings.Replace(read(t, dir, "stations.json"), `"action": "Cook"`, `"action": ""`, 1))
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), "stations.json") {
		t.Fatalf("a station without an action: %v", err)
	}
}

func TestRejectsDuplicateNodesAcrossFiles(t *testing.T) {
	dir := copyData(t)
	write(t, dir, "nodes/more.json", read(t, dir, "nodes/lumberjacking.json"))
	_, err := Load(dir)
	if err == nil || !strings.Contains(err.Error(), "duplicate node id") || !strings.Contains(err.Error(), "named after its skill") {
		t.Fatalf("expected duplicate node and file name errors, got %v", err)
	}
}

func TestRegionNodesMustExist(t *testing.T) {
	dir := copyData(t)
	if err := os.Mkdir(filepath.Join(dir, "regions"), 0o755); err != nil {
		t.Fatal(err)
	}
	fixture := read(t, "../navmesh/testdata", "corridor.region.json")
	withNode := strings.Replace(fixture, `"resource_nodes": []`, `"resource_nodes": [{"node_id": "%s", "pos": [1.0, 0.0, 1.0]}]`, 1)
	if withNode == fixture {
		t.Fatal("the fixture has no empty resource_nodes")
	}
	write(t, dir, "regions/corridor.region.json", strings.Replace(withNode, "%s", "fern_tree", 1))
	if c := mustLoad(t, dir); len(c.Regions[0].ResourceNodes) != 1 {
		t.Fatal("the node marker wasn't loaded")
	}
	write(t, dir, "regions/corridor.region.json", strings.Replace(withNode, "%s", "money_tree", 1))
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), `unknown node "money_tree"`) {
		t.Fatalf("expected an unknown node error, got %v", err)
	}
}

func TestRejectsBadCombatData(t *testing.T) {
	cases := map[string]struct{ file, from, to, want string }{
		"start level":     {"combat.json", `"start_level": 10`, `"start_level": 0`, "hitpoints.start_level"},
		"hp per level":    {"combat.json", `"hp_per_level": 10`, `"hp_per_level": 1000`, "hitpoints.hp_per_level"},
		"melee range":     {"combat.json", `"melee_range_m": 1.5`, `"melee_range_m": 50`, "melee_range_m"},
		"unarmed style":   {"combat.json", `"style": "crush"`, `"style": "kick"`, "unarmed.style"},
		"hitpoints share": {"combat.json", `"hitpoints_share": [1, 3]`, `"hitpoints_share": [4, 3]`, "hitpoints_share"},
		"unknown field":   {"combat.json", `"melee_range_m"`, `"melee_reach_m"`, "unknown field"},
		"creature id":     {"creatures/small_raptor.json", `"id": "small_raptor"`, `"id": "big_raptor"`, "doesn't match the file name"},
		"creature hp":     {"creatures/small_raptor.json", `"hitpoints": 30`, `"hitpoints": 0`, "hitpoints must be"},
		"creature style":  {"creatures/small_raptor.json", `"style": "slash"`, `"style": "bite"`, "unknown attack.style"},
		"creature leash":  {"creatures/small_raptor.json", `"leash_m": 14`, `"leash_m": 3`, "leash_m"},
		"creature drops":  {"creatures/small_raptor.json", `"drops": "small_raptor"`, `"drops": "big_raptor"`, `unknown drop table "big_raptor"`},
		"drop item":       {"drops/small_raptor.json", `"item": "bones"`, `"item": "dino_egg"`, `always[0]: unknown item "dino_egg"`},
		"drop table item": {"drops/small_raptor.json", `"item": "flint"`, `"item": "dino_egg"`, `table[2]: unknown item "dino_egg"`},
		"drop weights":    {"drops/small_raptor.json", `"out_of": 100`, `"out_of": 101`, "weights add up to 100, not out_of (101)"},
		"drop weight":     {"drops/small_raptor.json", `"weight": 14`, `"weight": 0`, "weight must be at least 1"},
		"drop qty range":  {"drops/small_raptor.json", `"qty": [3, 12]`, `"qty": [12, 3]`, "quantity must be"},
		"drop qty shape":  {"drops/small_raptor.json", `"qty": [3, 12]`, `"qty": [3, 4, 5]`, "a quantity range is [min, max]"},
		"drop too many":   {"drops/small_raptor.json", `"qty": [1, 2]`, `"qty": [1, 31]`, "quantity must be 1..30"},
		"drop nothing":    {"drops/small_raptor.json", `{ "nothing": true, "weight": 20 }`, `{ "nothing": true, "qty": 1, "weight": 20 }`, "nothing is a table entry with only a weight"},
		"drop rolls":      {"drops/small_raptor.json", `"rolls": 1`, `"rolls": 0`, "rolls must be"},
		"drop id":         {"drops/small_raptor.json", `"id": "small_raptor"`, `"id": "big_raptor"`, "doesn't match the file name"},
		"drop unused":     {"creatures/small_raptor.json", `"drops": "small_raptor",`, ``, "drops/small_raptor.json: no creature drops it"},
		"creature shape":  {"creatures/small_raptor.json", `"shape": "small_raptor"`, `"shape": "blob"`, "model.shape"},
		// Hunting (data/hunting.json, and a creature's hunting_level).
		"hunting level negative": {"creatures/small_raptor.json", `"xp_pct": 100`, `"xp_pct": 100, "hunting_level": -1`, "hunting_level must be 0 or more"},
		"hunting level past cap": {"creatures/small_raptor.json", `"xp_pct": 100`, `"xp_pct": 100, "hunting_level": 101`, "hunting_level must be at most 100"},
		"hunting task below gate": {"creatures/small_raptor.json", `"xp_pct": 100`, `"xp_pct": 100, "hunting_level": 5`,
			"hunting_level 1 is below the 5 it needs to be damaged"},
		"hunting creature":  {"hunting.json", `"creature": "protoceratops"`, `"creature": "t_rex"`, `unknown creature "t_rex"`},
		"hunting kills":     {"hunting.json", `"min_kills": 3, "max_kills": 5`, `"min_kills": 5, "max_kills": 3`, "min_kills <= max_kills"},
		"hunting skip cost": {"hunting.json", `"skip_cost": 30`, `"skip_cost": -30`, "points.skip_cost"},
		"hunting skill": {"skills.json", `,
    { "id": "hunting", "name": "Hunting", "group": "other" }`, ``, `need a "hunting" skill`},
		"weapon off hand": {"items.json", `"slot": "main_hand",
        "weapon"`, `"slot": "off_hand",
        "weapon"`, "only a main_hand item can be a weapon"},
		"weapon speed":   {"items.json", `"attack_speed_ms": 2400`, `"attack_speed_ms": 10`, "attack_speed_ms"},
		"bonus too big":  {"items.json", `"accuracy": { "melee": 8 }`, `"accuracy": { "melee": 9999 }`, "a bonus must be"},
		"top-up version": {"items.json", `{ "version": 1,`, `{ "version": 2,`, "versions count up from 1"},
		"top-up unknown": {"items.json", `[{ "item": "bone_club", "qty": 1 }]`, `[{ "item": "nothing", "qty": 1 }]`, "unknown item"},
		// Bosses (the boss block of a creature file).
		"boss aggro past leash": {"creatures/raptor_matriarch.json", `"aggressive_m": 8`, `"aggressive_m": 18`, "aggressive_m"},
		"boss short warning":    {"creatures/raptor_matriarch.json", `"warn_ms": 1000`, `"warn_ms": 500`, `boss attack "pounce" shows for 500 ms, under ground_shapes.min_warn_ms`},
		"boss shape kind":       {"creatures/raptor_matriarch.json", `"kind": "circle"`, `"kind": "square"`, `unknown shape.kind "square"`},
		"boss ring sizes":       {"creatures/raptor_matriarch.json", `"inner_m": 1.0`, `"inner_m": 9.0`, "the shape's sizes don't fit its kind"},
		"boss at":               {"creatures/raptor_matriarch.json", `"at": "self"`, `"at": "behind"`, "at must be target or self"},
		"boss self leap":        {"creatures/raptor_matriarch.json", `"at": "target",`, `"at": "self",`, "only an attack at the target can leap"},
		"boss damage":           {"creatures/raptor_matriarch.json", `"damage": 30`, `"damage": 0`, "damage must be"},
		"boss every":            {"creatures/raptor_matriarch.json", `"every_ms": 15000`, `"every_ms": 1000`, "every_ms must be longer than warn_ms"},
		"boss repeat gap":       {"creatures/raptor_matriarch.json", `"gap_ms": 1200`, `"gap_ms": 20000`, "repeat.gap_ms"},
		"boss duplicate attack": {"creatures/raptor_matriarch.json", `"id": "tail_sweep"`, `"id": "pounce"`, `bad or duplicate id "pounce"`},
		"boss call creature":    {"creatures/raptor_matriarch.json", `"creature": "small_raptor"`, `"creature": "t_rex"`, `boss.call.creature: unknown creature "t_rex"`},
		"boss calls a boss":     {"creatures/raptor_matriarch.json", `"creature": "small_raptor"`, `"creature": "raptor_matriarch"`, "is a boss itself"},
		"boss call count":       {"creatures/raptor_matriarch.json", `"count": 2`, `"count": 0`, "boss.call.count"},
		"boss unknown field":    {"creatures/raptor_matriarch.json", `"leap": true,`, `"leap": true, "stun": true,`, "unknown field"},
		// Abilities (data/abilities.json) and the items that name them.
		"ability cooldown": {"abilities.json", `"cooldown_ms": 8000`, `"cooldown_ms": 10`, `"dash": cooldown_ms must be`},
		"ability key":      {"abilities.json", `"key": 3,`, `"key": 1,`, `a brace goes on key 3, not 1`},
		"ability two kinds": {"abilities.json", `"brace": {`, `"dash": { "distance_m": 1, "duration_ms": 100, "invulnerable_ms": 0 }, "brace": {`,
			`"brace" needs exactly one of`},
		"ability unknown field": {"abilities.json", `"id": "dash",`, `"id": "dash", "key_x": 0,`, "unknown field"},
		"leap range":            {"abilities.json", `"range_m": 6.0`, `"range_m": 1.0`, "leap.range_m must be over the melee range"},
		"leap land":             {"abilities.json", `"land_m": 1.0`, `"land_m": 2.0`, "leap.land_m"},
		"key 2 class":           {"abilities.json", `"class": "melee",`, `"class": "magic",`, `unknown class "magic"`},
		"key 2 no class":        {"abilities.json", `"class": "melee",`, ``, "key-2 abilities, and only they, name the weapon class"},
		"brace pct":             {"abilities.json", `"damage_taken_pct": 50`, `"damage_taken_pct": 100`, "brace.damage_taken_pct"},
		"bleed hits":            {"abilities.json", `"hits": 3`, `"hits": 0`, "bleed.hits"},
		"min warn":              {"abilities.json", `"min_warn_ms": 600`, `"min_warn_ms": 100`, "ground_shapes.min_warn_ms"},
		"unknown special":       {"items.json", `"special": "bleed"`, `"special": "backstab"`, `weapon.special "backstab" isn't a key-4 ability`},
		"special not key 4":     {"items.json", `"special": "bleed"`, `"special": "dash"`, `weapon.special "dash" isn't a key-4 ability`},
		"modifier ability": {"items.json", `"bonuses": { "defence": { "melee": 2, "ranged": 2 } }`,
			`"bonuses": { "defence": { "melee": 2, "ranged": 2 } }, "modifiers": [{ "ability": "zoom", "stat": "cooldown_pct", "value": -10 }]`,
			`modifies unknown ability "zoom"`},
		"modifier stat": {"items.json", `"bonuses": { "defence": { "melee": 2, "ranged": 2 } }`,
			`"bonuses": { "defence": { "melee": 2, "ranged": 2 } }, "modifiers": [{ "ability": "brace", "stat": "distance_pct", "value": 50 }]`,
			`distance_pct doesn't apply to "brace"`},
		"modifier unknown stat": {"items.json", `"bonuses": { "defence": { "melee": 2, "ranged": 2 } }`,
			`"bonuses": { "defence": { "melee": 2, "ranged": 2 } }, "modifiers": [{ "ability": "dash", "stat": "speed_pct", "value": 50 }]`,
			`unknown modifier stat "speed_pct"`},
		"modifier value": {"items.json", `"bonuses": { "defence": { "melee": 2, "ranged": 2 } }`,
			`"bonuses": { "defence": { "melee": 2, "ranged": 2 } }, "modifiers": [{ "ability": "dash", "stat": "distance_pct", "value": 1000 }]`,
			"a modifier's value must be"},
		"modifier twice": {"items.json", `"bonuses": { "defence": { "melee": 2, "ranged": 2 } }`,
			`"bonuses": { "defence": { "melee": 2, "ranged": 2 } }, "modifiers": [{ "ability": "dash", "stat": "distance_pct", "value": 50 }, { "ability": "dash", "stat": "distance_pct", "value": 50 }]`,
			"modifies dash distance_pct twice"},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			dir := copyData(t)
			text := read(t, dir, tc.file)
			if !strings.Contains(text, tc.from) {
				t.Fatalf("%s has no %q", tc.file, tc.from)
			}
			write(t, dir, tc.file, strings.Replace(text, tc.from, tc.to, 1))
			_, err := Load(dir)
			if err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error should mention %q, got: %v", tc.want, err)
			}
		})
	}
}

func TestRegionCreaturesMustExist(t *testing.T) {
	dir := copyData(t)
	if err := os.Mkdir(filepath.Join(dir, "regions"), 0o755); err != nil {
		t.Fatal(err)
	}
	region := read(t, repoData, "regions/test_greybox.region.json")
	if !strings.Contains(region, `"creature_id":"small_raptor"`) {
		t.Fatal("the greybox has no raptors")
	}
	write(t, dir, "regions/test_greybox.region.json", strings.ReplaceAll(region, `"creature_id":"small_raptor"`, `"creature_id":"t_rex"`))
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), `unknown creature "t_rex"`) {
		t.Errorf("expected an unknown creature error, got %v", err)
	}
}

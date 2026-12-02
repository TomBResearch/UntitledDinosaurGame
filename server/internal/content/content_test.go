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
	write(t, dir, "regions/broken.region.json", strings.Replace(fixture, `"format": 1`, `"format": 9`, 1))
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
	if strings.Join(names, ",") != "appearance.json,content_hash.txt,items.json,nodes,progression.json,recipes,skills.json,stations.json" {
		t.Errorf("unexpected client files: %v", names)
	}
	nodes, _ := filepath.Glob(filepath.Join(out, "nodes", "*.json"))
	if len(nodes) != 4 {
		t.Errorf("expected the four nodes files, got %v", nodes)
	}
	if recipes, _ := filepath.Glob(filepath.Join(out, "recipes", "*.json")); len(recipes) != 1 {
		t.Errorf("expected the cooking recipes, got %v", recipes)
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

func copyData(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, sub := range []string{"nodes", "recipes"} {
		if err := os.Mkdir(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, n := range []string{"appearance.json", "items.json", "progression.json", "skills.json", "chat_filter.json", "name_filter.json",
		"stations.json", "nodes/lumberjacking.json", "nodes/excavating.json", "nodes/digging.json", "nodes/angling.json",
		"recipes/cooking.json"} {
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
	for _, id := range []string{"flint_axe", "antler_pick", "bone_shovel"} {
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
		"not gathering":      {`"skill": "lumberjacking"`, `"skill": "cooking"`},
		"level 0":            {`"level": 1,`, `"level": 0,`},
		"too quick":          {`"attempt_ms": 2400`, `"attempt_ms": 100`},
		"chance over max":    {`"base_pct": 45`, `"base_pct": 99`},
		"three decimals":     {`"per_level_pct": 2,`, `"per_level_pct": 2.125,`},
		"yield backwards":    {`"min": 3, "max": 6`, `"min": 6, "max": 3`},
		"no respawn":         {`"respawn_ms": 12000`, `"respawn_ms": 0`},
		"unknown shape":      {`"shape": "tree"`, `"shape": "bush"`},
		"bad colour":         {`"colour": "#3f7d33"`, `"colour": "green"`},
		"tier nobody has":    {`"level": 15,`, `"level": 15, "min_tool_tier": 9,`},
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

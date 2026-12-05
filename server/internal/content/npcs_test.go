package content

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// NPCs and dialogue (data/npcs/, data/dialogue/): loaded and checked with the rest of data/, only
// the NPCs' names and looks reach the client, and a region can only place NPCs that exist. The
// dialogue rules themselves are tested in internal/dialogue.

// withNPC is copyData plus a test NPC and its dialogue (testdata/).
func withNPC(t *testing.T) string {
	t.Helper()
	dir := copyData(t)
	for _, sub := range []string{"npcs", "dialogue"} {
		if err := os.Mkdir(filepath.Join(dir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
		write(t, dir, sub+"/test_elder.json", read(t, "testdata", sub+"/test_elder.json"))
	}
	return dir
}

func TestNPCsLoad(t *testing.T) {
	c := mustLoad(t, withNPC(t))
	n := c.Dialogue.NPC("test_elder")
	if n == nil || n.Name != "Test Elder" || n.Dialogue == nil || n.Dialogue.Start == nil {
		t.Fatalf("test_elder: %+v", n)
	}
	// No NPCs or dialogue at all is fine too.
	if c := mustLoad(t, copyData(t)); len(c.Dialogue.NPCs()) != 0 {
		t.Error("NPCs from nowhere")
	}
}

func TestNPCsAreCheckedWithTheRestOfData(t *testing.T) {
	cases := map[string]struct{ file, from, to, want string }{
		"unknown dialogue":  {"npcs/test_elder.json", `"dialogue": "test_elder"`, `"dialogue": "nobody"`, `unknown dialogue "nobody"`},
		"bad look":          {"npcs/test_elder.json", `"hairColour": "grey"`, `"hairColour": "green"`, "model.look isn't made of choices"},
		"unknown look part": {"npcs/test_elder.json", `"beard": "long"`, `"beard": "long", "hat": "big"`, `unknown part "hat"`},
		"unknown worn item": {"npcs/test_elder.json", `"pelt_loincloth"`, `"golden_crown"`, `unknown item "golden_crown"`},
		"unknown shape":     {"npcs/test_elder.json", `"shape": "caveman"`, `"shape": "robot"`, "model.shape"},
		"misnamed file":     {"npcs/test_elder.json", `"id": "test_elder"`, `"id": "other_test_elder"`, "doesn't match the file name"},
		"unknown item":      {"dialogue/test_elder.json", `"give": "lungfish"`, `"give": "gold"`, `unknown item "gold"`},
		"unknown skill":     {"dialogue/test_elder.json", `"skill": "lumberjacking"`, `"skill": "juggling"`, `unknown skill "juggling"`},
		"unknown field":     {"dialogue/test_elder.json", `"next": "about"`, `"nxt": "about"`, `unknown field "nxt"`},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			dir := withNPC(t)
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

func TestTheClientGetsNPCsButNotTheirDialogue(t *testing.T) {
	c := mustLoad(t, withNPC(t))
	out := t.TempDir()
	if err := c.EmitClient(out); err != nil {
		t.Fatal(err)
	}
	npcs := read(t, out, "npcs.json")
	for _, want := range []string{`"test_elder"`, `"Test Elder"`, `"shape": "caveman"`, `"hairColour": "grey"`, `"pelt_loincloth"`} {
		if !strings.Contains(npcs, want) {
			t.Errorf("npcs.json should have %s:\n%s", want, npcs)
		}
	}
	if strings.Contains(npcs, `"dialogue"`) || strings.Contains(npcs, "Hello, {player}") {
		t.Errorf("npcs.json gives away the dialogue:\n%s", npcs)
	}
	if _, err := os.Stat(filepath.Join(out, "dialogue")); !os.IsNotExist(err) {
		t.Error("dialogue was copied to the client")
	}
}

func TestRegionNPCsMustExist(t *testing.T) {
	dir := withNPC(t)
	if err := os.Mkdir(filepath.Join(dir, "regions"), 0o755); err != nil {
		t.Fatal(err)
	}
	fixture := read(t, "../navmesh/testdata", "corridor.region.json")
	withNPC := strings.Replace(fixture, `"resource_nodes": []`, `"resource_nodes": [], "npcs": [{"npc_id": "%s", "pos": [1.0, 0.0, 1.0], "yaw": 0.0}]`, 1)
	if withNPC == fixture {
		t.Fatal("the fixture has no empty resource_nodes")
	}
	write(t, dir, "regions/corridor.region.json", strings.Replace(withNPC, "%s", "test_elder", 1))
	if c := mustLoad(t, dir); len(c.Regions[0].NPCs) != 1 {
		t.Fatal("the NPC marker wasn't loaded")
	}
	write(t, dir, "regions/corridor.region.json", strings.Replace(withNPC, "%s", "nobody", 1))
	if _, err := Load(dir); err == nil || !strings.Contains(err.Error(), `npcs[0] is unknown NPC "nobody"`) {
		t.Fatalf("expected an unknown NPC error, got %v", err)
	}
}

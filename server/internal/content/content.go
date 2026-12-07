// Package content loads, validates and hashes the game content in data/ (ADR 0011).
package content

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/ability"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/chat"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/combat"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/dialogue"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/drops"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/gather"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/hunting"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/names"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/navmesh"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/progression"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/quest"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/recipe"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/skills"
)

// Progression is data/progression.json.
type Progression struct {
	MaxLevel int               `json:"max_level"`
	MaxXP    int64             `json:"max_xp"`
	XPCurve  progression.Curve `json:"xp_curve"`
	Movement struct {
		// WalkSpeed is how fast a player walks along a path, in metres per second.
		WalkSpeed float64 `json:"walk_speed_m_s"`
	} `json:"movement"`
	Chat struct {
		// RadiusM: a chat line reaches every player within this distance of the speaker, in metres (3D).
		RadiusM float64 `json:"radius_m"`
		// MaxChars is the longest chat line, in Unicode code points.
		MaxChars int `json:"max_chars"`
	} `json:"chat"`
	Session struct {
		// IdleLogoutS: a player who sends no input (a click, a key that does something, chat) for this
		// many seconds is logged out, saved where they stand (open question S4).
		IdleLogoutS int `json:"idle_logout_s"`
		// IdleWarningS: how long before the idle logout the player is warned.
		IdleWarningS int `json:"idle_warning_s"`
	} `json:"session"`
	Server struct {
		TickHz int `json:"tick_hz"`
	} `json:"server"`
	Interact struct {
		// ReachM: how close (metres, 3D) a player must be to use a bank or pick up a ground item.
		ReachM float64 `json:"reach_m"`
	} `json:"interact"`
	GroundItems struct {
		// VisibleS: how long an item on the ground lasts, seen only by its owner, before it disappears.
		VisibleS int `json:"visible_s"`
	} `json:"ground_items"`
	Gathering struct {
		// StandM: clicking a node walks you to this far from it, on your side. You gather from it once
		// within interact.reach_m, like using anything else.
		StandM float64 `json:"stand_m"`
	} `json:"gathering"`
	Eating struct {
		// DelayMs: after eating you can't eat again, or attack, for this long (docs/design/combat.md).
		DelayMs int `json:"delay_ms"`
	} `json:"eating"`
	Reports struct {
		// PerHour: the most reports a player may send in an hour, like the account platform's own
		// limit (docs/architecture/security.md, "Reports").
		PerHour int `json:"per_hour"`
		// ChatLines: how many of the last chat lines a player was sent go with their report (the
		// platform takes at most MaxReportChatLines).
		ChatLines int `json:"chat_lines"`
		// DetailsMaxChars: the longest a report's details may be, in Unicode code points.
		DetailsMaxChars int `json:"details_max_chars"`
	} `json:"reports"`
}

// Skill is one entry in data/skills.json.
type Skill struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	Group string `json:"group"`
}

// ChatFilterFile is data/chat_filter.json: the words masked in chat. Server only.
type ChatFilterFile struct {
	About         string            `json:"about"`
	Substitutions map[string]string `json:"substitutions"`
	Words         []string          `json:"words"`
}

// MaxChatChars is the most max_chars can be: chat text is string<480> on the wire, 4 bytes a character.
const MaxChatChars = 120

// MaxReportChatLines is the most chat lines the account platform takes with a report, and
// MaxReportDetailsChars the longest report details report_player can carry (string<800>, 4 bytes a
// character).
const (
	MaxReportChatLines    = 50
	MaxReportDetailsChars = 200
)

// Content is everything loaded from data/.
type Content struct {
	Progression Progression
	Skills      []Skill
	XP          *progression.Table
	// SkillSet is the skills in file order with the XP table: what each player's XP is kept in.
	SkillSet *skills.Catalog
	// ChatFilter is built from data/chat_filter.json.
	ChatFilter *chat.Filter
	// NameFilter is built from data/name_filter.json (and the chat word list): character names.
	NameFilter *names.Filter
	// Appearance is data/appearance.json: the character creation choices.
	Appearance *Appearance
	// Items is data/items.json: every item, and a new character's starting kit.
	Items *item.Catalog
	// Nodes is data/nodes/*.json: the trees, rocks and dig sites, and what gathering from them gives.
	Nodes *gather.Catalog
	// Recipes is data/stations.json and data/recipes/*.json: the stations (camp fires) and what's
	// made at them.
	Recipes *recipe.Catalog
	// Combat is data/combat.json: the combat rules. Server only (ADR 0008).
	Combat *combat.Rules
	// Creatures is data/creatures/*.json. The client gets only their names, examine text, levels
	// and looks (creatures.json, made by EmitClient).
	Creatures *combat.CreatureCatalog
	// Abilities is data/abilities.json: the ability keys 1-4. The client gets the file for the ability
	// bar's names and descriptions.
	Abilities *ability.Catalog
	// Hunting is data/hunting.json: the creatures Hunting tasks name, and the Hunt points rules.
	// Server only; the wiki shows the table (EmitWiki).
	Hunting *hunting.Catalog
	// Drops is data/drops/*.json: the creature drop tables. Server only; the wiki shows them, rare
	// chances as "rare" (EmitWiki).
	Drops *drops.Catalog
	// Dialogue is data/npcs/*.json and data/dialogue/*.json: the NPC types and their conversations.
	// The client gets only the NPCs' names, examine text and looks (npcs.json, made by EmitClient);
	// the dialogue stays on the server, which runs every conversation.
	Dialogue *dialogue.Catalog

	// Quests is data/quests/*.json. The client gets only what the journal shows (quests.json, made by
	// EmitClient): names, journal text, requirements and rewards, but not what moves a stage on.
	Quests *quest.Catalog
	// Regions are data/regions/*.region.json, sorted by id, exported from the Godot scenes (ADR 0004).
	// They're server-only and not part of Hash: the client has the scenes themselves.
	Regions []*navmesh.Region
	// Hash is a SHA-256 of the normalised data files. Clients send it in `hello`; a mismatch means "please refresh".
	Hash string
	// files holds each source file's normalised JSON, by path relative to data/.
	files map[string][]byte
}

// The files that are copied to the client as they are. Everything server-only is left out (ADR 0011),
// including chat_filter.json and name_filter.json: the client never filters, the server does.
// Every nodes/*.json and recipes/*.json is copied too.
var clientFiles = []string{"abilities.json", "appearance.json", "items.json", "progression.json", "skills.json", "stations.json"}

// clientDirs are the folders of data/ copied to the client whole.
var clientDirs = []string{"nodes", "recipes"}

var idPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,47}$`)
var skillGroups = map[string]bool{"combat": true, "gathering": true, "processing": true, "other": true}

// Load reads and validates data/. Every problem found is returned together, not just the first.
func Load(dir string) (*Content, error) {
	c := &Content{files: map[string][]byte{}}
	var problems []error
	if err := c.readJSON(dir, "progression.json", &c.Progression); err != nil {
		problems = append(problems, err)
	}
	var skillsFile struct {
		Skills []Skill `json:"skills"`
	}
	if err := c.readJSON(dir, "skills.json", &skillsFile); err != nil {
		problems = append(problems, err)
	}
	c.Skills = skillsFile.Skills
	var filter ChatFilterFile
	if err := c.readJSON(dir, "chat_filter.json", &filter); err != nil {
		problems = append(problems, err)
	}
	var nameFilter names.FilterFile
	if err := c.readJSON(dir, "name_filter.json", &nameFilter); err != nil {
		problems = append(problems, err)
	}
	var appearance AppearanceFile
	if err := c.readJSON(dir, "appearance.json", &appearance); err != nil {
		problems = append(problems, err)
	}
	var items item.File
	if err := c.readJSON(dir, "items.json", &items); err != nil {
		problems = append(problems, err)
	}
	nodeFiles, err := readDir[gather.File](c, dir, "nodes")
	if err != nil {
		problems = append(problems, err)
	}
	var stations recipe.StationsFile
	if err := c.readJSON(dir, "stations.json", &stations); err != nil {
		problems = append(problems, err)
	}
	recipeFiles, err := readDir[recipe.File](c, dir, "recipes")
	if err != nil {
		problems = append(problems, err)
	}
	var combatFile combat.File
	if err := c.readJSON(dir, "combat.json", &combatFile); err != nil {
		problems = append(problems, err)
	}
	var abilitiesFile ability.File
	if err := c.readJSON(dir, "abilities.json", &abilitiesFile); err != nil {
		problems = append(problems, err)
	}
	creatureFiles, err := readDir[combat.CreatureFile](c, dir, "creatures")
	if err != nil {
		problems = append(problems, err)
	}
	dropFiles, err := readDir[drops.File](c, dir, "drops")
	if err != nil {
		problems = append(problems, err)
	}
	var huntingFile hunting.File
	if err := c.readJSON(dir, "hunting.json", &huntingFile); err != nil {
		problems = append(problems, err)
	}
	npcFiles, err := readDir[dialogue.NPCFile](c, dir, "npcs")
	if err != nil {
		problems = append(problems, err)
	}
	dialogueFiles, err := readDir[dialogue.File](c, dir, "dialogue")
	if err != nil {
		problems = append(problems, err)
	}
	questFiles, err := readDir[quest.File](c, dir, "quests")
	if err != nil {
		problems = append(problems, err)
	}
	if len(problems) > 0 {
		return nil, errors.Join(problems...)
	}

	p := c.Progression
	if p.Server.TickHz < 1 || p.Server.TickHz > 60 {
		problems = append(problems, fmt.Errorf("progression.json: server.tick_hz must be 1..60, got %d", p.Server.TickHz))
	}
	if w := p.Movement.WalkSpeed; !(w >= 0.5 && w <= 20) {
		problems = append(problems, fmt.Errorf("progression.json: movement.walk_speed_m_s must be 0.5..20, got %v", w))
	}
	if r := p.Chat.RadiusM; !(r >= 1 && r <= 60) {
		problems = append(problems, fmt.Errorf("progression.json: chat.radius_m must be 1..60, got %v", r))
	}
	if n := p.Chat.MaxChars; n < 1 || n > MaxChatChars {
		problems = append(problems, fmt.Errorf("progression.json: chat.max_chars must be 1..%d, got %d", MaxChatChars, n))
	}
	if r := p.Interact.ReachM; !(r >= 0.5 && r <= 5) {
		problems = append(problems, fmt.Errorf("progression.json: interact.reach_m must be 0.5..5, got %v", r))
	}
	if v := p.GroundItems.VisibleS; v < 10 || v > 3600 {
		problems = append(problems, fmt.Errorf("progression.json: ground_items.visible_s must be 10..3600, got %d", v))
	}
	if s := p.Session; s.IdleLogoutS < 60 || s.IdleLogoutS > 4*3600 {
		problems = append(problems, fmt.Errorf("progression.json: session.idle_logout_s must be 60..14400, got %d", s.IdleLogoutS))
	} else if s.IdleWarningS < 1 || s.IdleWarningS >= s.IdleLogoutS || s.IdleWarningS > 65535 {
		problems = append(problems, fmt.Errorf("progression.json: session.idle_warning_s must be 1..idle_logout_s-1, got %d", s.IdleWarningS))
	}
	if d := p.Eating.DelayMs; d < 0 || d > 10_000 {
		problems = append(problems, fmt.Errorf("progression.json: eating.delay_ms must be 0..10000, got %d", d))
	}
	if r := p.Reports; r.PerHour < 1 || r.PerHour > 10 {
		problems = append(problems, fmt.Errorf("progression.json: reports.per_hour must be 1..10 (the platform's limit), got %d", r.PerHour))
	}
	if n := p.Reports.ChatLines; n < 0 || n > MaxReportChatLines {
		problems = append(problems, fmt.Errorf("progression.json: reports.chat_lines must be 0..%d, got %d", MaxReportChatLines, n))
	}
	if n := p.Reports.DetailsMaxChars; n < 0 || n > MaxReportDetailsChars {
		problems = append(problems, fmt.Errorf("progression.json: reports.details_max_chars must be 0..%d, got %d", MaxReportDetailsChars, n))
	}
	if g := p.Gathering; !(g.StandM >= 0.5 && g.StandM < p.Interact.ReachM) {
		problems = append(problems, fmt.Errorf("progression.json: gathering.stand_m must be at least 0.5 and less than interact.reach_m"))
	}
	if f, err := chat.NewFilter(filter.Words, filter.Substitutions); err != nil {
		problems = append(problems, fmt.Errorf("chat_filter.json: %w", err))
	} else {
		c.ChatFilter = f
	}
	if f, err := names.NewFilter(nameFilter, c.ChatFilter); err != nil {
		problems = append(problems, fmt.Errorf("name_filter.json: %w", err))
	} else {
		c.NameFilter = f
	}
	var appearanceProblems []error
	c.Appearance, appearanceProblems = buildAppearance(appearance)
	problems = append(problems, appearanceProblems...)
	table, err := progression.NewTable(p.XPCurve, p.MaxLevel, p.MaxXP)
	if err != nil {
		problems = append(problems, fmt.Errorf("progression.json: %w", err))
	}
	c.XP = table

	seen := map[string]bool{}
	for i, s := range c.Skills {
		switch {
		case !idPattern.MatchString(s.ID):
			problems = append(problems, fmt.Errorf("skills.json: skill %d has a bad id %q (lower-case letters, digits, underscores)", i, s.ID))
		case seen[s.ID]:
			problems = append(problems, fmt.Errorf("skills.json: duplicate id %q", s.ID))
		}
		seen[s.ID] = true
		if s.Name == "" {
			problems = append(problems, fmt.Errorf("skills.json: %q has no name", s.ID))
		}
		if !skillGroups[s.Group] {
			problems = append(problems, fmt.Errorf("skills.json: %q has unknown group %q", s.ID, s.Group))
		}
	}
	var itemProblems []error
	c.Items, itemProblems = item.NewCatalog(items, seen, p.MaxLevel)
	problems = append(problems, itemProblems...)
	if table != nil && len(problems) == 0 {
		ids := make([]string, len(c.Skills))
		for i, s := range c.Skills {
			ids[i] = s.ID
		}
		if c.SkillSet, err = skills.NewCatalog(ids, table); err != nil {
			problems = append(problems, fmt.Errorf("skills.json: %w", err))
		}
	}
	if c.SkillSet != nil && len(problems) == 0 {
		gatherable, processing := map[string]bool{}, map[string]bool{}
		for _, s := range c.Skills {
			// Herbology (processing) also has nodes: herb patches, picked by hand.
			gatherable[s.ID] = s.Group == "gathering" || s.Group == "processing"
			processing[s.ID] = s.Group == "processing"
		}
		files := make([]gather.NamedFile, len(nodeFiles))
		for i, f := range nodeFiles {
			files[i] = gather.NamedFile{Name: f.name, File: f.file}
		}
		var more []error
		c.Nodes, more = gather.NewCatalog(files, c.Items, c.SkillSet, gatherable, p.MaxLevel)
		problems = append(problems, more...)
		rfiles := make([]recipe.NamedFile, len(recipeFiles))
		for i, f := range recipeFiles {
			rfiles[i] = recipe.NamedFile{Name: f.name, File: f.file}
		}
		c.Recipes, more = recipe.NewCatalog(stations, rfiles, c.Items, c.SkillSet, processing, p.MaxLevel)
		problems = append(problems, more...)
	}
	if c.SkillSet != nil && c.Items != nil && len(problems) == 0 {
		var combatProblems []error
		c.Combat, combatProblems = combat.NewRules(combatFile, c.SkillSet, p.Server.TickHz, p.MaxLevel)
		problems = append(problems, combatProblems...)
		dfiles := make([]drops.NamedFile, len(dropFiles))
		for i, f := range dropFiles {
			dfiles[i] = drops.NamedFile{Name: f.name, File: f.file}
		}
		var dropProblems []error
		c.Drops, dropProblems = drops.NewCatalog(dfiles, c.Items)
		problems = append(problems, dropProblems...)
		cfiles := make([]combat.NamedCreatureFile, len(creatureFiles))
		for i, f := range creatureFiles {
			cfiles[i] = combat.NamedCreatureFile{Name: f.name, File: f.file}
		}
		c.Creatures, combatProblems = combat.NewCreatureCatalog(cfiles, c.Combat, c.Drops)
		problems = append(problems, combatProblems...)
		var abilityProblems []error
		c.Abilities, abilityProblems = ability.NewCatalog(abilitiesFile, c.Items, p.Server.TickHz, c.Combat.MeleeRange)
		problems = append(problems, abilityProblems...)
		if c.Abilities != nil {
			// Every boss attack shows for at least the shortest warning (ground_shapes.min_warn_ms).
			for _, cr := range c.Creatures.All() {
				if cr.Boss == nil {
					continue
				}
				for _, a := range cr.Boss.Attacks {
					if a.WarnTicks < c.Abilities.MinWarnTicks {
						problems = append(problems, fmt.Errorf("creatures/%s.json: boss attack %q shows for %d ms, under ground_shapes.min_warn_ms", cr.ID, a.ID, a.WarnMs))
					}
				}
			}
		}
		for _, cr := range c.Creatures.All() {
			if cr.HuntingLevel > p.MaxLevel {
				problems = append(problems, fmt.Errorf("creatures/%s.json: hunting_level must be at most %d, got %d", cr.ID, p.MaxLevel, cr.HuntingLevel))
			}
		}
		var huntingProblems []error
		c.Hunting, huntingProblems = hunting.NewCatalog(huntingFile, c.Creatures, p.MaxLevel)
		problems = append(problems, huntingProblems...)
		if i, ok := c.SkillSet.Index(hunting.SkillID); ok {
			c.Hunting.Skill = i
		} else {
			problems = append(problems, fmt.Errorf("skills.json: Hunting tasks (hunting.json) need a %q skill", hunting.SkillID))
		}
		used := map[*drops.Table]bool{}
		for _, cr := range c.Creatures.All() {
			used[cr.Drops] = true
		}
		for _, t := range c.Drops.All() {
			if !used[t] {
				problems = append(problems, fmt.Errorf("drops/%s.json: no creature drops it", t.ID))
			}
		}
	}
	if c.SkillSet != nil && c.Items != nil && len(problems) == 0 {
		problems = append(problems, c.loadDialogue(npcFiles, dialogueFiles)...)
	}
	var regionProblems []error
	c.Regions, regionProblems = loadRegions(dir)
	problems = append(problems, regionProblems...)
	if c.Creatures != nil {
		for _, r := range c.Regions {
			for i, s := range r.CreatureSpawns {
				cr := c.Creatures.Get(s.CreatureID)
				switch {
				case cr == nil:
					problems = append(problems, fmt.Errorf("regions/%s.region.json: creature_spawns[%d] is unknown creature %q", r.ID, i, s.CreatureID))
				case s.WanderRadius >= cr.Leash:
					problems = append(problems, fmt.Errorf("regions/%s.region.json: creature_spawns[%d] wanders %v m, past its leash (%v m)", r.ID, i, s.WanderRadius, cr.Leash))
				}
			}
		}
	}
	// Quest areas are named across every region: a quest names one by id alone.
	areas := map[string]string{}
	for _, r := range c.Regions {
		for _, a := range r.QuestAreas {
			if other, dup := areas[a.ID]; dup {
				problems = append(problems, fmt.Errorf("regions/%s.region.json: quest area %q is also in %s", r.ID, a.ID, other))
			}
			areas[a.ID] = r.ID
		}
	}
	if c.Creatures != nil && c.Nodes != nil {
		qfiles := make([]quest.NamedFile, len(questFiles))
		for i, f := range questFiles {
			qfiles[i] = quest.NamedFile{Name: f.name, File: f.file}
		}
		var questProblems []error
		c.Quests, questProblems = quest.NewCatalog(qfiles, quest.Refs{
			Items:    c.Items,
			Skill:    func(id string) bool { _, ok := c.SkillSet.Index(id); return ok },
			Creature: func(id string) bool { return c.Creatures.Get(id) != nil },
			Node:     func(id string) bool { return c.Nodes.Get(id) != nil },
			Area:     func(id string) bool { _, ok := areas[id]; return ok },
			MaxLevel: p.MaxLevel,
			MaxXP:    p.MaxXP,
		})
		problems = append(problems, questProblems...)
	}
	if c.Quests != nil && c.Dialogue != nil {
		problems = append(problems, checkQuestLinks(c.Quests, c.Dialogue)...)
	}
	if c.Nodes != nil {
		for _, r := range c.Regions {
			for i, n := range r.ResourceNodes {
				if c.Nodes.Get(n.NodeID) == nil {
					problems = append(problems, fmt.Errorf("regions/%s.region.json: resource_nodes[%d] is unknown node %q", r.ID, i, n.NodeID))
				}
			}
		}
	}
	if c.Dialogue != nil {
		for _, r := range c.Regions {
			for i, n := range r.NPCs {
				if c.Dialogue.NPC(n.NPCID) == nil {
					problems = append(problems, fmt.Errorf("regions/%s.region.json: npcs[%d] is unknown NPC %q", r.ID, i, n.NPCID))
				}
			}
		}
	}
	if len(problems) > 0 {
		return nil, errors.Join(problems...)
	}
	c.Hash = c.hash()
	return c, nil
}

// named is a file read from a folder of data/, with its name relative to data/.
type named[T any] struct {
	name string
	file T
}

// readDir reads every <sub>/*.json, sorted by name.
func readDir[T any](c *Content, dir, sub string) ([]named[T], error) {
	paths, err := filepath.Glob(filepath.Join(dir, sub, "*.json"))
	if err != nil {
		return nil, err
	}
	sort.Strings(paths)
	var files []named[T]
	var problems []error
	for _, path := range paths {
		name := sub + "/" + filepath.Base(path)
		var f T
		if err := c.readJSON(dir, name, &f); err != nil {
			problems = append(problems, err)
			continue
		}
		files = append(files, named[T]{name, f})
	}
	return files, errors.Join(problems...)
}

// loadRegions reads and validates every regions/*.region.json, if there are any.
func loadRegions(dir string) ([]*navmesh.Region, []error) {
	paths, err := filepath.Glob(filepath.Join(dir, "regions", "*.region.json"))
	if err != nil {
		return nil, []error{err}
	}
	sort.Strings(paths)
	var regions []*navmesh.Region
	var problems []error
	for _, path := range paths {
		name := "regions/" + filepath.Base(path)
		raw, err := os.ReadFile(path)
		if err != nil {
			problems = append(problems, err)
			continue
		}
		r, err := navmesh.ParseRegion(raw)
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", name, err))
			continue
		}
		if want := strings.TrimSuffix(filepath.Base(path), ".region.json"); r.ID != want {
			problems = append(problems, fmt.Errorf("%s: region_id %q doesn't match the file name", name, r.ID))
		}
		regions = append(regions, r)
	}
	return regions, problems
}

// readJSON decodes one file strictly (unknown fields are errors) and keeps its normalised form for hashing.
func (c *Content) readJSON(dir, name string, into any) error {
	raw, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, raw); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	c.files[name] = compact.Bytes()
	return nil
}

func (c *Content) hash() string {
	names := make([]string, 0, len(c.files))
	for n := range c.files {
		names = append(names, n)
	}
	sort.Strings(names)
	h := sha256.New()
	for _, n := range names {
		fmt.Fprintf(h, "%s\x00%d\x00", n, len(c.files[n]))
		h.Write(c.files[n])
	}
	return hex.EncodeToString(h.Sum(nil))
}

// EmitClient writes the client-safe subset into dir (client/data/), plus content_hash.txt.
func (c *Content) EmitClient(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	names := slices.Clone(clientFiles)
	for _, sub := range clientDirs {
		if err := os.MkdirAll(filepath.Join(dir, sub), 0o755); err != nil {
			return err
		}
		// Files that are no longer in data/ mustn't linger in the client's copy.
		old, _ := filepath.Glob(filepath.Join(dir, sub, "*.json"))
		for _, path := range old {
			if _, ok := c.files[sub+"/"+filepath.Base(path)]; !ok {
				if err := os.Remove(path); err != nil {
					return err
				}
			}
		}
		for name := range c.files {
			if strings.HasPrefix(name, sub+"/") {
				names = append(names, name)
			}
		}
	}
	for _, name := range names {
		var pretty bytes.Buffer
		if err := json.Indent(&pretty, c.files[name], "", "  "); err != nil {
			return err
		}
		pretty.WriteByte('\n')
		if err := os.WriteFile(filepath.Join(dir, name), pretty.Bytes(), 0o644); err != nil {
			return err
		}
	}
	if err := c.emitCreatures(dir); err != nil {
		return err
	}
	if err := c.emitNPCs(dir); err != nil {
		return err
	}
	if err := c.emitQuests(dir); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "content_hash.txt"), []byte(c.Hash+"\n"), 0o644)
}

// clientCreature is what the client knows about a creature: what to call it, how to draw it, and
// its combat level. Its stats stay on the server (ADR 0008).
type clientCreature struct {
	ID      string                   `json:"id"`
	Name    string                   `json:"name"`
	Examine string                   `json:"examine"`
	Level   int                      `json:"level"`
	Model   combat.CreatureModelFile `json:"model"`
}

// emitCreatures writes creatures.json: every creature's client-safe fields, in file order.
func (c *Content) emitCreatures(dir string) error {
	out := struct {
		About     string           `json:"about"`
		Creatures []clientCreature `json:"creatures"`
	}{About: "Generated from data/creatures/ by dataval -emit-client. Don't edit.", Creatures: []clientCreature{}}
	names := make([]string, 0)
	for name := range c.files {
		if strings.HasPrefix(name, "creatures/") {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		var f combat.CreatureFile
		if err := json.Unmarshal(c.files[name], &f); err != nil {
			return err
		}
		out.Creatures = append(out.Creatures, clientCreature{ID: f.ID, Name: f.Name, Examine: f.Examine,
			Level: c.Creatures.Get(f.ID).Level, Model: f.Model})
	}
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "creatures.json"), append(b, '\n'), 0o644)
}

// clientQuest is what the client's journal knows about a quest: its name, the journal text, what it
// needs and what it gives. What moves each stage on stays on the server (rule 2), except a kill
// stage's count, which the journal shows as progress ("2/3").
type clientQuest struct {
	ID           string                 `json:"id"`
	Name         string                 `json:"name"`
	Premium      bool                   `json:"premium"`
	Start        string                 `json:"start"`
	Requirements quest.RequirementsFile `json:"requirements"`
	Stages       []clientQuestStage     `json:"stages"`
	Complete     string                 `json:"complete"`
	Rewards      quest.RewardsFile      `json:"rewards"`
}

type clientQuestStage struct {
	Journal string `json:"journal"`
	Count   int    `json:"count,omitempty"`
}

// emitQuests writes quests.json: every quest's journal fields, in file order (by id).
func (c *Content) emitQuests(dir string) error {
	out := struct {
		About  string        `json:"about"`
		Quests []clientQuest `json:"quests"`
	}{About: "Generated from data/quests/ by dataval -emit-client. Don't edit.", Quests: []clientQuest{}}
	names := make([]string, 0)
	for name := range c.files {
		if strings.HasPrefix(name, "quests/") {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		var f quest.File
		if err := json.Unmarshal(c.files[name], &f); err != nil {
			return err
		}
		q := clientQuest{ID: f.ID, Name: f.Name, Premium: f.Premium, Start: f.Start, Requirements: f.Requirements,
			Complete: f.Complete, Rewards: f.Rewards}
		for _, s := range f.Stages {
			st := clientQuestStage{Journal: s.Journal}
			if s.Until != nil && s.Until.Kill != nil {
				st.Count = s.Until.Kill.Count
			}
			q.Stages = append(q.Stages, st)
		}
		out.Quests = append(out.Quests, q)
	}
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(dir, "quests.json"), append(b, '\n'), 0o644)
}

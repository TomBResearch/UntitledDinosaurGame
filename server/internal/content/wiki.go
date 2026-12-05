package content

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/drops"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/hunting"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/progression"
)

// Generated wiki tables (docs/architecture/content-pipeline.md, "Generated outputs", and ADR 0012).
// The wiki stays ordinary committed Markdown; dataval rewrites the generated part between two
// marker comments, and the fast check fails if it's stale, like the protocol codecs. GitHub and the
// site generator both hide the comments.

// WikiXPPage is the wiki page holding the XP table, relative to wiki/.
const WikiXPPage = "levels-and-xp.md"

const (
	xpTableStart = "<!-- xp-table: generated from data/progression.json by dataval -emit-wiki. Don't edit by hand. -->"
	xpTableEnd   = "<!-- /xp-table -->"
)

// XPTableMarkdown is the XP table for the wiki: the total XP to reach each level, in two side-by-side
// halves so it's half as long.
func XPTableMarkdown(t *progression.Table) string {
	var b strings.Builder
	b.WriteString("| Level | XP | Level | XP |\n|---|---|---|---|\n")
	half := (t.MaxLevel + 1) / 2
	for l := 1; l <= half; l++ {
		fmt.Fprintf(&b, "| %d | %s |", l, thousands(t.XPForLevel(l)))
		if r := l + half; r <= t.MaxLevel {
			fmt.Fprintf(&b, " %d | %s |", r, thousands(t.XPForLevel(r)))
		} else {
			b.WriteString("  |  |")
		}
		b.WriteByte('\n')
	}
	return b.String()
}

// thousands writes n with comma separators: 6387165 -> 6,387,165.
func thousands(n int64) string {
	s := strconv.FormatInt(n, 10)
	var b strings.Builder
	for i, c := range s {
		if i > 0 && (len(s)-i)%3 == 0 {
			b.WriteByte(',')
		}
		b.WriteRune(c)
	}
	return b.String()
}

// WikiFiles returns every generated wiki file's new contents, by path relative to wiki/, worked out
// from the current files in wikiDir: the XP table, each gathering skill's page (SkillPage:
// lumberjacking.md) with its nodes and tools, each processing skill's page with its recipes (and the
// weapons, slingshots, shot, staffs and charm stones it makes, if any: weapon-crafting.md and
// crafting.md), the food table, the Ranged page's slingshot and shot tables, the Voodoo page's staff
// and charm stone tables, and each creature's page (its id
// with hyphens: small-raptor.md) with its drop table.
func (c *Content) WikiFiles(wikiDir string) (map[string][]byte, error) {
	out := map[string][]byte{}
	gen := func(name, start, end, body string) error {
		// A page may have several generated tables: each builds on the last.
		old, ok := out[name]
		if !ok {
			var err error
			if old, err = os.ReadFile(filepath.Join(wikiDir, name)); err != nil {
				return err
			}
		}
		updated, err := replaceBetween(old, start, end, body)
		if err != nil {
			return fmt.Errorf("wiki/%s: %w", name, err)
		}
		out[name] = updated
		return nil
	}
	if err := gen(WikiXPPage, xpTableStart, xpTableEnd, XPTableMarkdown(c.XP)); err != nil {
		return nil, err
	}
	for _, skill := range c.gatheringSkills() {
		start, end := gatheringMarkers(skill)
		if err := gen(c.SkillPage(skill), start, end, c.GatheringMarkdown(skill)); err != nil {
			return nil, err
		}
	}
	for _, skill := range c.processingSkills() {
		start, end := recipeMarkers(skill)
		if err := gen(c.SkillPage(skill), start, end, c.RecipeMarkdown(skill)); err != nil {
			return nil, err
		}
		if weapons := c.WeaponsMarkdown(skill); weapons != "" {
			start, end := weaponMarkers(skill)
			if err := gen(c.SkillPage(skill), start, end, weapons); err != nil {
				return nil, err
			}
		}
		if gear := c.GearMarkdown(skill); gear != "" {
			start, end := gearMarkers(skill)
			if err := gen(c.SkillPage(skill), start, end, gear); err != nil {
				return nil, err
			}
		}
		if tools := c.ToolsMarkdown(skill); tools != "" {
			start, end := toolMarkers(skill)
			if err := gen(c.SkillPage(skill), start, end, tools); err != nil {
				return nil, err
			}
		}
		for _, class := range []item.Class{item.Ranged, item.Voodoo} {
			if t := c.DistantWeaponsMarkdown(class, skill); t != "" {
				start, end := tableMarkers(distant[class].weaponTable, skill)
				if err := gen(c.SkillPage(skill), start, end, t); err != nil {
					return nil, err
				}
			}
			if t := c.AmmoMarkdown(class, skill); t != "" {
				start, end := tableMarkers(distant[class].ammoTable, skill)
				if err := gen(c.SkillPage(skill), start, end, t); err != nil {
					return nil, err
				}
			}
		}
		if potions := c.PotionsMarkdown(skill); potions != "" {
			start, end := potionMarkers(skill)
			if err := gen(c.SkillPage(skill), start, end, potions); err != nil {
				return nil, err
			}
		}
	}
	if err := gen(WikiFoodPage, foodStart, foodEnd, c.FoodMarkdown()); err != nil {
		return nil, err
	}
	for _, class := range []item.Class{item.Ranged, item.Voodoo} {
		if t := c.DistantWeaponsMarkdown(class, ""); t != "" {
			start, end := tableMarkers(distant[class].weaponTable, "")
			if err := gen(classPages[class], start, end, t); err != nil {
				return nil, err
			}
			start, end = tableMarkers(distant[class].ammoTable, "")
			if err := gen(classPages[class], start, end, c.AmmoMarkdown(class, "")); err != nil {
				return nil, err
			}
		}
	}
	if c.Hunting != nil {
		if err := gen(WikiHuntingPage, huntingTasksStart, huntingTasksEnd, c.HuntingTasksMarkdown()); err != nil {
			return nil, err
		}
		if err := gen(WikiHuntingPage, huntingPointsStart, huntingPointsEnd, c.HuntingPointsMarkdown()); err != nil {
			return nil, err
		}
	}
	for _, cr := range c.Creatures.All() {
		if cr.Drops == nil {
			continue
		}
		start, end := dropMarkers(cr.Drops.ID)
		if err := gen(CreaturePage(cr.ID), start, end, DropsMarkdown(cr.Drops)); err != nil {
			return nil, err
		}
	}
	return out, nil
}

// SkillPage is a skill's wiki page, relative to wiki/: its display name in lower case, with hyphens
// for spaces ("Weapon-Crafting" is weapon-crafting.md).
func (c *Content) SkillPage(skill string) string {
	return strings.ReplaceAll(strings.ToLower(c.skillName(skill)), " ", "-") + ".md"
}

// CreaturePage is a creature's wiki page, relative to wiki/: its id with hyphens.
func CreaturePage(id string) string { return strings.ReplaceAll(id, "_", "-") + ".md" }

func dropMarkers(table string) (start, end string) {
	return "<!-- drop-table: generated from data/drops/" + table + ".json and data/items.json by dataval -emit-wiki. Don't edit by hand. -->",
		"<!-- /drop-table -->"
}

// Rarity words for the wiki: the exact chances stay in data/ (docs/design/items-and-bank.md).
const (
	rarityAlways   = "Always"
	rarityCommon   = "Common"
	rarityUncommon = "Uncommon"
	rarityRare     = "Rare"
	// commonOneIn: a drop that comes at least once in this many kills, on average, is common.
	commonOneIn = 10
)

// Rarity is how the wiki describes a table entry: always; common (1 in 10 kills or better); rare (1
// in 100 or rarer, drops.RareOneIn); uncommon between.
func Rarity(t *drops.Table, e drops.Entry) string {
	switch kills := t.Chance(e); {
	case e.Weight == 0:
		return rarityAlways
	case e.Rare:
		return rarityRare
	case kills <= commonOneIn:
		return rarityCommon
	default:
		return rarityUncommon
	}
}

// DropsMarkdown is a drop table for the wiki: each item, how many, and how often in words, always
// drops first, then the table in file order.
func DropsMarkdown(t *drops.Table) string {
	var b strings.Builder
	b.WriteString("| Item | Quantity | Rarity |\n|---|---|---|\n")
	row := func(e drops.Entry) {
		qty := strconv.Itoa(int(e.Min))
		if e.Max > e.Min {
			qty += "–" + strconv.Itoa(int(e.Max))
		}
		fmt.Fprintf(&b, "| %s | %s | %s |\n", e.Def.Name, qty, Rarity(t, e))
	}
	for _, e := range t.Always {
		row(e)
	}
	for _, e := range t.Table {
		if e.Def != nil {
			row(e)
		}
	}
	return b.String()
}

// processingSkills are the skills with recipes, in data/skills.json order.
func (c *Content) processingSkills() []string {
	var out []string
	for _, s := range c.Skills {
		for _, r := range c.Recipes.All() {
			if r.SkillID == s.ID {
				out = append(out, s.ID)
				break
			}
		}
	}
	return out
}

func recipeMarkers(skill string) (start, end string) {
	return "<!-- recipe-table: generated from data/recipes/" + skill + ".json and data/items.json by dataval -emit-wiki. Don't edit by hand. -->",
		"<!-- /recipe-table -->"
}

// RecipeMarkdown is a processing skill's recipe table for the wiki: what each recipe makes, from
// what, the level and XP, and, if it can fail, the level from which it never does.
func (c *Content) RecipeMarkdown(skill string) string {
	var b strings.Builder
	canFail := false
	for _, r := range c.Recipes.All() {
		canFail = canFail || r.SkillID == skill && r.CanFail
	}
	b.WriteString("| Makes | From | Level | XP |")
	if canFail {
		b.WriteString(" Never fails from level |")
	}
	b.WriteString("\n|---|---|---|---|")
	if canFail {
		b.WriteString("---|")
	}
	b.WriteString("\n")
	stacks := func(in []item.Stack) string {
		var parts []string
		for _, s := range in {
			if s.Qty > 1 {
				parts = append(parts, fmt.Sprintf("%d × %s", s.Qty, s.Def.Name))
			} else {
				parts = append(parts, s.Def.Name)
			}
		}
		return strings.Join(parts, ", ")
	}
	for _, r := range c.Recipes.All() {
		if r.SkillID != skill {
			continue
		}
		fmt.Fprintf(&b, "| %s | %s | %d | %d |", stacks(r.Outputs), stacks(r.Inputs), r.Level, r.XP)
		if canFail {
			switch l := r.NoFailLevel(); {
			case !r.CanFail:
				b.WriteString(" Never fails |")
			case l == 0 || l > c.Progression.MaxLevel:
				b.WriteString(" Always might |")
			default:
				fmt.Fprintf(&b, " %d |", l)
			}
		}
		b.WriteString("\n")
	}
	return b.String()
}

func weaponMarkers(skill string) (start, end string) {
	return "<!-- weapon-table: generated from data/recipes/" + skill + ".json and data/items.json by dataval -emit-wiki. Don't edit by hand. -->",
		"<!-- /weapon-table -->"
}

// WeaponsMarkdown is the table of melee weapons a processing skill makes, for its wiki page: each one's
// style, how often it swings, its melee bonuses and the levels needed to wield it, in recipe order.
// It's "" if the skill makes no weapons.
func (c *Content) WeaponsMarkdown(skill string) string {
	var b strings.Builder
	seen := map[*item.Def]bool{}
	for _, r := range c.Recipes.All() {
		if r.SkillID != skill {
			continue
		}
		for _, out := range r.Outputs {
			d := out.Def
			if seen[d] || d.Equip == nil || d.Equip.Weapon == nil || d.Equip.Weapon.FiresAmmo() {
				continue
			}
			seen[d] = true
			if b.Len() == 0 {
				b.WriteString("| Weapon | Style | Swings every | Accuracy | Strength | Needs to wield |\n|---|---|---|---|---|---|\n")
			}
			w, bon := d.Equip.Weapon, d.Equip.Bonuses
			style := w.Style.String()
			needs := c.requirementWords(d.Equip.Requirements)
			fmt.Fprintf(&b, "| %s | %s | %s s | %+d | %+d | %s |\n", d.Name, strings.ToUpper(style[:1])+style[1:],
				strconv.FormatFloat(float64(w.AttackSpeedMs)/1000, 'f', -1, 64), bon.Accuracy[item.Melee], bon.Strength[item.Melee], needs)
		}
	}
	return b.String()
}

func gearMarkers(skill string) (start, end string) {
	return "<!-- gear-table: generated from data/recipes/" + skill + ".json and data/items.json by dataval -emit-wiki. Don't edit by hand. -->",
		"<!-- /gear-table -->"
}

// GearMarkdown is the table of things to wear that a processing skill makes (armour and jewellery:
// equipment that's neither a weapon, a tool nor ammo), for its wiki page: each one's slot, its bonuses and
// the levels needed to wear it, in recipe order. It's "" if the skill makes none.
func (c *Content) GearMarkdown(skill string) string {
	var b strings.Builder
	for _, d := range c.madeBy(skill) {
		if d.Equip == nil || d.Equip.Weapon != nil || d.Tool != nil || d.Ammo != nil {
			continue
		}
		if b.Len() == 0 {
			b.WriteString("| Item | Worn on | Bonuses | Needs to wear |\n|---|---|---|---|\n")
		}
		slot := strings.ReplaceAll(d.Equip.Slot.String(), "_", " ")
		fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", d.Name, strings.ToUpper(slot[:1])+slot[1:], bonusWords(&d.Equip.Bonuses),
			c.requirementWords(d.Equip.Requirements))
	}
	return b.String()
}

func toolMarkers(skill string) (start, end string) {
	return "<!-- tool-table: generated from data/recipes/" + skill + ".json and data/items.json by dataval -emit-wiki. Don't edit by hand. -->",
		"<!-- /tool-table -->"
}

// ToolsMarkdown is the table of gathering tools a processing skill makes, for its wiki page: which
// skill each is for, the level needed to use it and how fast it is, in recipe order. It's "" if the
// skill makes none.
func (c *Content) ToolsMarkdown(skill string) string {
	var b strings.Builder
	for _, d := range c.madeBy(skill) {
		if d.Tool == nil {
			continue
		}
		if b.Len() == 0 {
			b.WriteString("| Tool | For | Level to use | Speed |\n|---|---|---|---|\n")
		}
		fmt.Fprintf(&b, "| %s | %s | %d | %s |\n", d.Name, c.skillName(d.Tool.Skill), d.Tool.Level, speedWords(d.Tool.SpeedPct))
	}
	return b.String()
}

// Ranged and voodoo weapons and their ammo have two tables each: on the page of the skill that makes
// them (slingshots, shot and staffs on weapon-crafting.md, charm stones on crafting.md, from their
// recipes) and on the class's own page (ranged.md, voodoo.md: every one in data/items.json).

// distantWords are how a class's tables word things.
type distantWords struct {
	weaponTable, ammoTable string // the marker names
	weapon, ammo           string // the first columns' headings
	every, upTo            string // "Fires every", "Fires up to"
	needs, from, any       string // "Needs to fire", "Fired from", "Any slingshot"
}

var distant = map[item.Class]distantWords{
	item.Ranged: {"slingshot-table", "shot-table", "Slingshot", "Shot", "Fires every", "Fires up to", "Needs to fire", "Fired from", "Any slingshot"},
	item.Voodoo: {"staff-table", "charm-table", "Staff", "Charm stone", "Casts every", "Casts up to", "Needs to cast", "Cast from", "Any staff"},
}

func tableMarkers(table, skill string) (start, end string) {
	if skill == "" {
		return "<!-- " + table + ": generated from data/items.json by dataval -emit-wiki. Don't edit by hand. -->", "<!-- /" + table + " -->"
	}
	return "<!-- " + table + ": generated from data/recipes/" + skill + ".json and data/items.json by dataval -emit-wiki. Don't edit by hand. -->",
		"<!-- /" + table + " -->"
}

// Each class's own wiki page, with every one of its weapons and ammo.
const (
	WikiRangedPage = "ranged.md"
	WikiVoodooPage = "voodoo.md"
)

var classPages = map[item.Class]string{item.Ranged: WikiRangedPage, item.Voodoo: WikiVoodooPage}

// distantSource is the items a ranged or voodoo table lists: those a processing skill makes (in recipe
// order), or every item (file order) for skill "".
func (c *Content) distantSource(skill string) []*item.Def {
	if skill == "" {
		return c.Items.All()
	}
	return c.madeBy(skill)
}

// DistantWeaponsMarkdown is the table of ranged or voodoo weapons (skill "" for all of them, or those a
// processing skill makes): how often each attacks, how far, its bonuses, the best ammo it uses and the
// levels needed to wield it. It's "" if there are none.
func (c *Content) DistantWeaponsMarkdown(class item.Class, skill string) string {
	words := distant[class]
	var b strings.Builder
	for _, d := range c.distantSource(skill) {
		if d.Equip == nil || d.Equip.Weapon == nil || d.Equip.Weapon.Style.Class() != class {
			continue
		}
		if b.Len() == 0 {
			fmt.Fprintf(&b, "| %s | %s | Range | Bonuses | %s | Needs to wield |\n|---|---|---|---|---|---|\n", words.weapon, words.every, words.upTo)
		}
		w := d.Equip.Weapon
		best := "–"
		if a := c.Items.BestAmmo(w); a != nil {
			best = a.Name
		}
		fmt.Fprintf(&b, "| %s | %s s | %s m | %s | %s | %s |\n", d.Name, strconv.FormatFloat(float64(w.AttackSpeedMs)/1000, 'f', -1, 64),
			strconv.FormatFloat(w.RangeM, 'f', -1, 64), bonusWords(&d.Equip.Bonuses), best, c.requirementWords(d.Equip.Requirements))
	}
	return b.String()
}

// AmmoMarkdown is the table of a class's ammo (skill "" for all of it, or what a processing skill
// makes): its bonuses, the levels needed to use it and the weapons that can. It's "" if there's none.
func (c *Content) AmmoMarkdown(class item.Class, skill string) string {
	words := distant[class]
	var b strings.Builder
	for _, d := range c.distantSource(skill) {
		if d.Ammo == nil || d.Ammo.Class != class {
			continue
		}
		if b.Len() == 0 {
			fmt.Fprintf(&b, "| %s | Bonuses | %s | %s |\n|---|---|---|---|\n", words.ammo, words.needs, words.from)
		}
		fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", d.Name, bonusWords(&d.Equip.Bonuses), c.requirementWords(d.Equip.Requirements), c.usedBy(d))
	}
	return b.String()
}

// usedBy says which weapons use some ammo: "Any slingshot", "Pine slingshot or better" (the weakest
// that can, by ammo tier: every stronger one can too), "Redwood slingshot" (the only one), or
// "Nothing yet".
func (c *Content) usedBy(ammo *item.Def) string {
	var weakest *item.Def
	all, count := true, 0
	for _, d := range c.Items.All() {
		if d.Equip == nil || d.Equip.Weapon == nil || d.Equip.Weapon.Style.Class() != ammo.Ammo.Class {
			continue
		}
		if !d.Equip.Weapon.Uses(ammo.Ammo) {
			all = false
			continue
		}
		count++
		if weakest == nil || d.Equip.Weapon.AmmoTier < weakest.Equip.Weapon.AmmoTier {
			weakest = d
		}
	}
	switch {
	case count == 0:
		return "Nothing yet"
	case all:
		return distant[ammo.Ammo.Class].any
	case count == 1:
		return weakest.Name
	}
	return weakest.Name + " or better"
}

// madeBy is every item a processing skill's recipes make, once each, in recipe order.
func (c *Content) madeBy(skill string) []*item.Def {
	var out []*item.Def
	seen := map[*item.Def]bool{}
	for _, r := range c.Recipes.All() {
		if r.SkillID != skill {
			continue
		}
		for _, o := range r.Outputs {
			if !seen[o.Def] {
				seen[o.Def] = true
				out = append(out, o.Def)
			}
		}
	}
	return out
}

// bonusWords says an item's combat bonuses: "+2 accuracy", or by class where they differ ("+2 melee
// and ranged defence"); "None" if it has none.
func bonusWords(bon *item.Bonuses) string {
	classes := [item.NumClasses]string{"melee", "ranged", "voodoo"}
	var parts []string
	for _, kind := range []struct {
		name string
		by   [item.NumClasses]int
	}{{"accuracy", bon.Accuracy}, {"strength", bon.Strength}, {"defence", bon.Defence}} {
		if kind.by[item.Melee] != 0 && kind.by == [item.NumClasses]int{kind.by[0], kind.by[0], kind.by[0]} {
			parts = append(parts, fmt.Sprintf("%+d %s", kind.by[0], kind.name))
			continue
		}
		// Classes with the same bonus go together, in class order.
		var values []int
		byValue := map[int][]string{}
		for cl, v := range kind.by {
			if v == 0 {
				continue
			}
			if byValue[v] == nil {
				values = append(values, v)
			}
			byValue[v] = append(byValue[v], classes[cl])
		}
		for _, v := range values {
			parts = append(parts, fmt.Sprintf("%+d %s %s", v, strings.Join(byValue[v], " and "), kind.name))
		}
	}
	if len(parts) == 0 {
		return "None"
	}
	return strings.Join(parts, ", ")
}

// requirementWords lists the levels needed to equip an item ("Defence 10"), or "Nothing".
func (c *Content) requirementWords(reqs []item.Requirement) string {
	if len(reqs) == 0 {
		return "Nothing"
	}
	var parts []string
	for _, req := range reqs {
		parts = append(parts, fmt.Sprintf("%s %d", c.skillName(req.Skill), req.Level))
	}
	return strings.Join(parts, ", ")
}

// speedWords is a tool's speed: "Normal" at 100%, otherwise "1.5× as fast".
func speedWords(pct int) string {
	if pct == 100 {
		return "Normal"
	}
	return strconv.FormatFloat(float64(pct)/100, 'f', -1, 64) + "× as fast"
}

func potionMarkers(skill string) (start, end string) {
	return "<!-- potion-table: generated from data/recipes/" + skill + ".json and data/items.json by dataval -emit-wiki. Don't edit by hand. -->",
		"<!-- /potion-table -->"
}

// PotionsMarkdown is the table of potions a processing skill makes, for its wiki page: what each one
// raises, by how much, and for how long, in recipe order. It's "" if the skill makes no potions.
func (c *Content) PotionsMarkdown(skill string) string {
	var b strings.Builder
	seen := map[*item.Def]bool{}
	for _, r := range c.Recipes.All() {
		if r.SkillID != skill {
			continue
		}
		for _, out := range r.Outputs {
			d := out.Def
			if seen[d] || d.Potion == nil {
				continue
			}
			seen[d] = true
			if b.Len() == 0 {
				b.WriteString("| Potion | Raises | By | Lasts |\n|---|---|---|---|\n")
			}
			var skills []string
			by := ""
			for i, pb := range d.Potion.Boosts {
				skills = append(skills, c.skillName(pb.Skill))
				amount := boostWords(pb)
				switch {
				case i == 0:
					by = amount
				case amount != by:
					by += "; " + amount // different boosts per skill: list each
				}
			}
			fmt.Fprintf(&b, "| %s | %s | %s | %s |\n", d.Name, strings.Join(skills, " and "), by, duration(d.Potion.DurationMs))
		}
	}
	return b.String()
}

// boostWords says how much a boost raises a level: "2 + 10% of your level".
func boostWords(pb item.PotionBoost) string {
	switch {
	case pb.Pct == 0:
		return strconv.Itoa(pb.Levels)
	case pb.Levels == 0:
		return fmt.Sprintf("%d%% of your level", pb.Pct)
	}
	return fmt.Sprintf("%d + %d%% of your level", pb.Levels, pb.Pct)
}

// duration is a time for the wiki: "5 minutes", "90 seconds", "1 minute 30 seconds".
func duration(ms int) string {
	secs := ms / 1000
	plural := func(n int, unit string) string {
		if n == 1 {
			return "1 " + unit
		}
		return strconv.Itoa(n) + " " + unit + "s"
	}
	switch m, s := secs/60, secs%60; {
	case m == 0:
		return plural(s, "second")
	case s == 0:
		return plural(m, "minute")
	default:
		return plural(m, "minute") + " " + plural(s, "second")
	}
}

// skillName is a skill's display name ("Strength"), or its id if it has none.
func (c *Content) skillName(id string) string {
	for _, s := range c.Skills {
		if s.ID == id {
			return s.Name
		}
	}
	return id
}

// WikiHuntingPage is the wiki page with the Hunting task and points tables.
const WikiHuntingPage = "hunting.md"

const (
	huntingTasksStart  = "<!-- hunting-tasks: generated from data/hunting.json and data/creatures/ by dataval -emit-wiki. Don't edit by hand. -->"
	huntingTasksEnd    = "<!-- /hunting-tasks -->"
	huntingPointsStart = "<!-- hunting-points: generated from data/hunting.json by dataval -emit-wiki. Don't edit by hand. -->"
	huntingPointsEnd   = "<!-- /hunting-points -->"
)

// HuntingTasksMarkdown is the wiki's table of the creatures a Hunting task can name: who can get
// each, how many kills it asks for, and the Hunting XP each kill gives (its max HP).
func (c *Content) HuntingTasksMarkdown() string {
	var b strings.Builder
	b.WriteString("| Creature | Hunting level | Combat level | Kills | Hunting XP a kill |\n|---|---|---|---|---|\n")
	for _, o := range c.Hunting.Options {
		kills := strconv.Itoa(o.MinKills)
		if o.MaxKills > o.MinKills {
			kills += "–" + strconv.Itoa(o.MaxKills)
		}
		fmt.Fprintf(&b, "| [%s](%s) | %d | %d | %s | %d |\n", o.Creature.Name, CreaturePage(o.Creature.ID),
			o.HuntingLevel, o.CombatLevel, kills, hunting.XPFor(o.Creature))
	}
	return b.String()
}

// HuntingPointsMarkdown is the wiki's table of Hunt points: what a task gives and a skip costs.
func (c *Content) HuntingPointsMarkdown() string {
	h := c.Hunting
	var b strings.Builder
	b.WriteString("| | Hunt points |\n|---|---|\n")
	fmt.Fprintf(&b, "| Finishing a task | %d |\n", h.PerTask)
	fmt.Fprintf(&b, "| Finishing every %s task in a row, instead | %d |\n", ordinal(h.StreakEvery), h.StreakTask)
	fmt.Fprintf(&b, "| Skipping a task (resets the streak) | −%d |\n", h.SkipCost)
	return b.String()
}

// ordinal is n as "1st", "2nd", "3rd", "10th".
func ordinal(n int) string {
	suffix := "th"
	if n%100 < 11 || n%100 > 13 {
		switch n % 10 {
		case 1:
			suffix = "st"
		case 2:
			suffix = "nd"
		case 3:
			suffix = "rd"
		}
	}
	return strconv.Itoa(n) + suffix
}

// WikiFoodPage is the wiki page with the food table.
const WikiFoodPage = "cooking.md"

const (
	foodStart = "<!-- food-table: generated from data/items.json by dataval -emit-wiki. Don't edit by hand. -->"
	foodEnd   = "<!-- /food-table -->"
)

// FoodMarkdown is the wiki's table of everything you can eat and how much it heals.
func (c *Content) FoodMarkdown() string {
	var b strings.Builder
	b.WriteString("| Food | Heals |\n|---|---|\n")
	for _, d := range c.Items.All() {
		if d.Food != nil {
			fmt.Fprintf(&b, "| %s | %d |\n", d.Name, d.Food.Heal)
		}
	}
	return b.String()
}

// gatheringSkills are the skills with nodes, in data/skills.json order.
func (c *Content) gatheringSkills() []string {
	var out []string
	for _, s := range c.Skills {
		for _, n := range c.Nodes.All() {
			if n.SkillID == s.ID {
				out = append(out, s.ID)
				break
			}
		}
	}
	return out
}

func gatheringMarkers(skill string) (start, end string) {
	return "<!-- gathering-tables: generated from data/nodes/" + skill + ".json and data/items.json by dataval -emit-wiki. Don't edit by hand. -->",
		"<!-- /gathering-tables -->"
}

// GatheringMarkdown is a gathering skill's tables for the wiki: where to gather (each node's level,
// XP and finds) and the tools (level and speed), if it has any: herbs are picked by hand.
func (c *Content) GatheringMarkdown(skill string) string {
	var b strings.Builder
	b.WriteString("| Where | Level | XP | You get |\n|---|---|---|---|\n")
	for _, n := range c.Nodes.All() {
		if n.SkillID != skill {
			continue
		}
		var gets []string
		for _, g := range n.Gives {
			name := g.Def.Name
			if g.Qty > 1 {
				name = fmt.Sprintf("%d × %s", g.Qty, name)
			}
			switch share := g.Weight * 100 / max(1, n.TotalWeight); {
			case len(n.Gives) == 1:
			case share < 5:
				name += " (rare)"
			case share < 25:
				name += " (uncommon)"
			}
			gets = append(gets, name)
		}
		fmt.Fprintf(&b, "| %s | %d | %d | %s |\n", n.Name, n.Level, n.XP, strings.Join(gets, ", "))
	}
	tools := false
	for _, d := range c.Items.All() {
		if d.Tool == nil || d.Tool.Skill != skill {
			continue
		}
		if !tools {
			// Skills gathered by hand (Herbology) have no tools, and no table.
			b.WriteString("\n| Tool | Level | Speed |\n|---|---|---|\n")
			tools = true
		}
		fmt.Fprintf(&b, "| %s | %d | %s |\n", d.Name, d.Tool.Level, speedWords(d.Tool.SpeedPct))
	}
	return b.String()
}

// StaleWiki lists the generated wiki files that don't match data/ (relative to wiki/).
func (c *Content) StaleWiki(wikiDir string) ([]string, error) {
	files, err := c.WikiFiles(wikiDir)
	if err != nil {
		return nil, err
	}
	var stale []string
	for name, want := range files {
		have, err := os.ReadFile(filepath.Join(wikiDir, name))
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(have, want) {
			stale = append(stale, name)
		}
	}
	return stale, nil
}

// EmitWiki rewrites the generated parts of the wiki pages in wikiDir. It returns the files it
// changed.
func (c *Content) EmitWiki(wikiDir string) ([]string, error) {
	stale, err := c.StaleWiki(wikiDir)
	if err != nil || len(stale) == 0 {
		return nil, err
	}
	files, err := c.WikiFiles(wikiDir)
	if err != nil {
		return nil, err
	}
	for _, name := range stale {
		if err := os.WriteFile(filepath.Join(wikiDir, name), files[name], 0o644); err != nil {
			return nil, err
		}
	}
	return stale, nil
}

// replaceBetween replaces what's between the start and end marker lines with body.
func replaceBetween(doc []byte, start, end, body string) ([]byte, error) {
	s := bytes.Index(doc, []byte(start+"\n"))
	if s < 0 {
		return nil, fmt.Errorf("no %q line", start)
	}
	from := s + len(start) + 1
	e := bytes.Index(doc[from:], []byte(end))
	if e < 0 {
		return nil, fmt.Errorf("no %q after %q", end, start)
	}
	out := append([]byte(nil), doc[:from]...)
	out = append(out, body...)
	return append(out, doc[from+e:]...), nil
}

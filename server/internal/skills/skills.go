// Package skills is a player's XP and levels in every skill (docs/design/progression.md,
// docs/design/skills.md). XP is stored per skill; levels are always worked out from it with the curve
// in data/progression.json (progression.Table), so the curve can be retuned without losing anyone's
// progress.
//
// A Catalog is the skill list from data/skills.json and the XP table, shared read-only by every
// region. A Set is one player's XP, owned by the region's tick goroutine like the rest of the player.
// Other systems (gathering, combat, quests) grant XP through the region (Region.GrantXP), which sends
// the player xp_gained and level_up; equip requirements and node levels ask Set.LevelOf.
package skills

import (
	"fmt"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/progression"
)

// Catalog is the skills in data/skills.json, in file order, with the XP table. A skill's index in
// the catalog is what the protocol sends (skills, xp_gained, level_up): the client has the same
// skills.json, and the content hash in hello makes sure of it.
type Catalog struct {
	ids   []string
	index map[string]int
	table *progression.Table
}

// MaxSkills is how many skills the protocol can carry (skills.xp is list<u32, 64>, the skill fields
// are u8).
const MaxSkills = 64

// NewCatalog makes a catalog of these skill ids, in order, using table for levels.
func NewCatalog(ids []string, table *progression.Table) (*Catalog, error) {
	switch {
	case table == nil:
		return nil, fmt.Errorf("skills: no XP table")
	case len(ids) == 0 || len(ids) > MaxSkills:
		return nil, fmt.Errorf("skills: %d skills, want 1..%d", len(ids), MaxSkills)
	case table.MaxLevel > 255:
		return nil, fmt.Errorf("skills: max level %d doesn't fit level_up.level (u8)", table.MaxLevel)
	case table.MaxXP > 1<<32-1:
		return nil, fmt.Errorf("skills: max XP %d doesn't fit the protocol's u32", table.MaxXP)
	}
	c := &Catalog{ids: append([]string(nil), ids...), index: make(map[string]int, len(ids)), table: table}
	for i, id := range ids {
		if _, dup := c.index[id]; dup {
			return nil, fmt.Errorf("skills: duplicate skill %q", id)
		}
		c.index[id] = i
	}
	return c, nil
}

// Len is how many skills there are.
func (c *Catalog) Len() int { return len(c.ids) }

// ID is the id of skill i.
func (c *Catalog) ID(i int) string { return c.ids[i] }

// Index is the index of a skill id, or false if there's no such skill.
func (c *Catalog) Index(id string) (int, bool) {
	i, ok := c.index[id]
	return i, ok
}

// Table is the XP table.
func (c *Catalog) Table() *progression.Table { return c.table }

// Set is one player's XP in every skill, with the levels it gives. The zero Set is unusable: make
// one with NewSet.
type Set struct {
	cat    *Catalog
	xp     []int64
	levels []uint8
}

// NewSet makes a set with 0 XP (level 1) in every skill.
func NewSet(c *Catalog) Set {
	s := Set{cat: c, xp: make([]int64, c.Len()), levels: make([]uint8, c.Len())}
	for i := range s.levels {
		s.levels[i] = 1
	}
	return s
}

// Load sets XP from a saved character, by skill id. Skills it doesn't name stay at 0; ids that
// aren't skills any more are ignored (the database keeps them). XP is clamped to 0..MaxXP.
func (s *Set) Load(saved map[string]int64) {
	for id, xp := range saved {
		if i, ok := s.cat.Index(id); ok {
			s.xp[i] = min(max(xp, 0), s.cat.table.MaxXP)
			s.levels[i] = uint8(s.cat.table.LevelForXP(s.xp[i]))
		}
	}
}

// Catalog is the set's skill list.
func (s *Set) Catalog() *Catalog { return s.cat }

// XP is the total XP in skill i.
func (s *Set) XP(i int) int64 { return s.xp[i] }

// Level is the level in skill i.
func (s *Set) Level(i int) int { return int(s.levels[i]) }

// LevelOf is the level in the skill with this id, or false if there's no such skill. Other systems
// use it for requirements ("Strength 5 to wield this").
func (s *Set) LevelOf(id string) (int, bool) {
	i, ok := s.cat.Index(id)
	if !ok {
		return 0, false
	}
	return int(s.levels[i]), true
}

// Total is the total level: the sum of every skill's level.
func (s *Set) Total() int {
	n := 0
	for _, l := range s.levels {
		n += int(l)
	}
	return n
}

// AppendXP appends every skill's XP, in catalog order, as the protocol's u32 (skills.xp).
func (s *Set) AppendXP(dst []uint32) []uint32 {
	for _, xp := range s.xp {
		dst = append(dst, uint32(xp))
	}
	return dst
}

// Saved is the set's XP by skill id, for saving. It allocates a new map.
func (s *Set) Saved() map[string]int64 {
	out := make(map[string]int64, len(s.xp))
	for i, xp := range s.xp {
		out[s.cat.ids[i]] = xp
	}
	return out
}

// Gain is what a grant did.
type Gain struct {
	Skill int
	// Amount is the XP actually added: less than asked at the XP cap, 0 if nothing changed.
	Amount int64
	// XP is the skill's new total.
	XP int64
	// From and To are the levels before and after. To > From is a level-up (maybe several levels).
	From, To int
}

// LevelledUp reports whether the grant raised the level.
func (g Gain) LevelledUp() bool { return g.To > g.From }

// Grant adds amount XP to skill i, capped at the table's MaxXP. A non-positive amount changes
// nothing.
func (s *Set) Grant(i int, amount int64) Gain {
	old := s.xp[i]
	s.xp[i] = s.cat.table.AddXP(old, amount)
	from := int(s.levels[i])
	to := from
	if s.xp[i] != old {
		to = s.cat.table.LevelForXP(s.xp[i])
		s.levels[i] = uint8(to)
	}
	return Gain{Skill: i, Amount: s.xp[i] - old, XP: s.xp[i], From: from, To: to}
}

// Raise lifts skill i's XP to at least xp (a starting level, such as Hitpoints 10), and reports
// whether it changed. XP is never lowered.
func (s *Set) Raise(i int, xp int64) bool {
	xp = min(xp, s.cat.table.MaxXP)
	if s.xp[i] >= xp {
		return false
	}
	s.xp[i] = xp
	s.levels[i] = uint8(s.cat.table.LevelForXP(xp))
	return true
}

package item

import (
	"fmt"
	"slices"
)

// RenameFile is one versioned set of item renames in data/items.json (renames): saved items with an
// id in Items move to the new id when they're loaded (ADR 0021).
type RenameFile struct {
	Version int `json:"version"`
	// Items maps an old id to the id it becomes.
	Items map[string]string `json:"items"`
}

// buildRenames checks the renames. Versions count up from 1; each renames at least one item, to an
// item that exists, and within a version nothing is renamed twice (an id it renames to isn't one it
// renames from). The old ids may be gone from the data, or reused by new items: a save records the
// rename version it was written at, so an old save's id is never mistaken for the new item's.
func (c *Catalog) buildRenames(fs []RenameFile) []error {
	var problems []error
	bad := func(format string, args ...any) {
		problems = append(problems, fmt.Errorf("items.json: renames: "+format, args...))
	}
	for i, rf := range fs {
		if rf.Version != i+1 {
			bad("renames[%d] has version %d; versions count up from 1 with no gaps", i, rf.Version)
		}
		if len(rf.Items) == 0 {
			bad("version %d renames nothing", rf.Version)
		}
		from := make([]string, 0, len(rf.Items))
		for k := range rf.Items {
			from = append(from, k)
		}
		slices.Sort(from)
		for _, old := range from {
			to := rf.Items[old]
			switch {
			case !idPattern.MatchString(old):
				bad("version %d: bad id %q", rf.Version, old)
			case c.byID[to] == nil:
				bad("version %d: %q becomes %q, which isn't an item", rf.Version, old, to)
			case old == to:
				bad("version %d: %q becomes itself", rf.Version, old)
			case rf.Items[to] != "":
				bad("version %d: %q becomes %q, which this version renames too", rf.Version, old, to)
			}
		}
		c.renames = append(c.renames, rf.Items)
	}
	return problems
}

// RenameVersion is the latest rename version (0 if there are none): what every save is written at.
func (c *Catalog) RenameVersion() int { return len(c.renames) }

// renamed is id after every rename since version from.
func (c *Catalog) renamed(id string, from int) string {
	for _, m := range c.renames[from:] {
		if to, ok := m[id]; ok {
			id = to
		}
	}
	return id
}

// checkRenameVersion refuses a save written at a rename version the data doesn't have.
func (c *Catalog) checkRenameVersion(what string, v int) error {
	if v < 0 || v > len(c.renames) {
		return fmt.Errorf("item: saved %s: rename version %d, but the data has %d", what, v, len(c.renames))
	}
	return nil
}

// NewBank is an empty bank, for a character that has never saved one. It's at the latest rename
// version, like a loaded bank, so what goes in it is never renamed again.
func (c *Catalog) NewBank() *Bank { return &Bank{ids: len(c.renames)} }

// Package drops is the creature drop tables from data/drops/ (docs/architecture/content-pipeline.md,
// "Drop tables"; docs/design/items-and-bank.md, "Drops and ground items"): what a creature always
// drops, and the weighted rolls on top, with quantity ranges and rare entries at 1 in N.
//
// The package holds no state and has no randomness of its own: Roll takes the region's seeded random
// numbers, so a kill is repeatable in tests and the statistics are tested directly. The region turns
// each drop into ground items through the item module (item.Spawn, reason loot).
package drops

import (
	"bytes"
	"encoding/json"
	"fmt"
	"regexp"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
)

// RareOneIn is where rare starts: a drop that comes at most once in this many kills, on average, is
// rare. Rare drops are announced to the killer and get an audit row (items-and-bank.md).
const RareOneIn = 100

// Limits on a table.
const (
	MaxRolls   = 10
	MaxOutOf   = 1_000_000
	MaxEntries = 64
)

// File is one data/drops/<id>.json.
type File struct {
	ID string `json:"id"`
	// Always is dropped on every kill.
	Always []EntryFile `json:"always"`
	// Rolls is how many times Table is rolled on each kill (0 if it's empty).
	Rolls int `json:"rolls"`
	// OutOf is what the weights in Table add up to: an entry with weight w comes on w in OutOf rolls.
	OutOf int         `json:"out_of"`
	Table []EntryFile `json:"table"`
}

// EntryFile is one line of a table: an item and how many, or nothing.
type EntryFile struct {
	Item    string `json:"item,omitempty"`
	Nothing bool   `json:"nothing,omitempty"`
	Qty     Qty    `json:"qty"`
	// Weight is only for Table entries (not Always).
	Weight int `json:"weight,omitempty"`
}

// Qty is a quantity in a file: a number, or [min, max] (each equally likely).
type Qty struct{ Min, Max int32 }

// UnmarshalJSON reads 3 or [1, 4].
func (q *Qty) UnmarshalJSON(b []byte) error {
	b = bytes.TrimSpace(b)
	if len(b) > 0 && b[0] == '[' {
		var r []int32
		if err := json.Unmarshal(b, &r); err != nil {
			return err
		}
		if len(r) != 2 {
			return fmt.Errorf("a quantity range is [min, max], got %d numbers", len(r))
		}
		q.Min, q.Max = r[0], r[1]
		return nil
	}
	var n int32
	if err := json.Unmarshal(b, &n); err != nil {
		return err
	}
	q.Min, q.Max = n, n
	return nil
}

// Entry is a checked table line. Def is nil for nothing.
type Entry struct {
	Def      *item.Def
	Min, Max int32
	// Weight is out of the table's OutOf (0 for an Always entry).
	Weight int
	// Rare: on average it comes once in RareOneIn kills or fewer (Rolls × Weight / OutOf <= 1/100).
	Rare bool
}

// Table is one creature drop table.
type Table struct {
	ID     string
	Always []Entry
	Rolls  int
	OutOf  int
	Table  []Entry
	// upTo[i] is the total weight of Table[0..i]: a roll r in [0, OutOf) picks the first i with
	// r < upTo[i].
	upTo []int
}

// Drop is one rolled drop: Qty of Def, and whether it's a rare one.
type Drop struct {
	Def  *item.Def
	Qty  int32
	Rare bool
}

// Rand is the random numbers a roll uses: the region's seeded *rand.Rand.
type Rand interface {
	IntN(n int) int
}

// Roll appends one kill's drops to out (pass a reused buffer's out[:0]): every Always entry, then
// Rolls picks from Table, skipping nothing. Quantities are picked evenly in each entry's range.
func (t *Table) Roll(rng Rand, out []Drop) []Drop {
	if t == nil {
		return out
	}
	for i := range t.Always {
		out = append(out, t.Always[i].drop(rng))
	}
	for range t.Rolls {
		if e := t.Pick(rng.IntN(t.OutOf)); e.Def != nil {
			out = append(out, e.drop(rng))
		}
	}
	return out
}

// RollRare is Roll with every roll landing on the table's rarest entry (the lowest weight; the first
// of those): a dev aid for seeing a rare drop without 100 kills. A table with no item entries rolls
// as usual.
func (t *Table) RollRare(rng Rand, out []Drop) []Drop {
	if t == nil {
		return out
	}
	rarest := -1
	for i, e := range t.Table {
		if e.Def != nil && (rarest < 0 || e.Weight < t.Table[rarest].Weight) {
			rarest = i
		}
	}
	if rarest < 0 {
		return t.Roll(rng, out)
	}
	for i := range t.Always {
		out = append(out, t.Always[i].drop(rng))
	}
	for range t.Rolls {
		out = append(out, t.Table[rarest].drop(rng))
	}
	return out
}

// Pick is the table entry for a roll in [0, OutOf).
func (t *Table) Pick(roll int) Entry {
	lo, hi := 0, len(t.upTo)-1
	for lo < hi {
		mid := (lo + hi) / 2
		if roll < t.upTo[mid] {
			hi = mid
		} else {
			lo = mid + 1
		}
	}
	return t.Table[lo]
}

func (e *Entry) drop(rng Rand) Drop {
	qty := e.Min
	if e.Max > e.Min {
		qty += int32(rng.IntN(int(e.Max-e.Min) + 1))
	}
	return Drop{Def: e.Def, Qty: qty, Rare: e.Rare}
}

// Catalog is every drop table, by id.
type Catalog struct {
	all  []*Table
	byID map[string]*Table
}

// NamedFile is a drop table file with its path relative to data/.
type NamedFile struct {
	Name string
	File File
}

var idPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,47}$`)

// NewCatalog checks every table against the items: each item exists, each quantity is possible, and
// the weights add up to out_of.
func NewCatalog(files []NamedFile, items *item.Catalog) (*Catalog, []error) {
	var problems []error
	c := &Catalog{byID: map[string]*Table{}}
	for _, nf := range files {
		f := nf.File
		bad := func(format string, args ...any) {
			problems = append(problems, fmt.Errorf("%s: "+format, append([]any{nf.Name}, args...)...))
		}
		switch {
		case !idPattern.MatchString(f.ID):
			bad("bad id %q (lower-case letters, digits, underscores)", f.ID)
			continue
		case nf.Name != "drops/"+f.ID+".json":
			bad("id %q doesn't match the file name", f.ID)
		case c.byID[f.ID] != nil:
			bad("duplicate id %q", f.ID)
			continue
		}
		t := &Table{ID: f.ID, Rolls: f.Rolls, OutOf: f.OutOf}
		entry := func(where string, ef EntryFile, weighted bool) (Entry, bool) {
			var e Entry
			if weighted {
				if ef.Weight < 1 {
					bad("%s: weight must be at least 1, got %d", where, ef.Weight)
					return e, false
				}
				e.Weight = ef.Weight
			} else if ef.Weight != 0 {
				bad("%s: only table entries have a weight", where)
				return e, false
			}
			if ef.Nothing {
				if !weighted || ef.Item != "" || ef.Qty != (Qty{}) {
					bad("%s: nothing is a table entry with only a weight", where)
					return e, false
				}
				return e, true
			}
			def := items.Get(ef.Item)
			if def == nil {
				bad("%s: unknown item %q", where, ef.Item)
				return e, false
			}
			limit := int32(item.MaxStack)
			if !def.Stackable {
				limit = item.InventorySize // each one lands as its own ground item
			}
			if ef.Qty.Min < 1 || ef.Qty.Max < ef.Qty.Min || ef.Qty.Max > limit {
				bad("%s: %q quantity must be 1..%d (a number, or [min, max] with min <= max), got %d..%d",
					where, ef.Item, limit, ef.Qty.Min, ef.Qty.Max)
				return e, false
			}
			e.Def, e.Min, e.Max = def, ef.Qty.Min, ef.Qty.Max
			return e, true
		}
		for i, ef := range f.Always {
			if e, ok := entry(fmt.Sprintf("always[%d]", i), ef, false); ok {
				t.Always = append(t.Always, e)
			}
		}
		if len(f.Table) > MaxEntries {
			bad("at most %d table entries, got %d", MaxEntries, len(f.Table))
		}
		total := 0
		for i, ef := range f.Table {
			if e, ok := entry(fmt.Sprintf("table[%d]", i), ef, true); ok {
				t.Table = append(t.Table, e)
				total += e.Weight
				t.upTo = append(t.upTo, total)
			}
		}
		switch {
		case len(f.Table) == 0 && (f.Rolls != 0 || f.OutOf != 0):
			bad("rolls and out_of are only for a table: leave them out")
		case len(f.Table) == 0:
		case f.Rolls < 1 || f.Rolls > MaxRolls:
			bad("rolls must be 1..%d, got %d", MaxRolls, f.Rolls)
		case f.OutOf < 1 || f.OutOf > MaxOutOf:
			bad("out_of must be 1..%d, got %d", MaxOutOf, f.OutOf)
		case total != f.OutOf && len(t.Table) == len(f.Table):
			bad("the table's weights add up to %d, not out_of (%d): add a nothing entry for the rest", total, f.OutOf)
		}
		if len(f.Always) == 0 && len(f.Table) == 0 {
			bad("drops nothing: give it always or a table")
		}
		for i := range t.Table {
			e := &t.Table[i]
			e.Rare = e.Def != nil && f.OutOf > 0 && int64(f.Rolls)*int64(e.Weight)*RareOneIn <= int64(f.OutOf)
		}
		c.all = append(c.all, t)
		c.byID[t.ID] = t
	}
	return c, problems
}

// Get returns the table with this id, or nil.
func (c *Catalog) Get(id string) *Table {
	if c == nil {
		return nil
	}
	return c.byID[id]
}

// All is every table, in file order.
func (c *Catalog) All() []*Table {
	if c == nil {
		return nil
	}
	return c.all
}

// Chance is how often an entry comes per kill on average, as kills per drop: 100 for 1 in 100. It's
// OutOf / (Rolls × Weight), and 1 for an Always entry.
func (t *Table) Chance(e Entry) float64 {
	if e.Weight == 0 {
		return 1
	}
	return float64(t.OutOf) / float64(t.Rolls*e.Weight)
}

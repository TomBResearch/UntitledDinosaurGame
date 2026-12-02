package region

import (
	"strings"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/drops"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/persist"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// Drop tables (docs/architecture/world-server.md, "Drop tables"). A creature that dies rolls its
// table (data/drops/) with the region's seeded random numbers, and every drop lands through loot for
// the player who did the most damage. A rare drop (1 in 100 kills or rarer) is also announced to that
// player (rare_drop) and audited: a row in the database's rare_drops table, written off the tick by
// the saver.

// RareDropLog takes rare drop audit rows off the tick (persist.Saver). RecordRareDrop must never
// block or wait for the database.
type RareDropLog interface {
	RecordRareDrop(persist.RareDrop)
}

// dropLoot rolls a dead creature's drop table for owner, the key of the player who did the most
// damage (who may have left since).
func (r *Region) dropLoot(owner string, e *entity) {
	def := e.creature.def
	if def.Drops == nil {
		return
	}
	killer := r.playerByKey(owner)
	if killer != nil && killer.devLucky {
		killer.devLucky = false
		r.drops = def.Drops.RollRare(r.rng, r.drops[:0])
	} else {
		r.drops = def.Drops.Roll(r.rng, r.drops[:0])
	}
	for _, d := range r.drops {
		_ = r.loot(owner, e.pos, d.Def, d.Qty) // drop tables are checked: never invalid
		if d.Rare {
			r.rareDrop(owner, killer, def.ID, d)
		}
	}
}

// rareDrop announces a rare drop to its owner, if they're here, and audits it if they're a saved
// character (dev players are never saved, so they leave no rows).
func (r *Region) rareDrop(owner string, killer *entity, creature string, d drops.Drop) {
	r.Stats.RareDrops++
	if killer != nil {
		r.mRareDrop = proto.RareDrop{ItemID: d.Def.ID, Qty: uint32(d.Qty)}
		killer.out = mustAppend(killer.out, &r.mRareDrop)
	}
	character, ok := strings.CutPrefix(owner, "c:")
	if !ok || r.cfg.RareDrops == nil {
		return
	}
	r.cfg.RareDrops.RecordRareDrop(persist.RareDrop{CharacterID: character, Item: d.Def.ID, Qty: d.Qty,
		Creature: creature, Region: r.id})
}

// playerByKey is the player in the region with this owner key (ownerKey), or nil.
func (r *Region) playerByKey(key string) *entity {
	for i := range r.ents {
		if p := &r.ents[i]; p.id != 0 && p.kind == proto.EntityKindPlayer && p.key == key {
			return p
		}
	}
	return nil
}

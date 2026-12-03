package region

import (
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/navmesh"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// Ranged attacks (docs/architecture/world-server.md, "Ranged"; the rules are docs/design/combat.md,
// "Ranged"). A player wielding a ranged weapon attacks from up to its RangeM (3D) once the navmesh
// shows a clear line to the target, and each attack fires one of the ammo worn in the ammo slot. The
// weapon fires ammo only up to its AmmoTier. A fired shot is used up, but Rules.RecoverPct in 100
// land under the target, seen only by the shooter: they join the shooter's pile of that ammo there
// (within Rules.PileM) if there is one, so a fight leaves one pile per kind of shot.
//
// An ability that fires (key 2's knockback shot, M5's Voodoo task) checks ammoReady, fires with loose
// (one ammo used, the projectile drawn), applies its own effect, then calls landShot with the shot.

// reach is how close e must be to its target to attack it, and whether it also needs line of sight
// (a ranged weapon).
func (r *Region) reach(e *entity) (metres float64, ranged bool) {
	if e.creature == nil {
		if w := e.items.Weapon(); w != nil && w.Ranged() {
			return w.RangeM, true
		}
	}
	return r.cfg.Combat.MeleeRange, false
}

// lineOfSight reports whether nothing stands between a and t: the straight line between them crosses
// no edge of the navmesh (a wall, a rock, the river bank).
func (r *Region) lineOfSight(a, t *entity) bool {
	hit, ok := r.mesh.Raycast(a.pos, t.pos)
	return ok && !hit.Blocked
}

// ammoReady reports whether player e can fire their weapon: always for melee; for a ranged weapon,
// only with ammo worn that's no better than it fires. If not, they're told why (ranged_message) and
// stop attacking.
func (r *Region) ammoReady(e *entity) bool {
	w := e.items.Weapon()
	if e.creature != nil || w == nil || !w.Ranged() {
		return true
	}
	worn := e.items.Equipped(item.Ammo)
	switch {
	case worn.Empty():
		r.Stats.NoAmmo++
		r.rangedMessage(e, proto.RangedNoteNoAmmo, "")
	case worn.Def.Ammo.Tier > w.AmmoTier:
		r.Stats.AmmoTooStrong++
		r.rangedMessage(e, proto.RangedNoteAmmoTooStrong, worn.Def.ID)
	default:
		return true
	}
	r.loseTarget(e)
	return false
}

// loose fires one of e's worn ammo at t: it leaves the ammo slot (the caller now holds it, and must
// landShot it), and everyone who can see e is told (projectile). It's false, with nothing fired, if
// e's ammo isn't ready (ammoReady).
func (r *Region) loose(e, t *entity) (item.Stack, bool) {
	if !r.ammoReady(e) {
		return item.Stack{}, false
	}
	shot, err := e.items.FireAmmo()
	if err != nil {
		return item.Stack{}, false // ammoReady checked there's some
	}
	r.Stats.ShotsFired++
	if e.items.Equipped(item.Ammo).Empty() {
		r.itemsChanged(e) // the last one: what they're wearing changed
	} else {
		inv, equip := e.items.TakeDirty()
		r.sendItems(e, inv, equip, false) // only the count changed: just them
	}
	r.mProjectile = proto.Projectile{Source: uint32(e.id), Target: uint32(t.id), ItemID: shot.Def.ID}
	r.broadcast(e, &r.mProjectile)
	return shot, true
}

// landShot ends a fired shot: Rules.RecoverPct in 100 land at pos (under the target) for e to pick up,
// added to e's pile of that ammo within Rules.PileM if there is one (which then lasts the ground item
// time again); the rest are used up.
func (r *Region) landShot(e *entity, pos navmesh.Vec3, shot item.Stack) {
	rules := r.cfg.Combat
	if shot.Empty() {
		return
	}
	if r.rng.IntN(100) >= rules.RecoverPct {
		item.Despawn(&shot, item.ReasonFired, r.cfg.Ledger)
		return
	}
	r.Stats.ShotsRecovered++
	if g := r.pileAt(e.key, shot.Def, pos); g != nil && int64(g.ground.Qty)+int64(shot.Qty) <= int64(item.MaxStack) {
		g.ground.Qty += shot.Qty
		g.expires = r.tick + r.cfg.GroundTicks
		r.grid.forWatchers(r, g, func(w *entity) { r.sendEnter(w, g) }) // the new count
		return
	}
	r.land(shot, pos, e.key)
}

// pileAt finds owner's ground item of d within Rules.PileM (XZ) of pos, in pos's grid cell, or nil.
func (r *Region) pileAt(owner string, d *item.Def, pos navmesh.Vec3) *entity {
	reach := r.cfg.Combat.PileM
	for _, idx := range r.grid.cells[r.grid.cellOf(pos)] {
		g := &r.ents[idx]
		if g.kind != proto.EntityKindGroundItem || g.owner != owner || g.ground.Def != d {
			continue
		}
		if dx, dz := g.pos.X-pos.X, g.pos.Z-pos.Z; dx*dx+dz*dz <= reach*reach {
			return g
		}
	}
	return nil
}

func (r *Region) rangedMessage(e *entity, note proto.RangedNote, itemID string) {
	r.mRangedMsg = proto.RangedMessage{Note: note, ItemID: itemID}
	e.out = mustAppend(e.out, &r.mRangedMsg)
}

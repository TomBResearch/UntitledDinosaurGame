package region

import (
	"errors"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/navmesh"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// Ground items (docs/design/items-and-bank.md, "Drops and ground items"). Each is an entity of kind
// ground_item holding one stack, owned by a player (their key) and seen only by them, until it's
// picked up or Config.GroundTicks pass and it disappears. They're never saved: a restart loses them.
//
// New ground items wait in r.landing until placeGround puts them in the world, once per tick after
// movement: making an entity can grow r.ents, which mustn't happen while a step holds pointers into
// it (an intent's player, or a loop over every entity).

// landing is a ground item waiting to be placed.
type landing struct {
	stack item.Stack
	pos   navmesh.Vec3
	owner string
}

// dropItem drops the whole stack in the player's inventory slot where they stand.
func (r *Region) dropItem(e *entity, slot int) error {
	st, err := e.items.Drop(slot)
	if err != nil {
		return err
	}
	r.Stats.ItemsDropped++
	r.land(st, e.pos, e.key)
	return nil
}

// loot puts a creature's drop on the ground at pos (on the navmesh) for owner, the key of the player
// who did the most damage (even if they've since left): only they see it, for the ground item time
// (docs/design/items-and-bank.md). It's the hook a dying creature calls for each item it drops (each
// line its drop table rolls, once drop tables exist); an item that doesn't stack lands as qty
// separate items. Rare-drop announcements and audit rows come with drop tables.
func (r *Region) loot(owner string, pos navmesh.Vec3, d *item.Def, qty int32) error {
	if d == nil || qty < 1 {
		return item.ErrInvalid
	}
	n, each := int32(1), qty
	if !d.Stackable {
		n, each = qty, 1
	}
	for range n {
		st, err := item.Spawn(d, each, item.ReasonLoot, nil)
		if err != nil {
			return err
		}
		r.Stats.ItemsLooted++
		r.land(st, pos, owner)
	}
	return nil
}

func (r *Region) land(st item.Stack, pos navmesh.Vec3, owner string) {
	r.landing = append(r.landing, landing{stack: st, pos: dequantise(quantise(pos)), owner: owner})
}

// placeGround puts every waiting ground item in the world; its owner, if they're in view, gets
// ground_item.
func (r *Region) placeGround() {
	for i := range r.landing {
		l := &r.landing[i]
		g := r.alloc()
		g.kind = proto.EntityKindGroundItem
		g.pos = l.pos
		g.ground = l.stack
		g.owner = l.owner
		g.expires = r.tick + r.cfg.GroundTicks
		r.grid.insert(r, g)
		l.stack = item.Stack{}
	}
	r.landing = r.landing[:0]
}

// groundIntent handles ground_take: walk to the item, then pick it up.
func (r *Region) groundIntent(e *entity, m *proto.GroundTake) {
	if !e.itemTokens.take(r.cfg.ItemLimit, r.tick, r.ticksPerMinute) {
		r.Stats.ItemRateLimited++
		r.invalid(e)
		return
	}
	id := EntityID(m.Entity)
	g := r.get(id)
	switch {
	case g == nil:
		// It may have disappeared since the client saw it.
		r.refuseItem(e, proto.ItemRefused{Reason: proto.ItemRefusalGone})
	case g.kind != proto.EntityKindGroundItem || g.owner != e.key:
		// Not an item, or one this player can't see.
		r.Stats.ItemInvalid++
		r.invalid(e)
	default:
		r.approach(e, goal{kind: goalTake, target: id}, g.pos)
	}
}

// take picks up a ground item the player is in reach of: all of it, if their inventory has room.
func (r *Region) take(e *entity, id EntityID) {
	g := r.get(id)
	if g == nil || g.kind != proto.EntityKindGroundItem || g.owner != e.key {
		r.refuseItem(e, proto.ItemRefused{Reason: proto.ItemRefusalGone})
		return
	}
	if err := e.items.Take(&g.ground); err != nil {
		if errors.Is(err, item.ErrNoRoom) {
			r.refuseItem(e, proto.ItemRefused{Reason: proto.ItemRefusalNoRoom})
		}
		return // an invalid stack can't be on the ground
	}
	r.Stats.ItemsTaken++
	r.remove(id)
	r.itemsChanged(e)
}

// expireGround removes the ground items whose time is up (a sink: they're gone).
func (r *Region) expireGround(g *entity) {
	item.Despawn(&g.ground, item.ReasonExpired, nil)
	r.Stats.ItemsExpired++
	r.remove(g.id)
}

// canSee reports whether player w may see entity e: everyone sees everything except ground items,
// which only their owner sees.
func canSee(w, e *entity) bool {
	return e.kind != proto.EntityKindGroundItem || w.key == e.owner
}

// ownerKey is what a player's ground items are owned by: their character (so they're still theirs
// after logging back in), or for a dev player (never saved) their name.
func ownerKey(in Input) string {
	if in.Character != "" {
		return "c:" + in.Character
	}
	return "dev:" + in.Name
}

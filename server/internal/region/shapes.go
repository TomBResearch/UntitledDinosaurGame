package region

import (
	"errors"
	"math"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/shape"
)

// Ground shapes (docs/architecture/world-server.md, "Ground shapes"; docs/design/combat.md, "Creatures
// and boss mechanics"). An attack that comes down on an area is cast as a shape: everyone who can see
// whoever cast it is told at once (ground_shape), with the tick it lands, at least MinWarnTicks
// later. On that tick, after movement, the server checks every living player's position against the
// shape and hits each one inside it, through damage (combat.go), so a dash's moment of being unhittable
// and a brace both count. Players who come into view while a shape is showing aren't told about it.

// groundAttack is a cast shape waiting to land.
type groundAttack struct {
	id     uint32
	s      shape.Shape
	land   uint32
	damage int
	// by is the creature that cast it, which is who hit the players it lands on (0: nobody, for the
	// dev command, so nobody gets XP or is fought back).
	by EntityID
}

var (
	errBadShape  = errors.New("region: a ground shape needs valid sizes")
	errShortWarn = errors.New("region: a ground shape must show for at least the minimum warning")
)

// castShape shows s to everyone who can see from (the caster) and lands it warn ticks from now for
// damage on everyone in it. by is who the hit comes from (0: nobody), and attack its attack's id in
// by's data ("" for none): the client shows by making that attack. It returns the shape's id.
func (r *Region) castShape(from *entity, by EntityID, attack string, s shape.Shape, warn uint32, damage int) (uint32, error) {
	switch {
	case !s.Valid():
		return 0, errBadShape
	case warn < r.cfg.Abilities.MinWarnTicks:
		return 0, errShortWarn
	}
	r.nextShapeID++
	if r.nextShapeID == 0 {
		r.nextShapeID = 1
	}
	g := groundAttack{id: r.nextShapeID, s: s, land: r.tick + warn, damage: damage, by: by}
	r.shapes = append(r.shapes, g)
	r.Stats.ShapesCast++
	facing := math.Mod(s.Facing*180/math.Pi*100, 36000)
	if facing < 0 {
		facing += 36000
	}
	r.mShape = proto.GroundShape{ID: g.id, Kind: proto.ShapeKind(s.Kind), Origin: quantise(s.Origin),
		Facing: uint16(math.Round(facing)) % 36000, Radius: cmU16(s.Radius), Inner: cmU16(s.Inner),
		Angle: uint16(math.Round(s.AngleDeg)), Length: cmU16(s.Length), Width: cmU16(s.Width), LandTick: g.land,
		Source: uint32(by), Attack: attack}
	r.broadcast(from, &r.mShape)
	return g.id, nil
}

// landShapes lands every shape due this tick. It runs at the start of the fight step, after movement,
// so it sees where everyone is on the tick it lands.
func (r *Region) landShapes() {
	if len(r.shapes) == 0 {
		return
	}
	kept := r.shapes[:0]
	for _, g := range r.shapes {
		if g.land > r.tick {
			kept = append(kept, g)
			continue
		}
		r.Stats.ShapesLanded++
		src := r.get(g.by)
		if src != nil && src.dead {
			src = nil
		}
		for i := range r.ents {
			p := &r.ents[i]
			if p.id == 0 || p.kind != proto.EntityKindPlayer || p.dead || !g.s.Contains(p.pos) {
				continue
			}
			r.Stats.ShapeHits++
			r.inCombat(p)
			r.damage(p, src, g.damage)
		}
	}
	r.shapes = kept
}

// cmU16 is metres as whole centimetres in a u16 (shape sizes are at most shape.MaxSize).
func cmU16(m float64) uint16 { return uint16(min(math.MaxUint16, max(0, math.Round(m*100)))) }

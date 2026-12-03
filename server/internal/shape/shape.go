// Package shape is the geometry of attacks shown on the ground before they land (docs/design/combat.md,
// "Creatures and boss mechanics"): a circle, a cone, a line or a ring, lying flat in XZ. The region
// shows each one for at least ability.Catalog.MinWarnTicks and checks every player's position
// against it on the tick it lands. Positional, with no grid.
package shape

import (
	"fmt"
	"math"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/navmesh"
)

// Kind is a shape's kind. The values match the protocol's ShapeKind (a test checks).
type Kind uint8

const (
	// Circle: everything within Radius of Origin.
	Circle Kind = iota
	// Cone: within Radius of Origin and within Angle/2 of Facing, like a fan.
	Cone
	// Line: a rectangle Length long and Width wide, from Origin towards Facing.
	Line
	// Ring: between Inner and Radius from Origin, safe in the middle.
	Ring
	// NumKinds is how many kinds there are.
	NumKinds
)

var kindIDs = [NumKinds]string{"circle", "cone", "line", "ring"}

func (k Kind) String() string {
	if k < NumKinds {
		return kindIDs[k]
	}
	return fmt.Sprintf("Kind(%d)", uint8(k))
}

// Parse reads a kind's id.
func Parse(id string) (Kind, bool) {
	for i, s := range kindIDs {
		if s == id {
			return Kind(i), true
		}
	}
	return 0, false
}

// Height is how far above or below a shape (metres) someone can be and still be in it, so an attack on
// a ledge doesn't reach the path below.
const Height = 2.0

// Limits on a shape's size, in metres and degrees. They keep it in the protocol's u16 centimetres.
const (
	MaxSize     = 60.0
	MinAngleDeg = 10
	MaxAngleDeg = 360
)

// Shape is one ground shape. Facing is a direction in XZ, as an angle in radians from +X towards +Z
// (cone and line only).
type Shape struct {
	Kind   Kind
	Origin navmesh.Vec3
	Facing float64
	// Radius is a circle's, a cone's or a ring's outer radius; Inner a ring's inner radius.
	Radius, Inner float64
	// AngleDeg is a cone's full width in degrees.
	AngleDeg float64
	// Length and Width are a line's.
	Length, Width float64
}

// Valid reports whether the shape is one the region can send and check: sizes above 0 and at most
// MaxSize, a ring's inner radius inside its outer, and a cone's angle in range.
func (s Shape) Valid() bool {
	in := func(v float64) bool { return v > 0 && v <= MaxSize }
	switch s.Kind {
	case Circle:
		return in(s.Radius)
	case Cone:
		return in(s.Radius) && s.AngleDeg >= MinAngleDeg && s.AngleDeg <= MaxAngleDeg
	case Line:
		return in(s.Length) && in(s.Width)
	case Ring:
		return in(s.Radius) && s.Inner > 0 && s.Inner < s.Radius
	}
	return false
}

// Contains reports whether p is in the shape. The edge counts as in.
func (s Shape) Contains(p navmesh.Vec3) bool {
	if math.Abs(p.Y-s.Origin.Y) > Height {
		return false
	}
	dx, dz := p.X-s.Origin.X, p.Z-s.Origin.Z
	d2 := dx*dx + dz*dz
	switch s.Kind {
	case Circle:
		return d2 <= s.Radius*s.Radius
	case Ring:
		return d2 <= s.Radius*s.Radius && d2 >= s.Inner*s.Inner
	case Cone:
		if d2 > s.Radius*s.Radius {
			return false
		}
		if d2 == 0 || s.AngleDeg >= 360 {
			return true
		}
		diff := math.Abs(math.Remainder(math.Atan2(dz, dx)-s.Facing, 2*math.Pi))
		return diff <= s.AngleDeg/2*math.Pi/180+1e-9
	case Line:
		fx, fz := math.Cos(s.Facing), math.Sin(s.Facing)
		along := dx*fx + dz*fz
		across := -dx*fz + dz*fx
		return along >= 0 && along <= s.Length && math.Abs(across) <= s.Width/2
	}
	return false
}

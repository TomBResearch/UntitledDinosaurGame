package shape

import (
	"math"
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/navmesh"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

func at(x, z float64) navmesh.Vec3 { return navmesh.Vec3{X: x, Y: 1, Z: z} }

func TestKindsMatchTheProtocol(t *testing.T) {
	for k, want := range map[Kind]proto.ShapeKind{Circle: proto.ShapeKindCircle, Cone: proto.ShapeKindCone,
		Line: proto.ShapeKindLine, Ring: proto.ShapeKindRing} {
		if uint8(k) != uint8(want) {
			t.Errorf("%v is %d, the protocol says %d", k, k, want)
		}
		if p, ok := Parse(k.String()); !ok || p != k {
			t.Errorf("%v doesn't parse back", k)
		}
	}
	if _, ok := Parse("square"); ok {
		t.Error("parsed a square")
	}
}

func TestContains(t *testing.T) {
	o := at(10, 10)
	circle := Shape{Kind: Circle, Origin: o, Radius: 3}
	// A 90° cone facing +Z, and a line 8 m long and 2 m wide facing +X.
	cone := Shape{Kind: Cone, Origin: o, Facing: math.Pi / 2, Radius: 5, AngleDeg: 90}
	line := Shape{Kind: Line, Origin: o, Length: 8, Width: 2}
	ring := Shape{Kind: Ring, Origin: o, Radius: 5, Inner: 2}
	cases := []struct {
		name string
		s    Shape
		p    navmesh.Vec3
		in   bool
	}{
		{"circle centre", circle, o, true},
		{"circle edge", circle, at(13, 10), true},
		{"circle just out", circle, at(13.01, 10), false},
		{"circle diagonal", circle, at(12, 12), true},
		{"circle far above", circle, navmesh.Vec3{X: 10, Y: 1 + Height + 0.1, Z: 10}, false},
		{"circle a little above", circle, navmesh.Vec3{X: 10, Y: 1 + Height - 0.1, Z: 10}, true},
		{"cone ahead", cone, at(10, 14), true},
		{"cone at 44°", cone, at(10+3*math.Sin(44*math.Pi/180), 10+3*math.Cos(44*math.Pi/180)), true},
		{"cone at 46°", cone, at(10+3*math.Sin(46*math.Pi/180), 10+3*math.Cos(46*math.Pi/180)), false},
		{"cone behind", cone, at(10, 7), false},
		{"cone too far", cone, at(10, 15.1), false},
		{"cone apex", cone, o, true},
		{"line start", line, o, true},
		{"line end", line, at(18, 10), true},
		{"line past the end", line, at(18.1, 10), false},
		{"line behind", line, at(9.9, 10), false},
		{"line edge", line, at(14, 11), true},
		{"line beside", line, at(14, 11.1), false},
		{"ring band", ring, at(13.5, 10), true},
		{"ring inner edge", ring, at(12, 10), true},
		{"ring middle is safe", ring, at(11, 10), false},
		{"ring centre is safe", ring, o, false},
		{"ring outside", ring, at(15.5, 10), false},
	}
	for _, c := range cases {
		if got := c.s.Contains(c.p); got != c.in {
			t.Errorf("%s: Contains(%v) = %v, want %v", c.name, c.p, got, c.in)
		}
	}
	// A cone facing across the ±π seam still works.
	back := Shape{Kind: Cone, Origin: o, Facing: math.Pi, Radius: 5, AngleDeg: 60}
	if !back.Contains(at(7, 10.5)) || !back.Contains(at(7, 9.5)) || back.Contains(at(13, 10)) {
		t.Error("a cone facing -X is wrong either side of the seam")
	}
	// A line facing +Z (rotated).
	north := Shape{Kind: Line, Origin: o, Facing: math.Pi / 2, Length: 4, Width: 1}
	if !north.Contains(at(10, 13)) || north.Contains(at(13, 10)) {
		t.Error("a line facing +Z is wrong")
	}
}

func TestValid(t *testing.T) {
	good := []Shape{
		{Kind: Circle, Radius: 3},
		{Kind: Cone, Radius: 5, AngleDeg: 90},
		{Kind: Line, Length: 8, Width: 2},
		{Kind: Ring, Radius: 5, Inner: 2},
	}
	for _, s := range good {
		if !s.Valid() {
			t.Errorf("%+v should be valid", s)
		}
	}
	bad := []Shape{
		{Kind: Circle},
		{Kind: Circle, Radius: MaxSize + 1},
		{Kind: Cone, Radius: 5, AngleDeg: 5},
		{Kind: Cone, Radius: 5, AngleDeg: 400},
		{Kind: Line, Length: 8},
		{Kind: Ring, Radius: 5, Inner: 5},
		{Kind: Ring, Radius: 5},
		{Kind: NumKinds, Radius: 1},
	}
	for _, s := range bad {
		if s.Valid() {
			t.Errorf("%+v should be invalid", s)
		}
	}
}

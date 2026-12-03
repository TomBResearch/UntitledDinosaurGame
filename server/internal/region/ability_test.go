package region

import (
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/content"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/navmesh"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/shape"
)

// Abilities and ground shapes through Region.Step (docs/design/combat.md, "Abilities (keys 1-4)").

func (h *harness) useAbility(s SessionID, key uint8, target EntityID, at navmesh.Vec3) {
	h.send(Input{Kind: InputIntent, Session: s, Msg: &proto.UseAbility{Key: key, Target: uint32(target), Position: quantise(at)}})
}

// keysOf is the last abilities message in msgs.
func keysOf(t *testing.T, msgs []proto.Message) []proto.AbilityKey {
	t.Helper()
	ab, ok := lastOf[*proto.Abilities](msgs)
	if !ok {
		t.Fatal("no abilities message")
	}
	return ab.Keys
}

func noteOf(t *testing.T, msgs []proto.Message, want proto.AbilityNote) {
	t.Helper()
	m, ok := first[*proto.AbilityMessage](msgs)
	if !ok || m.Note != want {
		t.Fatalf("want ability_message %v, got %v (%v)", want, m, msgs)
	}
	if _, ok := first[*proto.AbilityUsed](msgs); ok {
		t.Fatal("a refused ability was used")
	}
}

// open is a spot on the greybox with clear ground for at least 8 m to the east.
func (h *harness) open() navmesh.Vec3 {
	h.t.Helper()
	p := dequantise(quantise(h.r.spawns[0]))
	if hit, ok := h.mesh.Raycast(p, navmesh.Vec3{X: p.X + 8, Y: p.Y, Z: p.Z}); !ok || hit.Blocked {
		h.t.Fatal("the spawn has no clear ground to the east")
	}
	return p
}

func TestWhatsOnEachKey(t *testing.T) {
	h := newHarness(t)
	c, _ := testData(t)
	cl, msgs := h.joinWithItems(1, "Grug", kit(t, c, "bone_club", "sharp_tooth_dagger"))
	keys := keysOf(t, msgs)
	want := []string{"dash", "leap", "brace", ""} // bare hands: melee, no special
	for i, k := range keys {
		if int(k.Key) != i+1 || k.Ability != want[i] || k.ReadyTick != 0 || k.Armed {
			t.Fatalf("key %d: %+v, want %q", i+1, k, want[i])
		}
	}
	if keys[0].CooldownTicks != uint32(8*h.hz) || keys[1].CooldownTicks != uint32(12*h.hz) || keys[2].CooldownTicks != uint32(20*h.hz) {
		t.Fatalf("cooldowns %+v", keys)
	}
	// The club has no special (craftable gear has none); the Sharp-tooth dagger's is Bleed.
	h.itemAction(1, proto.ItemContainerInventory, 0, "bone_club", proto.ItemOptionEquip)
	h.r.Step()
	if k := keysOf(t, cl.take()); k[3].Ability != "" || k[1].Ability != "leap" {
		t.Fatalf("with the club: %+v", k)
	}
	h.useAbility(1, 4, 0, navmesh.Vec3{})
	h.r.Step()
	noteOf(t, cl.take(), proto.AbilityNoteNone)
	h.setLevel(c, 1, "strength", 25)
	h.itemAction(1, proto.ItemContainerInventory, 1, "sharp_tooth_dagger", proto.ItemOptionEquip)
	h.r.Step()
	if k := keysOf(t, cl.take()); k[3].Ability != "bleed" || k[3].CooldownTicks != uint32(15*h.hz) {
		t.Fatalf("with the dagger: %+v", k)
	}
	// A key that doesn't exist isn't fair.
	h.useAbility(1, 5, 0, navmesh.Vec3{})
	h.useAbility(1, 0, 0, navmesh.Vec3{})
	h.r.Step()
	if h.r.Stats.AbilityInvalid != 2 {
		t.Fatalf("%d invalid ability intents, want 2", h.r.Stats.AbilityInvalid)
	}
}

func TestDash(t *testing.T) {
	h := newHarness(t)
	cl := h.join(1, "Ugg")
	start := h.open()
	h.place(1, start)
	cl.take()
	cast := h.r.tick + 1
	h.useAbility(1, 1, 0, navmesh.Vec3{X: start.X + 20, Y: start.Y, Z: start.Z}) // the mouse is 20 m away
	h.r.Step()
	msgs := cl.take()
	ps, ok := first[*proto.PathStarted](msgs)
	if !ok || len(ps.Path.Waypoints) != 2 || ps.Path.StartTick != cast {
		t.Fatalf("dash path %+v (%v)", ps, msgs)
	}
	// 4 m east, in a straight line, taking 0.3 s (6 ticks).
	if l := pathLength(ps.Path); math.Abs(l-400) > 2 {
		t.Fatalf("dashed %.1f cm, want 400", l)
	}
	end := dequantise(ps.Path.Waypoints[1])
	if math.Abs(end.X-start.X-4) > 0.02 || math.Abs(end.Z-start.Z) > 0.02 {
		t.Fatalf("dashed to %v from %v", end, start)
	}
	moveTicks := uint32(math.Ceil(pathLength(ps.Path) * float64(h.hz) / float64(ps.Path.Speed)))
	if moveTicks != 6 {
		t.Fatalf("the dash takes %d ticks, want 6", moveTicks)
	}
	used, ok := first[*proto.AbilityUsed](msgs)
	if !ok || used.Ability != "dash" || used.UntilTick != cast+5 {
		t.Fatalf("ability_used %+v: can't be hit for 6 ticks, to %d", used, cast+5)
	}
	if k := keysOf(t, msgs); k[0].ReadyTick != cast+uint32(8*h.hz) {
		t.Fatalf("dash ready at %d, want %d", k[0].ReadyTick, cast+uint32(8*h.hz))
	}
	h.steps(6)
	if e := h.entity(1); e.moving || e.pos.Dist(end) > 0.01 {
		t.Fatalf("after 6 ticks the dash isn't over at %v", e.pos)
	}
	// Cooling down: nothing happens, and it says so.
	cl.take()
	h.useAbility(1, 1, 0, start)
	h.r.Step()
	noteOf(t, cl.take(), proto.AbilityNoteCoolingDown)
	// Ready again exactly 8 s after it was used.
	for h.r.tick+1 < cast+uint32(8*h.hz) {
		h.r.Step()
	}
	cl.take()
	h.useAbility(1, 1, 0, start)
	h.r.Step()
	if _, ok := first[*proto.AbilityUsed](cl.take()); !ok {
		t.Fatal("the dash wasn't ready 8 s later")
	}
	// Dashing at your own feet has no direction.
	h.entity(1).abilityReady[0] = 0
	h.steps(10)
	cl.take()
	h.useAbility(1, 1, 0, h.entity(1).pos)
	h.r.Step()
	noteOf(t, cl.take(), proto.AbilityNoteBlocked)
	// A point further than anyone could click isn't fair.
	h.useAbility(1, 1, 0, navmesh.Vec3{X: 5000})
	h.r.Step()
	if h.r.Stats.AbilityInvalid != 1 {
		t.Fatal("a dash at a point 5 km away wasn't invalid")
	}
}

func TestDashStopsAtWalls(t *testing.T) {
	h := newHarness(t)
	cl := h.join(1, "Ugg")
	// Find ground with a wall (the mesh's edge) 1-3 m to the east.
	var from navmesh.Vec3
	var wall float64
	found := false
	for x := -60.0; x < 60 && !found; x += 1.7 {
		for z := -60.0; z < 60 && !found; z += 1.3 {
			loc, ok := h.mesh.ClosestPoint(navmesh.Vec3{X: x, Y: 50, Z: z}, 100)
			if !ok || math.Abs(loc.Pos.X-x) > 0.01 || math.Abs(loc.Pos.Z-z) > 0.01 {
				continue
			}
			p := dequantise(quantise(loc.Pos))
			hit, ok := h.mesh.Raycast(p, navmesh.Vec3{X: p.X + 4, Y: p.Y, Z: p.Z})
			if ok && hit.Blocked && hit.T > 0.3 && hit.T < 0.75 {
				from, wall, found = p, hit.Pos.X, true
			}
		}
	}
	if !found {
		t.Fatal("no wall on the greybox to dash at")
	}
	h.place(1, from)
	cl.take()
	h.useAbility(1, 1, 0, navmesh.Vec3{X: from.X + 10, Y: from.Y, Z: from.Z})
	h.r.Step()
	ps, ok := first[*proto.PathStarted](cl.take())
	if !ok {
		t.Fatal("no dash")
	}
	end := dequantise(ps.Path.Waypoints[1])
	if end.X > wall || wall-end.X > wallGap+0.02 {
		t.Fatalf("dashed to x=%.2f with the wall at %.2f", end.X, wall)
	}
	if _, ok := h.mesh.ClosestPoint(end, 0.05); !ok {
		t.Fatalf("the dash ended off the mesh at %v", end)
	}
}

// groundHarness is a dev player at full HP (100) standing on open ground.
func groundHarness(t *testing.T) (*harness, *fakeClient, navmesh.Vec3) {
	h := newHarness(t)
	cl := h.join(1, "Ugg")
	p := h.open()
	h.place(1, p)
	cl.take()
	return h, cl, p
}

func TestAGroundShapeLandsOnItsTick(t *testing.T) {
	h, cl, p := groundHarness(t)
	e := h.entity(1)
	warn := h.r.cfg.Abilities.MinWarnTicks
	if warn*1000 < uint32(600*h.hz) {
		t.Fatalf("shapes show for %d ticks, under 600 ms", warn)
	}
	h.r.Step()
	if _, err := h.r.castShape(e, 0, shape.Shape{Kind: shape.Circle, Origin: p, Radius: 3}, warn-1, 10); err == nil {
		t.Fatal("a shape shown for less than the minimum was cast")
	}
	if _, err := h.r.castShape(e, 0, shape.Shape{Kind: shape.Circle, Origin: p}, warn, 10); err == nil {
		t.Fatal("a shape with no size was cast")
	}
	id, err := h.r.castShape(e, 0, shape.Shape{Kind: shape.Circle, Origin: p, Radius: 3}, warn, 10)
	if err != nil {
		t.Fatal(err)
	}
	land := h.r.tick + warn
	h.r.Step() // the cast goes out in this frame
	gs, ok := first[*proto.GroundShape](cl.take())
	if !ok || gs.ID != id || gs.Kind != proto.ShapeKindCircle || gs.Radius != 300 || gs.LandTick != land || gs.Origin != quantise(p) {
		t.Fatalf("ground_shape %+v", gs)
	}
	for h.r.tick+1 < land {
		h.r.Step()
		if e.hp != 100 {
			t.Fatalf("hit at tick %d, before it landed at %d", h.r.tick, land)
		}
	}
	h.r.Step()
	if h.r.tick != land || e.hp != 90 {
		t.Fatalf("tick %d: HP %d, want 90 on the landing tick %d", h.r.tick, e.hp, land)
	}
	hit, ok := first[*proto.Hit](cl.take())
	if !ok || hit.Target != uint32(e.id) || hit.Amount != 10 || hit.Source != 0 {
		t.Fatalf("hit %+v", hit)
	}
	if len(h.r.shapes) != 0 || h.r.Stats.ShapesLanded != 1 || h.r.Stats.ShapeHits != 1 {
		t.Fatal("the shape didn't land once")
	}
	if e.xpChanged || e.target != 0 {
		t.Fatal("a shape from nobody gave XP or started a fight")
	}
}

// Dash's escape: out of the shape, or in it but unhittable on the tick it lands.
func TestDashingOutOfAGroundShape(t *testing.T) {
	cases := []struct {
		name string
		// radius of the circle round the player; dashAt: ticks before landing to dash (0: don't)
		radius float64
		dashAt uint32
		hurt   bool
	}{
		{"standing still", 3, 0, true},
		{"dash out early", 3, 10, false},
		{"dash out at the last moment", 3, 6, false},
		{"dash too late to get out, but unhittable", 20, 3, false},
		{"dash on the landing tick", 20, 1, false},
		{"dash too early to be unhittable, still in it", 20, 8, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			h, _, p := groundHarness(t)
			e := h.entity(1)
			warn := uint32(30) // 1.5 s
			if _, err := h.r.castShape(e, 0, shape.Shape{Kind: shape.Circle, Origin: p, Radius: c.radius}, warn, 10); err != nil {
				t.Fatal(err)
			}
			land := h.r.tick + warn
			for h.r.tick < land {
				if c.dashAt > 0 && h.r.tick+c.dashAt == land {
					// Sent now, handled at the start of the next tick: c.dashAt ticks before it lands.
					h.useAbility(1, 1, 0, navmesh.Vec3{X: p.X + 20, Y: p.Y, Z: p.Z})
				}
				h.r.Step()
			}
			if hurt := e.hp < 100; hurt != c.hurt {
				t.Fatalf("hurt %v (HP %d at %v), want %v", hurt, e.hp, e.pos, c.hurt)
			}
			if c.dashAt > 0 && !c.hurt && c.radius > 4 && h.r.Stats.Dodged != 1 {
				t.Fatal("not counted as dodged")
			}
		})
	}
}

func TestEveryShapeAndTheDevCommand(t *testing.T) {
	for _, kind := range []string{"circle", "cone", "line", "ring"} {
		t.Run(kind, func(t *testing.T) {
			h := newHarness(t)
			h.r.cfg.DevCommands = true
			cl := h.join(1, "Ugg")
			h.place(1, h.open())
			cl.take()
			e := h.entity(1)
			h.say(1, "::shape "+kind)
			h.r.Step()
			gs, ok := first[*proto.GroundShape](cl.take())
			if !ok || shape.Kind(gs.Kind).String() != kind || gs.LandTick != h.r.tick+h.r.cfg.Abilities.MinWarnTicks {
				t.Fatalf("ground_shape %+v", gs)
			}
			h.steps(int(h.r.cfg.Abilities.MinWarnTicks))
			if e.hp != 100-devShapeDamage {
				t.Fatalf("HP %d: the %s didn't land on the player standing in it", e.hp, kind)
			}
		})
	}
	// Longer warnings, never shorter; a saved character can't; the ring's middle is safe.
	h := newHarness(t)
	h.r.cfg.DevCommands = true
	cl := h.join(1, "Ugg")
	p := h.open()
	h.place(1, p)
	cl.take()
	h.say(1, "::shape circle 2000")
	h.say(1, "::shape circle 100")
	h.r.Step()
	gs := all[*proto.GroundShape](cl.take())
	if len(gs) != 2 || gs[0].LandTick != h.r.tick+uint32(2*h.hz) || gs[1].LandTick != h.r.tick+h.r.cfg.Abilities.MinWarnTicks {
		t.Fatalf("shapes %+v", gs)
	}
	e := h.entity(1)
	if _, err := h.r.castShape(e, 0, shape.Shape{Kind: shape.Ring, Origin: p, Radius: 5, Inner: 2}, 20, 10); err != nil {
		t.Fatal(err)
	}
	h.steps(20)
	if e.hp != 100-devShapeDamage {
		t.Fatalf("HP %d: the ring's middle should be safe (only the dev circle hits)", e.hp)
	}
	f := newCreaturesHarness(t)
	f.r.cfg.DevCommands = true
	c, _ := testData(t)
	fc := f.joinFighter(1, c, nil)
	f.say(1, "::shape circle")
	f.r.Step()
	if _, ok := first[*proto.GroundShape](fc.take()); ok {
		t.Fatal("a saved character used ::shape")
	}
}

func TestBraceHalvesDamage(t *testing.T) {
	h, cl, p := groundHarness(t)
	e := h.entity(1)
	h.useAbility(1, 3, 0, navmesh.Vec3{})
	h.r.Step()
	used, ok := first[*proto.AbilityUsed](cl.take())
	braced := h.r.tick
	if !ok || used.Ability != "brace" || used.UntilTick != braced+uint32(2*h.hz)-1 {
		t.Fatalf("ability_used %+v", used)
	}
	if _, err := h.r.castShape(e, 0, shape.Shape{Kind: shape.Circle, Origin: p, Radius: 3}, 20, 15); err != nil {
		t.Fatal(err)
	}
	h.steps(20)
	if e.hp != 100-7 { // half of 15, rounded down
		t.Fatalf("HP %d, want 93 while bracing", e.hp)
	}
	// After 2 s it's over.
	for h.r.tick < braced+uint32(2*h.hz) {
		h.r.Step()
	}
	if _, err := h.r.castShape(e, 0, shape.Shape{Kind: shape.Circle, Origin: p, Radius: 3}, 20, 15); err != nil {
		t.Fatal(err)
	}
	h.steps(20)
	if e.hp != 93-15 {
		t.Fatalf("HP %d, want 78 once the brace is over", e.hp)
	}
}

// awayFrom is a point on the ground d metres from e, with a clear straight line to it.
func (h *harness) awayFrom(e *entity, d float64) navmesh.Vec3 {
	h.t.Helper()
	for a := 0.0; a < 2*math.Pi; a += math.Pi / 16 {
		loc, ok := h.mesh.ClosestPoint(navmesh.Vec3{X: e.pos.X + d*math.Cos(a), Y: e.pos.Y, Z: e.pos.Z + d*math.Sin(a)}, 0.5)
		if !ok {
			continue
		}
		p := dequantise(quantise(loc.Pos))
		if hit, ok := h.mesh.Raycast(p, e.pos); ok && !hit.Blocked && math.Abs(p.Dist(e.pos)-d) < 0.3 {
			return p
		}
	}
	h.t.Fatalf("no clear ground %v m from %v", d, e.pos)
	return navmesh.Vec3{}
}

func TestLeap(t *testing.T) {
	h := newCreaturesHarness(t)
	c, _ := testData(t)
	cl := h.joinFighter(1, c, nil)
	h.wieldClub(1)
	rid := h.besideRaptor(1) // 3 m away
	rap := h.r.get(rid)
	rap.creature.nextWander = math.MaxUint32 // it stays put
	e := h.entity(1)
	cl.take()
	// Nothing to leap at.
	h.useAbility(1, 2, 0, navmesh.Vec3{})
	h.r.Step()
	noteOf(t, cl.take(), proto.AbilityNoteNoTarget)
	// Too far: 8 m.
	h.place(1, h.awayFrom(rap, 8))
	cl.take()
	h.useAbility(1, 2, rid, navmesh.Vec3{})
	h.r.Step()
	if d := e.pos.Dist(rap.pos); d < 6.5 {
		t.Fatalf("only %.2f m away", d)
	}
	noteOf(t, cl.take(), proto.AbilityNoteTooFar)
	// Too close: already in range.
	h.place(1, h.awayFrom(rap, 1))
	cl.take()
	h.useAbility(1, 2, rid, navmesh.Vec3{})
	h.r.Step()
	noteOf(t, cl.take(), proto.AbilityNoteTooClose)
	// 5 m: it leaps, lands beside the raptor and fights it.
	h.place(1, h.awayFrom(rap, 5))
	cl.take()
	h.useAbility(1, 2, rid, navmesh.Vec3{})
	h.r.Step()
	leapt := h.r.tick
	msgs := cl.take()
	used, ok := first[*proto.AbilityUsed](msgs)
	if !ok || used.Ability != "leap" || e.target != rid {
		t.Fatalf("no leap: %v", msgs)
	}
	if k := keysOf(t, msgs); k[1].ReadyTick != leapt+uint32(12*h.hz) {
		t.Fatalf("leap ready at %d", k[1].ReadyTick)
	}
	ps, _ := first[*proto.PathStarted](msgs)
	if len(ps.Path.Waypoints) != 2 {
		t.Fatalf("leap path %+v", ps.Path)
	}
	h.stepUntil(int(used.UntilTick-leapt)+1, "landing", func() bool { return !e.moving })
	if d := e.pos.Dist(rap.pos); d > h.r.cfg.Combat.MeleeRange {
		t.Fatalf("landed %.2f m from the raptor", d)
	}
	swings := h.r.Stats.Swings
	h.steps(2)
	if h.r.Stats.Swings == swings && e.nextSwing <= h.r.tick {
		t.Fatal("didn't attack after landing")
	}
	// Leaping isn't a swing: the auto-attack timer runs as it was.
	if h.r.Stats.Swings > swings+1 {
		t.Fatal("extra swings")
	}
}

func TestBleedSpecial(t *testing.T) {
	h := newCreaturesHarness(t)
	c, _ := testData(t)
	strXP := c.XP.XPForLevel(25)
	cl := h.joinFighter(1, c, map[string]int64{"strength": strXP})
	e := h.entity(1)
	if err := e.items.Add(c.Items.Get("sharp_tooth_dagger"), 1, 0, nil); err != nil {
		t.Fatal(err)
	}
	slot := -1
	for i := range 30 {
		if st := e.items.Inventory(i); !st.Empty() && st.Def.ID == "sharp_tooth_dagger" {
			slot = i
		}
	}
	h.itemAction(1, proto.ItemContainerInventory, uint8(slot), "sharp_tooth_dagger", proto.ItemOptionEquip)
	h.r.Step()
	rid := h.besideRaptor(1)
	rap := h.r.get(rid)
	rap.hp, rap.maxHP = 1000, 1000 // so nothing dies
	cl.take()
	// No target: nothing to strike.
	h.useAbility(1, 4, 0, navmesh.Vec3{})
	h.r.Step()
	noteOf(t, cl.take(), proto.AbilityNoteNoTarget)
	// Attack, and press 4 while walking up: it's armed, then strikes on arriving.
	h.attack(1, rid)
	h.r.Step()
	h.useAbility(1, 4, 0, navmesh.Vec3{})
	h.r.Step()
	if k := keysOf(t, cl.take()); !k[3].Armed || k[3].ReadyTick != 0 {
		t.Fatalf("not armed: %+v", k[3])
	}
	// Pressed again: disarmed. And again: armed.
	h.useAbility(1, 4, 0, navmesh.Vec3{})
	h.r.Step()
	if k := keysOf(t, cl.take()); k[3].Armed {
		t.Fatal("pressing 4 again didn't disarm it")
	}
	h.useAbility(1, 4, 0, navmesh.Vec3{})
	h.r.Step()
	cl.take()
	var struck uint32
	h.stepUntil(5*h.hz, "the special", func() bool {
		for _, m := range all[*proto.AbilityUsed](cl.take()) {
			if m.Ability == "bleed" {
				struck = h.r.tick
			}
		}
		return struck != 0
	})
	if !e.specialArmed && e.abilityReady[3] != struck+uint32(15*h.hz) {
		t.Fatalf("bleed ready at %d, want %d", e.abilityReady[3], struck+uint32(15*h.hz))
	}
	// It was a swing: the timer restarts from it (the dagger: 1.8 s).
	if e.nextSwing != struck+uint32(1.8*float64(h.hz)) {
		t.Fatalf("next swing at %d, want %d", e.nextSwing, struck+36)
	}
	st := h.r.attackOf(e)
	per := (st.maxHit*25 + 50) / 100
	if rap.bleedHits != 3 || rap.bleedDamage != per || rap.bleedBy != e.id {
		t.Fatalf("bleeding %d x %d by %v, want 3 x %d", rap.bleedHits, rap.bleedDamage, rap.bleedBy, per)
	}
	// Three bleeds, one each second, from the player (the dagger's own swings, every 1.8 s, never
	// land on a whole second in this window).
	var bleeds []uint32
	cl.take()
	for range 4 * h.hz {
		h.r.Step()
		for _, m := range all[*proto.Hit](cl.take()) {
			if m.Target == uint32(rid) && m.Source == uint32(e.id) && int(m.Amount) == per && (h.r.tick-struck)%uint32(h.hz) == 0 {
				bleeds = append(bleeds, h.r.tick-struck)
			}
		}
	}
	if len(bleeds) != 3 || bleeds[0] != uint32(h.hz) || bleeds[2] != uint32(3*h.hz) || h.r.Stats.BleedHits != 3 {
		t.Fatalf("bleeds at %v ticks after the strike, want 1, 2 and 3 s (%d bleed hits)", bleeds, h.r.Stats.BleedHits)
	}
	// Cooling down for 15 s.
	cl.take()
	h.useAbility(1, 4, 0, navmesh.Vec3{})
	h.r.Step()
	noteOf(t, cl.take(), proto.AbilityNoteCoolingDown)
	// Attacking something else disarms it.
	e.abilityReady[3] = 0
	h.useAbility(1, 4, 0, navmesh.Vec3{})
	h.r.Step()
	if !e.specialArmed && e.abilityReady[3] == 0 {
		t.Fatal("not armed or struck")
	}
	if e.specialArmed {
		for _, o := range h.raptors() {
			if o.id != rid {
				h.attack(1, o.id)
				break
			}
		}
		h.r.Step()
		if e.specialArmed {
			t.Fatal("still armed after changing target")
		}
	}
}

// Modifiers, with test data only: no real item has one yet (the owner, 2026-12-03).
func TestGearModifiers(t *testing.T) {
	dir := t.TempDir()
	if err := os.CopyFS(dir, os.DirFS("../../../data")); err != nil {
		t.Fatal(err)
	}
	items := filepath.Join(dir, "items.json")
	b, err := os.ReadFile(items)
	if err != nil {
		t.Fatal(err)
	}
	boots := `"slot": "feet", "requirements": { "defence": 10 },
        "bonuses": { "defence": { "melee": 2, "ranged": 2 } }`
	text := string(b)
	if !strings.Contains(text, boots) {
		t.Fatal("the hide boots changed")
	}
	text = strings.Replace(text, boots, boots+`,
        "modifiers": [{ "ability": "dash", "stat": "distance_pct", "value": 100 }, { "ability": "dash", "stat": "cooldown_pct", "value": -50 },
          { "ability": "brace", "stat": "duration_pct", "value": 50 }]`, 1)
	if err := os.WriteFile(items, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := content.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	var rf *navmesh.Region
	for _, r := range c.Regions {
		if r.ID == "test_greybox" {
			bare := *r
			bare.ResourceNodes, bare.CreatureSpawns = nil, nil
			rf = &bare
		}
	}
	h := harnessFor(t, c, rf)
	cl, _ := h.joinWithItems(1, "Grug", kit(t, c, "hide_boots"))
	h.setLevel(c, 1, "defence", 10)
	h.itemAction(1, proto.ItemContainerInventory, 0, "hide_boots", proto.ItemOptionEquip)
	h.r.Step()
	k := keysOf(t, cl.take())
	if k[0].CooldownTicks != uint32(4*h.hz) || k[2].CooldownTicks != uint32(20*h.hz) {
		t.Fatalf("with the boots: %+v", k)
	}
	start := h.open()
	h.place(1, start)
	cl.take()
	h.useAbility(1, 1, 0, navmesh.Vec3{X: start.X + 20, Y: start.Y, Z: start.Z})
	h.r.Step()
	ps, ok := first[*proto.PathStarted](cl.take())
	if !ok || math.Abs(pathLength(ps.Path)-800) > 2 {
		t.Fatalf("dashed %.1f cm with double distance, want 800", pathLength(ps.Path))
	}
	h.useAbility(1, 3, 0, navmesh.Vec3{})
	h.r.Step()
	if e := h.entity(1); e.braceUntil != h.r.tick+uint32(3*h.hz) {
		t.Fatalf("brace lasts %d ticks, want 3 s", e.braceUntil-h.r.tick)
	}
}

// Abilities with a slingshot (wave 1 has no ranged key 2 or special): keys 2 and 4 are empty and
// refused, with no leap; Brace doesn't interrupt firing; and after a Dash (which stops attacking,
// like a click) attacking again fires again.
func TestAbilitiesWithASlingshot(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.r.cfg.IdleTicks = 0
	cl := h.joinFighter(1, c, nil)
	h.readySlingshot(1)
	me := func() *entity { return h.entity(1) }
	if k := keysOf(t, cl.take()); k[0].Ability != "dash" || k[1].Ability != "" || k[2].Ability != "brace" || k[3].Ability != "" {
		t.Fatalf("with a slingshot: %+v", k)
	}
	rid := h.besideAt(1, "small_raptor", 8)
	raptor := func() *entity { return h.r.get(rid) }
	raptor().creature.nextWander = math.MaxUint32
	from := me().pos
	cl.take()

	// Key 2 at the raptor: no leap with a ranged weapon. Key 4: no special.
	h.useAbility(1, 2, rid, navmesh.Vec3{})
	h.r.Step()
	noteOf(t, cl.take(), proto.AbilityNoteNone)
	if me().moving || me().pos != from || me().target != 0 {
		t.Fatalf("key 2 with a slingshot moved or targeted: at %v, target %d", me().pos, me().target)
	}
	h.useAbility(1, 4, 0, navmesh.Vec3{})
	h.r.Step()
	noteOf(t, cl.take(), proto.AbilityNoteNone)

	// shoot waits for the player's next shot at the raptor.
	shoot := func(what string) {
		t.Helper()
		h.stepUntil(20*h.hz, what, func() bool {
			for _, m := range cl.take() {
				if p, ok := m.(*proto.Projectile); ok && p.Source == uint32(me().id) && p.Target == uint32(rid) {
					return true
				}
			}
			return false
		})
	}
	h.attack(1, rid)
	shoot("the first shot")

	// Brace while firing: the fight goes on.
	h.useAbility(1, 3, 0, navmesh.Vec3{})
	h.r.Step()
	if u, ok := first[*proto.AbilityUsed](cl.take()); !ok || u.Ability != "brace" {
		t.Fatal("couldn't brace with a slingshot")
	}
	if me().target != rid {
		t.Fatal("bracing stopped the fight")
	}
	shoot("a shot while braced")

	// Dash sideways: it stops attacking, like a click on the ground.
	d := raptor().pos.Sub(me().pos)
	side := navmesh.Vec3{X: me().pos.X - d.Z, Y: me().pos.Y, Z: me().pos.Z + d.X}
	h.useAbility(1, 1, 0, side)
	h.r.Step()
	if u, ok := first[*proto.AbilityUsed](cl.take()); !ok || u.Ability != "dash" {
		t.Fatal("couldn't dash with a slingshot")
	}
	if me().target != 0 {
		t.Fatal("still attacking mid-dash")
	}
	h.steps(6)
	if me().moving {
		t.Fatal("the dash didn't end")
	}
	// Attack again: it fires again.
	cl.take()
	h.attack(1, rid)
	shoot("a shot after the dash")
}

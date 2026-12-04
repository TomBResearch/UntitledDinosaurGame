package region

import (
	"math"
	"slices"
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/content"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/navmesh"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// Voodoo and key 2 against the Raptor matriarch (the owner, 2026-12-03: she isn't immune to either).
// Bind holds her where she stands, so a due pounce waits, but she still bites and tail-sweeps; the
// knockback shot moves her, but a shape she's showing lands where it was drawn; Blast splashes the
// raptors she calls; and her rare Raptor's eye makes the Raptor's eye staff.

// armWith gives player s one weapon and qty of ammo and wears both.
func (h *harness) armWith(c *content.Content, s SessionID, weapon, ammo string, qty int32) {
	h.t.Helper()
	h.give(c, s, weapon, 1)
	h.give(c, s, ammo, qty)
	h.wear(s, weapon)
	h.wear(s, ammo)
	if st := h.entity(s).items.Equipped(item.MainHand); st.Empty() || st.Def.ID != weapon {
		h.t.Fatalf("wielding %v, not %s", st, weapon)
	}
}

// groundNear is a point on the mesh d metres from p in sight of it, starting at angle a and going
// round.
func (h *harness) groundNear(p navmesh.Vec3, d, a float64) navmesh.Vec3 {
	h.t.Helper()
	for i := range 16 {
		b := a + float64(i)*math.Pi/8
		loc, ok := h.mesh.ClosestPoint(navmesh.Vec3{X: p.X + d*math.Cos(b), Y: p.Y, Z: p.Z + d*math.Sin(b)}, 2)
		if q := dequantise(quantise(loc.Pos)); ok && math.Abs(q.Dist(p)-d) < 0.2 && h.sees(q, p) {
			return q
		}
	}
	h.t.Fatalf("no ground %v m from %v", d, p)
	return navmesh.Vec3{}
}

// Bound, she stays where she is for 2 s: she doesn't chase, and a pounce that comes due waits until
// she's free. A tail sweep (round herself) still goes ahead, and she still bites whoever is in reach.
func TestBindHoldsTheMatriarch(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.r.cfg.IdleTicks = 0
	cl := h.joinBossFighter(1, c)
	h.armWith(c, 1, "fern_staff", "bone_charm_stone", 50)
	e := h.entity(1)
	m := h.fightHer(1) // 3 m away, and she's coming
	b := m.creature.boss
	b.next[0], b.next[1] = math.MaxUint32, math.MaxUint32
	cl.take()

	h.useAbility(1, 2, m.id, navmesh.Vec3{})
	h.r.Step()
	msgs := cl.take()
	start := h.r.tick
	root, ok := first[*proto.Rooted](msgs)
	if !ok || EntityID(root.Entity) != m.id || m.rootUntil != start+2*uint32(h.hz) || root.UntilTick != m.rootUntil-1 {
		t.Fatalf("rooted %+v, her root until %d (tick %d): %v", root, m.rootUntil, start, msgs)
	}
	if m.moving {
		t.Fatal("bound, she's still running")
	}
	from := m.pos
	// Her pounce comes due now, and her sweep a moment later.
	b.next[0], b.next[1] = h.r.tick+1, h.r.tick+2
	var sweep *proto.GroundShape
	bit := false
	for h.r.tick < m.rootUntil-1 {
		h.r.Step()
		msgs := cl.take()
		if m.pos.DistXZ(from) > 0.01 {
			t.Fatalf("bound, she moved from %v to %v at tick %d", from, m.pos, h.r.tick)
		}
		for _, g := range all[*proto.GroundShape](msgs) {
			if g.Kind != proto.ShapeKindRing {
				t.Fatalf("she cast a %v while bound: her pounce should wait", g.Kind)
			}
			sweep = g
		}
		if sweep != nil && h.r.tick == sweep.LandTick {
			// Her sweep has landed: step in close, with her bite due.
			h.place(1, h.groundNear(m.pos, 1, 0))
			m.nextSwing = h.r.tick
		}
		if len(hitsFrom(msgs, m.id, e.id)) > 0 && sweep != nil && h.r.tick > sweep.LandTick {
			bit = true
		}
	}
	if sweep == nil || sweep.LandTick >= m.rootUntil {
		t.Fatalf("no tail sweep while she was bound (%+v)", sweep)
	}
	if !bit {
		t.Fatal("bound, she didn't bite the player beside her")
	}
	if b.next[0] != start+1 {
		t.Fatal("her pounce was spent while she was bound")
	}
	// Free, she pounces: the one that was waiting.
	g, _ := h.nextShape(cl, h.hz)
	if g.Kind != proto.ShapeKindCircle || h.r.tick < m.rootUntil {
		t.Fatalf("after the root: %+v at tick %d (root until %d)", g, h.r.tick, m.rootUntil)
	}
}

// Below half her HP she pounces twice in a row; a bind between the two holds the second until it ends.
func TestBindHoldsHerSecondPounce(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.r.cfg.IdleTicks = 0
	cl := h.joinBossFighter(1, c)
	h.armWith(c, 1, "fern_staff", "bone_charm_stone", 50)
	m := h.fightHer(1)
	b := m.creature.boss
	b.next[1] = math.MaxUint32
	b.called = true // no pack: just the pounces
	m.hp = m.maxHP / 2
	b.next[0] = h.r.tick + 1
	g, _ := h.nextShape(cl, h.hz)
	if g.Kind != proto.ShapeKindCircle || b.repeatLeft != 1 {
		t.Fatalf("first pounce %+v, %d more to come", g, b.repeatLeft)
	}
	h.stepUntil(2*h.hz, "her first pounce landing", func() bool { return h.r.tick >= g.LandTick && !m.moving })
	h.r.setTarget(h.entity(1), 0) // no casts but the bind
	h.place(1, h.groundNear(m.pos, 4, 0))
	cl.take()
	h.useAbility(1, 2, m.id, navmesh.Vec3{})
	h.r.Step()
	if _, ok := first[*proto.Rooted](cl.take()); !ok {
		t.Fatal("no bind")
	}
	for h.r.tick < m.rootUntil-1 {
		h.r.Step()
		if _, ok := first[*proto.GroundShape](cl.take()); ok {
			t.Fatalf("she pounced again while bound, at tick %d", h.r.tick)
		}
	}
	if b.repeatLeft != 1 {
		t.Fatalf("the second pounce was dropped (%d left)", b.repeatLeft)
	}
	g, _ = h.nextShape(cl, h.hz)
	if g.Kind != proto.ShapeKindCircle || h.r.tick < m.rootUntil {
		t.Fatalf("after the root: %+v at tick %d", g, h.r.tick)
	}
}

// The knockback shot pushes her 3 m, even while her tail sweep is showing, and the sweep still lands
// where it was drawn: on the player she was standing by, though she's no longer in reach of them.
func TestKnockingTheMatriarchBack(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.r.cfg.IdleTicks = 0
	cl := h.joinBossFighter(1, c)
	h.armWith(c, 1, "fern_slingshot", "stone_shot", 50)
	e := h.entity(1)
	m := h.fightHer(1)
	b := m.creature.boss
	b.next[0], b.next[1] = math.MaxUint32, h.r.tick+1
	g, _ := h.nextShape(cl, h.hz)
	sweep := shapeOf(g)
	if g.Kind != proto.ShapeKindRing || !sweep.Contains(e.pos) {
		t.Fatalf("sweep %+v doesn't reach the player at %v", g, e.pos)
	}
	from := m.pos
	dir := navmesh.Vec3{X: from.X - e.pos.X, Z: from.Z - e.pos.Z}
	n := math.Hypot(dir.X, dir.Z)
	want, ok := h.r.straightTo(from, navmesh.Vec3{X: from.X + dir.X/n*3, Y: from.Y, Z: from.Z + dir.Z/n*3})
	if !ok || want.DistXZ(from) < 2.9 {
		t.Fatalf("no room behind her to test a 3 m push (to %v)", want)
	}
	hp := e.hp
	h.useAbility(1, 2, m.id, navmesh.Vec3{})
	h.r.Step()
	if _, ok := first[*proto.Projectile](cl.take()); !ok || h.r.Stats.KnockedBack != 1 {
		t.Fatal("no knockback shot")
	}
	h.stepUntil(h.hz, "her landing", func() bool { return !m.moving })
	if m.pos.DistXZ(want) > 0.05 || h.r.tick >= g.LandTick {
		t.Fatalf("pushed to %v, want %v (tick %d, the sweep lands at %d)", m.pos, want, h.r.tick, g.LandTick)
	}
	var msgs []proto.Message
	for h.r.tick < g.LandTick {
		h.r.Step()
		msgs = append(msgs, cl.take()...)
	}
	if m.pos.DistXZ(e.pos) <= float64(g.Radius)/100 {
		t.Fatal("the player is still in reach of a sweep round where she is now")
	}
	if hits := hitsFrom(msgs, m.id, e.id); len(hits) != 1 || hits[0] != 30 || e.hp != hp-30 {
		t.Fatalf("hits %v (HP %d to %d): the sweep should land where it was drawn, for 30", hits, hp, e.hp)
	}
}

// Blast on the matriarch splashes the raptors she called, if they're within 2 m of her.
func TestBlastSplashesHerPack(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.r.cfg.IdleTicks = 0
	cl := h.joinBossFighter(1, c)
	h.setLevel(c, 1, "voodoo", 40)
	h.armWith(c, 1, "raptors_eye_staff", "shell_charm_stone", 20)
	e := h.entity(1)
	m := h.fightHer(1)
	b := m.creature.boss
	b.next[0], b.next[1] = math.MaxUint32, math.MaxUint32
	m.hp = m.maxHP / 2
	h.steps(2)
	var pack []*entity
	for _, r := range h.raptors() {
		if r.creature.leader == m.id {
			pack = append(pack, r)
		}
	}
	if len(pack) != 2 {
		t.Fatalf("%d called raptors", len(pack))
	}
	// One beside her and one further off, standing still, tough enough to live through it.
	near, far := pack[0], pack[1]
	near.pos = h.groundNear(m.pos, 1, math.Pi/2)
	far.pos = h.groundNear(m.pos, 3.5, -math.Pi/2)
	for _, r := range append(pack, m) {
		h.r.stop(r, r.moving)
		r.hp, r.maxHP = 500, 500
	}
	h.r.updateInterest()
	e.nextSwing = h.r.tick + 1000 // the blast goes off in place of a cast that's a long way off
	cl.take()

	h.useAbility(1, 4, 0, navmesh.Vec3{})
	h.r.Step()
	msgs := cl.take()
	if bl, ok := first[*proto.Blast](msgs); !ok || EntityID(bl.Target) != m.id || bl.Radius != 200 {
		t.Fatalf("blast %+v: %v", bl, msgs)
	}
	got := map[EntityID]int{}
	for _, hit := range all[*proto.Hit](msgs) {
		if EntityID(hit.Source) == e.id {
			got[EntityID(hit.Target)]++
		}
	}
	if got[m.id] != 1 || got[near.id] != 1 || got[far.id] != 0 || h.r.Stats.BlastSplashes != 1 {
		t.Fatalf("hits %v (her %d, near %d, far %d)", got, m.id, near.id, far.id)
	}
}

// Her Raptor's eye, picked up from her drop, makes the Raptor's eye staff at the knapping stone, which
// casts Blast.
func TestHerEyeMakesTheStaff(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.r.cfg.IdleTicks = 0
	cl := h.joinBossFighter(1, c)
	e := h.entity(1)
	m := h.fightHer(1)
	e.devLucky = true // her rarest drop
	cl.take()
	m.creature.hurtBy(e.key, 1)
	h.r.damage(m, e, int(m.hp))
	h.r.Step()
	var eye *proto.GroundItem
	for _, g := range all[*proto.GroundItem](cl.take()) {
		if g.ItemID == "raptors_eye" {
			eye = g
		}
	}
	if eye == nil {
		t.Fatal("no Raptor's eye on the ground")
	}
	h.send(Input{Kind: InputIntent, Session: 1, Msg: &proto.GroundTake{Entity: eye.Entity}})
	def := c.Items.Get("raptors_eye")
	h.stepUntil(10*h.hz, "picking up the eye", func() bool { return e.items.Count(def) == 1 })

	rc := c.Recipes.Get("raptors_eye_staff")
	h.setLevel(c, 1, "weaponcrafting", rc.Level)
	h.give(c, 1, "hornbeam_logs", 3)
	slot := -1
	for i := range item.InventorySize {
		if st := e.items.Inventory(i); !st.Empty() && st.Def == def {
			slot = i
		}
	}
	h.place(1, h.ground(h.r.stations[proto.StationKindKnappingStone][0].X+1, h.r.stations[proto.StationKindKnappingStone][0].Z))
	menu := h.knappingMenu(1, cl, uint8(slot), "raptors_eye")
	if !slices.Equal(menu.Recipes, []string{"raptors_eye_staff"}) {
		t.Fatalf("using the eye on the stone lists %v", menu.Recipes)
	}
	h.make(1, "raptors_eye_staff", 1)
	staff := c.Items.Get("raptors_eye_staff")
	h.stepUntil(int(rc.ActionTicks(h.hz))+2, "the staff", func() bool { return e.items.Count(staff) == 1 })
	if e.items.Count(def) != 0 || e.items.Count(c.Items.Get("hornbeam_logs")) != 0 {
		t.Fatal("the eye or the logs weren't used up")
	}
	h.setLevel(c, 1, "voodoo", 36)
	h.wear(1, "raptors_eye_staff")
	if a := h.r.cfg.Abilities.Special(e.items.Weapon()); a == nil || a.ID != "blast" {
		t.Fatalf("the staff's special is %v", a)
	}
}

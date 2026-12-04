package region

import (
	"math"
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/content"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/navmesh"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// Voodoo (M5, the owner's answers of 2026-12-03; docs/design/combat.md, "Voodoo"): staffs cast charm
// stones worn in the ammo slot, through Ranged's range and line of sight, and key 2 is the knockback
// shot with a slingshot and bind with a staff.

// wear puts on the first stack of id in player s's inventory.
func (h *harness) wear(s SessionID, id string) {
	h.t.Helper()
	e := h.entity(s)
	for i := range item.InventorySize {
		if st := e.items.Inventory(i); !st.Empty() && st.Def.ID == id {
			h.itemAction(s, proto.ItemContainerInventory, uint8(i), id, proto.ItemOptionEquip)
			h.r.Step()
			return
		}
	}
	h.t.Fatalf("no %s to wear", id)
}

// readyStaff wields the starting kit's Fern staff and wears its 50 bone charm stones.
func (h *harness) readyStaff(s SessionID) {
	h.t.Helper()
	h.wear(s, "fern_staff")
	h.wear(s, "bone_charm_stone")
	e := h.entity(s)
	if w := e.items.Weapon(); w == nil || w.Style.Class() != item.Voodoo || e.items.Equipped(item.Ammo).Qty != 50 {
		h.t.Fatalf("wielding %v with %v", w, e.items.Equipped(item.Ammo))
	}
}

// standOff puts player s about d metres from creature e, where they can see it.
func (h *harness) standOff(s SessionID, e *entity, d float64) {
	h.t.Helper()
	for a := 0.0; a < 2*math.Pi; a += math.Pi / 8 {
		loc, ok := h.mesh.ClosestPoint(navmesh.Vec3{X: e.pos.X + d*math.Cos(a), Y: e.pos.Y, Z: e.pos.Z + d*math.Sin(a)}, 2)
		if p := dequantise(quantise(loc.Pos)); ok && math.Abs(p.Dist(e.pos)-d) < 0.3 && h.sees(p, e.pos) {
			h.place(s, p)
			return
		}
	}
	h.t.Fatalf("nowhere %v m from %v in sight of it", d, e.pos)
}

// give adds qty of id to player s's inventory.
func (h *harness) give(c *content.Content, s SessionID, id string, qty int32) {
	h.t.Helper()
	if err := h.entity(s).items.Add(c.Items.Get(id), qty, item.ReasonTest, nil); err != nil {
		h.t.Fatal(err)
	}
}

func TestKillARaptorWithTheStaff(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.r.cfg.IdleTicks = 0
	ledger := &itemLedger{}
	h.r.cfg.Ledger = ledger
	cl := h.joinFighter(1, c, nil)
	h.readyStaff(1)
	me := func() *entity { return h.entity(1) }
	// 9 m away: just out of a staff's 8 m reach, so they walk a little first.
	rid := h.besideAt(1, "small_raptor", 9)
	cl.take()
	rules := h.r.cfg.Combat
	startHP := me().skills.XP(rules.Hitpoints)
	charm := c.Items.Get("bone_charm_stone")
	weapon := me().items.Weapon()
	if weapon.RangeM != 8 {
		t.Fatalf("a staff reaches %v m, want 8", weapon.RangeM)
	}

	h.attack(1, rid)
	var cast []uint32
	dealt, hits := 0, 0
	died := false
	h.stepUntil(300*h.hz, "the raptor dying", func() bool {
		for _, m := range cl.take() {
			switch m := m.(type) {
			case *proto.Projectile:
				if m.Source != uint32(me().id) {
					continue
				}
				cast = append(cast, h.r.tick)
				r := h.r.get(rid)
				if m.Target != uint32(rid) || m.ItemID != "bone_charm_stone" {
					t.Fatalf("projectile %+v", m)
				}
				if d := me().pos.Dist(r.pos); d > weapon.RangeM+1e-6 || !h.sees(me().pos, r.pos) {
					t.Fatalf("cast from %.2f m (reach %v), line of sight %v", d, weapon.RangeM, h.sees(me().pos, r.pos))
				}
			case *proto.Hit:
				if m.Source == uint32(me().id) && m.Target == uint32(rid) {
					hits++
					dealt += int(m.Amount)
				}
			case *proto.Died:
				died = died || m.Entity == uint32(rid)
			}
		}
		return died
	})
	if len(cast) == 0 || hits != len(cast) || dealt != 30 {
		t.Fatalf("%d casts, %d hits, %d damage", len(cast), hits, dealt)
	}
	every := uint32(2400 * h.hz / 1000)
	for i := 1; i < len(cast); i++ {
		if cast[i]-cast[i-1] != every {
			t.Fatalf("casts at ticks %v, want every %d", cast, every)
		}
	}
	// One charm stone per cast, and none can be picked up again.
	n := int64(len(cast))
	h.r.Step()
	if got := int64(me().items.Equipped(item.Ammo).Qty); got != 50-n {
		t.Fatalf("%d charm stones left after %d casts", got, n)
	}
	if h.r.Stats.ShotsRecovered != 0 || ledger.byReason[item.ReasonFired] != n || ledger.byItem[charm] != -n {
		t.Fatalf("recovered %d; ledger %d used, %+d charm stones; want %d used", h.r.Stats.ShotsRecovered,
			ledger.byReason[item.ReasonFired], ledger.byItem[charm], n)
	}
	for i := range h.r.ents {
		if g := &h.r.ents[i]; g.id != 0 && g.kind == proto.EntityKindGroundItem && g.ground.Def == charm {
			t.Fatal("a charm stone was left on the ground")
		}
	}
	// Attack stance with a staff: 4 Voodoo XP per damage, a third of that to Hitpoints, nothing else.
	if got := me().skills.XP(rules.Voodoo); got != int64(4*dealt) {
		t.Fatalf("%d Voodoo XP for %d damage", got, dealt)
	}
	if got := me().skills.XP(rules.Hitpoints) - startHP; got != int64(4*dealt/3) {
		t.Fatalf("%d Hitpoints XP for %d damage", got, dealt)
	}
	if me().skills.XP(rules.Strength) != 0 || me().skills.XP(rules.Ranged) != 0 || me().skills.XP(rules.Defence) != 0 {
		t.Fatal("other combat XP from a staff in the attack stance")
	}
}

// The max hits line up with Ranged's, tier for tier (the owner's proposal): 10 with a Fern staff and
// bone charm stones at level 1, as stone shot; 92 with a Redwood staff and tooth charm stones at 50,
// as obsidian shot.
func TestVoodooMaxHits(t *testing.T) {
	c, _ := testData(t)
	rules := c.Combat
	strength := func(ids ...string) int {
		total := 0
		for _, id := range ids {
			total += c.Items.Get(id).Equip.Bonuses.Strength[item.Voodoo]
		}
		return total
	}
	ranged := func(id string) int { return c.Items.Get(id).Equip.Bonuses.Strength[item.Ranged] }
	for _, tc := range []struct {
		level         int
		staff, charm  string
		shot          string
		want, wantMax int
	}{
		{1, "fern_staff", "bone_charm_stone", "stone_shot", 10, 10},
		{50, "redwood_staff", "tooth_charm_stone", "obsidian_shot", 92, 92},
	} {
		got := rules.MaxHit(tc.level, strength(tc.staff, tc.charm))
		if got != tc.want || rules.MaxHit(tc.level, ranged(tc.shot)) != tc.wantMax {
			t.Errorf("level %d %s with %s: max hit %d, want %d (%s: %d)", tc.level, tc.staff, tc.charm, got, tc.want,
				tc.shot, rules.MaxHit(tc.level, ranged(tc.shot)))
		}
	}
}

// A staff with no charm stones, with shot, or with charm stones too good for it doesn't cast, and says
// why; a slingshot doesn't fire charm stones.
func TestStaffAmmoRules(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.r.cfg.IdleTicks = 0
	cl := h.joinFighter(1, c, nil)
	me := func() *entity { return h.entity(1) }
	h.wear(1, "fern_staff")
	rid := h.besideAt(1, "small_raptor", 6)
	cl.take()
	note := func(want proto.RangedNote, itemID string) {
		t.Helper()
		h.attack(1, rid)
		h.r.Step()
		msgs := cl.take()
		m, ok := first[*proto.RangedMessage](msgs)
		if !ok || m.Note != want || m.ItemID != itemID {
			t.Fatalf("want ranged_message %v %q, got %+v", want, itemID, msgs)
		}
		if _, cast := first[*proto.Projectile](msgs); cast || me().target != 0 || me().moving {
			t.Fatalf("attacking anyway: target %d, moving %v", me().target, me().moving)
		}
		// Key 2 is refused the same way, with nothing used up and no cooldown.
		h.useAbility(1, 2, rid, navmesh.Vec3{})
		h.r.Step()
		msgs = cl.take()
		if m, ok := first[*proto.RangedMessage](msgs); !ok || m.Note != want {
			t.Fatalf("key 2: want ranged_message %v, got %+v", want, msgs)
		}
		if _, used := first[*proto.AbilityUsed](msgs); used || me().abilityReady[1] > h.r.tick {
			t.Fatal("key 2 was used anyway")
		}
	}
	note(proto.RangedNoteNoAmmo, "")
	h.wear(1, "stone_shot")
	cl.take()
	note(proto.RangedNoteWrongAmmo, "stone_shot")

	// The other way round: charm stones in a slingshot.
	h.wear(1, "bone_charm_stone")
	h.wear(1, "fern_slingshot")
	cl.take()
	note(proto.RangedNoteWrongAmmo, "bone_charm_stone")

	// Shell charm stones need Voodoo 15 to wear, and a Pine staff or better to cast.
	h.give(c, 1, "shell_charm_stone", 5)
	h.give(c, 1, "pine_staff", 1)
	h.wear(1, "fern_staff")
	h.setLevel(c, 1, "voodoo", 20)
	h.wear(1, "shell_charm_stone")
	cl.take()
	if a := me().items.Equipped(item.Ammo); a.Def == nil || a.Def.ID != "shell_charm_stone" {
		t.Fatalf("wearing %v", a)
	}
	note(proto.RangedNoteAmmoTooStrong, "shell_charm_stone")
	h.wear(1, "pine_staff")
	cl.take()
	h.attack(1, rid)
	h.stepUntil(10*h.hz, "a shell charm cast", func() bool {
		p, ok := first[*proto.Projectile](cl.take())
		return ok && p.ItemID == "shell_charm_stone"
	})
}

// Bind (key 2 with a staff): a cast at once, then, hit or miss, the creature can't move for 2 s. It
// fights back from where it is, and once it's free it comes for you.
func TestBindRootsACreature(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.r.cfg.IdleTicks = 0
	cl := h.joinFighter(1, c, nil)
	h.readyStaff(1)
	me := func() *entity { return h.entity(1) }
	rid := h.besideAt(1, "small_raptor", 7)
	raptor := func() *entity { return h.r.get(rid) }
	raptor().creature.nextWander = math.MaxUint32
	cl.take()

	h.useAbility(1, 2, rid, navmesh.Vec3{})
	h.r.Step()
	msgs := cl.take()
	cast, ok := first[*proto.Projectile](msgs)
	if !ok || cast.ItemID != "bone_charm_stone" || cast.Target != uint32(rid) {
		t.Fatalf("no cast: %+v", msgs)
	}
	if u, ok := first[*proto.AbilityUsed](msgs); !ok || u.Ability != "bind" {
		t.Fatalf("ability_used %+v", u)
	}
	root, ok := first[*proto.Rooted](msgs)
	if !ok || root.Entity != uint32(rid) || root.UntilTick != raptor().rootUntil-1 {
		t.Fatalf("rooted %+v (until %d)", root, raptor().rootUntil)
	}
	if left := raptor().rootUntil - h.r.tick; left < uint32(2*h.hz)-1 || left > uint32(2*h.hz) {
		t.Fatalf("rooted for %d more ticks, want 2 s", left)
	}
	if me().target != rid || raptor().target != me().id || me().items.Equipped(item.Ammo).Qty != 49 || h.r.Stats.Bound != 1 {
		t.Fatalf("target %d, its target %d, %d charm stones left", me().target, raptor().target, me().items.Equipped(item.Ammo).Qty)
	}
	// Its cooldown: 12 s, and pressing it again is refused.
	if k := keysOf(t, msgs); k[1].Ability != "bind" || k[1].ReadyTick != h.r.tick+uint32(12*h.hz)-1 && k[1].ReadyTick != h.r.tick+uint32(12*h.hz) {
		t.Fatalf("key 2 %+v at tick %d", k[1], h.r.tick)
	}
	h.useAbility(1, 2, rid, navmesh.Vec3{})
	h.r.Step()
	noteOf(t, cl.take(), proto.AbilityNoteCoolingDown)

	// It stays put while bound, although it wants to fight.
	at := raptor().pos
	for h.r.tick < raptor().rootUntil {
		if raptor().moving || raptor().pos != at {
			t.Fatalf("a bound raptor moved at tick %d", h.r.tick)
		}
		h.r.Step()
	}
	h.stepUntil(2*h.hz, "the raptor coming for them", func() bool { return raptor().pos.Dist(at) > 0.5 })
	if raptor().target != me().id {
		t.Fatal("the raptor gave up")
	}
}

// A bound creature still attacks whoever is in its reach.
func TestABoundCreatureStillBites(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.r.cfg.IdleTicks = 0
	cl := h.joinFighter(1, c, nil)
	h.readyStaff(1)
	rid := h.besideAt(1, "small_raptor", 6)
	raptor := func() *entity { return h.r.get(rid) }
	raptor().creature.nextWander = math.MaxUint32
	h.standOff(1, raptor(), 1.2)
	cl.take()
	h.useAbility(1, 2, rid, navmesh.Vec3{})
	h.r.Step()
	at := raptor().pos
	bitten := false
	for h.r.tick < raptor().rootUntil {
		for _, m := range all[*proto.Hit](cl.take()) {
			bitten = bitten || m.Source == uint32(rid)
		}
		if raptor().pos != at {
			t.Fatal("a bound raptor moved")
		}
		h.r.Step()
	}
	if !bitten {
		t.Fatal("a bound raptor in reach didn't attack")
	}
}

// A bound creature that gives up waits until it's free, then walks home and heals there, not where it
// was bound.
func TestABoundCreatureGoesHomeWhenFree(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.r.cfg.IdleTicks = 0
	h.joinFighter(1, c, nil)
	h.readyStaff(1)
	rid := h.besideAt(1, "small_raptor", 6)
	raptor := func() *entity { return h.r.get(rid) }
	raptor().creature.nextWander = math.MaxUint32
	// Somewhere well away from home first.
	home := h.home(raptor())
	var away navmesh.Vec3
	found := false
	for a := 0.0; a < 2*math.Pi && !found; a += math.Pi / 8 {
		if loc, ok := h.mesh.ClosestPoint(navmesh.Vec3{X: home.X + 4*math.Cos(a), Y: home.Y, Z: home.Z + 4*math.Sin(a)}, 2); ok &&
			loc.Pos.DistXZ(home) > 3.5 {
			away, found = loc.Pos, true
		}
	}
	if !found {
		t.Fatal("no ground 4 m from the raptor's home")
	}
	raptor().pos = dequantise(quantise(away))
	h.standOff(1, raptor(), 6)
	h.useAbility(1, 2, rid, navmesh.Vec3{})
	h.r.Step()
	if raptor().rootUntil <= h.r.tick {
		t.Fatal("not bound")
	}
	raptor().hp = 10
	h.r.setTarget(h.entity(1), 0) // the player stops attacking it
	h.r.loseTarget(raptor())      // and its fight ends, as after a leash or the player dying
	for h.r.tick < raptor().rootUntil {
		if raptor().moving || raptor().hp != 10 {
			t.Fatalf("while bound: moving %v, HP %d", raptor().moving, raptor().hp)
		}
		h.r.Step()
	}
	h.stepUntil(20*h.hz, "the raptor home and healed", func() bool { return raptor().hp == raptor().maxHP })
	if d := raptor().pos.DistXZ(home); d > homeSlackM {
		t.Fatalf("healed %.2f m from home", d)
	}
}

// The knockback shot (key 2 with a slingshot): a shot at once, then, hit or miss, the creature is
// pushed 3 m straight away, stopped by walls; it then comes straight back.
func TestKnockbackShot(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.r.cfg.IdleTicks = 0
	cl := h.joinFighter(1, c, nil)
	h.readySlingshot(1)
	me := func() *entity { return h.entity(1) }
	rid := h.besideAt(1, "small_raptor", 6)
	raptor := func() *entity { return h.r.get(rid) }
	raptor().creature.nextWander = math.MaxUint32
	cl.take()
	from := raptor().pos
	dx, dz := from.X-me().pos.X, from.Z-me().pos.Z
	d := math.Hypot(dx, dz)
	want, ok := h.r.straightTo(from, navmesh.Vec3{X: from.X + dx/d*3, Y: from.Y, Z: from.Z + dz/d*3})
	if !ok {
		t.Fatal("no room behind the raptor")
	}

	h.useAbility(1, 2, rid, navmesh.Vec3{})
	h.r.Step()
	msgs := cl.take()
	if p, ok := first[*proto.Projectile](msgs); !ok || p.ItemID != "stone_shot" || p.Target != uint32(rid) {
		t.Fatalf("no shot: %+v", msgs)
	}
	if u, ok := first[*proto.AbilityUsed](msgs); !ok || u.Ability != "knockback" {
		t.Fatalf("ability_used %+v", u)
	}
	if me().target != rid || me().items.Equipped(item.Ammo).Qty != 49 {
		t.Fatalf("target %d, %d shot left", me().target, me().items.Equipped(item.Ammo).Qty)
	}
	// It's pushed along a straight path, in about 0.2 s.
	var push *proto.PathStarted
	for _, m := range all[*proto.PathStarted](msgs) {
		if m.Entity == uint32(rid) {
			push = m
		}
	}
	if push == nil || len(push.Path.Waypoints) != 2 || dequantise(push.Path.Waypoints[1]).Dist(want) > 0.02 {
		t.Fatalf("pushed along %+v, want to %v", push, want)
	}
	h.stepUntil(h.hz/2, "the raptor landing", func() bool { return !raptor().moving || raptor().pos.Dist(want) < 0.02 })
	if got := raptor().pos.Dist(want); got > 0.05 {
		t.Fatalf("landed %.2f m from %v", got, want)
	}
	if h.r.Stats.KnockedBack != 1 || raptor().target != me().id {
		t.Fatalf("knocked back %d, its target %d", h.r.Stats.KnockedBack, raptor().target)
	}
	// Then it comes back for them.
	landed := raptor().pos.Dist(me().pos)
	h.stepUntil(3*h.hz, "the raptor coming back", func() bool { return raptor().pos.Dist(me().pos) < landed-1 })
	h.useAbility(1, 2, rid, navmesh.Vec3{})
	h.r.Step()
	noteOf(t, cl.take(), proto.AbilityNoteCoolingDown)
}

// Knocked past its leash, a creature gives up, as if it had been led there: it walks home and heals.
func TestKnockbackPastTheLeash(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.r.cfg.IdleTicks = 0
	h.joinFighter(1, c, nil)
	h.readySlingshot(1)
	var y float64
	on := func(x, z float64) (navmesh.Vec3, bool) {
		loc, ok := h.mesh.ClosestPoint(navmesh.Vec3{X: x, Y: y, Z: z}, 2)
		return loc.Pos, ok && loc.Pos.DistXZ(navmesh.Vec3{X: x, Z: z}) < 0.2
	}
	for _, r := range h.raptors() {
		r.creature.nextWander = math.MaxUint32
		// A short leash (this raptor's own copy), so there's open ground past it.
		def := *r.creature.def
		def.Leash = 5
		r.creature.def = &def
		home, leash := h.home(r), def.Leash
		y = home.Y
		for a := 0.0; a < 2*math.Pi; a += math.Pi / 8 {
			cx, cz := math.Cos(a), math.Sin(a)
			// The raptor 1.5 m inside its leash, the player 6 m back towards (and past) its home.
			rp, ok1 := on(home.X+cx*(leash-1.5), home.Z+cz*(leash-1.5))
			pp, ok2 := on(home.X+cx*(leash-7.5), home.Z+cz*(leash-7.5))
			if !ok1 || !ok2 || !h.sees(pp, rp) {
				continue
			}
			end, ok := h.r.straightTo(rp, navmesh.Vec3{X: rp.X + cx*3, Y: rp.Y, Z: rp.Z + cz*3})
			if !ok || end.Dist(home) < leash+0.5 {
				continue
			}
			r.pos = dequantise(quantise(rp))
			h.place(1, dequantise(quantise(pp)))
			rid := r.id
			raptor := func() *entity { return h.r.get(rid) }
			h.useAbility(1, 2, rid, navmesh.Vec3{})
			h.r.Step()
			if h.r.Stats.KnockedBack != 1 {
				t.Fatal("not knocked back")
			}
			h.r.setTarget(h.entity(1), 0) // no more shots: they'd bring it back
			h.stepUntil(h.hz, "it giving up", func() bool { return h.r.Stats.Leashed == 1 })
			if raptor().target != 0 || !raptor().creature.returning {
				t.Fatalf("target %d, returning %v", raptor().target, raptor().creature.returning)
			}
			raptor().hp = 5
			h.stepUntil(30*h.hz, "it home and healed", func() bool { return raptor().hp == raptor().maxHP })
			if d := raptor().pos.DistXZ(home); d > homeSlackM {
				t.Fatalf("healed %.2f m from home", d)
			}
			return
		}
	}
	t.Fatal("no raptor with open ground at the edge of its leash")
}

// Key 2 with a slingshot or staff is refused, using nothing, for a creature out of reach or out of
// sight, and with nothing to aim at.
func TestKey2RefusalsAtRange(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.r.cfg.IdleTicks = 0
	cl := h.joinFighter(1, c, nil)
	h.readyStaff(1)
	me := func() *entity { return h.entity(1) }
	rid := h.besideAt(1, "small_raptor", 10) // a staff reaches 8 m
	cl.take()
	h.useAbility(1, 2, rid, navmesh.Vec3{})
	h.r.Step()
	noteOf(t, cl.take(), proto.AbilityNoteTooFar)
	h.useAbility(1, 2, 0, navmesh.Vec3{}) // not attacking anything
	h.r.Step()
	noteOf(t, cl.take(), proto.AbilityNoteNoTarget)
	if me().items.Equipped(item.Ammo).Qty != 50 || me().target != 0 || h.r.Stats.Bound != 0 {
		t.Fatal("a refused key 2 did something")
	}
}

// Behind a wall, key 2 is refused: no line of sight (the U-shaped wall region of ranged_test.go).
func TestKey2NeedsLineOfSight(t *testing.T) {
	c, _ := testData(t)
	h := harnessFor(t, c, wallRegion(t))
	h.r.cfg.IdleTicks = 0
	cl := h.joinFighter(1, c, nil)
	h.readyStaff(1)
	rap := h.raptors()
	if len(rap) != 1 {
		t.Fatalf("%d raptors", len(rap))
	}
	rap[0].creature.nextWander = math.MaxUint32
	h.place(1, h.ground(2, 16)) // 6 m away, across the gap between the arms
	if h.sees(h.entity(1).pos, rap[0].pos) {
		t.Fatal("the wall doesn't block the view")
	}
	cl.take()
	h.useAbility(1, 2, rap[0].id, navmesh.Vec3{})
	h.r.Step()
	noteOf(t, cl.take(), proto.AbilityNoteBlocked)
}

// Blast (the Raptor's eye staff's key 4, the owner's 2026-12-03): a cast at once, in place of the next
// one, using one charm stone, at 125% on the target, and at 50% on every other creature within 2 m of
// it, each rolled like a cast; creatures further away aren't touched. The ones it hits fight back.
func TestBlastSplashesNearbyCreatures(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.r.cfg.IdleTicks = 0
	cl := h.joinFighter(1, c, nil)
	me := func() *entity { return h.entity(1) }
	h.setLevel(c, 1, "voodoo", 40)
	h.give(c, 1, "raptors_eye_staff", 1)
	h.give(c, 1, "shell_charm_stone", 10)
	h.wear(1, "raptors_eye_staff")
	h.wear(1, "shell_charm_stone")
	for _, p := range h.creatures("protoceratops") {
		p.creature.nextWander = math.MaxUint32
	}
	tid := h.besideAt(1, "protoceratops", 6)
	target := h.r.get(tid)
	var near, far *entity
	for _, p := range h.creatures("protoceratops") {
		if p.id == tid || p.moving {
			continue
		}
		spot := func(d float64) navmesh.Vec3 {
			for a := 0.0; a < 2*math.Pi; a += math.Pi / 8 {
				loc, ok := h.mesh.ClosestPoint(navmesh.Vec3{X: target.pos.X + d*math.Cos(a), Y: target.pos.Y, Z: target.pos.Z + d*math.Sin(a)}, 2)
				if q := dequantise(quantise(loc.Pos)); ok && math.Abs(q.Dist(target.pos)-d) < 0.2 {
					return q
				}
			}
			t.Fatalf("no ground %v m from the target", d)
			return navmesh.Vec3{}
		}
		switch {
		case near == nil:
			near, p.pos = p, spot(1.5)
		case far == nil:
			far, p.pos = p, spot(3)
		}
	}
	if near == nil || far == nil {
		t.Fatal("not enough Protoceratops")
	}
	h.r.updateInterest()
	for _, p := range []*entity{target, near, far} {
		p.hp, p.maxHP = 500, 500 // so nothing dies of it
	}
	// Attacking it, with the next cast a long way off: key 4 strikes at once, in its place.
	h.r.setTarget(me(), tid)
	me().nextSwing = h.r.tick + 1000
	cl.take()
	charms := me().items.Equipped(item.Ammo).Qty

	h.useAbility(1, 4, 0, navmesh.Vec3{})
	h.r.Step()
	msgs := cl.take()
	b, ok := first[*proto.Blast](msgs)
	if !ok || b.Source != uint32(me().id) || b.Target != uint32(tid) || b.Radius != 200 {
		t.Fatalf("blast %+v (%+v)", b, msgs)
	}
	st := h.r.attackOf(me())
	hits := map[uint32]int{}
	for _, m := range all[*proto.Hit](msgs) {
		if m.Source != uint32(me().id) {
			continue
		}
		hits[m.Target]++
		limit := (st.maxHit*125 + 50) / 100
		if m.Target != uint32(tid) {
			limit = (st.maxHit*50 + 50) / 100
		}
		if int(m.Amount) > limit {
			t.Fatalf("hit %d for %d, more than %d", m.Target, m.Amount, limit)
		}
	}
	if hits[uint32(tid)] != 1 || hits[uint32(near.id)] != 1 || hits[uint32(far.id)] != 0 || h.r.Stats.BlastSplashes != 1 {
		t.Fatalf("hits %v (target %d, near %d, far %d)", hits, tid, near.id, far.id)
	}
	if got := me().items.Equipped(item.Ammo).Qty; got != charms-1 {
		t.Fatalf("%d charm stones left, want %d", got, charms-1)
	}
	if h.r.get(near.id).target != me().id || h.r.get(far.id).target != 0 {
		t.Fatal("the splashed one didn't fight back, or the far one did")
	}
	if k := keysOf(t, msgs); k[3].Ability != "blast" || k[3].ReadyTick < h.r.tick+uint32(15*h.hz)-1 {
		t.Fatalf("key 4 %+v at tick %d", k[3], h.r.tick)
	}
}

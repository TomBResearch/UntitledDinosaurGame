package region

import (
	"math"
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/combat"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/navmesh"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// Ranged combat through Region.Step (docs/design/combat.md, "Ranged"): the starting Fern slingshot
// and stone shot (slots 5 and 6 of the starting kit) on the greybox's raptors, and line of sight on a
// small mesh with a wall.

// readySlingshot wields the starting Fern slingshot and puts the stone shot in the ammo slot.
func (h *harness) readySlingshot(s SessionID) {
	h.t.Helper()
	h.itemAction(s, proto.ItemContainerInventory, 5, "fern_slingshot", proto.ItemOptionEquip)
	h.r.Step()
	h.itemAction(s, proto.ItemContainerInventory, 6, "stone_shot", proto.ItemOptionEquip)
	h.r.Step()
	e := h.entity(s)
	if w := e.items.Weapon(); w == nil || !w.FiresAmmo() || e.items.Equipped(item.Ammo).Qty != 50 {
		h.t.Fatalf("wielding %v with %v", w, e.items.Equipped(item.Ammo))
	}
}

// sees reports whether nothing on the navmesh stands between a and b.
func (h *harness) sees(a, b navmesh.Vec3) bool {
	hit, ok := h.mesh.Raycast(a, b)
	return ok && !hit.Blocked
}

// besideAt puts player s about d metres from a creature of this type that's standing still, where
// they can see it, and returns its id.
func (h *harness) besideAt(s SessionID, typeID string, d float64) EntityID {
	h.t.Helper()
	for range 40 * h.hz {
		for _, c := range h.creatures(typeID) {
			if c.moving {
				continue
			}
			for _, off := range besideOffsets(d) {
				p := h.ground(c.pos.X+off[0], c.pos.Z+off[1])
				if math.Abs(p.Dist(c.pos)-d) < 0.5 && h.sees(p, c.pos) {
					h.place(s, p)
					return c.id
				}
			}
		}
		h.r.Step()
	}
	h.t.Fatalf("nowhere %v m from a still %s", d, typeID)
	return 0
}

// besideOffsets are the places d metres from a creature that besideAt tries: east, west, south and
// north first, then twelve more round it.
func besideOffsets(d float64) [][2]float64 {
	offs := [][2]float64{{d, 0}, {-d, 0}, {0, d}, {0, -d}}
	for i := range 16 {
		if i%4 == 0 {
			continue // the four above
		}
		a := float64(i) * math.Pi / 8
		offs = append(offs, [2]float64{d * math.Cos(a), d * math.Sin(a)})
	}
	return offs
}

// The M5 acceptance for Ranged: kill a raptor with the starting slingshot from 8 m without walking,
// one stone shot used per attack, Ranged XP for the damage, and some shot left under it to pick up,
// which goes back into the ammo slot.
func TestKillARaptorWithTheSlingshot(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.r.cfg.IdleTicks = 0
	ledger := &itemLedger{}
	h.r.cfg.Ledger = ledger
	cl := h.joinFighter(1, c, nil)
	h.readySlingshot(1)
	me := func() *entity { return h.entity(1) } // re-read: new ground items can move entities
	rid := h.besideAt(1, "small_raptor", 8)
	from := me().pos
	cl.take()
	rules := h.r.cfg.Combat
	startHP := me().skills.XP(rules.Hitpoints)
	stone := c.Items.Get("stone_shot")
	weapon := me().items.Weapon()

	h.attack(1, rid)
	var fired []uint32 // the ticks of the player's shots
	dealt, hits := 0, 0
	died := false
	h.stepUntil(300*h.hz, "the raptor dying", func() bool {
		for _, m := range cl.take() {
			switch m := m.(type) {
			case *proto.Projectile:
				if m.Source != uint32(me().id) {
					continue
				}
				fired = append(fired, h.r.tick)
				r := h.r.get(rid)
				if m.Target != uint32(rid) || m.ItemID != "stone_shot" {
					t.Fatalf("projectile %+v", m)
				}
				if d := me().pos.Dist(r.pos); d > weapon.RangeM+1e-6 || !h.sees(me().pos, r.pos) {
					t.Fatalf("fired from %.2f m (range %v), line of sight %v", d, weapon.RangeM, h.sees(me().pos, r.pos))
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
		if len(fired) == 0 && me().pos != from {
			t.Fatal("walked although the raptor was in range and in sight")
		}
		return died
	})
	if len(fired) == 0 || hits != len(fired) || dealt != 30 {
		t.Fatalf("%d shots, %d hits, %d damage", len(fired), hits, dealt)
	}
	// One every 2.4 s, the first at once.
	every := uint32(2400 * h.hz / 1000)
	for i := 1; i < len(fired); i++ {
		if fired[i]-fired[i-1] != every {
			t.Fatalf("shots at ticks %v, want every %d", fired, every)
		}
	}
	// One shot used per attack: the rest are still worn.
	shots := int64(len(fired))
	if got := int64(me().items.Equipped(item.Ammo).Qty); got != 50-shots || h.r.Stats.ShotsFired != uint64(shots) {
		t.Fatalf("%d shot left after %d shots (%d counted)", got, shots, h.r.Stats.ShotsFired)
	}
	// Attack stance with a slingshot: 4 Ranged XP per damage, a third of that to Hitpoints, no Strength.
	if got := me().skills.XP(rules.Ranged); got != int64(4*dealt) {
		t.Fatalf("%d Ranged XP for %d damage", got, dealt)
	}
	if got := me().skills.XP(rules.Hitpoints) - startHP; got != int64(4*dealt/3) {
		t.Fatalf("%d Hitpoints XP for %d damage", got, dealt)
	}
	if me().skills.XP(rules.Strength) != 0 || me().skills.XP(rules.Defence) != 0 {
		t.Fatal("Strength or Defence XP from a slingshot in the attack stance")
	}

	// Recovered shot lies on the ground for the player; the rest was used up. Nothing is lost or made.
	h.r.Step() // place what landed this tick
	recovered := int64(h.r.Stats.ShotsRecovered)
	var piles []EntityID
	var onGround int64
	for i := range h.r.ents {
		if g := &h.r.ents[i]; g.id != 0 && g.kind == proto.EntityKindGroundItem && g.ground.Def == stone {
			if g.owner != me().key {
				t.Fatalf("someone else's shot: %q", g.owner)
			}
			piles = append(piles, g.id)
			onGround += int64(g.ground.Qty)
		}
	}
	if recovered == 0 || onGround != recovered || len(piles) == 0 || len(piles) > int(recovered) {
		t.Fatalf("%d recovered, %d on the ground in %d piles", recovered, onGround, len(piles))
	}
	if ledger.byReason[item.ReasonFired] != shots-recovered || ledger.byItem[stone] != -(shots-recovered) {
		t.Fatalf("ledger: %d fired and lost, %+d stone shot; want %d", ledger.byReason[item.ReasonFired], ledger.byItem[stone], shots-recovered)
	}
	// Picking a pile up puts it back in the ammo slot.
	worn := int64(me().items.Equipped(item.Ammo).Qty)
	pile := piles[0]
	n := int64(h.r.get(pile).ground.Qty)
	h.send(Input{Kind: InputIntent, Session: 1, Msg: &proto.GroundTake{Entity: uint32(pile)}})
	h.stepUntil(30*h.hz, "picking it up", func() bool { return int64(me().items.Equipped(item.Ammo).Qty) == worn+n })
	for i := range item.InventorySize {
		if me().items.Inventory(i).Def == stone {
			t.Fatal("picked-up shot went in the inventory, not the ammo slot")
		}
	}
}

// A recovered shot joins the shooter's pile of the same shot nearby, which lasts the ground item time
// again; anywhere else, it's a new pile. With no recovery, every shot is used up.
func TestRecoveredShotGoesInOnePile(t *testing.T) {
	c, _ := testData(t)
	h := newHarness(t)
	ledger := &itemLedger{}
	h.r.cfg.Ledger = ledger
	cl, _ := h.joinWithItems(1, "Grug", item.Holder{})
	e := h.entity(1)
	stone, flint := c.Items.Get("stone_shot"), c.Items.Get("flint_shot")
	shot := func(d *item.Def) item.Stack { return item.Stack{Def: d, Qty: 1} }
	at := h.ground(e.pos.X+3, e.pos.Z)
	h.r.cfg.Combat = withRecovery(h.r.cfg.Combat, 100)
	h.r.landShot(e, at, shot(stone))
	h.r.Step()
	pile := h.groundAt(at)
	if pile == nil || pile.ground.Qty != 1 {
		t.Fatal("no pile")
	}
	pid, expires := pile.id, pile.expires
	cl.take()
	h.steps(10)
	e = h.entity(1)
	h.r.landShot(e, h.ground(at.X+0.5, at.Z), shot(stone)) // within pile_m: the same pile
	h.r.landShot(e, at, shot(flint))                       // another kind: its own pile
	h.r.landShot(e, h.ground(at.X+3, at.Z), shot(stone))   // further: a new pile
	h.r.Step()
	pile = h.r.get(pid)
	if pile.ground.Qty != 2 || pile.expires != expires+10 {
		t.Fatalf("the pile has %d, expiring at %d (was %d)", pile.ground.Qty, pile.expires, expires)
	}
	if g, ok := first[*proto.GroundItem](cl.take()); !ok || g.Entity != uint32(pile.id) || g.Qty != 2 {
		t.Fatalf("no ground_item with the new count: %+v", g)
	}
	if h.r.Stats.ShotsRecovered != 4 || h.countGround() != 3 {
		t.Fatalf("%d recovered into %d piles", h.r.Stats.ShotsRecovered, h.countGround())
	}
	h.r.cfg.Combat = withRecovery(h.r.cfg.Combat, 0)
	h.r.landShot(h.entity(1), at, shot(stone))
	h.r.Step()
	if pile = h.r.get(pid); pile.ground.Qty != 2 || ledger.byReason[item.ReasonFired] != 1 || ledger.byItem[stone] != -1 {
		t.Fatalf("an unrecovered shot: pile %d, ledger %v", pile.ground.Qty, ledger.byItem)
	}
}

func withRecovery(r *combat.Rules, pct int) *combat.Rules {
	n := *r
	n.RecoverPct[item.Ranged] = pct
	return &n
}

// groundAt is the ground item nearest p, within 0.1 m.
func (h *harness) groundAt(p navmesh.Vec3) *entity {
	for i := range h.r.ents {
		if g := &h.r.ents[i]; g.id != 0 && g.kind == proto.EntityKindGroundItem && g.pos.DistXZ(p) < 0.1 {
			return g
		}
	}
	return nil
}

func (h *harness) countGround() int {
	n := 0
	for i := range h.r.ents {
		if h.r.ents[i].id != 0 && h.r.ents[i].kind == proto.EntityKindGroundItem {
			n++
		}
	}
	return n
}

// With no shot, or shot too good for the slingshot, you don't attack and you're told why; running out
// mid-fight stops you. Shot needs its Ranged level to wear.
func TestNoShotOrShotTooGood(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.r.cfg.IdleTicks = 0
	cl := h.joinFighter(1, c, nil)
	me := func() *entity { return h.entity(1) } // re-read: new ground items can move entities
	h.itemAction(1, proto.ItemContainerInventory, 5, "fern_slingshot", proto.ItemOptionEquip)
	h.r.Step()
	rid := h.besideAt(1, "small_raptor", 8)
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
		if _, shot := first[*proto.Projectile](msgs); shot || me().target != 0 || me().moving {
			t.Fatalf("attacking anyway: target %d, moving %v", me().target, me().moving)
		}
	}
	note(proto.RangedNoteNoAmmo, "")

	// Flint shot needs Ranged 20 to wear; at 20, it's too good for a Fern slingshot.
	slot := func(id string) uint8 {
		for i := range item.InventorySize {
			if st := me().items.Inventory(i); !st.Empty() && st.Def.ID == id {
				return uint8(i)
			}
		}
		t.Fatalf("no %s", id)
		return 0
	}
	if err := me().items.Add(c.Items.Get("flint_shot"), 1, item.ReasonTest, nil); err != nil {
		t.Fatal(err)
	}
	if err := me().items.Add(c.Items.Get("pine_slingshot"), 1, item.ReasonTest, nil); err != nil {
		t.Fatal(err)
	}
	h.itemAction(1, proto.ItemContainerInventory, slot("flint_shot"), "flint_shot", proto.ItemOptionEquip)
	h.r.Step()
	if m, ok := first[*proto.ItemRefused](cl.take()); !ok || m.Reason != proto.ItemRefusalLevelTooLow || m.Skill != "ranged" || m.Level != 20 {
		t.Fatalf("wore flint shot at Ranged 1: %+v", m)
	}
	h.setLevel(c, 1, "ranged", 20)
	h.itemAction(1, proto.ItemContainerInventory, slot("flint_shot"), "flint_shot", proto.ItemOptionEquip)
	h.r.Step()
	cl.take()
	note(proto.RangedNoteAmmoTooStrong, "flint_shot")

	// A Pine slingshot fires it: one shot, then it runs out and stops.
	h.itemAction(1, proto.ItemContainerInventory, slot("pine_slingshot"), "pine_slingshot", proto.ItemOptionEquip)
	h.r.Step()
	cl.take()
	h.attack(1, rid)
	shots := 0
	var out *proto.RangedMessage
	h.stepUntil(30*h.hz, "running out", func() bool {
		for _, m := range cl.take() {
			switch m := m.(type) {
			case *proto.Projectile:
				if m.Source == uint32(me().id) {
					if m.ItemID != "flint_shot" {
						t.Fatalf("fired %s", m.ItemID)
					}
					shots++
				}
			case *proto.RangedMessage:
				out = m
			}
		}
		return out != nil || h.r.get(rid).dead
	})
	if out == nil || out.Note != proto.RangedNoteNoAmmo || shots != 1 || me().target != 0 || !me().items.Equipped(item.Ammo).Empty() {
		t.Fatalf("%d shots, then %+v; target %d", shots, out, me().target)
	}
}

// wallRegion is a U-shaped mesh: two 4 m wide arms running north from a strip along the south edge,
// with a 2 m gap between them (a wall). A raptor lives at the top of the east arm.
func wallRegion(t *testing.T) *navmesh.Region {
	t.Helper()
	v := []navmesh.Vec3{
		{X: 0, Z: 0}, {X: 4, Z: 0}, {X: 6, Z: 0}, {X: 10, Z: 0}, // 0-3: the south edge
		{X: 0, Z: 4}, {X: 4, Z: 4}, {X: 6, Z: 4}, {X: 10, Z: 4}, // 4-7
		{X: 0, Z: 20}, {X: 4, Z: 20}, {X: 6, Z: 20}, {X: 10, Z: 20}, // 8-11: the arms' ends
	}
	m, err := navmesh.Build(v, [][]int{{0, 1, 5, 4}, {1, 2, 6, 5}, {2, 3, 7, 6}, {4, 5, 9, 8}, {6, 7, 11, 10}})
	if err != nil {
		t.Fatal(err)
	}
	return &navmesh.Region{ID: "test_wall", Mesh: m, PlayerSpawns: []navmesh.Vec3{{X: 2, Z: 2}},
		CreatureSpawns: []navmesh.CreatureSpawn{{CreatureID: "small_raptor", Pos: navmesh.Vec3{X: 8, Z: 16}, Count: 1, WanderRadius: 0.3}}}
}

// Across the wall, 6 m away, the raptor is in range but out of sight: the player walks round until
// they can see it, then stops and fires.
func TestRangedNeedsLineOfSight(t *testing.T) {
	c, _ := testData(t)
	h := harnessFor(t, c, wallRegion(t))
	h.r.cfg.IdleTicks = 0
	cl := h.joinFighter(1, c, nil)
	h.readySlingshot(1)
	me := func() *entity { return h.entity(1) } // re-read: new ground items can move entities
	rid := h.creatures("small_raptor")[0].id
	h.place(1, h.ground(2, 16))
	rpos := func() navmesh.Vec3 { return h.r.get(rid).pos }
	if d := me().pos.Dist(rpos()); d > 10 || h.sees(me().pos, rpos()) {
		t.Fatalf("set-up: %.1f m apart, in sight %v", d, h.sees(me().pos, rpos()))
	}
	cl.take()
	h.attack(1, rid)
	var at navmesh.Vec3
	h.stepUntil(30*h.hz, "a shot", func() bool {
		for _, m := range cl.take() {
			if p, ok := m.(*proto.Projectile); ok && p.Source == uint32(me().id) {
				at = me().pos
				return true
			}
		}
		if h.r.Stats.ShotsFired == 0 && h.sees(me().pos, rpos()) && me().pos.Dist(rpos()) <= 10-0.3 && !me().moving {
			t.Fatal("standing in range and in sight without firing")
		}
		return false
	})
	if at.X < 4 || at.Dist(rpos()) > 10 || !h.sees(at, rpos()) {
		t.Fatalf("fired from %v at %v (%.1f m)", at, rpos(), at.Dist(rpos()))
	}
	h.r.Step()
	if me().moving {
		t.Fatal("still walking after firing")
	}
}

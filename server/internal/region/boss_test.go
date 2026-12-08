package region

import (
	"math"
	"slices"
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/content"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/navmesh"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/persist"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/shape"
)

// The Raptor matriarch, M5's mini-boss (docs/design/combat.md, "The Raptor matriarch"), through
// Region.Step on the greybox's real lair: her pounce and tail sweep shown on the ground and dodged
// (or not), the double pounce, the call and the creatures it brings, her drops, dying in her lair,
// and the M5 acceptance flow: a tier-20 player beats her by dashing out of everything she shows.

// Her lair is on the north-west plateau; the camp fire and respawn point are at the top of the ramp.
var (
	lairHome    = navmesh.Vec3{X: -68, Y: 12, Z: -72}
	lairRespawn = navmesh.Vec3{X: -43.5, Y: 12, Z: -57}
)

// matriarch is the live Raptor matriarch.
func (h *harness) matriarch() *entity {
	h.t.Helper()
	ms := h.creatures("raptor_matriarch")
	if len(ms) != 1 {
		h.t.Fatalf("%d Raptor matriarchs, want the lair's 1", len(ms))
	}
	return ms[0]
}

// joinBossFighter joins a saved character at Strength 20, Defence 15 and Hitpoints 20, wielding a
// Stone club in a full set of hide armour, with ten Coelacanths in slots 6 to 15: tier-20 gear.
func (h *harness) joinBossFighter(s SessionID, c *content.Content) *fakeClient {
	h.t.Helper()
	ids := []string{"stone_club", "hide_boots", "hide_gloves", "hide_cap", "hide_leggings", "hide_tunic"}
	items := kit(h.t.(*testing.T), c, ids...)
	if err := items.Add(c.Items.Get("coelacanth"), 10, item.ReasonTest, nil); err != nil {
		h.t.Fatal(err)
	}
	xp := map[string]int64{"strength": c.XP.XPForLevel(20), "defence": c.XP.XPForLevel(15), "hitpoints": c.XP.XPForLevel(20)}
	cl := &fakeClient{t: h.t, r: h.r}
	h.clients[s] = cl
	h.send(Input{Kind: InputJoin, Session: s, Client: cl, Name: "Grug", Character: "char-1", Lease: "lease-1",
		HP: persist.HPFull, Items: &items, XP: xp, AutoRetaliate: true})
	h.r.Step()
	w, ok := first[*proto.Welcome](cl.take())
	if !ok {
		h.t.Fatal("no welcome")
	}
	h.ids[s] = EntityID(w.Entity)
	for i, id := range ids {
		h.itemAction(s, proto.ItemContainerInventory, uint8(i), id, proto.ItemOptionEquip)
		h.r.Step()
	}
	e := h.entity(s)
	if b := e.items.Bonuses(); e.items.Weapon() == nil || b.Defence[item.Melee] != 22 || e.maxHP != 200 {
		h.t.Fatalf("not ready for the boss: bonuses %+v, max HP %d", b, e.maxHP)
	}
	cl.take()
	// Room for the creatures she calls, so their slots don't move the entities these tests hold.
	h.r.ents = slices.Grow(h.r.ents, 16)
	return cl
}

// nearHer puts player s d metres east of the matriarch (on the plateau), not fighting yet.
func (h *harness) nearHer(s SessionID, d float64) *entity {
	h.t.Helper()
	m := h.matriarch()
	h.stepUntil(30*h.hz, "the matriarch standing still", func() bool { return !m.moving })
	h.place(s, h.ground(m.pos.X+d, m.pos.Z))
	return m
}

// fightHer starts player s fighting the matriarch from 3 m away, and steps until she's fighting back
// with her fight's timers set.
func (h *harness) fightHer(s SessionID) *entity {
	h.t.Helper()
	m := h.nearHer(s, 3)
	h.attack(s, m.id)
	h.stepUntil(h.hz, "the matriarch fighting back", func() bool { return m.target == h.ids[s] && m.creature.boss.engaged })
	return m
}

// nextShape steps until a ground shape is shown to cl, and returns it (with every message so far).
func (h *harness) nextShape(cl *fakeClient, max int) (*proto.GroundShape, []proto.Message) {
	h.t.Helper()
	var msgs []proto.Message
	for range max {
		h.r.Step()
		msgs = append(msgs, cl.take()...)
		if g, ok := first[*proto.GroundShape](msgs); ok {
			return g, msgs
		}
	}
	h.t.Fatalf("no ground shape within %d ticks", max)
	return nil, nil
}

// shapeOf is a shown shape as the server checks it.
func shapeOf(g *proto.GroundShape) shape.Shape {
	return shape.Shape{Kind: shape.Kind(g.Kind), Origin: dequantise(g.Origin), Facing: float64(g.Facing) / 100 * math.Pi / 180,
		Radius: float64(g.Radius) / 100, Inner: float64(g.Inner) / 100, AngleDeg: float64(g.Angle),
		Length: float64(g.Length) / 100, Width: float64(g.Width) / 100}
}

// hitsFrom is how much each hit from src on target in msgs did.
func hitsFrom(msgs []proto.Message, src, target EntityID) []int {
	var out []int
	for _, m := range all[*proto.Hit](msgs) {
		if EntityID(m.Source) == src && EntityID(m.Target) == target {
			out = append(out, int(m.Amount))
		}
	}
	return out
}

// awayFromShape is a point 6 m from g's origin, straight out through p (or east if p is on it).
func awayFromShape(g *proto.GroundShape, p navmesh.Vec3) navmesh.Vec3 {
	o := dequantise(g.Origin)
	dx, dz := p.X-o.X, p.Z-o.Z
	if d := math.Hypot(dx, dz); d > 0.05 {
		dx, dz = dx/d, dz/d
	} else {
		dx, dz = 1, 0
	}
	return navmesh.Vec3{X: p.X + dx*6, Y: p.Y, Z: p.Z + dz*6}
}

func TestTheMatriarchsLair(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.r.Step()
	m := h.matriarch()
	d := m.creature.def
	if d.Level != 80 || m.combatLevel != 80 || d.MaxHP != 400 || m.hp != 400 || d.MaxHit != 12 {
		t.Fatalf("matriarch %+v", d)
	}
	if d.Aggro != 8 || d.Leash != 18 || d.RespawnTicks != uint32(120*h.hz) || d.Boss == nil || d.Boss.Call == nil ||
		d.Boss.Call.Creature != c.Creatures.Get("small_raptor") || d.Boss.Call.Count != 2 {
		t.Fatalf("matriarch %+v, boss %+v", d, d.Boss)
	}
	if home := h.home(m); home.DistXZ(lairHome) > 0.5 || math.Abs(home.Y-12) > 0.5 {
		t.Fatalf("her home is %v, want the plateau at %v", home, lairHome)
	}
	// Every attack shows for at least the minimum warning; the heavier sweep for longer.
	for _, a := range d.Boss.Attacks {
		if a.WarnTicks < h.r.cfg.Abilities.MinWarnTicks {
			t.Fatalf("%s shows for %d ticks", a.ID, a.WarnTicks)
		}
	}
	if p, s := d.Boss.Attacks[0], d.Boss.Attacks[1]; p.ID != "pounce" || s.ID != "tail_sweep" || s.WarnTicks <= p.WarnTicks ||
		s.Damage <= p.Damage {
		t.Fatalf("attacks %+v", d.Boss.Attacks)
	}
	// The ramp-top camp fire is the nearest respawn point to the lair, and a camp fire to cook at.
	if r := h.r.nearestRespawn(h.home(m)); r.DistXZ(lairRespawn) > 0.1 {
		t.Fatalf("dying in the lair respawns at %v, want the ramp top %v", r, lairRespawn)
	}
	fire := false
	for _, f := range h.r.stations[proto.StationKindCampFire] {
		fire = fire || f.DistXZ(navmesh.Vec3{X: -42, Z: -58}) < 1
	}
	if !fire {
		t.Fatal("no camp fire at the top of the ramp")
	}
	// Past her leash and wander from her home, so nobody wakes up in a fight.
	if dist := lairRespawn.Dist(h.home(m)); dist < d.Leash+d.WanderRadius {
		t.Fatalf("the camp is only %.1f m from her home", dist)
	}
}

// She attacks anyone who comes within 8 m, and leaves alone anyone further.
func TestTheMatriarchIsAggressive(t *testing.T) {
	h := newCreaturesHarness(t)
	h.r.cfg.IdleTicks = 0
	h.join(1, "Ugg")
	m := h.nearHer(1, 11)
	h.steps(2 * h.hz)
	if m.target != 0 {
		t.Fatal("she attacked someone 11 m away")
	}
	h.place(1, h.ground(m.pos.X+6, m.pos.Z))
	h.stepUntil(2, "her attacking someone 6 m away", func() bool { return m.target == h.ids[1] })
	if h.r.Stats.Aggro != 1 || m.speed != m.creature.def.RunSpeed {
		t.Fatalf("aggro %d, speed %d", h.r.Stats.Aggro, m.speed)
	}
}

// Her pounce: a circle where you stand, a second before it lands. She leaps and lands in its middle,
// and doesn't bite while it shows. Standing in it costs 20; dashing out costs nothing.
func TestHerPounce(t *testing.T) {
	for _, dash := range []bool{false, true} {
		name := "standing still"
		if dash {
			name = "dashing out"
		}
		t.Run(name, func(t *testing.T) {
			c, _ := testData(t)
			h := newCreaturesHarness(t)
			h.r.cfg.IdleTicks = 0
			cl := h.joinBossFighter(1, c)
			e := h.entity(1)
			m := h.fightHer(1)
			m.creature.boss.next[1] = math.MaxUint32 // no sweep: just the pounce
			g, _ := h.nextShape(cl, 5*h.hz)
			if g.Kind != proto.ShapeKindCircle || g.Radius != 250 || g.LandTick != h.r.tick+uint32(h.hz) {
				t.Fatalf("pounce %+v at tick %d", g, h.r.tick)
			}
			if g.Source != uint32(m.id) || g.Attack != "pounce" {
				t.Fatalf("the pounce's shape says it's %q from %d, not her (%d) pouncing", g.Attack, g.Source, m.id)
			}
			s := shapeOf(g)
			if !s.Contains(e.pos) || !m.moving {
				t.Fatal("the pounce isn't where the player stands, or she isn't leaping")
			}
			if dash {
				h.useAbility(1, 1, 0, awayFromShape(g, e.pos))
			}
			var msgs []proto.Message
			for h.r.tick < g.LandTick {
				h.r.Step()
				msgs = append(msgs, cl.take()...)
				if h.r.tick < g.LandTick && len(hitsFrom(msgs, m.id, e.id)) > 0 {
					t.Fatal("she bit while her pounce was showing")
				}
			}
			if m.pos.DistXZ(s.Origin) > 0.05 {
				t.Fatalf("she landed at %v, not in the middle %v", m.pos, s.Origin)
			}
			hits := hitsFrom(msgs, m.id, e.id)
			if dash {
				if s.Contains(e.pos) || len(hits) > 0 && hits[0] == 20 {
					t.Fatalf("dashed to %v and was still hit %v", e.pos, hits)
				}
				return
			}
			if len(hits) == 0 || hits[0] != 20 {
				t.Fatalf("standing in the pounce: hits %v, want 20", hits)
			}
		})
	}
}

// Her tail sweep: a ring round her, from 1 m to 4.5 m, 1.4 s before it lands, for 30. A dash from
// melee range clears it; Brace halves it.
func TestHerTailSweep(t *testing.T) {
	for _, how := range []string{"standing still", "dashing out", "bracing"} {
		t.Run(how, func(t *testing.T) {
			c, _ := testData(t)
			h := newCreaturesHarness(t)
			h.r.cfg.IdleTicks = 0
			cl := h.joinBossFighter(1, c)
			e := h.entity(1)
			m := h.fightHer(1)
			m.creature.boss.next[0] = math.MaxUint32 // no pounce: just the sweep
			g, _ := h.nextShape(cl, 10*h.hz)
			if g.Kind != proto.ShapeKindRing || g.Inner != 100 || g.Radius != 450 ||
				g.LandTick != h.r.tick+uint32(7*h.hz/5) {
				t.Fatalf("sweep %+v at tick %d", g, h.r.tick)
			}
			if g.Source != uint32(m.id) || g.Attack != "tail_sweep" {
				t.Fatalf("the sweep's shape says it's %q from %d, not her (%d) sweeping", g.Attack, g.Source, m.id)
			}
			s := shapeOf(g)
			if !s.Contains(e.pos) || m.moving || s.Origin.DistXZ(m.pos) > 0.01 {
				t.Fatalf("the player at %.2f m from her isn't in the sweep round her", e.pos.DistXZ(m.pos))
			}
			switch how {
			case "dashing out":
				h.useAbility(1, 1, 0, awayFromShape(g, e.pos))
			case "bracing":
				h.useAbility(1, 3, 0, navmesh.Vec3{})
				h.steps(int(g.LandTick-h.r.tick) - 20) // brace lasts 2 s: start it in the last second
			}
			var msgs []proto.Message
			for h.r.tick < g.LandTick {
				h.r.Step()
				msgs = append(msgs, cl.take()...)
			}
			hits := hitsFrom(msgs, m.id, e.id)
			want := map[string]int{"standing still": 30, "bracing": 15}[how]
			if how == "dashing out" {
				if s.Contains(e.pos) || h.r.Stats.ShapeHits != 0 {
					t.Fatalf("a dash from melee range left the player in the ring at %.2f m", e.pos.DistXZ(m.pos))
				}
				return
			}
			if len(hits) == 0 || hits[0] != want {
				t.Fatalf("hits %v, want %d", hits, want)
			}
		})
	}
}

// At or below half her HP she pounces twice in a row, 1.2 s apart; above it, once.
func TestHerDoublePounceBelowHalf(t *testing.T) {
	for _, half := range []bool{false, true} {
		c, _ := testData(t)
		h := newCreaturesHarness(t)
		h.r.cfg.IdleTicks = 0
		cl := h.joinBossFighter(1, c)
		e := h.entity(1)
		m := h.fightHer(1)
		m.creature.boss.next[1] = math.MaxUint32
		if half {
			m.hp = m.maxHP / 2
		}
		e.hp = e.maxHP
		var casts []uint32
		for range 6 * h.hz {
			h.r.Step()
			for range all[*proto.GroundShape](cl.take()) {
				casts = append(casts, h.r.tick)
			}
			e.hp = e.maxHP // stay standing in it all
		}
		switch {
		case !half && len(casts) != 1:
			t.Fatalf("above half: %d pounces in 6 s, want 1", len(casts))
		case half && (len(casts) != 2 || casts[1]-casts[0] != uint32(6*h.hz/5)):
			t.Fatalf("at half: pounces at %v, want two 1.2 s apart", casts)
		}
	}
}

// At half her HP she calls, once a fight: two small raptors appear beside her and fight her target.
// They drop nothing, and go as soon as her fight ends; after she heals at home she can call again.
func TestHerCallForHelp(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.r.cfg.IdleTicks = 0
	cl := h.joinBossFighter(1, c)
	e := h.entity(1)
	m := h.fightHer(1)
	before := len(h.raptors())
	m.hp = m.maxHP/2 + 1
	h.steps(2)
	if h.r.Stats.BossCalls != 0 {
		t.Fatal("she called above half her HP")
	}
	m.hp = m.maxHP / 2
	h.r.Step()
	msgs := cl.take()
	if call, ok := first[*proto.CreatureCall](msgs); !ok || EntityID(call.Entity) != m.id {
		t.Fatalf("no creature_call from her: %v", msgs)
	}
	called := func() []*entity {
		var out []*entity
		for _, r := range h.raptors() {
			if r.creature.leader == m.id {
				out = append(out, r)
			}
		}
		return out
	}
	pack := called()
	if len(pack) != 2 || len(h.raptors()) != before+2 {
		t.Fatalf("%d called raptors", len(pack))
	}
	for _, r := range pack {
		if d := r.pos.DistXZ(m.pos); d > summonSideM+0.1 {
			t.Fatalf("a called raptor appeared %.1f m from her", d)
		}
	}
	h.r.Step()
	for _, r := range pack {
		if r.target != e.id || r.speed != r.creature.def.RunSpeed {
			t.Fatal("a called raptor isn't fighting her target")
		}
	}
	// Once a fight, however low she goes.
	m.hp = m.maxHP / 4
	h.steps(h.hz)
	if h.r.Stats.BossCalls != 1 || len(called()) != 2 {
		t.Fatalf("%d calls, %d called", h.r.Stats.BossCalls, len(called()))
	}

	// A called raptor drops nothing when it dies.
	r := pack[0]
	ground := h.countGround()
	r.creature.hurtBy(e.key, 1)
	h.r.damage(r, e, int(r.hp))
	h.steps(int(h.r.cfg.Combat.CorpseTicks) + 2)
	if h.countGround() != ground || h.r.get(r.id) != nil {
		t.Fatal("a called raptor dropped loot, or its body stayed")
	}
	for _, d := range h.r.dueCreatures {
		if h.r.sites[d.site].def.ID == "small_raptor" && len(h.raptors()) < before {
			t.Fatal("a called raptor is due to respawn")
		}
	}

	// She leashes (her target ran too far): the rest of the pack goes at once.
	h.r.setTarget(e, 0) // and stopped attacking her
	e.retaliate = false
	h.place(1, h.ground(lairRespawn.X, lairRespawn.Z))
	h.stepUntil(30*h.hz, "her giving up", func() bool { return m.target == 0 })
	h.r.Step()
	if len(called()) != 0 || h.r.Stats.SummonsGone != 1 {
		t.Fatalf("%d called raptors still here after she gave up", len(called()))
	}
	// Home and healed, she starts the next fight from the beginning: she can call again.
	h.stepUntil(60*h.hz, "her healing at home", func() bool { return m.hp == m.maxHP && !m.creature.returning })
	if m.creature.boss.called || m.creature.boss.engaged {
		t.Fatal("her fight didn't reset at home")
	}
	h.place(1, h.ground(m.pos.X+3, m.pos.Z))
	h.stepUntil(2, "a new fight", func() bool { return m.target == e.id })
	m.hp = m.maxHP / 2
	h.r.Step()
	if h.r.Stats.BossCalls != 2 || len(called()) != 2 {
		t.Fatal("she didn't call in her next fight")
	}
}

// When she dies, her pack goes, and her loot is the top damage dealer's: bones and shells always.
func TestTheMatriarchsDeathAndDrops(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.r.cfg.IdleTicks = 0
	cl := h.joinBossFighter(1, c)
	e := h.entity(1)
	m := h.fightHer(1)
	m.hp = m.maxHP / 2
	h.steps(2)
	if len(h.raptors()) != 5 {
		t.Fatalf("%d raptors, want the greybox's 3 and her 2", len(h.raptors()))
	}
	cl.take()
	m.creature.hurtBy(e.key, 1)
	h.r.damage(m, e, int(m.hp))
	h.r.Step()
	msgs := cl.take()
	got := map[string]int{}
	for _, g := range all[*proto.GroundItem](msgs) {
		got[g.ItemID] += int(g.Qty)
	}
	if got["bones"] != 3 || got["shells"] < 25 {
		t.Fatalf("her loot %v, want 3 bones and at least 25 shells", got)
	}
	if len(h.raptors()) != 3 {
		t.Fatalf("%d raptors after she died, want her pack gone", len(h.raptors()))
	}
	// She comes back 2 minutes after she died.
	died := h.r.tick - 1
	h.stepUntil(130*h.hz, "her respawn", func() bool { return len(h.creatures("raptor_matriarch")) == 1 })
	if h.r.tick-died != uint32(120*h.hz) {
		t.Fatalf("she came back after %d ticks", h.r.tick-died)
	}
}

// Death is safe; dying in her lair wakes you at the camp fire at the top of the ramp.
func TestDyingInTheLair(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.r.cfg.IdleTicks = 0
	cl := h.joinBossFighter(1, c)
	e := h.entity(1)
	m := h.fightHer(1)
	h.r.damage(e, m, int(e.hp))
	if !e.dead {
		t.Fatal("not dead")
	}
	cl.take()
	h.stepUntil(5*h.hz, "the respawn", func() bool { return !e.dead })
	if e.pos.DistXZ(lairRespawn) > 0.1 {
		t.Fatalf("respawned at %v, want the ramp top %v", e.pos, lairRespawn)
	}
	h.r.Step()
	if m.target != 0 {
		t.Fatal("she's still fighting someone who died")
	}
}

// The M5 acceptance flow: a player with tier-20 gear beats her by dashing out of every attack she
// shows (and walking out when Dash is still waiting), eating when low, and is never hit by one.
func TestBeatingTheMatriarchByDashing(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.r.cfg.IdleTicks = 0
	cl := h.joinBossFighter(1, c)
	e := h.entity(1)
	m := h.fightHer(1)
	mid := m.id
	type shown struct {
		g *proto.GroundShape
		s shape.Shape
	}
	var showing []shown
	shapeHits, dashes, walks, eaten, shapes := 0, 0, 0, 0, 0
	for range 10 * 60 * h.hz {
		for _, g := range all[*proto.GroundShape](cl.take()) {
			showing = append(showing, shown{g, shapeOf(g)})
			shapes++
		}
		// Get out of anything about to land on us.
		escaping := false
		for _, sh := range showing {
			if !sh.s.Contains(e.pos) || e.dead {
				continue
			}
			escaping = true
			to := awayFromShape(sh.g, e.pos)
			if !e.moving {
				if h.r.tick >= e.abilityReady[0] {
					h.useAbility(1, 1, 0, to)
					dashes++
				} else {
					h.moveTo(1, to)
					walks++
				}
			}
			break
		}
		// Eat when low, otherwise keep fighting her.
		if !escaping && !e.dead {
			if e.hp < e.maxHP*45/100 && h.r.tick >= e.eatUntil {
				for i := range 30 {
					if st := e.items.Inventory(i); st.Def != nil && st.Def.ID == "coelacanth" {
						h.itemAction(1, proto.ItemContainerInventory, uint8(i), "coelacanth", proto.ItemOptionEat)
						eaten++
						break
					}
				}
			} else if e.target != mid && len(showing) == 0 {
				h.attack(1, mid)
			}
		}
		h.r.Step()
		// What landed this tick, and whether it caught us.
		kept := showing[:0]
		for _, sh := range showing {
			if sh.g.LandTick > h.r.tick {
				kept = append(kept, sh)
				continue
			}
			if sh.s.Contains(e.pos) && h.r.tick >= e.invulnUntil {
				shapeHits++
			}
		}
		showing = kept
		if e.dead {
			t.Fatal("the player died")
		}
		if h.r.get(mid) == nil || h.r.get(mid).dead {
			break
		}
	}
	if b := h.r.get(mid); b != nil && !b.dead {
		t.Fatalf("she's still standing after 10 minutes with %d HP", b.hp)
	}
	t.Logf("beaten at tick %d: %d shapes, %d dashes, %d walks, %d eaten, player HP %d", h.r.tick, shapes, dashes, walks, eaten, e.hp)
	if shapeHits != 0 || dashes == 0 || shapes < 4 || h.r.Stats.BossCalls != 1 {
		t.Fatalf("%d of %d shapes hit the player (%d dashes, %d calls)", shapeHits, shapes, dashes, h.r.Stats.BossCalls)
	}
}

// Her one rare drop is the Raptor's eye: announced to the killer, and audited for a saved character.
func TestTheRaptorsEyeIsHerRareDrop(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.r.cfg.IdleTicks = 0
	audit := &fakeRareLog{}
	h.r.cfg.RareDrops = audit
	cl := h.joinBossFighter(1, c)
	e := h.entity(1)
	m := h.fightHer(1)
	e.devLucky = true // her rarest drop, as the dev command would
	cl.take()
	m.creature.hurtBy(e.key, 1)
	h.r.damage(m, e, int(m.hp))
	h.r.Step()
	rare, ok := first[*proto.RareDrop](cl.take())
	if !ok || rare.ItemID != "raptors_eye" || rare.Qty != 1 {
		t.Fatalf("rare drop %+v, want the Raptor's eye", rare)
	}
	if def := c.Items.Get("raptors_eye"); def == nil || !def.Tradeable {
		t.Fatal("the Raptor's eye isn't a tradeable item")
	}
	if len(audit.rows) != 1 || audit.rows[0].Item != "raptors_eye" || audit.rows[0].Creature != "raptor_matriarch" {
		t.Fatalf("audit rows %+v", audit.rows)
	}
}

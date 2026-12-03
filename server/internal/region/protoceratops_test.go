package region

import (
	"math"
	"slices"
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// The Protoceratops, M4's hide creature (docs/design/combat.md, owner 2026-12-03), through
// Region.Step on the greybox's real herd. What makes it slower than a raptor is all in its data.

func TestAProtoceratopsHerdGrazesNearHome(t *testing.T) {
	h := newCreaturesHarness(t)
	herd := h.creatures("protoceratops")
	if len(herd) != 4 {
		t.Fatalf("%d protoceratops, want the greybox's herd of 4", len(herd))
	}
	def := herd[0].creature.def
	if def.Level != 8 || herd[0].combatLevel != 8 || herd[0].hp != def.MaxHP || def.MaxHP != 40 {
		t.Fatalf("protoceratops %+v, level %d", herd[0], def.Level)
	}
	// Slower than a raptor, on its feet and with its attacks; a bit tougher.
	rap := h.r.cfg.Creatures.Get("small_raptor")
	if def.WalkSpeed >= rap.WalkSpeed || def.RunSpeed >= rap.RunSpeed || def.AttackTicks <= rap.AttackTicks ||
		def.MaxHP <= rap.MaxHP || def.Level <= rap.Level {
		t.Fatalf("protoceratops %+v isn't a slower, tougher raptor %+v", def, rap)
	}
	// The herd shares one home.
	for _, p := range herd[1:] {
		if h.home(p) != h.home(herd[0]) {
			t.Fatal("the herd has more than one home")
		}
	}
	walks := 0
	for range 120 * h.hz {
		h.r.Step()
		for _, p := range herd {
			if p.moving && p.path.StartTick == h.r.tick {
				walks++
				if p.path.Speed != def.WalkSpeed {
					t.Fatalf("grazing at %d cm/s, want the walk speed %d", p.path.Speed, def.WalkSpeed)
				}
			}
			if d := p.pos.Dist(h.home(p)); d > def.WanderRadius+0.05 {
				t.Fatalf("a protoceratops wandered %.2f m from home (radius %v)", d, def.WanderRadius)
			}
		}
	}
	// 2 minutes is 8 to 24 wanders each.
	if walks < 20 {
		t.Fatalf("only %d wanders in 2 minutes", walks)
	}
}

// Hit one and it fights back, chasing at its run speed; the rest of the herd keeps grazing (owner:
// no herd defence). Run far enough and it gives up, goes home and heals.
func TestOnlyTheProtoceratopsYouHitFightsBack(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.r.cfg.IdleTicks = 0
	cl := h.joinFighter(1, c, nil)
	h.wieldClub(1)
	e := h.entity(1)
	pid := h.beside(1, "protoceratops")
	p := h.r.get(pid)
	def := p.creature.def
	home := h.home(p)

	h.attack(1, pid)
	h.stepUntil(60*h.hz, "a hit that hurt", func() bool { return p.hp < p.maxHP })
	if p.target != e.id {
		t.Fatal("the protoceratops didn't fight back")
	}
	herdStill := func() {
		t.Helper()
		for _, o := range h.creatures("protoceratops") {
			if o.id != pid && o.target != 0 {
				t.Fatal("another of the herd joined in")
			}
		}
	}
	herdStill()
	// It hits back, on its own slower timer.
	var swings []uint32
	h.stepUntil(30*h.hz, "two of its swings", func() bool {
		for _, m := range all[*proto.Hit](cl.take()) {
			if m.Source == uint32(pid) {
				swings = append(swings, h.r.tick)
			}
		}
		herdStill()
		return len(swings) >= 2
	})
	if gap := swings[1] - swings[0]; gap != def.AttackTicks {
		t.Fatalf("swung %d ticks apart, want its attack speed %d", gap, def.AttackTicks)
	}

	// Run away: it chases at its run speed, then gives up at its leash.
	h.moveTo(1, h.ground(home.X+40, home.Z))
	h.stepUntil(5*h.hz, "the chase", func() bool { return p.moving })
	if p.path.Speed != def.RunSpeed {
		t.Fatalf("chasing at %d cm/s, want its run speed %d", p.path.Speed, def.RunSpeed)
	}
	maxFromHome := 0.0
	h.stepUntil(30*h.hz, "it giving up", func() bool {
		maxFromHome = math.Max(maxFromHome, p.pos.Dist(home))
		herdStill()
		return p.target == 0
	})
	if step := float64(def.RunSpeed) / 100 / float64(h.hz); maxFromHome > def.Leash+step+0.01 {
		t.Fatalf("chased %.2f m from home, leash %v", maxFromHome, def.Leash)
	}
	h.stepUntil(30*h.hz, "it healing at home", func() bool { return !p.creature.returning })
	if p.pos.Dist(home) > 0.05 || p.hp != p.maxHP {
		t.Fatalf("home %.2f m away with %d/%d HP", p.pos.Dist(home), p.hp, p.maxHP)
	}
}

// Every kill drops bones and a hide, plus at most one thing from its table (data/drops/).
func TestAProtoceratopsAlwaysDropsBonesAndAHide(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.r.cfg.IdleTicks = 0
	cl := h.joinFighter(1, c, nil)
	def := h.r.cfg.Creatures.Get("protoceratops")
	var table []string
	for _, en := range def.Drops.Table {
		if en.Def != nil {
			table = append(table, en.Def.ID)
		}
		if en.Rare {
			t.Fatalf("%s is a rare drop; the owner said no rare drop", en.Def.ID)
		}
	}
	if len(table) != 3 {
		t.Fatalf("drop table %v", table)
	}
	home := h.home(h.creatures("protoceratops")[0])
	h.place(1, h.ground(home.X+3, home.Z))
	cl.take()

	extras := map[string]int{}
	for kill := range 40 {
		herd := h.creatures("protoceratops")
		if len(herd) == 0 {
			t.Fatal("the herd is gone")
		}
		p := herd[0]
		p.creature.hurtBy(h.entity(1).key, 1)
		p.hp = 0
		h.r.die(p)
		h.r.Step()
		got := groundIDs(cl.take())
		if len(got) < 2 || len(got) > 3 || got[0] != "bones" || got[1] != "protoceratops_hide" {
			t.Fatalf("kill %d dropped %v, want bones, a hide and at most one more", kill, got)
		}
		if len(got) == 3 {
			if !slices.Contains(table, got[2]) {
				t.Fatalf("kill %d dropped %q, which isn't on its table", kill, got[2])
			}
			extras[got[2]]++
		}
		if len(h.creatures("protoceratops")) == 0 {
			h.stepUntil(int(def.RespawnTicks)+1, "the herd respawning", func() bool {
				return len(h.creatures("protoceratops")) > 0
			})
		}
	}
	if len(extras) < 2 {
		t.Fatalf("40 kills rolled only %v from the table", extras)
	}
}

func TestAKilledProtoceratopsRespawnsAfterItsRespawnTime(t *testing.T) {
	h := newCreaturesHarness(t)
	def := h.r.cfg.Creatures.Get("protoceratops")
	p := h.creatures("protoceratops")[0]
	home := h.home(p)
	p.hp = 0
	h.r.die(p)
	diedAt := h.r.tick
	h.stepUntil(int(def.RespawnTicks)+1, "it respawning", func() bool { return len(h.creatures("protoceratops")) == 4 })
	if h.r.tick-diedAt != def.RespawnTicks || def.RespawnTicks != 40*uint32(h.hz) {
		t.Fatalf("respawned %d ticks after dying, want %d (40 s)", h.r.tick-diedAt, def.RespawnTicks)
	}
	for _, q := range h.creatures("protoceratops") {
		if q.hp != q.maxHP || q.pos.Dist(home) > def.WanderRadius+0.05 {
			t.Fatalf("a respawned protoceratops at %.1f m from home with %d/%d HP", q.pos.Dist(home), q.hp, q.maxHP)
		}
	}
}

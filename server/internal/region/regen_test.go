package region

import (
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/persist"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// HP regeneration (C5) and auto-retaliate (C6), answered by the owner on 2026-12-02.

func TestHPRegeneratesOutOfCombat(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.r.cfg.IdleTicks = 0
	rules := h.r.cfg.Combat
	if rules.RegenHP != 1 || rules.RegenTicks != uint32(6*h.hz) || rules.RegenAfterTicks != uint32(10*h.hz) {
		t.Fatalf("regen %d HP every %d ticks after %d: want data/combat.json's 1, 6 s, 10 s",
			rules.RegenHP, rules.RegenTicks, rules.RegenAfterTicks)
	}
	cl := h.joinFighter(1, c, nil)
	e := h.entity(1)
	e.hp = 95
	e.regenAt = h.r.tick + rules.RegenTicks
	cl.take()

	// One HP every 6 s, exactly, with own_hp each time.
	var ticks []uint32
	h.stepUntil(int(6*rules.RegenTicks), "full HP", func() bool {
		if hp, ok := first[*proto.OwnHP](cl.take()); ok {
			if int32(hp.HP) != e.hp {
				t.Fatalf("own_hp %d, HP %d", hp.HP, e.hp)
			}
			ticks = append(ticks, h.r.tick)
		}
		return e.hp == e.maxHP
	})
	if len(ticks) != 5 {
		t.Fatalf("%d regenerations from 95 to 100", len(ticks))
	}
	for i := 1; i < len(ticks); i++ {
		if ticks[i]-ticks[i-1] != rules.RegenTicks {
			t.Fatalf("regenerated at ticks %v, want every %d", ticks, rules.RegenTicks)
		}
	}
	// Nothing past full.
	h.steps(int(3 * rules.RegenTicks))
	if e.hp != e.maxHP || h.r.Stats.Regens != 5 {
		t.Fatalf("HP %d/%d after %d regenerations", e.hp, e.maxHP, h.r.Stats.Regens)
	}

	// Being attacked (a miss counts) holds regeneration off for 10 s from the last attack.
	rid := h.besideRaptor(1)
	rap := h.r.get(rid)
	e.retaliate = false // stand there and take it
	e.hp = 50
	h.r.swing(rap, e)
	attacked := h.r.tick
	before := e.hp
	h.stepUntil(int(rules.RegenAfterTicks)+1, "regeneration after the fight", func() bool { return e.hp > before })
	if h.r.tick != attacked+rules.RegenAfterTicks {
		t.Fatalf("regenerated %d ticks after the attack, want %d", h.r.tick-attacked, rules.RegenAfterTicks)
	}
	// Attacking holds it off too.
	h.r.swing(e, rap)
	if e.regenAt != h.r.tick+rules.RegenAfterTicks {
		t.Fatal("attacking didn't hold regeneration off")
	}

	// The dead don't regenerate.
	e.regenAt = 0
	h.r.damage(e, nil, int(e.hp))
	h.steps(int(rules.RespawnTicks) - 1)
	if e.hp != 0 {
		t.Fatalf("a dead player regenerated to %d", e.hp)
	}
}

// joinRetaliator is a fighter beside a raptor that's about to attack them; on says whether their
// auto-retaliate is on.
func (h *harness) joinRetaliator(t *testing.T, on bool) (*fakeClient, *entity, *entity) {
	c, _ := testData(t)
	h.r.cfg.IdleTicks = 0
	cl := h.joinFighter(1, c, nil)
	e := h.entity(1)
	if !e.retaliate {
		t.Fatal("auto-retaliate isn't on by default")
	}
	if !on {
		h.send(Input{Kind: InputIntent, Session: 1, Msg: &proto.SetAutoRetaliate{On: false}})
		h.r.Step()
		if m, ok := first[*proto.AutoRetaliateChanged](cl.take()); !ok || m.On || e.retaliate {
			t.Fatalf("turning it off: %+v", m)
		}
	}
	rap := h.r.get(h.besideRaptor(1))
	h.r.setTarget(rap, e.id) // as if the player had hit it and walked off
	cl.take()
	return cl, e, rap
}

func TestAnIdlePlayerRetaliates(t *testing.T) {
	h := newCreaturesHarness(t)
	cl, e, rap := h.joinRetaliator(t, true)
	h.stepUntil(10*h.hz, "the raptor's first attack", func() bool { return h.r.Stats.Swings > 0 })
	if e.target != rap.id || h.r.Stats.Retaliations != 1 {
		t.Fatalf("the player is attacking %v, want the raptor", e.target)
	}
	// They really fight back: their own hits land on the raptor.
	h.stepUntil(10*h.hz, "the player's hit", func() bool {
		for _, m := range all[*proto.Hit](cl.take()) {
			if m.Source == uint32(e.id) && m.Target == uint32(rap.id) {
				return true
			}
		}
		return false
	})
}

func TestRetaliateOffOrBusyDoesNothing(t *testing.T) {
	h := newCreaturesHarness(t)
	_, e, _ := h.joinRetaliator(t, false)
	h.stepUntil(10*h.hz, "the raptor's first attack", func() bool { return h.r.Stats.Swings > 0 })
	if e.target != 0 || h.r.Stats.Retaliations != 0 {
		t.Fatal("retaliated with auto-retaliate off")
	}

	// On, but already fighting another raptor: it doesn't switch targets.
	h2 := newCreaturesHarness(t)
	_, e2, rap2 := h2.joinRetaliator(t, true)
	var other *entity
	for _, r := range h2.raptors() {
		if r.id != rap2.id {
			other = r
		}
	}
	h2.r.setTarget(e2, other.id)
	h2.stepUntil(20*h2.hz, "the first raptor's attack", func() bool {
		for i := range h2.r.ents {
			if x := &h2.r.ents[i]; x.id == rap2.id && x.nextSwing > 0 {
				return true
			}
		}
		return false
	})
	if e2.target != other.id || h2.r.Stats.Retaliations != 0 {
		t.Fatal("a busy player switched to retaliate")
	}

	// Walking, gathering, walking up to something or banking isn't idle.
	e2.target = 0
	for name, busy := range map[string]func(x *entity){
		"walking":   func(x *entity) { x.moving = true },
		"clicked":   func(x *entity) { x.pendingMove = true },
		"gathering": func(x *entity) { x.gathering = true },
		"walk-up":   func(x *entity) { x.goal = goal{kind: goalBank} },
		"banking":   func(x *entity) { x.bankOpen = true },
		"making":    func(x *entity) { x.making = h2.r.cfg.Recipes.All()[0] },
		"make menu": func(x *entity) { x.menu = stationRef{set: true} },
	} {
		x := *e2
		busy(&x)
		if x.idle() {
			t.Errorf("%s counts as idle", name)
		}
	}
	if x := *e2; x.moving || !x.idle() {
		t.Fatal("standing doing nothing isn't idle")
	}
}

func TestAutoRetaliateIsSavedAndLoaded(t *testing.T) {
	h, f := saverHarness(t)
	cl := &fakeClient{t: t, r: h.r}
	h.clients[1] = cl
	at := h.spawn()
	h.send(Input{Kind: InputJoin, Session: 1, Client: cl, Name: "Grug", Character: "c1", Lease: "l1", HP: persist.HPFull,
		XP: map[string]int64{"hitpoints": 1805}, Start: &at, AutoRetaliate: false})
	h.r.Step()
	msgs := cl.take()
	if m, ok := first[*proto.AutoRetaliateChanged](msgs); !ok || m.On {
		t.Fatalf("joined with %+v, want off", m)
	}
	h.ids[1] = EntityID(msgs[0].(*proto.Welcome).Entity)
	h.steps(int(h.r.cfg.SaveEvery))
	if s := f.take(); len(s) != 0 {
		t.Fatalf("nothing changed, but saved %+v", s)
	}
	h.send(Input{Kind: InputIntent, Session: 1, Msg: &proto.SetAutoRetaliate{On: true}})
	h.steps(int(h.r.cfg.SaveEvery))
	saves := f.take()
	if len(saves) != 1 || !saves[0].AutoRetaliate {
		t.Fatalf("saves %+v, want one with auto-retaliate on", saves)
	}
}

// A player cooking at a camp fire is busy: a raptor biting them doesn't make them drop the pan.
func TestACookingPlayerDoesntRetaliate(t *testing.T) {
	h := newCreaturesHarness(t)
	cl, e, rap := h.joinRetaliator(t, true)
	cooking := h.r.cfg.Recipes.All()[0]
	e.making, e.makeLeft, e.nextMake = cooking, 5, h.r.tick+uint32(600*h.hz) // mid-batch, next one far off
	h.stepUntil(10*h.hz, "the raptor's first attack", func() bool { return h.r.Stats.Swings > 0 })
	h.steps(2 * h.hz)
	if e.target != 0 || h.r.Stats.Retaliations != 0 || e.making != cooking {
		t.Fatalf("a cooking player retaliated (target %v) or stopped making (%v)", e.target, e.making)
	}
	for _, m := range all[*proto.Hit](cl.take()) {
		if m.Source == uint32(e.id) {
			t.Fatal("a cooking player hit back")
		}
	}
	// Done cooking, standing there: the next bite starts the fight.
	e.making, e.makeLeft = nil, 0
	h.stepUntil(10*h.hz, "retaliating once idle", func() bool { return e.target == rap.id })
}

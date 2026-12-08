package region

import (
	"math"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/combat"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/navmesh"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// Bosses (docs/architecture/world-server.md, "Bosses"; docs/design/combat.md, "The Raptor
// matriarch"). A creature whose data has a boss block fights like any other, and also casts its
// ground attacks (shapes.go) when they're due and its target is in range: one at a time, standing
// still (or leaping, for a pounce) and not biting while a shape is showing. At or below an attack's
// repeat threshold it casts it several times in a row. Once a fight, at or below its call threshold,
// it calls creatures to help (summons): they appear beside it, attack its target, drop nothing and
// disappear as soon as it has no fight (it died, gave up and went home, or its target is gone).
// Everything resets when it heals at home.

// bossState is a boss's part of a creature.
type bossState struct {
	// engaged: next holds this fight's timers (set when a fight starts, cleared when it ends).
	engaged bool
	// next is the tick each attack (by index in the data) is next due.
	next []uint32
	// busyUntil: a shape it cast is showing until then, so it neither bites nor walks.
	busyUntil uint32
	// A repeat in progress: the attack, how many more casts, and when the next is due.
	repeatAttack, repeatLeft int
	repeatAt                 uint32
	// called: it has called for help this fight (reset when it heals at home).
	called bool
}

// summonDue is a called creature waiting to appear (spawnCreatures), beside its leader.
type summonDue struct {
	leader EntityID
	def    *combat.Creature
	pos    navmesh.Vec3
}

// summonSideM is how far beside the boss called creatures appear.
const summonSideM = 2.5

func newBossState(d *combat.Boss) *bossState {
	return &bossState{next: make([]uint32, len(d.Attacks))}
}

// hpAtMost reports whether e's HP is at or below pct% of its maximum.
func hpAtMost(e *entity, pct int) bool {
	return int64(e.hp)*100 <= int64(pct)*int64(e.maxHP)
}

// bossThink is a fighting boss's turn (after its leash check): call for help if it's time, then
// cast a ground attack if one is due and nothing it cast is still showing.
func (r *Region) bossThink(e *entity) {
	c := e.creature
	b, d := c.boss, c.def.Boss
	t := r.get(e.target)
	if t == nil || t.dead {
		return // pursue drops it
	}
	if !b.engaged {
		b.engaged = true
		for i, a := range d.Attacks {
			b.next[i] = r.tick + a.FirstTicks
		}
		b.repeatLeft = 0
	}
	if call := d.Call; call != nil && call.Creature != nil && !b.called && hpAtMost(e, call.BelowHPPct) {
		b.called = true
		r.callForHelp(e, call)
	}
	if r.tick < b.busyUntil {
		return
	}
	if b.repeatLeft > 0 {
		if r.tick < b.repeatAt {
			return // the next of a repeat waits for nothing else
		}
		a := &d.Attacks[b.repeatAttack]
		if a.Leap && !r.bossMayLeap(e) {
			return // bound: the next pounce waits until it's free
		}
		if r.bossCast(e, t, a) {
			b.repeatLeft--
			b.repeatAt = r.tick + a.RepeatGapTicks
		} else {
			b.repeatLeft = 0 // out of range or held: the rest of the repeat is dropped
		}
		return
	}
	for i := range d.Attacks {
		a := &d.Attacks[i]
		if r.tick < b.next[i] || !r.bossCast(e, t, a) {
			continue // not due, or not now (out of range, or a leap it can't make): it waits
		}
		b.next[i] = r.tick + a.EveryTicks
		if a.RepeatBelowPct > 0 && hpAtMost(e, a.RepeatBelowPct) {
			b.repeatAttack, b.repeatLeft, b.repeatAt = i, a.RepeatTimes-1, r.tick+a.RepeatGapTicks
		}
		return
	}
}

// bossCast casts attack a at boss e's target t if t is in range: the shape where t stands (and a
// leap onto it) or round e, landing a.WarnTicks from now. It reports whether it cast.
func (r *Region) bossCast(e, t *entity, a *combat.BossAttack) bool {
	here, there := r.here(e), r.here(t)
	if here.DistSq(there) > a.Range*a.Range {
		return false
	}
	if a.Leap && !r.bossMayLeap(e) {
		return false
	}
	s := a.Shape
	s.Origin = here
	s.Facing = math.Atan2(there.Z-here.Z, there.X-here.X)
	var dest navmesh.Vec3
	leap := false
	if a.AtTarget {
		s.Origin = there
		if a.Leap {
			// It lands in the middle: where t stands, or short of a wall in the way (the shape goes
			// where it lands). Already on top of t, it stays put.
			dest, leap = r.straightTo(here, there)
			if leap {
				s.Origin = dest
			} else {
				s.Origin = here
			}
		}
	}
	if _, err := r.castShape(e, e.id, a.ID, s, a.WarnTicks, a.Damage); err != nil {
		return false // the data is checked at load, so this can't happen
	}
	switch {
	case leap:
		r.lunge(e, here, dest, a.WarnTicks)
	case e.moving:
		e.pos = here
		r.stop(e, true)
	}
	e.creature.boss.busyUntil = r.tick + a.WarnTicks
	r.Stats.BossAttacks++
	return true
}

// bossMayLeap reports whether boss e can leap now: not while it's bound (Bind, ability.go), so a
// due pounce, or the next of a repeat, waits until the root ends (owner, 2026-12-03). Bites and
// shapes round itself still go ahead while it's rooted.
func (r *Region) bossMayLeap(e *entity) bool {
	return r.tick >= e.rootUntil
}

// callForHelp shouts (creature_call, to everyone who can see e) and queues call.Count creatures to
// appear beside e, alternately to its left and right, a step further each pair.
func (r *Region) callForHelp(e *entity, call *combat.BossCall) {
	r.Stats.BossCalls++
	r.mCall = proto.CreatureCall{Entity: uint32(e.id)}
	r.broadcast(e, &r.mCall)
	here := r.here(e)
	facing := 0.0
	if t := r.get(e.target); t != nil {
		p := r.here(t)
		facing = math.Atan2(p.Z-here.Z, p.X-here.X)
	}
	for i := range call.Count {
		side := math.Pi / 2
		if i%2 == 1 {
			side = -side
		}
		d := summonSideM * float64(1+i/2)
		want := navmesh.Vec3{X: here.X + math.Cos(facing+side)*d, Y: here.Y, Z: here.Z + math.Sin(facing+side)*d}
		pos, ok := r.straightTo(here, want)
		if !ok {
			pos = dequantise(quantise(here))
		}
		r.dueSummons = append(r.dueSummons, summonDue{leader: e.id, def: call.Creature, pos: pos})
	}
}

// spawnSummons makes the called creatures that are due (from spawnCreatures, outside any loop
// holding pointers into r.ents). One whose leader has no fight by now doesn't come. They pick up
// their leader's target on their first think, once everyone who can see them has been told they're
// there.
func (r *Region) spawnSummons() {
	for _, d := range r.dueSummons {
		l := r.get(d.leader)
		if l == nil || l.dead || l.creature == nil || l.target == 0 {
			continue
		}
		site := l.creature.site
		e := r.alloc() // l may move: don't use it after this
		e.kind = proto.EntityKindCreature
		e.typeID = d.def.ID
		e.name = d.def.Name
		e.combatLevel = d.def.Level
		e.creature = &creatureState{def: d.def, site: site, leader: d.leader}
		e.pos = d.pos
		e.hp, e.maxHP = d.def.MaxHP, d.def.MaxHP
		e.speed = d.def.RunSpeed
		r.grid.insert(r, e)
		r.Stats.Summoned++
	}
	r.dueSummons = r.dueSummons[:0]
}

// summonThink is a called creature's AI: it fights its leader's target, and goes as soon as its
// leader has no fight.
func (r *Region) summonThink(e *entity) {
	c := e.creature
	l := r.get(c.leader)
	if l == nil || l.dead || l.creature == nil || l.target == 0 {
		r.Stats.SummonsGone++
		r.remove(e.id)
		return
	}
	if t := r.get(e.target); t == nil || t.dead {
		r.engage(e, l.target)
	}
}

// engage starts creature e fighting target at its run speed, and stops it going home.
func (r *Region) engage(e *entity, target EntityID) {
	e.creature.returning = false
	r.setTarget(e, target)
	e.speed = e.creature.def.RunSpeed
	e.repathAt = navmesh.Vec3{X: math.Inf(1)}
}

// aggro is an aggressive creature's look round: the nearest living player within its aggressive
// range (3D), or nil.
func (r *Region) aggro(e *entity) *entity {
	reach := e.creature.def.Aggro
	var best *entity
	bestD := reach * reach
	for i := range r.ents {
		p := &r.ents[i]
		if p.id == 0 || p.kind != proto.EntityKindPlayer || p.dead {
			continue
		}
		if d := p.pos.DistSq(e.pos); d <= bestD {
			best, bestD = p, d
		}
	}
	return best
}

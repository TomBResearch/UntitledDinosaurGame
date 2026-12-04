package region

import (
	"fmt"
	"math"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/combat"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/navmesh"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// Creatures (docs/design/combat.md, "Creatures and boss mechanics"). Each is an entity of kind
// creature made from a spawn marker in the region file. A passive creature wanders near its spawn
// point until someone attacks it, then fights back; an aggressive one also attacks any player who
// comes within its aggressive range. Either way it chases its target, but once it's further than its
// leash from its spawn point it gives up, walks home and heals fully. Bosses and the creatures they
// call are in boss.go.
// A dead creature's body lies there for CorpseTicks, then it's gone, and it comes back at its spawn
// point RespawnTicks after it died.

// creatureState is a creature's part of an entity.
type creatureState struct {
	def  *combat.Creature
	site int // its spawn site, in r.sites
	// returning: it gave up a fight and is walking home, to heal when it gets there.
	returning  bool
	nextWander uint32
	// boss is a boss's fight state (nil for others). leader is the boss that called this creature
	// (0: it came from its spawn site, and isn't a called one).
	boss   *bossState
	leader EntityID
	// damage is how much each player (by key) has done to it since it last healed, for its drop.
	damage []damageBy
}

type damageBy struct {
	key    string
	amount int
}

func (c *creatureState) hurtBy(key string, amount int) {
	for i := range c.damage {
		if c.damage[i].key == key {
			c.damage[i].amount += amount
			return
		}
	}
	c.damage = append(c.damage, damageBy{key, amount})
}

// topDamage is the key of the player who did the most damage (the first to do it, on a tie), or "".
func (c *creatureState) topDamage() string {
	best, bestAmount := "", 0
	for _, d := range c.damage {
		if d.amount > bestAmount {
			best, bestAmount = d.key, d.amount
		}
	}
	return best
}

// site is one creature spawn: where its creatures live, how far they wander and how long they take
// to come back.
type site struct {
	def     *combat.Creature
	home    navmesh.Vec3
	wander  float64
	respawn uint32
}

// due is a creature waiting to (re)appear at a site.
type due struct {
	site int
	at   uint32
}

// spawnSites reads the region file's creature spawns. Their creatures appear in the first tick.
func (r *Region) spawnSites(rf *navmesh.Region) error {
	if len(rf.CreatureSpawns) > 0 && r.cfg.Creatures == nil {
		return fmt.Errorf("region %s: creature spawns but no creature data", rf.ID)
	}
	for i, s := range rf.CreatureSpawns {
		def := r.cfg.Creatures.Get(s.CreatureID)
		if def == nil {
			return fmt.Errorf("region %s: creature_spawns[%d] is unknown creature %q", rf.ID, i, s.CreatureID)
		}
		loc, ok := rf.Mesh.ClosestPoint(s.Pos, r.cfg.Paths.SnapRadius)
		if !ok {
			return fmt.Errorf("region %s: creature_spawns[%d] is off the navmesh", rf.ID, i)
		}
		st := site{def: def, home: dequantise(quantise(loc.Pos)), wander: def.WanderRadius, respawn: def.RespawnTicks}
		if s.WanderRadius > 0 {
			st.wander = s.WanderRadius
		}
		if t := combat.SecondsToTicks(s.RespawnS, r.cfg.TickHz); t > 0 {
			st.respawn = t
		}
		if st.wander >= def.Leash {
			return fmt.Errorf("region %s: creature_spawns[%d] wanders past its leash", rf.ID, i)
		}
		r.sites = append(r.sites, st)
		for range s.Count {
			r.dueCreatures = append(r.dueCreatures, due{site: len(r.sites) - 1, at: 0})
		}
	}
	return nil
}

// spawnCreatures makes the creatures that are due. It runs after movement and combat, outside any
// loop holding pointers into r.ents, because making an entity can grow it.
func (r *Region) spawnCreatures() {
	kept := r.dueCreatures[:0]
	for _, d := range r.dueCreatures {
		if d.at > r.tick {
			kept = append(kept, d)
			continue
		}
		s := &r.sites[d.site]
		e := r.alloc()
		e.kind = proto.EntityKindCreature
		e.typeID = s.def.ID
		e.name = s.def.Name
		e.combatLevel = s.def.Level
		e.creature = &creatureState{def: s.def, site: d.site, nextWander: r.tick + r.wanderWait(s.def)}
		if s.def.Boss != nil {
			e.creature.boss = newBossState(s.def.Boss)
		}
		e.pos = r.wanderPoint(s)
		e.hp, e.maxHP = s.def.MaxHP, s.def.MaxHP
		e.speed = s.def.WalkSpeed
		r.grid.insert(r, e)
		r.Stats.CreaturesSpawned++
	}
	r.dueCreatures = kept
	r.spawnSummons()
}

// think is a creature's AI for this tick (before it pursues any target).
func (r *Region) think(e *entity) {
	c := e.creature
	if c.leader != 0 {
		r.summonThink(e)
		return
	}
	s := &r.sites[c.site]
	if e.moving && r.tick < e.lungeUntil {
		return // knocked back (ability.go): it lands first
	}
	rooted := r.tick < e.rootUntil
	if rooted && e.moving {
		r.stop(e, true) // bound (ability.go): it stays put, wherever it was going
	}
	if e.target != 0 {
		if e.pos.DistSq(s.home) > c.def.Leash*c.def.Leash {
			r.Stats.Leashed++
			r.loseTarget(e)
			return
		}
		if c.boss != nil {
			r.bossThink(e)
		}
		return
	}
	if rooted {
		return
	}
	if c.returning {
		if !e.moving {
			if e.pos.DistSq(s.home) > homeSlackM*homeSlackM {
				// Stopped short (bound on the way): set off home again.
				if r.walkTo(e, s.home); e.moving {
					return
				}
			}
			// Home: heal fully, and forget who hurt it.
			c.returning = false
			c.damage = c.damage[:0]
			e.bleedHits = 0
			if c.boss != nil {
				c.boss.called = false // a new fight, from the start
			}
			c.nextWander = r.tick + r.wanderWait(c.def)
			if e.hp < e.maxHP {
				e.hp = e.maxHP
				r.mHPChanged = proto.HPChanged{Entity: uint32(e.id), HP: hpFraction(e)}
				r.broadcast(e, &r.mHPChanged)
			}
		}
		return
	}
	if c.def.Aggro > 0 {
		if p := r.aggro(e); p != nil {
			r.Stats.Aggro++
			r.engage(e, p.id)
			return
		}
	}
	if !e.moving && r.tick >= c.nextWander {
		c.nextWander = r.tick + r.wanderWait(c.def)
		e.speed = c.def.WalkSpeed
		r.walkTo(e, r.wanderPoint(s))
	}
}

// goHome sends a creature that gave up a fight back to its spawn point, to heal there.
func (r *Region) goHome(e *entity) {
	c := e.creature
	if c == nil || e.dead {
		return
	}
	c.returning = true
	if c.boss != nil {
		c.boss.engaged, c.boss.repeatLeft = false, 0 // its timers start again next fight
	}
	e.speed = c.def.WalkSpeed
	if r.tick < e.rootUntil {
		return // bound: it sets off when it's free (think)
	}
	r.walkTo(e, r.sites[c.site].home)
}

// homeSlackM is how close to its spawn point a creature that gave up a fight must be to count as
// home.
const homeSlackM = 0.5

// wanderWait is how long a creature waits before its next wander, picked evenly.
func (r *Region) wanderWait(d *combat.Creature) uint32 {
	return d.WanderMinTicks + uint32(r.rng.IntN(int(d.WanderMaxTicks-d.WanderMinTicks)+1))
}

// wanderPoint is a random point within a site's wander radius of its home, in a straight line on
// the navmesh from home (so it never wanders round a river to get there), on the centimetre grid.
func (r *Region) wanderPoint(s *site) navmesh.Vec3 {
	if s.wander <= 0 {
		return s.home
	}
	a := r.rng.Float64() * 2 * math.Pi
	d := math.Sqrt(r.rng.Float64()) * s.wander
	hit, ok := r.mesh.Raycast(s.home, navmesh.Vec3{X: s.home.X + math.Cos(a)*d, Y: s.home.Y, Z: s.home.Z + math.Sin(a)*d})
	if !ok {
		return s.home
	}
	return dequantise(quantise(hit.Pos))
}

// removeCorpse takes a dead creature's body out of the world, and schedules it to come back.
func (r *Region) removeCorpse(e *entity) {
	c := e.creature
	if c.leader != 0 {
		r.remove(e.id) // a called creature never comes back on its own
		return
	}
	r.dueCreatures = append(r.dueCreatures, due{site: c.site, at: e.deadUntil - r.cfg.Combat.CorpseTicks + r.sites[c.site].respawn})
	r.remove(e.id)
}

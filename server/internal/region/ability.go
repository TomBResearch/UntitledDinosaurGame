package region

import (
	"math"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/ability"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/navmesh"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// Abilities (docs/architecture/world-server.md, "Abilities"; the rules are docs/design/combat.md,
// "Abilities (keys 1-4)"). use_ability names a key; the server works out what's on it from the
// player's gear (ability.Catalog), checks its cooldown and everything else, and applies it. A refused
// key uses nothing up and says why (ability_message). Each key has its own cooldown, kept by key, so
// swapping weapons doesn't reset key 4. Cooldowns aren't saved: they're at most a few seconds.
//
//   - Key 1, dash: a straight move towards the point the player gave, up to the dash distance and
//     stopped by walls, as a path at the dash's own speed. They can't be hit (damage does nothing)
//     from the tick they dash for InvulnerableTicks. Like a click, it stops attacking, gathering and
//     making.
//   - Key 2, the utility for the weapon's class. Melee: leap at a creature within range, landing
//     LandM from it in a straight line and attacking it. Ranged (knockback) and voodoo (bind): an
//     attack at once on a creature within the weapon's range and in sight, in place of their next
//     one (their attack timer restarts from it), using one ammo; then, hit or miss, the knockback
//     pushes the creature DistanceM straight away from them (stopped by walls), and the bind roots
//     it for DurationTicks (rootUntil: it can't walk, but still attacks whoever is in reach). A new
//     bind restarts the root. Neither changes leashing: a creature knocked past its leash gives up,
//     and a bound one isn't moving.
//   - Key 3, brace: the damage they take is cut to DamageTakenPct for DurationTicks.
//   - Key 4, the weapon's special: armed on the creature they're attacking, it strikes as soon as
//     they're in reach (at once if they already are: the weapon's range and in sight for a staff or
//     slingshot), in place of their next attack: their attack timer restarts from it, and a staff's
//     or slingshot's uses one ammo. Its cooldown starts when it strikes. Pressing it again while
//     armed disarms it. Bleed leaves the target bleeding; Blast hits it for TargetPct% and every other
//     creature within RadiusM of it for SplashPct% (each rolled like an attack; no players: there's
//     no fighting between players).
//
// Using an ability doesn't change the auto-attack timer, except the special.

// abilityOn is what's on key (1-4) for player e right now, or nil.
func (r *Region) abilityOn(e *entity, key int) *ability.Ability {
	ab := r.cfg.Abilities
	switch key {
	case 1:
		return ab.Dash
	case 2:
		return ab.Utility[r.classOf(e)]
	case 3:
		return ab.Brace
	case 4:
		return ab.Special(e.items.Weapon())
	}
	return nil
}

// classOf is the combat class of what player e attacks with (bare hands are melee).
func (r *Region) classOf(e *entity) item.Class {
	style := r.cfg.Combat.UnarmedStyle
	if w := e.items.Weapon(); w != nil {
		style = w.Style
	}
	return style.Class()
}

// cooldownOf is a's cooldown for e, with e's gear's modifiers.
func (r *Region) cooldownOf(e *entity, a *ability.Ability) uint32 {
	return ability.ScaleTicks(a.CooldownTicks, e.items.Modifier(a.ID, "cooldown_pct"))
}

// abilityIntent handles use_ability.
func (r *Region) abilityIntent(e *entity, m *proto.UseAbility) {
	if !e.moveTokens.take(r.cfg.MoveLimit, r.tick, r.ticksPerMinute) {
		r.Stats.MoveRateLimited++
		r.invalid(e)
		return
	}
	key := int(m.Key)
	if key < 1 || key > ability.Keys {
		r.Stats.AbilityInvalid++
		r.invalid(e)
		return
	}
	a := r.abilityOn(e, key)
	switch {
	case a == nil:
		r.abilityNote(e, proto.AbilityNoteNone)
		return
	case key == 4 && e.specialArmed:
		e.specialArmed = false
		r.sendAbilities(e)
		return
	case r.tick < e.abilityReady[key-1]:
		r.abilityNote(e, proto.AbilityNoteCoolingDown)
		return
	}
	var used bool
	switch a.Kind {
	case ability.Dash:
		target := dequantise(m.Position)
		if target.Dist(e.pos) > r.cfg.MaxClickDistance {
			r.Stats.AbilityInvalid++
			r.invalid(e)
			return
		}
		used = r.dash(e, a, target)
	case ability.Leap:
		used = r.leap(e, a, EntityID(m.Target))
	case ability.Brace:
		e.braceUntil = r.tick + ability.ScaleTicks(a.DurationTicks, e.items.Modifier(a.ID, "duration_pct"))
		e.bracePct = a.DamageTakenPct
		r.abilityUsed(e, a, e.braceUntil-1)
		used = true
	case ability.Bleed, ability.Blast:
		r.armSpecial(e)
		return // its cooldown starts when it strikes
	case ability.Knockback, ability.Bind:
		used = r.strikeNow(e, a, EntityID(m.Target))
	}
	if !used {
		return
	}
	r.Stats.AbilitiesUsed++
	e.abilityReady[key-1] = r.tick + r.cooldownOf(e, a)
	r.sendAbilities(e)
}

// dash moves e up to the dash distance towards target, stopped by walls.
func (r *Region) dash(e *entity, a *ability.Ability, target navmesh.Vec3) bool {
	from := r.here(e)
	dx, dz := target.X-from.X, target.Z-from.Z
	d := math.Hypot(dx, dz)
	if d < 0.05 {
		r.abilityNote(e, proto.AbilityNoteBlocked) // no direction to dash in
		return false
	}
	dist := ability.Scale(a.DistanceM, e.items.Modifier(a.ID, "distance_pct"))
	end := navmesh.Vec3{X: from.X + dx/d*dist, Y: from.Y, Z: from.Z + dz/d*dist}
	dest, ok := r.straightTo(from, end)
	if !ok {
		r.abilityNote(e, proto.AbilityNoteBlocked)
		return false
	}
	// Like a click: it ends whatever they were doing, attacking included, so they don't walk straight
	// back into what they dashed out of.
	r.interrupt(e)
	r.setTarget(e, 0)
	e.goal, e.pendingMove = goal{}, false
	e.invulnUntil = r.tick + a.InvulnerableTicks
	r.lunge(e, from, dest, a.MoveTicks)
	r.abilityUsed(e, a, max(e.invulnUntil, r.tick+1)-1)
	return true
}

// leap jumps e at a creature (id, or the one e is attacking) within range: it lands a.LandM short of
// it and attacks it.
func (r *Region) leap(e *entity, a *ability.Ability, id EntityID) bool {
	if id == 0 {
		id = e.target
	}
	t := r.get(id)
	if t == nil || t.creature == nil || t.dead {
		r.abilityNote(e, proto.AbilityNoteNoTarget)
		return false
	}
	if r.refuseGated(e, t) {
		return false
	}
	from := r.here(e)
	d := from.Dist(t.pos)
	switch {
	case d > ability.Scale(a.RangeM, e.items.Modifier(a.ID, "distance_pct")):
		r.abilityNote(e, proto.AbilityNoteTooFar)
		return false
	case d <= r.cfg.Combat.MeleeRange:
		r.abilityNote(e, proto.AbilityNoteTooClose)
		return false
	}
	dx, dz := from.X-t.pos.X, from.Z-t.pos.Z
	h := math.Hypot(dx, dz)
	land := t.pos
	if h > 1e-6 {
		land = navmesh.Vec3{X: t.pos.X + dx/h*a.LandM, Y: t.pos.Y, Z: t.pos.Z + dz/h*a.LandM}
	}
	dest, ok := r.straightTo(from, land)
	if !ok || dest.DistSq(t.pos) > r.cfg.Combat.MeleeRange*r.cfg.Combat.MeleeRange {
		r.abilityNote(e, proto.AbilityNoteBlocked) // something in the way
		return false
	}
	r.interrupt(e)
	e.goal, e.pendingMove = goal{}, false
	r.Stats.Attacks++
	r.setTarget(e, t.id)
	r.lunge(e, from, dest, a.MoveTicks)
	e.repathAt = navmesh.Vec3{X: math.Inf(1)} // once it lands, follow the target at once
	r.abilityUsed(e, a, e.lungeUntil)
	return true
}

// strikeNow is key 2 for a ranged or voodoo weapon: an attack at once on a creature (id, or the one
// e is attacking) within the weapon's range and in sight, in place of e's next attack, then a's
// effect on it, hit or miss. It becomes e's target.
func (r *Region) strikeNow(e *entity, a *ability.Ability, id EntityID) bool {
	if id == 0 {
		id = e.target
	}
	t := r.get(id)
	if t == nil || t.creature == nil || t.dead {
		r.abilityNote(e, proto.AbilityNoteNoTarget)
		return false
	}
	if r.refuseGated(e, t) {
		return false
	}
	reach, _ := r.reach(e)
	switch {
	case r.tick < e.lungeUntil || r.tick < e.eatUntil:
		r.abilityNote(e, proto.AbilityNoteBusy)
		return false
	case e.pos.DistSq(t.pos) > reach*reach:
		r.abilityNote(e, proto.AbilityNoteTooFar)
		return false
	case !r.lineOfSight(e, t):
		r.abilityNote(e, proto.AbilityNoteBlocked)
		return false
	case !r.ammoReady(e):
		return false // no ammo, or the wrong ammo: ranged_message says which
	}
	// Like clicking the creature: it ends whatever they were doing, and they attack it from here.
	r.interrupt(e)
	e.goal, e.pendingMove = goal{}, false
	if e.target != t.id {
		r.Stats.Attacks++
		r.setTarget(e, t.id)
	}
	if e.moving {
		r.stop(e, true)
	}
	if !r.swing(e, t) {
		return false
	}
	r.abilityUsed(e, a, r.tick)
	if t.dead {
		return true
	}
	switch a.Kind {
	case ability.Knockback:
		r.knockBack(e, t, ability.Scale(a.DistanceM, e.items.Modifier(a.ID, "distance_pct")), a.MoveTicks)
	case ability.Bind:
		r.bind(t, ability.ScaleTicks(a.DurationTicks, e.items.Modifier(a.ID, "duration_pct")))
	}
	return true
}

// knockBack pushes creature t up to dist metres straight away from e, over about moveTicks, stopped
// short by walls. Too close to a wall to move at least minLungeM, it stays where it is.
func (r *Region) knockBack(e, t *entity, dist float64, moveTicks uint32) {
	from := r.here(t)
	dx, dz := from.X-e.pos.X, from.Z-e.pos.Z
	d := math.Hypot(dx, dz)
	if d < 1e-6 {
		return // right on top of each other: no way to push
	}
	dest, ok := r.straightTo(from, navmesh.Vec3{X: from.X + dx/d*dist, Y: from.Y, Z: from.Z + dz/d*dist})
	if !ok {
		return
	}
	r.Stats.KnockedBack++
	r.lunge(t, from, dest, moveTicks)
	t.repathAt = navmesh.Vec3{X: math.Inf(1)} // once it lands, it comes straight back
}

// bind roots creature t for ticks from now (a new bind restarts it), stopping it where it is, and
// tells everyone who can see it (rooted).
func (r *Region) bind(t *entity, ticks uint32) {
	r.Stats.Bound++
	t.rootUntil = r.tick + ticks
	if t.moving && r.tick >= t.lungeUntil {
		r.stop(t, true)
	}
	r.mRooted = proto.Rooted{Entity: uint32(t.id), UntilTick: t.rootUntil - 1}
	r.broadcast(t, &r.mRooted)
}

// armSpecial arms player e's special on the creature they're attacking, and strikes at once if they
// can.
func (r *Region) armSpecial(e *entity) {
	t := r.get(e.target)
	if t == nil || t.creature == nil || t.dead {
		r.abilityNote(e, proto.AbilityNoteNoTarget)
		return
	}
	e.specialArmed = true
	if !r.trySpecial(e, t) {
		r.sendAbilities(e)
	}
}

// trySpecial strikes e's armed special at t if it can now: within reach (and in sight, for a weapon
// that fires ammo), not mid-dash or mid-leap, and not just after eating. It reports whether it struck.
func (r *Region) trySpecial(e, t *entity) bool {
	reach, distant := r.reach(e)
	if !e.specialArmed || r.tick < e.lungeUntil || r.tick < e.eatUntil || e.pos.DistSq(t.pos) > reach*reach ||
		distant && !r.lineOfSight(e, t) {
		return false
	}
	a := r.abilityOn(e, 4)
	e.specialArmed = false
	if a == nil {
		r.sendAbilities(e) // the weapon changed under it
		return false
	}
	if !r.ammoReady(e) {
		return false // no ammo, or the wrong ammo: ranged_message says which, and they stop
	}
	r.Stats.AbilitiesUsed++
	e.abilityReady[3] = r.tick + r.cooldownOf(e, a)
	r.abilityUsed(e, a, r.tick+uint32(a.Hits)*a.EveryTicks)
	r.sendAbilities(e)
	st := r.attackOf(e)
	if a.Kind == ability.Blast {
		r.blast(e, t, a)
		return true
	}
	r.swing(e, t) // in place of the next swing: the timer restarts from now
	if a.Kind == ability.Bleed && !t.dead {
		// The wound bleeds whether the strike hit or not.
		per := max(1, ability.ScaleInt((st.maxHit*a.MaxHitPct+50)/100, e.items.Modifier(a.ID, "damage_pct")))
		t.bleedHits, t.bleedNext, t.bleedEvery, t.bleedDamage, t.bleedBy = a.Hits, r.tick+a.EveryTicks, a.EveryTicks, per, e.id
	}
	return true
}

// blast is e's Blast special on t, in place of e's next attack: TargetPct% of an attack's damage on t,
// then SplashPct% on every other living creature within RadiusM (3D) of where t was, each rolled like
// an attack. Everyone who can see t is told (blast), for the burst.
func (r *Region) blast(e, t *entity, a *ability.Ability) {
	centre := t.pos
	radius := ability.Scale(a.RadiusM, e.items.Modifier(a.ID, "radius_pct"))
	dmgPct := e.items.Modifier(a.ID, "damage_pct")
	// Who's caught in it, before anything dies.
	near := r.blastBuf[:0]
	for i := range r.ents {
		if o := &r.ents[i]; o.id != 0 && o.id != t.id && o.creature != nil && !o.dead && o.pos.DistSq(centre) <= radius*radius {
			near = append(near, o.id)
		}
	}
	r.blastBuf = near
	st := r.attackOf(e) // before the cast uses up what may be the last charm stone, and its bonus
	r.mBlast = proto.Blast{Source: uint32(e.id), Target: uint32(t.id), Radius: uint16(math.Round(radius * 100))}
	r.broadcast(t, &r.mBlast)
	if !r.swingPct(e, t, ability.ScaleInt(a.TargetPct, dmgPct)) {
		return
	}
	for _, id := range near {
		if o := r.get(id); o != nil && !o.dead {
			r.Stats.BlastSplashes++
			r.strike(e, o, st, ability.ScaleInt(a.SplashPct, dmgPct))
		}
	}
}

// bleed runs e's bleeding: one hit when it's due. It runs in the fight step.
func (r *Region) bleed(e *entity) {
	if e.bleedHits <= 0 || r.tick < e.bleedNext {
		return
	}
	e.bleedHits--
	e.bleedNext = r.tick + e.bleedEvery
	src := r.get(e.bleedBy)
	if src != nil && src.dead {
		src = nil
	}
	r.Stats.BleedHits++
	r.damage(e, src, e.bleedDamage)
}

// mitigate is how much of amount damage t takes now: none while it can't be hit (a dash), less while
// it's bracing.
func (r *Region) mitigate(t *entity, amount int) int {
	switch {
	case r.tick < t.invulnUntil:
		if amount > 0 {
			r.Stats.Dodged++
		}
		return 0
	case r.tick < t.braceUntil:
		return amount * t.bracePct / 100
	}
	return amount
}

// here is where e is this tick: on its path if it's moving.
func (r *Region) here(e *entity) navmesh.Vec3 {
	if e.moving {
		p, _ := e.positionAt(r.tick, r.cfg.TickHz)
		return p
	}
	return e.pos
}

// straightTo is how far along the straight line from→to e can go on the navmesh, on the centimetre
// grid: to itself, or just short of the wall that stops it. False if it can't go at least half a
// metre.
func (r *Region) straightTo(from, to navmesh.Vec3) (navmesh.Vec3, bool) {
	hit, ok := r.mesh.Raycast(from, to)
	if !ok {
		return navmesh.Vec3{}, false
	}
	dest := hit.Pos
	if hit.Blocked {
		// Stop just short of the wall, so the centimetre grid keeps it on the mesh.
		dx, dz := dest.X-from.X, dest.Z-from.Z
		if d := math.Hypot(dx, dz); d > wallGap {
			dest.X -= dx / d * wallGap
			dest.Z -= dz / d * wallGap
		}
	}
	dest = dequantise(quantise(dest))
	if dest.Dist(from) < minLungeM {
		return navmesh.Vec3{}, false
	}
	return dest, true
}

// Dashes and leaps: they stop wallGap short of a wall, and must go at least minLungeM.
const (
	wallGap   = 0.1
	minLungeM = 0.5
)

// lunge moves e in a straight line from from to dest, taking about moveTicks, as a path at its own
// speed that everyone who can see e is told about. Pursuit leaves it alone until it lands
// (lungeUntil).
func (r *Region) lunge(e *entity, from, dest navmesh.Vec3, moveTicks uint32) {
	a, b := quantise(from), quantise(dest)
	e.path.Waypoints = append(e.path.Waypoints[:0], a, b)
	dx, dy, dz := float64(b.X-a.X), float64(b.Y-a.Y), float64(b.Z-a.Z)
	length := math.Sqrt(dx*dx + dy*dy + dz*dz) // cm
	e.cum = append(e.cum[:0], 0, length)
	speed := uint32(math.Ceil(length * float64(r.cfg.TickHz) / float64(moveTicks)))
	r.closeBank(e)
	e.pos = dequantise(a)
	e.path.StartTick, e.path.Speed = r.tick, speed
	e.seg = 0
	e.moving = true
	e.lungeUntil = r.tick + uint32(math.Ceil(length*float64(r.cfg.TickHz)/float64(speed)))
	r.mStarted = proto.PathStarted{Entity: uint32(e.id), Path: e.path}
	r.broadcast(e, &r.mStarted)
}

// disarm drops player e's armed special (their target changed), telling them.
func (r *Region) disarm(e *entity) {
	if e.specialArmed {
		e.specialArmed = false
		r.sendAbilities(e)
	}
}

// sendAbilities tells player e what's on each key and when it's ready.
func (r *Region) sendAbilities(e *entity) {
	if e.kind != proto.EntityKindPlayer {
		return
	}
	keys := r.mAbilities.Keys[:0]
	for k := 1; k <= ability.Keys; k++ {
		ak := proto.AbilityKey{Key: uint8(k), ReadyTick: e.abilityReady[k-1]}
		if a := r.abilityOn(e, k); a != nil {
			ak.Ability, ak.CooldownTicks = a.ID, r.cooldownOf(e, a)
			ak.Armed = k == 4 && e.specialArmed
		}
		keys = append(keys, ak)
	}
	r.mAbilities.Keys = keys
	e.out = mustAppend(e.out, &r.mAbilities)
}

// abilityUsed tells everyone who can see e that it used a, with its effect lasting until (a tick).
func (r *Region) abilityUsed(e *entity, a *ability.Ability, until uint32) {
	r.mAbilityUsed = proto.AbilityUsed{Entity: uint32(e.id), Ability: a.ID, UntilTick: until}
	r.broadcast(e, &r.mAbilityUsed)
}

func (r *Region) abilityNote(e *entity, note proto.AbilityNote) {
	r.Stats.AbilityRefused++
	r.mAbilityMsg = proto.AbilityMessage{Note: note}
	e.out = mustAppend(e.out, &r.mAbilityMsg)
}

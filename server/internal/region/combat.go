package region

import (
	"math"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/combat"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/navmesh"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// Combat (docs/architecture/world-server.md, "Combat"; the rules are docs/design/combat.md).
//
// Players and creatures both have HP (hp, maxHP) and can have a target: who they're attacking. Each
// tick, after movement, every creature thinks (creature.go) and everyone with a target pursues it:
// walking into range (melee, or a ranged or voodoo weapon's range with line of sight: ranged.go),
// following it as it moves, and attacking whenever their next swing is due. A ranged or voodoo attack
// uses up one ammo. A swing rolls a hit chance from the attacker's accuracy against the defender's
// defence for the style's class, then damage from 0 to the attacker's max hit. A bound creature
// (ability.go) can't walk, but still attacks whoever is in reach. HP 0 is death: players respawn at the
// nearest respawn point after Rules.RespawnTicks with nothing lost, and creatures drop their loot for
// the player who did the most damage, then their body goes and they respawn later.

// Following a moving target (docs/architecture/world-server.md, "Pathfinding"): repath at most every
// followRepathTicks, and only if the target moved more than followRepathM since the last path.
const (
	followRepathTicks = 4
	followRepathM     = 1.0
)

// attackIntent handles attack: the target must be a creature in click range. A dead one gets
// combat_message(already_dead). It replaces whatever the player was doing.
func (r *Region) attackIntent(e *entity, m *proto.Attack) {
	if !e.moveTokens.take(r.cfg.MoveLimit, r.tick, r.ticksPerMinute) {
		r.Stats.MoveRateLimited++
		r.invalid(e)
		return
	}
	t := r.get(EntityID(m.Entity))
	if t == nil || t.creature == nil || t.pos.Dist(e.pos) > r.cfg.MaxClickDistance {
		// Not a creature (players can't fight each other), or nothing this player could have clicked.
		r.Stats.AttackInvalid++
		r.invalid(e)
		return
	}
	r.interrupt(e) // attacking stops gathering and making
	e.goal, e.pendingMove = goal{}, false
	if t.dead {
		r.combatMessage(e, proto.CombatNoteAlreadyDead)
		return
	}
	if r.refuseGated(e, t) {
		return // below the Hunting level it needs (hunting.go)
	}
	if !r.ammoReady(e) {
		// A ranged or voodoo weapon with no ammo, the wrong ammo or ammo too good for it: say so before
		// walking anywhere.
		return
	}
	r.Stats.Attacks++
	r.setTarget(e, t.id)
	e.repathAt = navmesh.Vec3{X: math.Inf(1)} // walk at once
}

// stanceIntent handles set_stance.
func (r *Region) stanceIntent(e *entity, m *proto.SetStance) {
	if !e.itemTokens.take(r.cfg.ItemLimit, r.tick, r.ticksPerMinute) {
		r.Stats.ItemRateLimited++
		r.invalid(e)
		return
	}
	e.stance = m.Stance
	r.mStance = proto.StanceChanged{Stance: e.stance}
	e.out = mustAppend(e.out, &r.mStance)
}

// setTarget changes who e is attacking (0: nobody), telling everyone who can see e.
func (r *Region) setTarget(e *entity, target EntityID) {
	if e.target == target {
		return
	}
	r.disarm(e) // an armed special is for the old target
	e.target = target
	r.mTarget = proto.CombatTarget{Entity: uint32(e.id), Target: uint32(target)}
	r.broadcast(e, &r.mTarget)
}

// fight runs after movement each tick: creatures think, then everyone with a target pursues it.
func (r *Region) fight() {
	r.landShapes() // shapes.go
	for i := range r.ents {
		e := &r.ents[i]
		if e.id == 0 || e.dead {
			continue
		}
		if e.bleedHits > 0 {
			r.bleed(e) // ability.go
			if e.dead {
				continue
			}
		}
		if e.creature != nil {
			r.think(e)
		}
		if e.target != 0 && !e.dead {
			r.pursue(e)
		}
	}
}

// pursue walks e towards its target and attacks it when in range and the swing is due. A target
// that's gone or dead is dropped; one that can't be reached ends the fight.
func (r *Region) pursue(e *entity) {
	t := r.get(e.target)
	if t == nil || t.dead {
		r.loseTarget(e)
		return
	}
	if e.moving && r.tick < e.lungeUntil {
		return // a dash or leap in the air (ability.go)
	}
	if c := e.creature; c != nil && c.boss != nil && r.tick < c.boss.busyUntil {
		return // a boss stands (or leaps) while its shape shows, and doesn't bite (boss.go)
	}
	reach, ranged := r.reach(e)
	if e.pos.DistSq(t.pos) <= reach*reach && (!ranged || r.lineOfSight(e, t)) {
		if e.moving {
			r.stop(e, true)
		}
		if r.trySpecial(e, t) { // an armed special strikes in place of the next swing (ability.go)
			return
		}
		if r.tick >= e.nextSwing {
			r.swing(e, t)
		}
		return
	}
	if r.tick < e.rootUntil {
		return // bound: it waits where it is (ability.go)
	}
	if e.moving && (r.tick-e.lastRepath < followRepathTicks || t.pos.DistSq(e.repathAt) <= followRepathM*followRepathM) {
		return
	}
	e.lastRepath, e.repathAt = r.tick, t.pos
	r.walkTo(e, t.pos)
	if !e.moving {
		// No way there (or nowhere to go, yet out of range).
		if e.kind == proto.EntityKindPlayer {
			r.combatMessage(e, proto.CombatNoteCantReach)
		}
		r.loseTarget(e)
	}
}

// loseTarget ends e's fight: a creature heads home, a player just stops attacking.
func (r *Region) loseTarget(e *entity) {
	r.setTarget(e, 0)
	if e.creature != nil {
		r.goHome(e)
	}
}

// attackStats are what one swing is rolled with.
type attackStats struct {
	level, accuracy, maxHit int
	style                   item.Style
	ticks                   uint32
	// firesAmmo: ranged and voodoo attacks use up ammo (ranged.go).
	firesAmmo bool
}

func (r *Region) attackOf(e *entity) attackStats {
	if c := e.creature; c != nil {
		d := c.def
		return attackStats{level: d.AttackLevel, accuracy: d.Accuracy, maxHit: d.MaxHit, style: d.Style, ticks: d.AttackTicks}
	}
	rules := r.cfg.Combat
	a := attackStats{style: rules.UnarmedStyle, ticks: rules.UnarmedTicks}
	if w := e.items.Weapon(); w != nil {
		a.style, a.ticks = w.Style, combat.Ticks(w.AttackSpeedMs, r.cfg.TickHz)
	}
	b := e.items.Bonuses()
	class := a.style.Class()
	a.firesAmmo = class != item.Melee
	a.level = r.effectiveLevel(e, r.attackSkill(class)) // a boost counts (boost.go)
	a.accuracy = b.Accuracy[class]
	a.maxHit = rules.MaxHit(a.level, b.Strength[class])
	return a
}

// defenceOf is e's Defence level and defence bonus against a class.
func (r *Region) defenceOf(e *entity, class item.Class) (level, bonus int) {
	if c := e.creature; c != nil {
		return c.def.DefenceLevel, c.def.Defence[class]
	}
	b := e.items.Bonuses()
	return r.effectiveLevel(e, r.cfg.Combat.Defence), b.Defence[class]
}

// attackSkill is the skill that rolls attacks of a class, and gets their XP in the Attack stance.
func (r *Region) attackSkill(class item.Class) int {
	rules := r.cfg.Combat
	switch class {
	case item.Ranged:
		return rules.Ranged
	case item.Voodoo:
		return rules.Voodoo
	}
	return rules.Strength
}

// swing is one attack by a on t, which is in range. A ranged or voodoo attack first fires one ammo
// (loose); with none to fire, a stops attacking instead. It reports whether a attacked.
func (r *Region) swing(a, t *entity) bool { return r.swingPct(a, t, 100) }

// swingPct is swing doing pct% of the damage rolled (a special).
func (r *Region) swingPct(a, t *entity, pct int) bool {
	st := r.attackOf(a)
	var shot item.Stack
	if st.firesAmmo {
		var ok bool
		if shot, ok = r.loose(a, t); !ok {
			return false
		}
	}
	a.nextSwing = r.tick + st.ticks
	r.Stats.Swings++
	tpos := t.pos
	r.strike(a, t, st, pct)
	if st.firesAmmo {
		r.landShot(a, tpos, shot)
	}
	return true
}

// strike rolls one attack by a on t with st, as a swing does, and deals pct% of the damage rolled
// (rounded): a hit chance from a's accuracy against t's defence for the style's class, then damage
// from 0 to the max hit.
func (r *Region) strike(a, t *entity, st attackStats, pct int) {
	defLevel, defBonus := r.defenceOf(t, st.style.Class())
	rules := r.cfg.Combat
	chance := combat.HitChance(rules.Roll(st.level, st.accuracy), rules.Roll(defLevel, defBonus))
	dmg := 0
	if r.rng.Float64() < chance {
		dmg = r.rng.IntN(st.maxHit + 1)
	}
	if pct != 100 {
		dmg = (dmg*pct + 50) / 100
	}
	r.inCombat(a)
	r.inCombat(t)
	r.damage(t, a, dmg)
}

// inCombat notes that e just attacked or was attacked: a player's HP regeneration waits until
// they've been out of combat for Rules.RegenAfterTicks.
func (r *Region) inCombat(e *entity) {
	if e.kind == proto.EntityKindPlayer {
		e.regenAt = r.tick + max(r.cfg.Combat.RegenAfterTicks, 1)
	}
}

// regen gives a hurt, living player Rules.RegenHP every Rules.RegenTicks once they're out of combat
// (open question C5, answered 2026-12-02). It runs in the timers step.
func (r *Region) regen(e *entity) {
	rules := r.cfg.Combat
	if e.dead || e.hp >= e.maxHP || rules.RegenHP <= 0 || r.tick < e.regenAt {
		return
	}
	e.regenAt = r.tick + rules.RegenTicks
	r.heal(e, rules.RegenHP)
	r.Stats.Regens++
}

// retaliateIntent handles set_auto_retaliate.
func (r *Region) retaliateIntent(e *entity, m *proto.SetAutoRetaliate) {
	if !e.itemTokens.take(r.cfg.ItemLimit, r.tick, r.ticksPerMinute) {
		r.Stats.ItemRateLimited++
		r.invalid(e)
		return
	}
	e.retaliate = m.On
	r.mRetaliate = proto.AutoRetaliateChanged{On: e.retaliate}
	e.out = mustAppend(e.out, &r.mRetaliate)
}

// idle reports whether a player is doing nothing: not walking or about to, not fighting, gathering,
// making something (cooking at a camp fire) or choosing what to make, walking up to something or
// banking. Auto-retaliate only takes over an idle player.
func (e *entity) idle() bool {
	return !e.moving && !e.pendingMove && e.target == 0 && !e.gathering && e.making == nil && !e.menu.set &&
		e.goal.kind == goalNone && !e.bankOpen
}

// damage takes up to amount HP from t, hit by src (which may be nil), and tells everyone who can see
// t. A player who did it gets combat XP; a creature that was hit fights back; HP 0 is death.
func (r *Region) damage(t, src *entity, amount int) {
	amount = r.mitigate(t, amount) // a dash or brace (ability.go)
	if src != nil && r.huntGated(src, t) {
		amount = 0 // a splash or bleed on a creature that needs a higher Hunting level (hunting.go)
	}
	amount = min(max(amount, 0), int(t.hp))
	t.hp -= int32(amount)
	r.mHit = proto.Hit{Target: uint32(t.id), Amount: uint16(amount), HP: hpFraction(t)}
	if src != nil {
		r.mHit.Source = uint32(src.id)
	}
	r.broadcast(t, &r.mHit)
	if t.kind == proto.EntityKindPlayer {
		r.sendOwnHP(t)
	}
	if src != nil && src.kind == proto.EntityKindPlayer && amount > 0 {
		r.combatXP(src, t, amount)
	}
	if c := t.creature; c != nil && src != nil {
		c.hurtBy(src.key, amount)
		if t.target == 0 && t.hp > 0 {
			// Passive creatures fight back when attacked.
			r.engage(t, src.id)
		}
	}
	if t.kind == proto.EntityKindPlayer && src != nil && t.hp > 0 && t.retaliate && t.idle() && !r.huntGated(t, src) {
		// Auto-retaliate (open question C6): an idle player fights back.
		r.Stats.Retaliations++
		r.setTarget(t, src.id)
		t.repathAt = navmesh.Vec3{X: math.Inf(1)}
	}
	if t.hp == 0 {
		r.die(t)
	}
}

// combatXP gives player e the XP for amount damage dealt to t: the stance's skill and the Hitpoints
// share. Their combat level and maximum HP follow any level-ups (grantXP).
func (r *Region) combatXP(e, t *entity, amount int) {
	rules := r.cfg.Combat
	if c := t.creature; c != nil {
		amount = amount * c.def.XPPct / 100
	}
	base, hp := rules.XPFor(amount, &e.hpXPRemainder)
	class := item.Melee
	if w := e.items.Weapon(); w != nil {
		class = w.Style.Class()
	}
	skill := r.attackSkill(class)
	if e.stance == proto.StanceDefend {
		skill = rules.Defence
	}
	r.grantXP(e, skill, base)
	r.grantXP(e, rules.Hitpoints, hp)
}

// levelledUp follows a level-up in skill to the new level, whatever gave the XP (combat, a quest
// reward, the ::xp dev command): a higher Hitpoints level raises maximum HP, and HP by as much, and
// any combat skill can change the combat level.
func (r *Region) levelledUp(e *entity, skill, level int) {
	rules := r.cfg.Combat
	if skill == rules.Hitpoints {
		old := e.maxHP
		e.maxHP = rules.MaxHP(level)
		if !e.dead {
			e.hp += e.maxHP - old
		}
		r.sendOwnHP(e)
		r.mHPChanged = proto.HPChanged{Entity: uint32(e.id), HP: hpFraction(e)}
		r.broadcast(e, &r.mHPChanged)
	}
	r.updateCombatLevel(e)
}

// updateCombatLevel works the player's combat level out again, telling everyone who can see them if
// it changed.
func (r *Region) updateCombatLevel(e *entity) {
	level := r.cfg.Combat.PlayerLevel(&e.skills)
	if level == e.combatLevel {
		return
	}
	e.combatLevel = level
	r.mLevelChanged = proto.CombatLevel{Entity: uint32(e.id), Level: uint16(level)}
	r.broadcast(e, &r.mLevelChanged)
}

// die is HP 0: everyone who can see e is told, everyone fighting it loses interest, and it stops
// whatever it was doing. A player respawns after RespawnTicks; a creature drops its loot, and its
// body goes after CorpseTicks.
func (r *Region) die(e *entity) {
	e.dead = true
	if e.moving {
		r.stop(e, true)
	}
	e.target = 0 // died says it all
	e.bleedHits, e.specialArmed, e.rootUntil = 0, false, 0
	r.mDied = proto.Died{Entity: uint32(e.id)}
	r.broadcast(e, &r.mDied)
	for i := range r.ents {
		if o := &r.ents[i]; o.id != 0 && o.target == e.id {
			r.loseTarget(o)
		}
	}
	if c := e.creature; c != nil {
		r.Stats.CreaturesKilled++
		e.deadUntil = r.tick + r.cfg.Combat.CorpseTicks
		if owner := c.topDamage(); owner != "" && c.leader == 0 { // called creatures drop nothing
			r.dropLoot(owner, e)
			r.huntKill(owner, e)  // a task kill counts for whoever gets the drops (hunting.go)
			r.questKill(owner, e) // and count for nobody's quests
		}
		return
	}
	r.Stats.PlayerDeaths++
	e.deadUntil = r.tick + r.cfg.Combat.RespawnTicks
	r.endBoosts(e) // death ends every boost (docs/design/death.md)
	r.interrupt(e)
	r.closeBank(e)
	e.goal, e.pendingMove = goal{}, false
}

// respawn brings a dead player back at the nearest respawn point with full HP. Everyone who could
// see them is told; anyone who can see only the new place gets entity_enter when interest updates.
func (r *Region) respawn(e *entity) {
	e.dead = false
	e.pos = r.nearestRespawn(e.pos)
	e.hp = e.maxHP
	e.nextSwing = r.tick
	e.regenAt = r.tick + r.cfg.Combat.RegenTicks
	r.mRespawned = proto.Respawned{Entity: uint32(e.id), Tick: r.tick, Position: quantise(e.pos)}
	r.broadcast(e, &r.mRespawned)
	r.sendOwnHP(e)
}

// nearestRespawn is the respawn point nearest p (3D), or the player spawn if the region has none.
func (r *Region) nearestRespawn(p navmesh.Vec3) navmesh.Vec3 {
	best, bestD := r.spawns[0], math.Inf(1)
	for _, q := range r.respawns {
		if d := q.DistSq(p); d < bestD {
			best, bestD = q, d
		}
	}
	return best
}

// heal gives e up to amount HP, never past its maximum, and returns how much it gave (0 for a dead
// or full entity). Food calls it. Everyone who can see e is told, and a player gets their exact HP.
func (r *Region) heal(e *entity, amount int32) int32 {
	if e.dead || amount <= 0 || e.hp >= e.maxHP {
		return 0
	}
	n := min(amount, e.maxHP-e.hp)
	e.hp += n
	r.mHPChanged = proto.HPChanged{Entity: uint32(e.id), HP: hpFraction(e)}
	r.broadcast(e, &r.mHPChanged)
	if e.kind == proto.EntityKindPlayer {
		r.sendOwnHP(e)
	}
	return n
}

// sendOwnHP tells a player their exact HP and maximum.
func (r *Region) sendOwnHP(e *entity) {
	r.mOwnHP = proto.OwnHP{HP: uint16(e.hp), MaxHP: uint16(e.maxHP)}
	e.out = mustAppend(e.out, &r.mOwnHP)
}

func (r *Region) combatMessage(e *entity, note proto.CombatNote) {
	r.mCombatMsg = proto.CombatMessage{Note: note}
	e.out = mustAppend(e.out, &r.mCombatMsg)
}

// hpFraction is e's HP as the protocol's 0-255 fraction of its maximum, rounded up so anyone alive
// shows some HP.
func hpFraction(e *entity) uint8 {
	if e.maxHP <= 0 || e.hp >= e.maxHP {
		return 255
	}
	if e.hp <= 0 {
		return 0
	}
	return uint8((int64(e.hp)*255 + int64(e.maxHP) - 1) / int64(e.maxHP))
}

// joinCombat sets a joining player's combat state: Hitpoints raised to the starting level if it's
// below (once: XP never goes down), HP from the save, combat level, and stance. They get their HP
// and stance straight after their items (join).
func (r *Region) joinCombat(e *entity, in Input) {
	rules := r.cfg.Combat
	if e.skills.Raise(rules.Hitpoints, rules.StartXP) && e.character != "" {
		e.xpChanged = true
	}
	e.maxHP = rules.MaxHP(e.skills.Level(rules.Hitpoints))
	switch {
	case in.Character == "" || in.HP == hpFullSaved || in.HP <= 0 || in.HP > e.maxHP:
		// Full: a new or dev player, saved at full HP, or saved dead (they'd have respawned).
		e.hp = e.maxHP
	default:
		e.hp = in.HP
	}
	e.savedHP = e.savedHPValue()
	e.combatLevel = rules.PlayerLevel(&e.skills)
	e.stance, e.savedStance = in.Stance, in.Stance
	e.retaliate, e.savedRetaliate = in.AutoRetaliate, in.AutoRetaliate
	if in.Character == "" {
		e.retaliate = true // dev players: the default
	}
	e.regenAt = r.tick + rules.RegenTicks
	e.speed = r.speed
}

// savedHPValue is e's HP as it's saved: persist.HPFull when full.
func (e *entity) savedHPValue() int32 {
	if e.hp >= e.maxHP {
		return hpFullSaved
	}
	return e.hp
}

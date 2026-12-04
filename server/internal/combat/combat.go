// Package combat is the combat rules from data/combat.json and the creatures from data/creatures/
// (docs/design/combat.md): hit chances, max hits, combat XP, maximum HP and combat level. Like
// gather, it holds no state and uses no randomness of its own: the region keeps every fight and rolls
// the dice, and these numbers are tested directly.
//
// The formulas are private (ADR 0008): data/combat.json is server-only, and the wiki explains combat
// without them.
package combat

import (
	"fmt"
	"math"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/skills"
)

// File is data/combat.json.
type File struct {
	About     string `json:"about"`
	Hitpoints struct {
		// StartLevel is a new character's Hitpoints level. Characters with less are raised to it when
		// they next join.
		StartLevel int `json:"start_level"`
		// HPPerLevel is how much maximum HP each Hitpoints level gives.
		HPPerLevel int `json:"hp_per_level"`
	} `json:"hitpoints"`
	// MeleeRangeM: how close (metres, 3D) an attacker must be to hit with melee.
	MeleeRangeM float64 `json:"melee_range_m"`
	// Ranged: what happens to fired ammo (docs/design/combat.md, "Ranged"). RecoverPct in 100 shots
	// land under the target for the shooter to pick up, joining a pile of the same ammo of theirs
	// within PileM (XZ) if there is one.
	Ranged struct {
		RecoverPct int     `json:"recover_pct"`
		PileM      float64 `json:"pile_m"`
	} `json:"ranged"`
	// Voodoo: what happens to cast charm stones (docs/design/combat.md, "Voodoo"): RecoverPct in 100
	// land under the target, as for Ranged.
	Voodoo struct {
		RecoverPct int `json:"recover_pct"`
	} `json:"voodoo"`
	// Unarmed is how bare hands (or a main-hand item that isn't a weapon) attack.
	Unarmed struct {
		Style         string `json:"style"`
		AttackSpeedMs int    `json:"attack_speed_ms"`
	} `json:"unarmed"`
	// Accuracy: an attack roll is (level + level_offset) × (accuracy bonus + bonus_offset), and a
	// defence roll the same with the defender's Defence level and defence bonus. The hit chance comes
	// from comparing them (HitChance).
	Accuracy struct {
		LevelOffset int `json:"level_offset"`
		BonusOffset int `json:"bonus_offset"`
	} `json:"accuracy"`
	// MaxHit: (level + level_offset) × (strength bonus + bonus_offset) / divisor, rounded.
	MaxHit struct {
		LevelOffset int `json:"level_offset"`
		BonusOffset int `json:"bonus_offset"`
		Divisor     int `json:"divisor"`
	} `json:"max_hit"`
	// XP for each point of damage a player deals: PerDamage to the stance's skill, and
	// HitpointsShare (a fraction, [numerator, denominator]) of that on top to Hitpoints.
	XP struct {
		PerDamage      int    `json:"per_damage"`
		HitpointsShare [2]int `json:"hitpoints_share"`
	} `json:"xp"`
	// Regen: a player who hasn't attacked or been attacked for AfterCombatMs gets HP back every
	// EveryMs (open question C5, answered 2026-12-02).
	Regen struct {
		HP            int `json:"hp"`
		EveryMs       int `json:"every_ms"`
		AfterCombatMs int `json:"after_combat_ms"`
	} `json:"regen"`
	Death struct {
		// RespawnMs: how long a dead player lies there before reappearing at a respawn point.
		RespawnMs int `json:"respawn_ms"`
		// CorpseMs: how long a dead creature lies there before it's gone.
		CorpseMs int `json:"corpse_ms"`
	} `json:"death"`
}

// Rules are the combat rules, with times in ticks.
type Rules struct {
	StartLevel, HPPerLevel int
	MeleeRange             float64
	// RecoverPct is the chance in 100, by the ammo's class, that a fired shot or cast charm stone can
	// be picked up; PileM is how close (XZ) it lands to a pile of the same ammo to join it.
	RecoverPct         [item.NumClasses]int
	PileM              float64
	UnarmedStyle       item.Style
	UnarmedTicks       uint32
	accLevel, accBonus int
	hitLevel, hitBonus int
	hitDivisor         int
	XPPerDamage        int64
	hpNum, hpDen       int64
	RespawnTicks       uint32
	CorpseTicks        uint32
	// Regen: RegenHP every RegenTicks, once RegenAfterTicks have passed since the player's last fight.
	RegenHP                     int32
	RegenTicks, RegenAfterTicks uint32
	TickHz                      int
	// Skill indexes (data/skills.json) of the combat skills.
	Strength, Ranged, Voodoo, Defence, Hitpoints int
	// StartXP is the Hitpoints XP of StartLevel.
	StartXP int64
}

// Ticks turns milliseconds into whole ticks, rounded, and at least one.
func Ticks(ms, tickHz int) uint32 {
	return uint32(max(1, int(math.Round(float64(ms)*float64(tickHz)/1000))))
}

// NewRules checks data/combat.json and works out the rules.
func NewRules(f File, sk *skills.Catalog, tickHz, maxLevel int) (*Rules, []error) {
	var problems []error
	bad := func(format string, args ...any) {
		problems = append(problems, fmt.Errorf("combat.json: "+format, args...))
	}
	r := &Rules{
		StartLevel: f.Hitpoints.StartLevel, HPPerLevel: f.Hitpoints.HPPerLevel,
		MeleeRange: f.MeleeRangeM,
		RecoverPct: [item.NumClasses]int{item.Ranged: f.Ranged.RecoverPct, item.Voodoo: f.Voodoo.RecoverPct},
		PileM:      f.Ranged.PileM,
		accLevel:   f.Accuracy.LevelOffset, accBonus: f.Accuracy.BonusOffset,
		hitLevel: f.MaxHit.LevelOffset, hitBonus: f.MaxHit.BonusOffset, hitDivisor: f.MaxHit.Divisor,
		XPPerDamage: int64(f.XP.PerDamage),
		hpNum:       int64(f.XP.HitpointsShare[0]), hpDen: int64(f.XP.HitpointsShare[1]),
		TickHz: tickHz,
	}
	if r.StartLevel < 1 || r.StartLevel > maxLevel {
		bad("hitpoints.start_level must be 1..%d, got %d", maxLevel, r.StartLevel)
	}
	// HP is sent to you as a u16, so the most HP must fit.
	if r.HPPerLevel < 1 || r.HPPerLevel*maxLevel > math.MaxUint16 {
		bad("hitpoints.hp_per_level must be 1..%d, got %d", math.MaxUint16/max(maxLevel, 1), r.HPPerLevel)
	}
	if !(r.MeleeRange >= 0.5 && r.MeleeRange <= 5) {
		bad("melee_range_m must be 0.5..5, got %v", r.MeleeRange)
	}
	for _, cl := range []item.Class{item.Ranged, item.Voodoo} {
		if pct := r.RecoverPct[cl]; pct < 0 || pct > 100 {
			bad("%s.recover_pct must be 0..100, got %d", cl, pct)
		}
	}
	if !(r.PileM >= 0 && r.PileM <= 5) {
		bad("ranged.pile_m must be 0..5, got %v", r.PileM)
	}
	style, ok := item.ParseStyle(f.Unarmed.Style)
	if !ok || style.Class() != item.Melee {
		bad("unarmed.style %q isn't a melee style", f.Unarmed.Style)
	}
	r.UnarmedStyle = style
	if ms := f.Unarmed.AttackSpeedMs; ms < item.MinAttackSpeedMs || ms > item.MaxAttackSpeedMs {
		bad("unarmed.attack_speed_ms must be %d..%d, got %d", item.MinAttackSpeedMs, item.MaxAttackSpeedMs, ms)
	}
	r.UnarmedTicks = Ticks(f.Unarmed.AttackSpeedMs, tickHz)
	if r.accLevel < 0 || r.accBonus < 1 {
		bad("accuracy.level_offset must be at least 0 and bonus_offset at least 1")
	}
	if r.hitLevel < 0 || r.hitBonus < 1 || r.hitDivisor < 1 {
		bad("max_hit.level_offset must be at least 0, and bonus_offset and divisor at least 1")
	}
	if r.XPPerDamage < 1 || r.XPPerDamage > 100 {
		bad("xp.per_damage must be 1..100, got %d", r.XPPerDamage)
	}
	if r.hpNum < 0 || r.hpDen < 1 || r.hpNum > r.hpDen {
		bad("xp.hitpoints_share must be a fraction from 0 to 1, got %d/%d", r.hpNum, r.hpDen)
	}
	if f.Death.RespawnMs < 0 || f.Death.RespawnMs > 60_000 {
		bad("death.respawn_ms must be 0..60000, got %d", f.Death.RespawnMs)
	}
	if f.Death.CorpseMs < 0 || f.Death.CorpseMs > 60_000 {
		bad("death.corpse_ms must be 0..60000, got %d", f.Death.CorpseMs)
	}
	if f.Regen.HP < 0 || f.Regen.HP > 1000 {
		bad("regen.hp must be 0..1000 (0: no regeneration), got %d", f.Regen.HP)
	}
	if f.Regen.EveryMs < 1000 || f.Regen.EveryMs > 600_000 {
		bad("regen.every_ms must be 1000..600000, got %d", f.Regen.EveryMs)
	}
	if f.Regen.AfterCombatMs < 0 || f.Regen.AfterCombatMs > 600_000 {
		bad("regen.after_combat_ms must be 0..600000, got %d", f.Regen.AfterCombatMs)
	}
	r.RegenHP = int32(f.Regen.HP)
	r.RegenTicks = Ticks(f.Regen.EveryMs, tickHz)
	r.RegenAfterTicks = uint32(math.Round(float64(f.Regen.AfterCombatMs) * float64(tickHz) / 1000))
	r.RespawnTicks = Ticks(f.Death.RespawnMs, tickHz)
	r.CorpseTicks = Ticks(f.Death.CorpseMs, tickHz)
	if sk != nil {
		for _, s := range []struct {
			id  string
			dst *int
		}{{"strength", &r.Strength}, {"ranged", &r.Ranged}, {"voodoo", &r.Voodoo}, {"defence", &r.Defence}, {"hitpoints", &r.Hitpoints}} {
			i, ok := sk.Index(s.id)
			if !ok {
				problems = append(problems, fmt.Errorf("skills.json: combat needs the %s skill", s.id))
			}
			*s.dst = i
		}
		if r.StartLevel >= 1 && r.StartLevel <= sk.Table().MaxLevel {
			r.StartXP = sk.Table().XPForLevel(r.StartLevel)
		}
	}
	return r, problems
}

// MaxHP is the maximum HP at a Hitpoints level.
func (r *Rules) MaxHP(hitpointsLevel int) int32 {
	return int32(hitpointsLevel * r.HPPerLevel)
}

// Roll is an attack or defence roll: (level + offset) × (bonus + offset).
func (r *Rules) Roll(level, bonus int) int64 {
	return int64(level+r.accLevel) * int64(max(1, bonus+r.accBonus))
}

// HitChance is the chance an attack roll beats a defence roll:
//
//	attack > defence: 1 − (defence + 2) / (2 × (attack + 1))
//	otherwise:        attack / (2 × (defence + 1))
func HitChance(attack, defence int64) float64 {
	a, d := float64(attack), float64(defence)
	if a > d {
		return 1 - (d+2)/(2*(a+1))
	}
	return a / (2 * (d + 1))
}

// MaxHit is the most one hit can do, at a level with a strength bonus.
func (r *Rules) MaxHit(level, strengthBonus int) int {
	return int(math.Floor(float64((level+r.hitLevel)*max(0, strengthBonus+r.hitBonus))/float64(r.hitDivisor) + 0.5))
}

// XPFor is the combat XP for damage dealt: base to the stance's skill, and the Hitpoints share in
// thirds (or whatever the share's denominator is) added to *hpRemainder, of which the whole part is
// returned as hp and the rest kept for the next hit, so no XP is lost to rounding.
func (r *Rules) XPFor(damage int, hpRemainder *int64) (base, hp int64) {
	base = int64(damage) * r.XPPerDamage
	*hpRemainder += base * r.hpNum
	hp = *hpRemainder / r.hpDen
	*hpRemainder %= r.hpDen
	return base, hp
}

// Level is a combat level: the best of the attack skills (Strength, Ranged, Voodoo), plus Defence,
// plus Hitpoints, with no scaling (owner's decision C2, 2026-12-02). A new character is 1 + 1 + 10 =
// 12; the most is 300.
func Level(strength, ranged, voodoo, defence, hitpoints int) int {
	return max(strength, ranged, voodoo) + defence + hitpoints
}

// PlayerLevel is a player's combat level from their skills.
func (r *Rules) PlayerLevel(s *skills.Set) int {
	return Level(s.Level(r.Strength), s.Level(r.Ranged), s.Level(r.Voodoo), s.Level(r.Defence), s.Level(r.Hitpoints))
}

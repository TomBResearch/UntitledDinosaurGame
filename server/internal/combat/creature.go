package combat

import (
	"fmt"
	"math"
	"regexp"
	"unicode/utf8"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/drops"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
)

// CreatureFile is one data/creatures/<id>.json.
type CreatureFile struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Examine string `json:"examine"`
	// Hitpoints is its maximum HP.
	Hitpoints int `json:"hitpoints"`
	Attack    struct {
		// Level is its attack level (like a player's Strength), for its hit chance.
		Level int `json:"level"`
		// Accuracy is its accuracy bonus.
		Accuracy int `json:"accuracy"`
		// MaxHit is the most one of its hits does.
		MaxHit int `json:"max_hit"`
		// Style is how it attacks (crush, stab or slash so far).
		Style string `json:"style"`
		// SpeedMs is the time between its attacks.
		SpeedMs int `json:"speed_ms"`
	} `json:"attack"`
	Defence struct {
		// Level is its Defence level.
		Level int `json:"level"`
		// Its defence bonus against each class.
		Melee  int `json:"melee"`
		Ranged int `json:"ranged"`
		Voodoo int `json:"voodoo"`
	} `json:"defence"`
	// WalkSpeed is how fast it wanders and goes home; RunSpeed how fast it chases (m/s).
	WalkSpeed float64 `json:"walk_speed_m_s"`
	RunSpeed  float64 `json:"run_speed_m_s"`
	Wander    struct {
		// RadiusM: it wanders to random points within this distance of its spawn point. A spawn
		// marker can set its own.
		RadiusM float64 `json:"radius_m"`
		// It waits between MinMs and MaxMs (picked evenly) before each wander.
		MinMs int `json:"min_ms"`
		MaxMs int `json:"max_ms"`
	} `json:"wander"`
	// LeashM: chasing someone, it gives up once it's this far from its spawn point, walks home and
	// heals fully.
	LeashM float64 `json:"leash_m"`
	// AggressiveM: above 0, it attacks any player who comes this close (3D) while it isn't fighting
	// or going home. 0 (or left out): passive, it only fights back.
	AggressiveM float64 `json:"aggressive_m,omitempty"`
	// RespawnMs: how long after dying it comes back. A spawn marker can set its own.
	RespawnMs int `json:"respawn_ms"`
	// XPPct scales the combat XP for damage done to it: 100 is the normal rate.
	XPPct int `json:"xp_pct"`
	// Drops is the id of its drop table in data/drops/, or "" if it drops nothing.
	Drops string `json:"drops,omitempty"`
	// Boss gives it ground attacks and a call for help (boss.go). Left out for ordinary creatures.
	Boss *BossFile `json:"boss,omitempty"`
	// HuntingLevel is the Hunting level a player needs to damage it (docs/design/skills.md,
	// "Hunting"). 0 (or left out): anyone can.
	HuntingLevel int `json:"hunting_level,omitempty"`
	// Model is how the client draws it. The server only checks it.
	Model CreatureModelFile `json:"model"`
}

// CreatureModelFile is a creature's look on the client: its model (client/assets/models/<shape>.glb),
// its body colour and its size.
type CreatureModelFile struct {
	Shape  string  `json:"shape"`
	Colour string  `json:"colour"`
	Scale  float64 `json:"scale"`
}

// Models the client has (client/assets/models/<shape>.glb; CreatureModel.MODELS in the client).
var creatureShapes = map[string]bool{"small_raptor": true, "protoceratops": true, "raptor_matriarch": true}

// Creature is one creature type.
type Creature struct {
	ID, Name                       string
	MaxHP                          int32
	AttackLevel, Accuracy, MaxHit  int
	Style                          item.Style
	AttackTicks                    uint32
	DefenceLevel                   int
	Defence                        [item.NumClasses]int
	WalkSpeed, RunSpeed            uint32 // cm/s
	WanderRadius                   float64
	WanderMinTicks, WanderMaxTicks uint32
	Leash                          float64
	// Aggro is how close a player must come for it to attack them unprovoked (0: passive).
	Aggro float64
	// Boss is its ground attacks and call (nil: an ordinary creature).
	Boss         *Boss
	RespawnTicks uint32
	XPPct        int
	// Drops is its drop table (nil: it drops nothing).
	Drops *drops.Table
	// Level is its combat level, worked out like a player's: attack + defence + Hitpoints level
	// (its HP over hp_per_level, rounded up).
	Level int
	// HuntingLevel is the Hunting level a player needs to damage it (0: none).
	HuntingLevel int
}

// CreatureCatalog is every creature type, by id.
type CreatureCatalog struct {
	all  []*Creature
	byID map[string]*Creature
}

// NamedCreatureFile is a creature file with its path relative to data/.
type NamedCreatureFile struct {
	Name string
	File CreatureFile
}

var idPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{1,31}$`)
var colourPattern = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// Limits on creature numbers.
const (
	MaxCreatureHP    = 60_000
	MaxCreatureLevel = 500
)

// NewCreatureCatalog checks every creature file against the rules and the drop tables.
func NewCreatureCatalog(files []NamedCreatureFile, r *Rules, tables *drops.Catalog) (*CreatureCatalog, []error) {
	var problems []error
	c := &CreatureCatalog{byID: map[string]*Creature{}}
	for _, nf := range files {
		f := nf.File
		bad := func(format string, args ...any) {
			problems = append(problems, fmt.Errorf("%s: "+format, append([]any{nf.Name}, args...)...))
		}
		switch {
		case !idPattern.MatchString(f.ID):
			// At most 32 bytes: it travels as entity_enter.type_id.
			bad("bad id %q (lower-case letters, digits, underscores, up to 32)", f.ID)
			continue
		case nf.Name != "creatures/"+f.ID+".json":
			bad("id %q doesn't match the file name", f.ID)
		case c.byID[f.ID] != nil:
			bad("duplicate id %q", f.ID)
			continue
		}
		if n := utf8.RuneCountInString(f.Name); n == 0 || n > item.MaxNameChars {
			bad("name must be 1..%d characters", item.MaxNameChars)
		}
		if n := len(f.Examine); n == 0 || n > item.MaxExamineLen {
			bad("examine text must be 1..%d bytes", item.MaxExamineLen)
		}
		cr := &Creature{
			ID: f.ID, Name: f.Name, MaxHP: int32(f.Hitpoints),
			AttackLevel: f.Attack.Level, Accuracy: f.Attack.Accuracy, MaxHit: f.Attack.MaxHit,
			DefenceLevel: f.Defence.Level, Defence: [item.NumClasses]int{f.Defence.Melee, f.Defence.Ranged, f.Defence.Voodoo},
			WanderRadius: f.Wander.RadiusM, Leash: f.LeashM, Aggro: f.AggressiveM, XPPct: f.XPPct,
			HuntingLevel: f.HuntingLevel,
		}
		if f.HuntingLevel < 0 {
			bad("hunting_level must be 0 or more, got %d", f.HuntingLevel) // content.Load checks the cap
		}
		if f.Hitpoints < 1 || f.Hitpoints > MaxCreatureHP {
			bad("hitpoints must be 1..%d, got %d", MaxCreatureHP, f.Hitpoints)
		}
		for _, l := range []struct {
			name  string
			level int
		}{{"attack.level", f.Attack.Level}, {"defence.level", f.Defence.Level}} {
			if l.level < 1 || l.level > MaxCreatureLevel {
				bad("%s must be 1..%d, got %d", l.name, MaxCreatureLevel, l.level)
			}
		}
		for _, b := range []int{f.Attack.Accuracy, f.Defence.Melee, f.Defence.Ranged, f.Defence.Voodoo} {
			if b < item.MinBonus || b > item.MaxBonus {
				bad("a bonus must be %d..%d, got %d", item.MinBonus, item.MaxBonus, b)
			}
		}
		if f.Attack.MaxHit < 0 || f.Attack.MaxHit > math.MaxUint16 {
			bad("attack.max_hit must be 0..%d, got %d", math.MaxUint16, f.Attack.MaxHit)
		}
		style, ok := item.ParseStyle(f.Attack.Style)
		if !ok || style.Class() != item.Melee {
			bad("unknown attack.style %q (melee only so far: crush, stab, slash)", f.Attack.Style)
		}
		cr.Style = style
		if f.Attack.SpeedMs < item.MinAttackSpeedMs || f.Attack.SpeedMs > item.MaxAttackSpeedMs {
			bad("attack.speed_ms must be %d..%d, got %d", item.MinAttackSpeedMs, item.MaxAttackSpeedMs, f.Attack.SpeedMs)
		}
		for _, s := range []float64{f.WalkSpeed, f.RunSpeed} {
			if !(s >= 0.5 && s <= 20) {
				bad("walk and run speeds must be 0.5..20 m/s, got %v", s)
			}
		}
		cr.WalkSpeed, cr.RunSpeed = uint32(math.Round(f.WalkSpeed*100)), uint32(math.Round(f.RunSpeed*100))
		if !(f.Wander.RadiusM >= 0 && f.Wander.RadiusM <= 50) {
			bad("wander.radius_m must be 0..50, got %v", f.Wander.RadiusM)
		}
		if f.Wander.MinMs < 500 || f.Wander.MaxMs < f.Wander.MinMs || f.Wander.MaxMs > 600_000 {
			bad("wander needs 500 <= min_ms <= max_ms <= 600000, got %d..%d", f.Wander.MinMs, f.Wander.MaxMs)
		}
		if !(f.LeashM > f.Wander.RadiusM && f.LeashM <= 100) {
			bad("leash_m must be more than wander.radius_m and at most 100, got %v", f.LeashM)
		}
		if !(f.AggressiveM >= 0 && f.AggressiveM < f.LeashM) {
			bad("aggressive_m must be 0 or more and less than leash_m, got %v", f.AggressiveM)
		}
		if f.Boss != nil {
			cr.Boss = newBoss(f.Boss, r, bad)
		}
		if f.RespawnMs < 1000 || f.RespawnMs > 3_600_000 {
			bad("respawn_ms must be 1000..3600000, got %d", f.RespawnMs)
		}
		if f.XPPct < 0 || f.XPPct > 1000 {
			bad("xp_pct must be 0..1000, got %d", f.XPPct)
		}
		if f.Drops != "" {
			if cr.Drops = tables.Get(f.Drops); cr.Drops == nil {
				bad("drops: unknown drop table %q", f.Drops)
			}
		}
		if !creatureShapes[f.Model.Shape] {
			bad("unknown model.shape %q", f.Model.Shape)
		}
		if !colourPattern.MatchString(f.Model.Colour) {
			bad("model.colour must be #rrggbb, got %q", f.Model.Colour)
		}
		if !(f.Model.Scale >= 0.25 && f.Model.Scale <= 10) {
			bad("model.scale must be 0.25..10, got %v", f.Model.Scale)
		}
		if r != nil {
			cr.AttackTicks = Ticks(f.Attack.SpeedMs, r.TickHz)
			cr.WanderMinTicks, cr.WanderMaxTicks = Ticks(f.Wander.MinMs, r.TickHz), Ticks(f.Wander.MaxMs, r.TickHz)
			cr.RespawnTicks = Ticks(f.RespawnMs, r.TickHz)
			if r.HPPerLevel > 0 {
				cr.Level = Level(cr.AttackLevel, 0, 0, cr.DefenceLevel, (f.Hitpoints+r.HPPerLevel-1)/r.HPPerLevel)
			}
		}
		c.all = append(c.all, cr)
		c.byID[cr.ID] = cr
	}
	problems = append(problems, c.resolveCalls(files)...)
	return c, problems
}

// Get returns the creature with this id, or nil.
func (c *CreatureCatalog) Get(id string) *Creature {
	if c == nil {
		return nil
	}
	return c.byID[id]
}

// All is every creature, in file order.
func (c *CreatureCatalog) All() []*Creature {
	if c == nil {
		return nil
	}
	return c.all
}

// SecondsToTicks turns seconds (a spawn marker's respawn time) into ticks, or 0 for none.
func SecondsToTicks(s float64, tickHz int) uint32 {
	if !(s > 0) {
		return 0
	}
	return Ticks(int(math.Round(s*1000)), tickHz)
}

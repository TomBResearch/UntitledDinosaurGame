package ability_test

import (
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/ability"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/content"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
)

// The repo's abilities, as the owner approved them on 2026-12-03 (docs/design/combat.md).
func TestRepoAbilities(t *testing.T) {
	c, err := content.Load("../../../data")
	if err != nil {
		t.Fatal(err)
	}
	ab := c.Abilities
	hz := c.Progression.Server.TickHz
	ticks := func(ms int) uint32 { return uint32(ms * hz / 1000) }
	if d := ab.Dash; d.ID != "dash" || d.Key != 1 || d.CooldownTicks != ticks(8000) || d.DistanceM != 4 ||
		d.MoveTicks != ticks(300) || d.InvulnerableTicks != ticks(300) {
		t.Errorf("dash %+v", d)
	}
	l := ab.Utility[item.Melee]
	if l == nil || l.ID != "leap" || l.Key != 2 || l.CooldownTicks != ticks(12000) || l.RangeM != 6 || l.LandM >= c.Combat.MeleeRange {
		t.Errorf("leap %+v", l)
	}
	// Key 2 for ranged and Voodoo (the owner, 2026-12-03): a 3 m knockback shot, and a 2 s bind.
	if k := ab.Utility[item.Ranged]; k == nil || k.ID != "knockback" || k.Kind != ability.Knockback || k.CooldownTicks != ticks(12000) || k.DistanceM != 3 {
		t.Errorf("knockback %+v", k)
	}
	if v := ab.Utility[item.Voodoo]; v == nil || v.ID != "bind" || v.Kind != ability.Bind || v.CooldownTicks != ticks(12000) || v.DurationTicks != ticks(2000) {
		t.Errorf("bind %+v", v)
	}
	if b := ab.Brace; b.ID != "brace" || b.Key != 3 || b.CooldownTicks != ticks(20000) || b.DamageTakenPct != 50 || b.DurationTicks != ticks(2000) {
		t.Errorf("brace %+v", b)
	}
	if ab.MinWarnTicks < ticks(600) {
		t.Errorf("shapes show for %d ticks, under 600 ms", ab.MinWarnTicks)
	}
	// Only the Sharp-tooth dagger has a special (the owner: craftable gear has none), and it's Bleed:
	// three hits of a quarter of your max hit over 3 s, every 15 s.
	for _, d := range c.Items.All() {
		if d.Equip == nil || d.Equip.Weapon == nil {
			continue
		}
		s := ab.Special(d.Equip.Weapon)
		if (s != nil) != (d.ID == "sharp_tooth_dagger") {
			t.Errorf("%s's special is %v", d.ID, s)
		}
		if len(d.Equip.Modifiers) > 0 {
			t.Errorf("%s has modifiers: real modifier gear comes later", d.ID)
		}
	}
	bleed := ab.Special(c.Items.Get("sharp_tooth_dagger").Equip.Weapon)
	if bleed.ID != "bleed" || bleed.Kind != ability.Bleed || bleed.Hits != 3 || bleed.EveryTicks != ticks(1000) ||
		bleed.MaxHitPct != 25 || bleed.CooldownTicks != ticks(15000) {
		t.Errorf("bleed %+v", bleed)
	}
	if ab.Special(nil) != nil {
		t.Error("bare hands have a special")
	}
}

func TestScale(t *testing.T) {
	cases := []struct {
		t    uint32
		pct  int
		want uint32
	}{{160, 0, 160}, {160, -50, 80}, {160, 100, 320}, {160, -75, 40}, {1, -75, 1}, {3, 50, 5}}
	for _, c := range cases {
		if got := ability.ScaleTicks(c.t, c.pct); got != c.want {
			t.Errorf("ScaleTicks(%d, %d) = %d, want %d", c.t, c.pct, got, c.want)
		}
	}
	if got := ability.Scale(4, 100); got != 8 {
		t.Errorf("Scale(4, 100) = %v", got)
	}
	if got := ability.ScaleInt(10, -25); got != 7 {
		t.Errorf("ScaleInt(10, -25) = %d", got)
	}
}

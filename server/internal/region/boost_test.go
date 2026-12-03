package region

import (
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/content"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// Drinking tonics and timed boosts (docs/design/herbology.md), through Region.Step with the real
// data: what a boost adds at each level, the tick it wears off, drinking again, a smaller boost
// refused with the dose kept, Strength and Defence side by side, combat reading the boosted level,
// and death and leaving ending boosts. Every number is worked out from data/items.json.

// skill is a skill's index in data/skills.json.
func skill(t *testing.T, c *content.Content, id string) int {
	t.Helper()
	i, ok := c.SkillSet.Index(id)
	if !ok {
		t.Fatalf("no skill %q", id)
	}
	return i
}

// setLevel gives the player exactly the XP for a level in a skill.
func setLevel(t *testing.T, c *content.Content, e *entity, id string, level int) {
	t.Helper()
	i := skill(t, c, id)
	e.skills.Raise(i, c.SkillSet.Table().XPForLevel(level))
	if e.skills.Level(i) != level {
		t.Fatalf("%s is %d, want %d", id, e.skills.Level(i), level)
	}
}

// drink drinks the tonic in an inventory slot and steps once.
func (h *harness) drink(s SessionID, slot uint8, id string) {
	h.itemAction(s, proto.ItemContainerInventory, slot, id, proto.ItemOptionDrink)
	h.r.Step()
}

// boostsOf is the boosts message among msgs (none: nil, false).
func boostsOf(msgs []proto.Message) ([]proto.Boost, bool) {
	m, ok := first[*proto.Boosts](msgs)
	if !ok {
		return nil, false
	}
	return m.Boosts, true
}

func TestATonicBoostsStrengthUntilItWearsOff(t *testing.T) {
	c, _ := testData(t)
	h := newHarness(t)
	ledger := &itemLedger{}
	h.r.cfg.Ledger = ledger
	grug, _ := h.joinWithItems(1, "Grug", kit(t, c, "strength_tonic"))
	e := h.entity(1)
	str := skill(t, c, "strength")
	tonic := c.Items.Get("strength_tonic")
	pb := tonic.Potion.Boosts[0]
	if pb.Skill != "strength" {
		t.Fatalf("the strength tonic boosts %s", pb.Skill)
	}
	want := pb.Amount(1)
	if want != pb.Levels || want < 1 {
		t.Fatalf("a boost of %d at level 1", want)
	}
	before := h.r.attackOf(e)

	h.drink(1, 0, "strength_tonic")
	drank := h.r.Tick()
	msgs := grug.take()
	if m, ok := first[*proto.Drank](msgs); !ok || m.ItemID != "strength_tonic" {
		t.Fatalf("want drank strength_tonic, got %+v", m)
	}
	ends := drank + msTicks(tonic.Potion.DurationMs, h.hz)
	if b, ok := boostsOf(msgs); !ok || len(b) != 1 || b[0] != (proto.Boost{Skill: uint8(str), Amount: uint8(want), EndsTick: ends}) {
		t.Fatalf("boosts %+v, want strength +%d until %d", b, want, ends)
	}
	if e.items.Count(tonic) != 0 || ledger.byItem[tonic] != -1 || ledger.byReason[item.ReasonDrink] != 1 {
		t.Fatalf("the dose wasn't used up: %d left, ledger %v", e.items.Count(tonic), ledger.byReason)
	}
	if got := h.r.effectiveLevel(e, str); got != 1+want {
		t.Fatalf("effective Strength %d, want %d", got, 1+want)
	}
	// Combat reads the boosted level: a higher max hit, and the attack roll uses it.
	after := h.r.attackOf(e)
	if after.level != 1+want || after.maxHit <= before.maxHit {
		t.Fatalf("attack level %d max hit %d, before %d and %d", after.level, after.maxHit, before.level, before.maxHit)
	}
	// It lasts until exactly ends, then wears off with a message.
	for h.r.Tick() < ends-1 {
		h.r.Step()
	}
	if msgs := grug.take(); len(all[*proto.BoostMessage](msgs)) != 0 || h.r.effectiveLevel(e, str) != 1+want {
		t.Fatalf("the boost ended early, at tick %d", h.r.Tick())
	}
	h.r.Step()
	msgs = grug.take()
	if m, ok := first[*proto.BoostMessage](msgs); !ok || m.Note != proto.BoostNoteWornOff || int(m.Skill) != str {
		t.Fatalf("want worn_off strength at tick %d, got %+v", ends, m)
	}
	if b, ok := boostsOf(msgs); !ok || len(b) != 0 {
		t.Fatalf("boosts after wearing off: %+v", b)
	}
	if got := h.r.effectiveLevel(e, str); got != 1 {
		t.Fatalf("effective Strength %d after it wore off", got)
	}
	if h.r.Stats.Drunk != 1 || h.r.Stats.ItemInvalid != 0 {
		t.Fatalf("drunk %d, invalid %d", h.r.Stats.Drunk, h.r.Stats.ItemInvalid)
	}
}

func TestTheBoostFollowsTheLevelAndCanPass100(t *testing.T) {
	c, _ := testData(t)
	pb := c.Items.Get("strength_tonic").Potion.Boosts[0]
	for _, level := range []int{1, 20, 55, 100} {
		h := newHarness(t)
		h.joinWithItems(1, "Grug", kit(t, c, "strength_tonic"))
		e := h.entity(1)
		setLevel(t, c, e, "strength", level)
		h.drink(1, 0, "strength_tonic")
		want := level + pb.Levels + level*pb.Pct/100
		if got := h.r.effectiveLevel(e, skill(t, c, "strength")); got != want {
			t.Errorf("at Strength %d: boosted to %d, want %d", level, got, want)
		}
	}
	// The owner's examples: +2 at 1, +4 at 20, +12 at 100.
	for level, want := range map[int]int{1: 2, 20: 4, 100: 12} {
		if got := pb.Amount(level); got != want {
			t.Errorf("a Strength tonic at %d gives %d, want %d", level, got, want)
		}
	}
}

func TestDrinkingAgainStartsTheBoostAgainWithoutStacking(t *testing.T) {
	c, _ := testData(t)
	h := newHarness(t)
	grug, _ := h.joinWithItems(1, "Grug", kit(t, c, "strength_tonic", "strength_tonic"))
	e := h.entity(1)
	str := skill(t, c, "strength")
	h.drink(1, 0, "strength_tonic")
	amount := h.r.effectiveLevel(e, str) - 1
	h.steps(100)
	grug.take()
	h.drink(1, 1, "strength_tonic")
	ends := h.r.Tick() + msTicks(c.Items.Get("strength_tonic").Potion.DurationMs, h.hz)
	if b, ok := boostsOf(grug.take()); !ok || len(b) != 1 || int(b[0].Amount) != amount || b[0].EndsTick != ends {
		t.Fatalf("after drinking again: %+v, want +%d until %d", b, amount, ends)
	}
	if h.r.effectiveLevel(e, str) != 1+amount {
		t.Fatal("two doses stacked")
	}
}

func TestASmallerBoostIsRefusedAndTheDoseKept(t *testing.T) {
	c, _ := testData(t)
	h := newHarness(t)
	grug, _ := h.joinWithItems(1, "Grug", kit(t, c, "battle_tonic", "strength_tonic", "defence_tonic", "battle_tonic"))
	e := h.entity(1)
	str, def := skill(t, c, "strength"), skill(t, c, "defence")
	battle := c.Items.Get("battle_tonic").Potion.Boosts
	if battle[0].Amount(1) <= c.Items.Get("strength_tonic").Potion.Boosts[0].Amount(1) {
		t.Fatal("the test needs the battle tonic to be the bigger boost")
	}
	h.drink(1, 0, "battle_tonic")
	if b, _ := boostsOf(grug.take()); len(b) != 2 {
		t.Fatalf("the battle tonic gave %+v, want Strength and Defence", b)
	}
	high := h.r.effectiveLevel(e, str)
	h.steps(50)
	until := e.boosts[0].until
	for slot, id := range map[uint8]string{1: "strength_tonic", 2: "defence_tonic"} {
		h.drink(1, slot, id)
		msgs := grug.take()
		if m, ok := first[*proto.BoostMessage](msgs); !ok || m.Note != proto.BoostNoteAlreadyStronger || m.ItemID != id {
			t.Fatalf("%s: want already_stronger, got %+v", id, m)
		}
		if _, ok := first[*proto.Drank](msgs); ok {
			t.Fatalf("%s was drunk", id)
		}
		if e.items.Inventory(int(slot)).Empty() {
			t.Fatalf("%s was used up", id)
		}
	}
	if h.r.effectiveLevel(e, str) != high || e.boosts[0].until != until || h.r.Stats.DrinkRefused != 2 || h.r.Stats.ItemInvalid != 0 {
		t.Fatalf("refused drinks changed the boost: level %d, until %d, refused %d", h.r.effectiveLevel(e, str), e.boosts[0].until, h.r.Stats.DrinkRefused)
	}
	// The same size again is allowed, and starts it again.
	h.drink(1, 3, "battle_tonic")
	if _, ok := first[*proto.Drank](grug.take()); !ok || e.boosts[0].until <= until || h.r.effectiveLevel(e, def) != 1+battle[1].Amount(1) {
		t.Fatal("a second battle tonic didn't start the boosts again")
	}
}

func TestStrengthAndDefenceBoostsRunSideBySide(t *testing.T) {
	c, _ := testData(t)
	h := newHarness(t)
	grug, _ := h.joinWithItems(1, "Grug", kit(t, c, "strength_tonic", "defence_tonic"))
	e := h.entity(1)
	str, def := skill(t, c, "strength"), skill(t, c, "defence")
	h.drink(1, 0, "strength_tonic")
	h.steps(20)
	grug.take()
	h.drink(1, 1, "defence_tonic")
	b, ok := boostsOf(grug.take())
	if !ok || len(b) != 2 || int(b[0].Skill) != str || int(b[1].Skill) != def || b[0].EndsTick >= b[1].EndsTick {
		t.Fatalf("boosts %+v: want Strength then Defence, Strength ending first", b)
	}
	level, bonus := h.r.defenceOf(e, item.Melee)
	if level != h.r.effectiveLevel(e, def) || level <= 1 || bonus != 0 {
		t.Fatalf("defence roll uses level %d", level)
	}
	// Strength wears off first; Defence keeps going.
	for len(e.boosts) == 2 {
		h.r.Step()
	}
	if b, _ := boostsOf(grug.take()); len(b) != 1 || int(b[0].Skill) != def {
		t.Fatalf("after Strength wore off: %+v", b)
	}
}

func TestABoostDoesntChangeCombatLevelOrWieldRequirements(t *testing.T) {
	c, _ := testData(t)
	h := newHarness(t)
	h.joinWithItems(1, "Grug", kit(t, c, "battle_tonic"))
	e := h.entity(1)
	level := e.combatLevel
	h.drink(1, 0, "battle_tonic")
	h.r.updateCombatLevel(e)
	if e.combatLevel != level || h.r.cfg.Combat.PlayerLevel(&e.skills) != level {
		t.Fatalf("combat level %d after a boost, was %d", e.combatLevel, level)
	}
	if got := e.levels().Level("strength"); got != 1 {
		t.Fatalf("wield requirements see Strength %d", got)
	}
}

func TestDeathAndLeavingEndBoosts(t *testing.T) {
	c, _ := testData(t)
	h := newHarness(t)
	grug, _ := h.joinWithItems(1, "Grug", kit(t, c, "strength_tonic", "strength_tonic"))
	e := h.entity(1)
	h.drink(1, 0, "strength_tonic")
	grug.take()
	h.r.damage(e, nil, int(e.hp)) // dies
	h.r.Step()
	if b, ok := boostsOf(grug.take()); !ok || len(b) != 0 || len(e.boosts) != 0 {
		t.Fatalf("after dying: %+v", b)
	}
	// Back on their feet, drink again, then leave and come back: nothing carries over.
	h.stepUntil(10*h.hz, "respawn", func() bool { return !e.dead })
	h.drink(1, 1, "strength_tonic")
	if len(e.boosts) != 1 {
		t.Fatal("couldn't drink after respawning")
	}
	h.send(Input{Kind: InputLeave, Session: 1})
	h.r.Step()
	_, msgs := h.joinWithItems(2, "Grug", kit(t, c, "strength_tonic"))
	if _, ok := boostsOf(msgs); ok || len(h.entity(2).boosts) != 0 || h.r.effectiveLevel(h.entity(2), skill(t, c, "strength")) != 1 {
		t.Fatal("a boost carried over a logout")
	}
}

func TestDrinkingSomethingUndrinkableIsInvalid(t *testing.T) {
	c, _ := testData(t)
	h := newHarness(t)
	h.joinWithItems(1, "Grug", kit(t, c, "lungfish", "horsetail"))
	h.drink(1, 0, "lungfish")
	h.drink(1, 1, "horsetail")
	if h.r.Stats.ItemInvalid != 2 || h.r.Stats.Drunk != 0 || len(h.entity(1).boosts) != 0 {
		t.Fatalf("invalid %d, drunk %d", h.r.Stats.ItemInvalid, h.r.Stats.Drunk)
	}
}

package region

import (
	"bytes"
	"math"
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/content"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/navmesh"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/persist"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// Combat through Region.Step on the greybox's real raptors (docs/design/combat.md).

// joinFighter joins a saved character with the starting kit (the bone club in slot 3), already at
// Hitpoints 10, and steps once. Its join messages are left for take.
func (h *harness) joinFighter(s SessionID, c *content.Content, xp map[string]int64) *fakeClient {
	h.t.Helper()
	items := c.Items.Start()
	if xp == nil {
		xp = map[string]int64{}
	}
	if _, ok := xp["hitpoints"]; !ok {
		xp["hitpoints"] = 1805
	}
	cl := &fakeClient{t: h.t, r: h.r}
	h.clients[s] = cl
	h.send(Input{Kind: InputJoin, Session: s, Client: cl, Name: "Grug", Character: "char-1", Lease: "lease-1",
		HP: persist.HPFull, Items: &items, XP: xp, AutoRetaliate: true}) // the default, as the world loads it
	h.r.Step()
	w, ok := first[*proto.Welcome](cl.take())
	if !ok {
		h.t.Fatal("no welcome")
	}
	h.ids[s] = EntityID(w.Entity)
	return cl
}

// wieldClub equips the bone club from slot 3.
func (h *harness) wieldClub(s SessionID) {
	h.t.Helper()
	h.itemAction(s, proto.ItemContainerInventory, 3, "bone_club", proto.ItemOptionEquip)
	h.r.Step()
	if w := h.entity(s).items.Weapon(); w == nil || w.Style != item.Crush {
		h.t.Fatal("the bone club isn't wielded as a crush weapon")
	}
}

// creatures are the live creatures of one type, in slot order.
func (h *harness) creatures(typeID string) []*entity {
	var out []*entity
	for i := range h.r.ents {
		if e := &h.r.ents[i]; e.id != 0 && e.creature != nil && !e.dead && e.typeID == typeID {
			out = append(out, e)
		}
	}
	return out
}

// raptors are the live small raptors, in slot order.
func (h *harness) raptors() []*entity { return h.creatures("small_raptor") }

// besideRaptor puts player s 3 m from a raptor that's standing still, and returns the raptor's id.
func (h *harness) besideRaptor(s SessionID) EntityID { return h.beside(s, "small_raptor") }

// beside puts player s 3 m from a creature of this type that's standing still, and returns its id.
func (h *harness) beside(s SessionID, typeID string) EntityID {
	h.t.Helper()
	for range 40 * h.hz {
		for _, c := range h.creatures(typeID) {
			if !c.moving {
				h.place(s, h.ground(c.pos.X+3, c.pos.Z))
				return c.id
			}
		}
		h.r.Step()
	}
	h.t.Fatalf("no %s stood still", typeID)
	return 0
}

func (h *harness) attack(s SessionID, target EntityID) {
	h.send(Input{Kind: InputIntent, Session: s, Msg: &proto.Attack{Entity: uint32(target)}})
}

func (h *harness) home(e *entity) navmesh.Vec3 { return h.r.sites[e.creature.site].home }

func TestRaptorsSpawnAndWanderNearHome(t *testing.T) {
	h := newCreaturesHarness(t)
	raps := h.raptors()
	if len(raps) != 3 {
		t.Fatalf("%d raptors, want the greybox's 3", len(raps))
	}
	def := raps[0].creature.def
	if raps[0].typeID != "small_raptor" || raps[0].hp != def.MaxHP || raps[0].combatLevel != def.Level || def.Level != 6 {
		t.Fatalf("raptor %+v", raps[0])
	}
	ids := []EntityID{raps[0].id, raps[1].id, raps[2].id}
	walks := 0
	for range 120 * h.hz {
		h.r.Step()
		for _, id := range ids {
			e := h.r.get(id)
			if e.moving && e.path.StartTick == h.r.tick {
				walks++
				if e.path.Speed != def.WalkSpeed {
					t.Fatalf("wandering at %d cm/s, want the walk speed %d", e.path.Speed, def.WalkSpeed)
				}
			}
			if d := e.pos.Dist(h.home(e)); d > def.WanderRadius+0.05 {
				t.Fatalf("a raptor wandered %.2f m from home (radius %v)", d, def.WanderRadius)
			}
		}
	}
	// 2 minutes is 10 to 30 wanders each.
	if walks < 15 {
		t.Fatalf("only %d wanders in 2 minutes", walks)
	}
	// A player who comes into view sees each raptor with its level and full HP.
	cl := h.join(1, "Ugg")
	h.place(1, h.ground(raps[0].pos.X, raps[0].pos.Z))
	h.entity(1).cell = -1 // re-enter the grid so the place's enters aren't discarded
	h.r.grid.insert(h.r, h.entity(1))
	seen := 0
	for _, m := range all[*proto.EntityEnter](cl.take()) {
		if m.Kind == proto.EntityKindCreature && m.TypeID != "protoceratops" { // the herd may be in view too
			seen++
			if m.TypeID != "small_raptor" || m.Name != "Small raptor" || m.CombatLevel != 6 || m.HP != 255 || m.Dead {
				t.Fatalf("raptor entity_enter %+v", m)
			}
		}
	}
	if seen != 3 {
		t.Fatalf("saw %d raptors", seen)
	}
}

func TestKillARaptorWithTheBoneClub(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.r.cfg.IdleTicks = 0
	cl := h.joinFighter(1, c, nil)
	h.wieldClub(1)
	e := h.entity(1)
	rid := h.besideRaptor(1)
	home := h.home(h.r.get(rid))
	cl.take()
	startStrength, startHP := e.skills.XP(h.r.cfg.Combat.Strength), e.skills.XP(h.r.cfg.Combat.Hitpoints)

	h.attack(1, rid)
	var mine []uint32 // the ticks of the player's swings
	dealt, taken := 0, 0
	var died bool
	var bones *proto.GroundItem
	h.stepUntil(300*h.hz, "the raptor dying", func() bool {
		for _, m := range cl.take() {
			switch m := m.(type) {
			case *proto.Hit:
				if m.Source == uint32(e.id) && m.Target == uint32(rid) {
					mine = append(mine, h.r.tick)
					dealt += int(m.Amount)
				}
				if m.Source == uint32(rid) && m.Target == uint32(e.id) {
					taken += int(m.Amount)
				}
			case *proto.Died:
				died = died || m.Entity == uint32(rid)
			case *proto.GroundItem:
				if m.ItemID == "bones" {
					bones = m
				}
			}
		}
		return died
	})
	raptor := h.r.get(rid)
	def := raptor.creature.def
	if dealt != int(raptor.maxHP) || !raptor.dead || raptor.hp != 0 {
		t.Fatalf("dealt %d damage to a %d HP raptor (dead %v)", dealt, raptor.maxHP, raptor.dead)
	}
	if taken == 0 || int(e.hp) != int(e.maxHP)-taken {
		t.Fatalf("the raptor did %d damage; HP %d/%d", taken, e.hp, e.maxHP)
	}
	// The club attacks exactly every 2.4 s.
	club := uint32(2400 * h.hz / 1000)
	for i := 1; i < len(mine); i++ {
		if mine[i]-mine[i-1] != club {
			t.Fatalf("swings at ticks %v, want every %d", mine, club)
		}
	}
	// Attack stance: 4 Strength XP and a third of that in Hitpoints per damage.
	if got := e.skills.XP(h.r.cfg.Combat.Strength) - startStrength; got != int64(4*dealt) {
		t.Fatalf("%d Strength XP for %d damage", got, dealt)
	}
	if got := e.skills.XP(h.r.cfg.Combat.Hitpoints) - startHP; got != int64(4*dealt/3) {
		t.Fatalf("%d Hitpoints XP for %d damage, want %d", got, dealt, 4*dealt/3)
	}
	if e.skills.XP(h.r.cfg.Combat.Defence) != 0 {
		t.Fatal("Defence XP in the attack stance")
	}
	if e.target != 0 {
		t.Fatal("still attacking a dead raptor")
	}

	// Its drops land for the killer, in the same tick: bones always (the rest is drops_test.go).
	if bones == nil || bones.Qty != 1 {
		t.Fatalf("no bones dropped: %+v", bones)
	}
	// The body goes, and a new raptor comes back at its spawn after its respawn time.
	diedAt := h.r.tick
	h.stepUntil(int(h.r.cfg.Combat.CorpseTicks)+1, "the body going", func() bool { return h.r.get(rid) == nil })
	if h.r.tick-diedAt != h.r.cfg.Combat.CorpseTicks {
		t.Fatalf("the body lay for %d ticks, want %d", h.r.tick-diedAt, h.r.cfg.Combat.CorpseTicks)
	}
	h.stepUntil(int(def.RespawnTicks), "the raptor respawning", func() bool { return len(h.raptors()) == 3 })
	if h.r.tick-diedAt != def.RespawnTicks {
		t.Fatalf("respawned %d ticks after dying, want %d", h.r.tick-diedAt, def.RespawnTicks)
	}
	for _, rap := range h.raptors() {
		if rap.hp != rap.maxHP {
			t.Fatal("a respawned raptor isn't at full HP")
		}
		if rap.pos.Dist(home) > rap.creature.def.WanderRadius+0.05 {
			t.Fatalf("a raptor respawned %.1f m from home", rap.pos.Dist(home))
		}
	}
}

func TestTheDefendStanceTrainsDefence(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.r.cfg.IdleTicks = 0
	cl := h.joinFighter(1, c, nil)
	h.send(Input{Kind: InputIntent, Session: 1, Msg: &proto.SetStance{Stance: proto.StanceDefend}})
	h.r.Step()
	if st, ok := first[*proto.StanceChanged](cl.take()); !ok || st.Stance != proto.StanceDefend {
		t.Fatalf("no stance_changed(defend): %+v", st)
	}
	e := h.entity(1)
	rid := h.besideRaptor(1)
	h.attack(1, rid)
	h.stepUntil(300*h.hz, "the raptor dying", func() bool { return h.r.get(rid).dead })
	rules := h.r.cfg.Combat
	if e.skills.XP(rules.Strength) != 0 {
		t.Fatal("Strength XP in the defend stance")
	}
	if got := e.skills.XP(rules.Defence); got != 4*30 {
		t.Fatalf("%d Defence XP for a 30 HP raptor, want 120", got)
	}
	if got := e.skills.XP(rules.Hitpoints); got != 1805+40 {
		t.Fatalf("%d Hitpoints XP, want 1805 + 40", got)
	}
}

func TestARaptorFightsBackThenLeashesHomeAndHeals(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.r.cfg.IdleTicks = 0
	cl := h.joinFighter(1, c, nil)
	h.wieldClub(1)
	e := h.entity(1)
	rid := h.besideRaptor(1)
	rap := h.r.get(rid)
	def := rap.creature.def
	home := h.home(rap)

	// Hit it until it's hurt; it turns on the player at its run speed.
	h.attack(1, rid)
	h.stepUntil(60*h.hz, "a hit that hurt", func() bool { return rap.hp < rap.maxHP })
	if rap.target != e.id {
		t.Fatal("the raptor didn't fight back")
	}
	// Run away, well past its leash.
	h.moveTo(1, h.spawnPos())
	cl.take()
	maxFromHome := 0.0
	h.stepUntil(30*h.hz, "the raptor giving up", func() bool {
		maxFromHome = math.Max(maxFromHome, rap.pos.Dist(home))
		return rap.target == 0
	})
	if h.r.Stats.Leashed != 1 || !rap.creature.returning {
		t.Fatalf("leashed %d times, returning %v", h.r.Stats.Leashed, rap.creature.returning)
	}
	// It gives up within a tick's run of its leash.
	if step := float64(def.RunSpeed) / 100 / float64(h.hz); maxFromHome > def.Leash+step+0.01 {
		t.Fatalf("chased %.2f m from home, leash %v", maxFromHome, def.Leash)
	}
	gaveUp := false
	for _, m := range all[*proto.CombatTarget](cl.take()) {
		gaveUp = gaveUp || m.Entity == uint32(rid) && m.Target == 0
	}
	if !gaveUp {
		t.Fatal("no combat_target(0) for the raptor")
	}
	// It walks home and heals fully.
	h.stepUntil(30*h.hz, "the raptor healing", func() bool { return !rap.creature.returning })
	if rap.pos.Dist(home) > 0.05 || rap.hp != rap.maxHP || len(rap.creature.damage) != 0 {
		t.Fatalf("home %.2f m away with %d/%d HP", rap.pos.Dist(home), rap.hp, rap.maxHP)
	}
}

// spawnPos is the player spawn, on the mesh.
func (h *harness) spawnPos() navmesh.Vec3 { return h.r.spawns[0] }

func TestDeathIsSafeAndRespawnsAtTheNearestRespawnPoint(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.r.cfg.IdleTicks = 0
	f := &fakeSaver{}
	h.r.cfg.Saver = f
	cl := h.joinFighter(1, c, map[string]int64{"strength": 5000})
	h.wieldClub(1)
	e := h.entity(1)
	rid := h.besideRaptor(1)
	items, xp := e.items.Marshal(), e.skills.Saved()

	e.hp = 1
	h.attack(1, rid)
	h.stepUntil(120*h.hz, "the player dying", func() bool { return e.dead })
	msgs := cl.take()
	if d, ok := first[*proto.Died](msgs); !ok || d.Entity != uint32(e.id) {
		t.Fatalf("no died for the player: %v", msgs)
	}
	rap := h.r.get(rid)
	if rap.dead {
		t.Skip("the raptor died first with this seed") // the test needs the raptor to win
	}
	if e.target != 0 || rap.target != 0 || !rap.creature.returning {
		t.Fatal("the fight didn't end with the death")
	}
	diedAt := h.r.tick

	// The dead can't walk or attack, but nothing about that is invalid.
	h.moveTo(1, h.spawnPos())
	h.attack(1, rid)
	h.r.Step()
	if _, ok := first[*proto.PathStarted](cl.take()); ok || e.moving || e.target != 0 {
		t.Fatal("a dead player walked or attacked")
	}

	h.stepUntil(int(h.r.cfg.Combat.RespawnTicks), "the respawn", func() bool { return !e.dead })
	if h.r.tick-diedAt != h.r.cfg.Combat.RespawnTicks {
		t.Fatalf("respawned %d ticks after dying, want %d", h.r.tick-diedAt, h.r.cfg.Combat.RespawnTicks)
	}
	msgs = cl.take()
	r, ok := first[*proto.Respawned](msgs)
	want := quantise(h.r.respawns[0])
	if !ok || r.Entity != uint32(e.id) || r.Position != want || quantise(e.pos) != want {
		t.Fatalf("respawned %+v, want at %v", r, want)
	}
	if hp, ok := first[*proto.OwnHP](msgs); !ok || hp.HP != hp.MaxHP || e.hp != e.maxHP {
		t.Fatalf("respawned with %+v", hp)
	}
	// Nothing lost: the items are as they were, and XP only went up.
	if !bytes.Equal(e.items.Marshal(), items) {
		t.Fatalf("items changed: %s, were %s", e.items.Marshal(), items)
	}
	for id, before := range xp {
		if after := e.skills.Saved()[id]; after < before {
			t.Fatalf("%s XP fell from %d to %d", id, before, after)
		}
	}
	// And they can fight again.
	h.attack(1, rid)
	h.r.Step()
	if e.target != rid {
		t.Fatal("can't attack after respawning")
	}
}

func TestLeavingWhileDeadSavesAtTheRespawnPoint(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	f := &fakeSaver{}
	h.r.cfg.Saver = f
	h.joinFighter(1, c, nil)
	e := h.entity(1)
	h.r.damage(e, nil, int(e.hp))
	if !e.dead {
		t.Fatal("not dead")
	}
	respawn := quantise(h.r.nearestRespawn(e.pos))
	h.send(Input{Kind: InputLeave, Session: 1})
	h.r.Step()
	saves := f.take()
	if len(saves) == 0 {
		t.Fatal("no save")
	}
	s := saves[len(saves)-1]
	if !s.Release || s.Pos != respawn || s.HP != persist.HPFull {
		t.Fatalf("saved %+v, want released at the respawn point with full HP", s)
	}
}

func TestHeal(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	cl := h.joinFighter(1, c, nil)
	watcher := h.join(2, "Ugg")
	e := h.entity(1)
	cl.take()
	watcher.take()
	if got := h.r.heal(e, 10); got != 0 {
		t.Fatalf("healed %d at full HP", got)
	}
	e.hp = 95
	if got := h.r.heal(e, 10); got != 5 || e.hp != 100 {
		t.Fatalf("healed %d to %d, want 5 to 100", got, e.hp)
	}
	h.r.Step()
	if hp, ok := first[*proto.OwnHP](cl.take()); !ok || hp.HP != 100 {
		t.Fatalf("own_hp %+v", hp)
	}
	if hp, ok := first[*proto.HPChanged](watcher.take()); !ok || hp.Entity != uint32(e.id) || hp.HP != 255 {
		t.Fatalf("a watcher got %+v", hp)
	}
	if got := h.r.heal(e, -5); got != 0 {
		t.Fatal("a negative heal")
	}
	h.r.damage(e, nil, 1000)
	if got := h.r.heal(e, 10); got != 0 || e.hp != 0 {
		t.Fatal("healed the dead")
	}
}

func TestBadAttackIntentsAreInvalid(t *testing.T) {
	c, rf := testData(t)
	h := harnessFor(t, c, rf) // nodes and creatures
	h.join(1, "Ugg")
	h.join(2, "Grug")
	tree := h.node("fern_tree")
	far := h.r.get(h.raptors()[0].id)
	for name, target := range map[string]uint32{
		"nothing":   12345,
		"yourself":  uint32(h.ids[1]),
		"a player":  uint32(h.ids[2]),
		"a tree":    uint32(tree.id),
		"a raptor ": uint32(far.id), // out of click range once the player's far away
	} {
		if name == "a raptor " {
			h.place(1, h.ground(95, -95)) // over 150 m from the raptors
		}
		before := h.r.Stats.AttackInvalid
		h.attack(1, EntityID(target))
		h.r.Step()
		if h.r.Stats.AttackInvalid != before+1 || h.entity(1).target != 0 {
			t.Errorf("attacking %s wasn't invalid", name)
		}
	}
}

func TestAttackingABodyIsAlreadyDead(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	cl := h.joinFighter(1, c, nil)
	rid := h.besideRaptor(1)
	rap := h.r.get(rid)
	h.r.damage(rap, h.entity(1), int(rap.hp))
	cl.take()
	h.attack(1, rid)
	h.r.Step()
	if m, ok := first[*proto.CombatMessage](cl.take()); !ok || m.Note != proto.CombatNoteAlreadyDead {
		t.Fatalf("want already_dead, got %+v", m)
	}
	if h.r.Stats.AttackInvalid != 0 || h.entity(1).target != 0 {
		t.Fatal("attacking a body was invalid, or started a fight")
	}
}

func TestCombatLevel(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	tab := h.r.cfg.Skills.Table()
	// The best attack skill, plus Defence, plus Hitpoints, unscaled.
	h.joinFighter(1, c, map[string]int64{"strength": tab.XPForLevel(20), "voodoo": tab.XPForLevel(35),
		"defence": tab.XPForLevel(40), "hitpoints": tab.XPForLevel(50)})
	if got := h.entity(1).combatLevel; got != 35+40+50 {
		t.Fatalf("combat level %d, want 125", got)
	}
	// A new character: 1 + 1 + 10.
	cl := h.joinFighter(2, c, map[string]int64{"hitpoints": 0})
	e := h.entity(2)
	if e.combatLevel != 12 || e.maxHP != 100 || e.hp != 100 {
		t.Fatalf("a new character is level %d with %d/%d HP", e.combatLevel, e.hp, e.maxHP)
	}
	// A Strength level-up is a combat level-up, told to everyone who can see them.
	cl.take()
	h.r.grantXP(e, h.r.cfg.Combat.Strength, tab.XPForLevel(2))
	h.r.updateCombatLevel(e)
	h.r.Step()
	if m, ok := first[*proto.CombatLevel](cl.take()); !ok || m.Entity != uint32(e.id) || m.Level != 13 {
		t.Fatalf("combat_level %+v", m)
	}
	// The most there is: 100 + 100 + 100.
	max := h.joinFighter(3, c, map[string]int64{"strength": tab.MaxXP, "defence": tab.MaxXP, "hitpoints": tab.MaxXP})
	_ = max
	if got := h.entity(3).combatLevel; got != 300 {
		t.Fatalf("maxed combat level %d, want 300", got)
	}
}

func TestHitpointsIsRaisedOnceToLevel10(t *testing.T) {
	h, f := saverHarness(t)
	tab := h.r.cfg.Skills.Table()
	join := func(s SessionID, character string, xp map[string]int64) *entity {
		cl := &fakeClient{t: t, r: h.r}
		h.clients[s] = cl
		at := h.spawn()
		h.send(Input{Kind: InputJoin, Session: s, Client: cl, Name: "Grug", Character: character, Lease: "l-" + character,
			HP: persist.HPFull, XP: xp, Start: &at})
		h.r.Step()
		w, _ := first[*proto.Welcome](cl.take())
		h.ids[s] = EntityID(w.Entity)
		return h.entity(s)
	}
	old := join(1, "old", map[string]int64{"hitpoints": 300})
	if old.skills.XP(h.skill("hitpoints")) != tab.XPForLevel(10) || old.maxHP != 100 || old.hp != 100 {
		t.Fatalf("an old character has %d Hitpoints XP and %d/%d HP", old.skills.XP(h.skill("hitpoints")), old.hp, old.maxHP)
	}
	higher := join(2, "higher", map[string]int64{"hitpoints": tab.XPForLevel(20)})
	if higher.skills.XP(h.skill("hitpoints")) != tab.XPForLevel(20) || higher.maxHP != 200 {
		t.Fatal("a character over level 10 was changed")
	}
	// The raise is saved at the first check; the other character had nothing to save.
	h.steps(int(h.r.cfg.SaveEvery))
	saves := f.take()
	if len(saves) != 1 || saves[0].CharacterID != "old" || saves[0].XP["hitpoints"] != tab.XPForLevel(10) {
		t.Fatalf("saves %+v", saves)
	}
}

func TestTheStanceIsSavedAndLoaded(t *testing.T) {
	h, f := saverHarness(t)
	cl := &fakeClient{t: t, r: h.r}
	h.clients[1] = cl
	h.send(Input{Kind: InputJoin, Session: 1, Client: cl, Name: "Grug", Character: "c1", Lease: "l1", HP: persist.HPFull,
		XP: map[string]int64{"hitpoints": 1805}, Stance: proto.StanceDefend})
	h.r.Step()
	msgs := cl.take()
	if st, ok := first[*proto.StanceChanged](msgs); !ok || st.Stance != proto.StanceDefend {
		t.Fatalf("joined with %+v", st)
	}
	h.ids[1] = EntityID(msgs[0].(*proto.Welcome).Entity)
	h.send(Input{Kind: InputIntent, Session: 1, Msg: &proto.SetStance{Stance: proto.StanceAttack}})
	h.steps(int(h.r.cfg.SaveEvery))
	saves := f.take()
	if len(saves) != 1 || saves[0].Stance != "attack" {
		t.Fatalf("saves %+v, want one with the attack stance", saves)
	}
	if ParseStance("defend") != proto.StanceDefend || ParseStance("") != proto.StanceAttack {
		t.Fatal("ParseStance")
	}
}

// "::item" puts items in a dev player's inventory, through the ledger, as far as they fit.
func TestDevItemCommand(t *testing.T) {
	c, _ := testData(t)
	h := newHarness(t)
	h.r.cfg.DevCommands = true
	h.r.cfg.Items = c.Items
	h.r.cfg.ChatLimit = Limit{PerMinute: 1 << 20, Burst: 1 << 10}
	ledger := &itemLedger{}
	h.r.cfg.Ledger = ledger
	cl, _ := h.joinWithItems(1, "Ugg", item.Holder{})
	cl.take()
	for _, line := range []string{"::item flint_spear", "::item hide_cap 2", "::item shells 250", "::item nonsense 1", "::item shells -3"} {
		h.say(1, line)
	}
	h.r.Step()
	e := h.entity(1)
	for id, want := range map[string]int64{"flint_spear": 1, "hide_cap": 2, "shells": 250} {
		if got := e.items.Count(c.Items.Get(id)); got != want {
			t.Errorf("%d %s, want %d", got, id, want)
		}
	}
	if _, ok := first[*proto.InventoryChanged](cl.take()); !ok {
		t.Error("the inventory wasn't sent")
	}
	if ledger.byReason[item.ReasonDev] == 0 {
		t.Error("not through the ledger")
	}
	h.say(1, "::item bone_club 40")
	h.r.Step()
	if got := e.items.Count(c.Items.Get("bone_club")); got != item.InventorySize-4 {
		t.Errorf("%d bone clubs, want the %d spaces left", got, item.InventorySize-4)
	}
	// Not without dev commands.
	h.r.cfg.DevCommands = false
	h.say(1, "::item shells 5")
	h.r.Step()
	if got := e.items.Count(c.Items.Get("shells")); got != 250 {
		t.Errorf("%d shells without dev commands", got)
	}
}

func TestDevHPCommand(t *testing.T) {
	h := newHarness(t)
	h.r.cfg.DevCommands = true
	cl := h.join(1, "Ugg")
	cl.take()
	h.say(1, "::hp 7")
	h.r.Step()
	if hp, ok := first[*proto.OwnHP](cl.take()); !ok || hp.HP != 7 || h.entity(1).hp != 7 {
		t.Fatalf("::hp 7 gave %+v", hp)
	}
}

// XP from outside combat (here "::xp"; a quest reward goes the same way) raises maximum HP and the
// combat level as a hit would, not only at the next hit.
func TestLevelUpsOutsideCombatRaiseMaxHPAndCombatLevel(t *testing.T) {
	h := newHarness(t)
	h.r.cfg.DevCommands = true
	cl := h.join(1, "Ugg")
	cl.take()
	e := h.entity(1)
	rules := h.r.cfg.Combat
	hp0, level0 := e.hp, e.combatLevel
	h.say(1, "::xp hitpoints 2000000")
	h.r.Step()
	got := cl.take()
	want := rules.MaxHP(e.skills.Level(rules.Hitpoints))
	if want <= hp0 || e.maxHP != want || e.hp != want {
		t.Fatalf("after ::xp hitpoints: HP %d/%d, want %d/%d (was %d)", e.hp, e.maxHP, want, want, hp0)
	}
	if own, ok := first[*proto.OwnHP](got); !ok || int32(own.HP) != want || int32(own.MaxHP) != want {
		t.Fatalf("own_hp %+v, want %d/%d", own, want, want)
	}
	if e.combatLevel <= level0 {
		t.Fatalf("combat level %d, was %d", e.combatLevel, level0)
	}
	if lv, ok := first[*proto.CombatLevel](got); !ok || int(lv.Level) != e.combatLevel {
		t.Fatalf("combat_level %+v, want %d", lv, e.combatLevel)
	}
}

package region

import (
	"context"
	"fmt"
	"log/slog"
	"testing"
	"time"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/navmesh"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/platform"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/platform/platformtest"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/staff"
)

// staffWorld is a region whose staff desk decides at once (staff.Inline), against a stand-in
// platform and an in-memory store, so every test is tick-stepped: the decision is in the inbox for
// the next Step.
type staffWorld struct {
	*harness
	plat  *platformtest.Platform
	store *staff.MemStore
	desk  *staff.Desk
	now   time.Time
	next  int
}

func newStaffWorld(t *testing.T) *staffWorld {
	t.Helper()
	w := &staffWorld{harness: newHarness(t), plat: platformtest.New(), store: staff.NewMemStore(),
		now: time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)}
	w.desk = staff.NewDesk(staff.DeskConfig{Accounts: w.plat, Store: w.store, World: 1,
		Now: func() time.Time { return w.now }, Log: slog.New(slog.DiscardHandler)})
	w.r.cfg.Staff = staff.Inline{Desk: w.desk}
	return w
}

// player joins a saved player (an account, with this role on the platform and on their ticket) at
// the spawn, and discards their join frames.
func (w *staffWorld) player(s SessionID, name string, role platform.Role) *fakeClient {
	w.t.Helper()
	w.next++
	acc := fmt.Sprintf("00000000-0000-4000-8000-%012d", w.next)
	w.plat.Set(platform.Account{ID: acc, Username: name, Role: role})
	c := &fakeClient{t: w.t, r: w.r}
	w.clients[s] = c
	data, _ := testData(w.t)
	items := data.Items.Start()
	bank := data.Items.NewBank()
	if err := bank.Add(data.Items.Get("bones"), 7, item.ReasonDev, nil); err != nil {
		w.t.Fatal(err)
	}
	w.send(Input{Kind: InputJoin, Session: s, Client: c, Name: name, Role: proto.Role(role.Rank()), Account: acc,
		Items: &items, Bank: bank})
	w.r.Step()
	msgs := c.take()
	wel, ok := first[*proto.Welcome](msgs)
	if !ok {
		w.t.Fatalf("%s got no welcome", name)
	}
	if or, ok := first[*proto.OwnRole](msgs); !ok || or.Role != proto.Role(role.Rank()) {
		w.t.Fatalf("%s: own_role %+v, want %s", name, or, role)
	}
	w.ids[s] = EntityID(wel.Entity)
	return c
}

func (w *staffWorld) account(s SessionID) string { return w.entity(s).account }

// act sends a staff intent from s about t's entity and steps twice: once to hand it to the desk, once
// to act on the decision.
func (w *staffWorld) act(s SessionID, msg proto.Message) {
	w.send(Input{Kind: InputIntent, Session: s, Msg: msg})
	w.r.Step()
	w.r.Step()
}

func staffMsg(a staff.Action, target EntityID) proto.Message {
	e := uint32(target)
	switch a {
	case staff.Open:
		return &proto.StaffOpen{Entity: e}
	case staff.Mute:
		return &proto.StaffMute{Entity: e, Length: proto.MuteLengthDay}
	case staff.Unmute:
		return &proto.StaffMute{Entity: e, Length: proto.MuteLengthUnmute}
	case staff.Kick:
		return &proto.StaffKick{Entity: e}
	case staff.Teleport:
		return &proto.StaffTeleport{Entity: e}
	case staff.ViewItems:
		return &proto.StaffViewItems{Entity: e}
	}
	panic("unknown action")
}

var allActions = []staff.Action{staff.Open, staff.Mute, staff.Unmute, staff.Kick, staff.Teleport, staff.ViewItems}

// Rule 8 (CLAUDE.md): for every staff action, every rank below moderator is refused as not staff,
// and every actor is refused on a target of an equal or higher rank (themselves included); only a
// strictly higher staff rank goes through. Each refusal changes nothing, and every attempt, either
// way, is audited.
func TestEveryStaffActionRefusesLowerAndEqualRanks(t *testing.T) {
	for _, a := range allActions {
		t.Run(a.String(), func(t *testing.T) {
			w := newStaffWorld(t)
			s := SessionID(0)
			far := dequantise(quantise(w.ground(20, 30))) // somewhere else on the greybox, in view of the spawn
			for _, actorRole := range platform.Roles {
				for _, targetRole := range platform.Roles {
					s += 2
					actorC := w.player(s, "Actor", actorRole)
					targetC := w.player(s+1, "Target", targetRole)
					w.entity(s + 1).pos = far
					w.r.updateInterest()
					actorC.take()
					targetC.take()
					if a == staff.Unmute {
						w.r.setMute(w.entity(s+1), true, 0)
						w.store.SetMute(w.account(s+1), staff.MuteState{Permanent: true})
					}
					before := len(w.store.Entries())
					w.act(s, staffMsg(a, w.ids[s+1]))

					allowed := actorRole.IsStaff() && actorRole.Rank() > targetRole.Rank()
					want := proto.StaffOutcomeDone
					switch {
					case !actorRole.IsStaff():
						want = proto.StaffOutcomeNotStaff
					case !allowed:
						want = proto.StaffOutcomeRank
					}
					what := fmt.Sprintf("%s acting on %s", actorRole, targetRole)
					got := actorC.take()
					checkStaffAnswer(t, what, a, want, got)

					entries := w.store.Entries()
					if len(entries) != before+1 {
						t.Fatalf("%s: %d audit rows, want 1", what, len(entries)-before)
					}
					e := entries[len(entries)-1]
					if e.Action != a || e.ActorRole != actorRole || e.ActorAccount != w.account(s) || e.ActorName != "Actor" ||
						e.TargetName != "Target" || e.Result != outcomeWord(want) || e.World != 1 || !e.At.Equal(w.now) {
						t.Fatalf("%s: audit %+v", what, e)
					}

					target := w.entity(s + 1)
					checkStaffEffect(t, what, w, a, allowed, s, target, targetC, far)
					// Clear up: leave whoever is left.
					w.send(Input{Kind: InputLeave, Session: s})
					w.send(Input{Kind: InputLeave, Session: s + 1})
					w.r.Step()
				}
			}
		})
	}
}

func outcomeWord(o proto.StaffOutcome) string {
	return map[proto.StaffOutcome]string{proto.StaffOutcomeDone: "done", proto.StaffOutcomeNotStaff: "not_staff",
		proto.StaffOutcomeRank: "rank", proto.StaffOutcomeGone: "gone", proto.StaffOutcomeUnavailable: "unavailable",
		proto.StaffOutcomeDead: "dead"}[o]
}

// checkStaffAnswer: an allowed open is answered with staff_panel and an allowed view with
// staff_items; everything else with one staff_result.
func checkStaffAnswer(t *testing.T, what string, a staff.Action, want proto.StaffOutcome, got []proto.Message) {
	t.Helper()
	panels, items, results := all[*proto.StaffPanel](got), all[*proto.StaffItems](got), all[*proto.StaffResult](got)
	switch {
	case want == proto.StaffOutcomeDone && a == staff.Open:
		if len(panels) != 1 || len(results) != 0 || len(items) != 0 {
			t.Fatalf("%s: got %v, want staff_panel", what, got)
		}
	case want == proto.StaffOutcomeDone && a == staff.ViewItems:
		if len(items) != 1 || len(results) != 0 || len(panels) != 0 {
			t.Fatalf("%s: got %v, want staff_items", what, got)
		}
	default:
		if len(results) != 1 || len(panels) != 0 || len(items) != 0 {
			t.Fatalf("%s: got %v, want one staff_result", what, got)
		}
		if r := results[0]; r.Action != a.Proto() || r.Outcome != want || r.Name != "Target" {
			t.Fatalf("%s: staff_result %+v, want outcome %v", what, r, want)
		}
	}
}

// checkStaffEffect: the action happened if it was allowed, and nothing happened if not.
func checkStaffEffect(t *testing.T, what string, w *staffWorld, a staff.Action, allowed bool, s SessionID,
	target *entity, targetC *fakeClient, far navmesh.Vec3) {
	t.Helper()
	targetGot := targetC.take()
	switch a {
	case staff.Kick:
		if allowed != (targetC.gone == DisconnectKicked) || allowed != (target == nil) {
			t.Fatalf("%s: kicked %v, want %v", what, targetC.gone, allowed)
		}
	case staff.Mute:
		muted := w.r.muted(target)
		m, _ := w.store.Mute(context.Background(), w.account(s+1), w.now)
		if muted != allowed || m.Active(w.now) != allowed {
			t.Fatalf("%s: muted %v, saved %+v, want %v", what, muted, m, allowed)
		}
		if ms := all[*proto.MuteState](targetGot); allowed != (len(ms) == 1) ||
			allowed && *ms[0] != (proto.MuteState{Note: proto.MuteNoteMuted, Seconds: 24 * 3600}) {
			t.Fatalf("%s: the target got %v", what, targetGot)
		}
	case staff.Unmute:
		m, _ := w.store.Mute(context.Background(), w.account(s+1), w.now)
		if w.r.muted(target) == allowed || m.Active(w.now) == allowed {
			t.Fatalf("%s: still muted %v, saved %+v, want unmuted %v", what, w.r.muted(target), m, allowed)
		}
		if ms := all[*proto.MuteState](targetGot); allowed != (len(ms) == 1) || allowed && ms[0].Note != proto.MuteNoteUnmuted {
			t.Fatalf("%s: the target got %v", what, targetGot)
		}
	case staff.Teleport:
		if moved := w.entity(s).pos == far; moved != allowed {
			t.Fatalf("%s: the actor is at %v, want teleported %v", what, w.entity(s).pos, allowed)
		}
	}
	if a != staff.Kick && targetC.gone != 0 {
		t.Fatalf("%s: the target was disconnected", what)
	}
	if a != staff.Mute && a != staff.Unmute && len(targetGot) > 0 && a != staff.Teleport {
		t.Fatalf("%s: the target was told %v", what, targetGot)
	}
}

// The role that counts is the platform's now, not the join ticket's: a moderator demoted since they
// joined is refused, and a player promoted since can act. A banned staff account counts as normal.
func TestStaffActionsUseTheFreshRole(t *testing.T) {
	w := newStaffWorld(t)
	mod := w.player(1, "Mod", platform.RoleModerator)
	w.player(2, "Grok", platform.RoleNormal)
	w.plat.Set(platform.Account{ID: w.account(1), Role: platform.RoleNormal})
	w.act(1, &proto.StaffKick{Entity: uint32(w.ids[2])})
	checkStaffAnswer(t, "demoted", staff.Kick, proto.StaffOutcomeNotStaff, renamed(mod.take(), "Grok"))
	if w.entity(2) == nil {
		t.Fatal("a demoted moderator kicked someone")
	}

	w.plat.Set(platform.Account{ID: w.account(1), Role: platform.RoleAdmin, Banned: true})
	w.act(1, &proto.StaffKick{Entity: uint32(w.ids[2])})
	checkStaffAnswer(t, "banned", staff.Kick, proto.StaffOutcomeNotStaff, renamed(mod.take(), "Grok"))

	// Grok is promoted to admin on the platform after joining as normal: now he outranks Mod.
	w.plat.Set(platform.Account{ID: w.account(1), Role: platform.RoleModerator})
	w.plat.Set(platform.Account{ID: w.account(2), Role: platform.RoleAdmin})
	w.act(1, &proto.StaffKick{Entity: uint32(w.ids[2])})
	checkStaffAnswer(t, "outranked", staff.Kick, proto.StaffOutcomeRank, renamed(mod.take(), "Grok"))

	// With the platform down nothing goes ahead, and the attempt is still audited.
	w.plat.Set(platform.Account{ID: w.account(2), Role: platform.RoleNormal})
	w.plat.Down = true
	w.act(1, &proto.StaffKick{Entity: uint32(w.ids[2])})
	checkStaffAnswer(t, "platform down", staff.Kick, proto.StaffOutcomeUnavailable, renamed(mod.take(), "Grok"))
	if w.entity(2) == nil {
		t.Fatal("kicked without a role check")
	}
	if e := w.store.Entries(); len(e) != 4 || e[3].Result != "unavailable" || e[3].ActorRole != "" {
		t.Fatalf("audit %+v", e)
	}
	w.plat.Down = false
	w.act(1, &proto.StaffKick{Entity: uint32(w.ids[2])})
	if w.entity(2) != nil || w.clients[2].gone != DisconnectKicked {
		t.Fatal("not kicked once the platform was back")
	}
}

// renamed is the messages with every staff_result's name checked against name (it's "Target" in
// the table test).
func renamed(msgs []proto.Message, name string) []proto.Message {
	for _, m := range msgs {
		if r, ok := m.(*proto.StaffResult); ok && r.Name == name {
			r.Name = "Target"
		}
	}
	return msgs
}

// A target that isn't a player here (nothing, a creature, someone who left) is refused as gone, after
// the actor's role is checked (a normal player is told they aren't staff, never anything about the
// target), and audited.
func TestStaffActionsOnNoPlayerAreRefused(t *testing.T) {
	w := newStaffWorld(t)
	w.r.cfg.StaffLimit = Limit{PerMinute: 600, Burst: 100}
	mod := w.player(1, "Mod", platform.RoleModerator)
	normal := w.player(2, "Grok", platform.RoleNormal)
	for _, a := range allActions {
		w.act(1, staffMsg(a, 999999))
		got := mod.take()
		if r, ok := first[*proto.StaffResult](got); !ok || len(all[*proto.StaffResult](got)) != 1 || r.Outcome != proto.StaffOutcomeGone || r.Action != a.Proto() {
			t.Fatalf("%s on nobody: %+v", a, got)
		}
		w.act(2, staffMsg(a, 999999))
		if r, ok := first[*proto.StaffResult](normal.take()); !ok || r.Outcome != proto.StaffOutcomeNotStaff {
			t.Fatalf("%s by a normal player on nobody: %+v", a, r)
		}
	}
	if e := w.store.Entries(); len(e) != 2*len(allActions) || e[0].TargetName != "" || e[0].Result != "gone" {
		t.Fatalf("audit %+v", e)
	}
}

// The staff menu shows the target's mute, and a mute holds across leaving and joining again: it's
// on the account. Chat is refused with how long is left until it ends, and then works again.
func TestAMuteIsToldAndLastsUntilItEnds(t *testing.T) {
	w := newStaffWorld(t)
	mod := w.player(1, "Mod", platform.RoleAdmin)
	grok := w.player(2, "Grok", platform.RoleNormal)
	w.act(1, &proto.StaffMute{Entity: uint32(w.ids[2]), Length: proto.MuteLengthHour})
	if r, _ := first[*proto.StaffResult](mod.take()); r == nil || r.Outcome != proto.StaffOutcomeDone || r.Length != proto.MuteLengthHour {
		t.Fatalf("mute result %+v", r)
	}
	if m, _ := first[*proto.MuteState](grok.take()); m == nil || *m != (proto.MuteState{Note: proto.MuteNoteMuted, Seconds: 3600}) {
		t.Fatalf("Grok was told %+v", m)
	}
	w.act(1, &proto.StaffOpen{Entity: uint32(w.ids[2])})
	if p, _ := first[*proto.StaffPanel](mod.take()); p == nil || *p != (proto.StaffPanel{Entity: uint32(w.ids[2]), Name: "Grok",
		Muted: true, MuteSeconds: 3600}) {
		t.Fatalf("panel %+v", p)
	}
	w.say(2, "hello?")
	w.r.Step()
	if got := grok.take(); len(got) != 1 || *got[0].(*proto.MuteState) != (proto.MuteState{Note: proto.MuteNoteStillMuted, Seconds: 3600}) {
		t.Fatalf("muted chat got %v", got)
	}
	if got := chats(mod); len(got) != 0 {
		t.Fatalf("a muted line reached Mod: %v", got)
	}

	// A permanent mute replaces it.
	w.act(1, &proto.StaffMute{Entity: uint32(w.ids[2]), Length: proto.MuteLengthPermanent})
	if m, _ := first[*proto.MuteState](grok.take()); m == nil || !m.Permanent || m.Seconds != 0 {
		t.Fatalf("Grok was told %+v", m)
	}
	saved, _ := w.store.Mute(context.Background(), w.account(2), w.now.Add(365*24*time.Hour))
	if !saved.Permanent {
		t.Fatalf("saved %+v", saved)
	}

	// Unmuted: chat works at once.
	w.act(1, &proto.StaffMute{Entity: uint32(w.ids[2]), Length: proto.MuteLengthUnmute})
	grok.take()
	w.say(2, "free")
	w.r.Step()
	if got := w.heardOnce(mod, 2); got != "free" {
		t.Fatalf("heard %q", got)
	}

	// A mute of a minute, by ticks: still muted on the last tick, free on the next.
	w.r.setMute(w.entity(2), false, time.Minute)
	w.steps(60*w.hz - 1)
	if !w.r.muted(w.entity(2)) {
		t.Fatal("unmuted early")
	}
	w.r.Step()
	if w.r.muted(w.entity(2)) {
		t.Fatal("still muted after a minute")
	}
}

// A player muted before joining is told on joining, with what's left; the world passes the saved
// mute in (world.session loads it with the character).
func TestAMutedPlayerIsToldWhenTheyJoin(t *testing.T) {
	w := newStaffWorld(t)
	c := &fakeClient{t: t, r: w.r}
	w.clients[1] = c
	w.send(Input{Kind: InputJoin, Session: 1, Client: c, Name: "Grok", MuteFor: 90 * time.Minute})
	w.r.Step()
	if m, _ := first[*proto.MuteState](c.take()); m == nil || *m != (proto.MuteState{Note: proto.MuteNoteStillMuted, Seconds: 5400}) {
		t.Fatalf("told %+v", m)
	}
}

// Teleport puts the moderator where the target stands and stops what they were doing; a dead
// moderator can't. View items shows the target's inventory, equipment and bank.
func TestTeleportAndViewItems(t *testing.T) {
	w := newStaffWorld(t)
	mod := w.player(1, "Mod", platform.RoleOwner)
	grok := w.player(2, "Grok", platform.RoleNormal)
	far := dequantise(quantise(w.ground(-40, -30)))
	w.entity(2).pos = far
	w.r.updateInterest()
	mod.take()
	grok.take()
	w.moveTo(1, w.ground(10, 20))
	w.steps(3)
	if !w.entity(1).moving {
		t.Fatal("not walking")
	}
	mod.take()
	w.act(1, &proto.StaffTeleport{Entity: uint32(w.ids[2])})
	if e := w.entity(1); e.moving || e.pos != far {
		t.Fatalf("Mod at %v moving %v, want standing at %v", e.pos, e.moving, far)
	}
	got := mod.take()
	if st, ok := first[*proto.PathStopped](got); !ok || st.Entity != uint32(w.ids[1]) || st.Position != quantise(far) {
		t.Fatalf("Mod got %v, want path_stopped at Grok", got)
	}
	if w.r.Stats.Teleports != 1 {
		t.Fatalf("Teleports %d", w.r.Stats.Teleports)
	}

	w.entity(1).dead = true
	w.act(1, &proto.StaffTeleport{Entity: uint32(w.ids[2])})
	if r, _ := first[*proto.StaffResult](mod.take()); r == nil || r.Outcome != proto.StaffOutcomeDead {
		t.Fatalf("a dead teleport: %+v", r)
	}
	w.entity(1).dead = false

	w.act(1, &proto.StaffViewItems{Entity: uint32(w.ids[2])})
	items, _ := first[*proto.StaffItems](mod.take())
	if items == nil || items.Name != "Grok" || items.Entity != uint32(w.ids[2]) {
		t.Fatalf("items %+v", items)
	}
	// Exactly what Grok has: the starting kit (inventory and equipment) and 7 bones in the bank.
	g := w.entity(2)
	var inv, worn int
	for i := range item.InventorySize {
		if !g.items.Inventory(i).Empty() {
			inv++
		}
	}
	for s := range item.Slot(item.NumSlots) {
		if !g.items.Equipped(s).Empty() {
			worn++
		}
	}
	if len(items.Inventory) != inv || inv == 0 || len(items.Equipment) != worn || worn == 0 {
		t.Fatalf("items %+v, want %d inventory and %d worn", items, inv, worn)
	}
	for _, sl := range items.Inventory {
		if st := g.items.Inventory(int(sl.Slot)); st.Def.ID != sl.ItemID || uint32(st.Qty) != sl.Qty {
			t.Fatalf("slot %d: %+v, Grok has %v", sl.Slot, sl, st)
		}
	}
	if len(items.Bank) != 1 || items.Bank[0] != (proto.BankSlot{Slot: 0, ItemID: "bones", Qty: 7}) {
		t.Fatalf("bank %+v", items.Bank)
	}
	// Read-only: nothing of Grok's changed, and he wasn't told.
	if got := grok.take(); len(all[*proto.InventoryChanged](got))+len(all[*proto.BankChanged](got)) != 0 {
		t.Fatalf("Grok got %v", got)
	}
}

// Staff intents are rate limited (one every 2 s, burst 5): over it they're invalid and never reach
// the desk, so a flood can't reach the platform or the database.
func TestStaffIntentsAreRateLimited(t *testing.T) {
	w := newStaffWorld(t)
	w.player(1, "Grok", platform.RoleNormal)
	for range 8 {
		w.send(Input{Kind: InputIntent, Session: 1, Msg: &proto.StaffOpen{Entity: 1}})
	}
	w.r.Step()
	if w.r.Stats.StaffAsked != 5 || w.r.Stats.StaffRateLimited != 3 {
		t.Fatalf("asked %d, limited %d", w.r.Stats.StaffAsked, w.r.Stats.StaffRateLimited)
	}
	if n := len(w.store.Entries()); n != 5 {
		t.Fatalf("%d audit rows, want 5", n)
	}
}

// With no desk (a region without staff configured), every staff action is refused as unavailable.
func TestNoDeskRefusesStaffActions(t *testing.T) {
	h := newHarness(t)
	cs := h.joinAll("Mod", "Grok")
	h.send(Input{Kind: InputIntent, Session: 1, Msg: &proto.StaffKick{Entity: uint32(h.ids[2])}})
	h.r.Step()
	if r, _ := first[*proto.StaffResult](cs[0].take()); r == nil || r.Outcome != proto.StaffOutcomeUnavailable {
		t.Fatalf("got %+v", r)
	}
	if h.entity(2) == nil {
		t.Fatal("kicked")
	}
}

package world

import (
	"context"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/platform/platformtest"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/staff"
)

// staffDesk is a running desk on an in-memory store and a stand-in platform, stopped when the test
// ends.
func staffDesk(t *testing.T, devRoles bool, store *staff.MemStore) *staff.Desk {
	desk := staff.NewDesk(staff.DeskConfig{Accounts: platformtest.New(), Store: store, DevRoles: devRoles,
		Now: func() time.Time { return ticketNow }})
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { desk.Run(ctx); close(done) }()
	t.Cleanup(func() { stop(); <-done })
	return desk
}

// joinDev joins a dev player and returns their connection and entity id.
func joinDev(t *testing.T, ctx context.Context, w *testWorld, ticket string) (*websocket.Conn, uint32, proto.Role) {
	t.Helper()
	c := w.dial(ctx, "/w/dev")
	send(t, ctx, c, w.hello(ticket))
	id := readUntil[*proto.Welcome](t, ctx, c).Entity
	return c, id, readUntil[*proto.OwnRole](t, ctx, c).Role
}

// On a dev world with dev roles (cmd/world: -dev-commands and no join tickets), "dev:Mod#moderator"
// is a moderator: over the wire, a normal player's kick is refused and audited, and the moderator's
// disconnects the player with kick(kicked).
func TestADevModeratorCanKickOverTheWire(t *testing.T) {
	store := staff.NewMemStore()
	desk := staffDesk(t, true, store)
	w := startWorld(t, func(c *Config) { c.DevRoles, c.Staff = true, desk })
	ctx := testCtx(t)
	mod, _, role := joinDev(t, ctx, w, "dev:Mod#moderator")
	if role != proto.RoleModerator {
		t.Fatalf("own_role %v", role)
	}
	ugg, uggID, _ := joinDev(t, ctx, w, "dev:Ugg")
	grok, grokID, role := joinDev(t, ctx, w, "dev:Grok")
	if role != proto.RoleNormal {
		t.Fatalf("own_role %v", role)
	}

	// A normal player sends the message anyway: refused, and Grok stays.
	send(t, ctx, ugg, &proto.StaffKick{Entity: grokID})
	if r := readUntil[*proto.StaffResult](t, ctx, ugg); r.Outcome != proto.StaffOutcomeNotStaff || r.Action != proto.StaffActionKick {
		t.Fatalf("Ugg's kick: %+v", r)
	}
	send(t, ctx, mod, &proto.StaffKick{Entity: grokID})
	expectKick(t, ctx, grok, proto.KickReasonKicked)
	if r := readUntil[*proto.StaffResult](t, ctx, mod); r.Outcome != proto.StaffOutcomeDone || r.Name != "Grok" {
		t.Fatalf("Mod's kick: %+v", r)
	}
	e := store.Entries()
	if len(e) != 2 || e[0].Result != "not_staff" || e[0].ActorName != "Ugg" || e[1].Result != "done" || e[1].ActorRole != "moderator" {
		t.Fatalf("audit %+v", e)
	}
	_ = uggID
}

// Without dev roles, a dev ticket's role is ignored: the player joins as normal.
func TestDevRolesOffIgnoreTheTicketsRole(t *testing.T) {
	w := startWorld(t, func(c *Config) { c.Staff = staffDesk(t, false, staff.NewMemStore()) })
	ctx := testCtx(t)
	if _, _, role := joinDev(t, ctx, w, "dev:Mod#owner"); role != proto.RoleNormal {
		t.Fatalf("own_role %v, want normal", role)
	}
	c := w.dial(ctx, "/w/dev")
	send(t, ctx, c, w.hello("dev:Mod#emperor"))
	expectKick(t, ctx, c, proto.KickReasonBadTicket)
}

// A dev ticket can carry a look (to try the caveman's looks locally), which everyone sees; a
// malformed one is refused like any bad ticket.
func TestADevTicketsLookIsShownToOthers(t *testing.T) {
	w := startWorld(t, nil)
	ctx := testCtx(t)
	joinDev(t, ctx, w, "dev:Krog/broad,tone_5,topknot,black,long")
	ugg, _, _ := joinDev(t, ctx, w, "dev:Ugg")
	for {
		e := readUntil[*proto.EntityEnter](t, ctx, ugg)
		if e.Name != "Krog" {
			continue
		}
		want := proto.Look{BodyType: "broad", SkinTone: "tone_5", HairStyle: "topknot", HairColour: "black", Beard: "long"}
		if e.Look == nil || *e.Look != want {
			t.Fatalf("Krog's look %+v", e.Look)
		}
		break
	}
	for _, bad := range []string{"dev:Bad/broad,tone_5", "dev:Bad/broad,tone 5,topknot,black,long", "dev:Bad/"} {
		c := w.dial(ctx, "/w/dev")
		send(t, ctx, c, w.hello(bad))
		expectKick(t, ctx, c, proto.KickReasonBadTicket)
	}
}

// A ticket player's saved mute is loaded with their character: they're told on joining, with what's
// left, and their chat is refused.
func TestASavedMuteHoldsOnJoining(t *testing.T) {
	store := staff.NewMemStore()
	store.SetMute(ticketAccount, staff.MuteState{Ends: ticketNow.Add(2 * time.Hour)})
	desk := staffDesk(t, false, store)
	w := ticketWorld(t, func(c *Config) { c.Staff = desk })
	ctx := testCtx(t)
	c := w.dial(ctx, "/w/1")
	send(t, ctx, c, w.hello(joinTicket(t, ticketKey, nil)))
	if m := readUntil[*proto.MuteState](t, ctx, c); *m != (proto.MuteState{Note: proto.MuteNoteStillMuted, Seconds: 7200}) {
		t.Fatalf("told %+v", m)
	}
	send(t, ctx, c, &proto.ChatSay{Text: "hello"})
	if m := readUntil[*proto.MuteState](t, ctx, c); m.Note != proto.MuteNoteStillMuted {
		t.Fatalf("chat answered with %+v", m)
	}
}

// If the mute can't be read, the join is refused (never let a muted player in unmuted), and the
// lease is given back.
func TestAnUnreadableMuteRefusesTheJoin(t *testing.T) {
	store := staff.NewMemStore()
	store.SetFail(true)
	w := ticketWorld(t, func(c *Config) { c.Staff = staffDesk(t, false, store) })
	ctx := testCtx(t)
	c := w.dial(ctx, "/w/1")
	send(t, ctx, c, w.hello(joinTicket(t, ticketKey, nil)))
	expectKick(t, ctx, c, proto.KickReasonUnavailable)
	store.SetFail(false)
	c = w.dial(ctx, "/w/1")
	send(t, ctx, c, w.hello(joinTicket(t, ticketKey, nil)))
	readUntil[*proto.Welcome](t, ctx, c)
}

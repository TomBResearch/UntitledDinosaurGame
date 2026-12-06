package staff_test

import (
	"context"
	"testing"
	"time"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/platform"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/platform/platformtest"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/staff"
)

const (
	modAcc  = "00000000-0000-4000-8000-000000000001"
	userAcc = "00000000-0000-4000-8000-000000000002"
)

var t0 = time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)

func setup(devRoles bool) (*staff.Desk, *platformtest.Platform, *staff.MemStore) {
	plat := platformtest.New()
	plat.Set(platform.Account{ID: modAcc, Role: platform.RoleModerator})
	plat.Set(platform.Account{ID: userAcc, Role: platform.RoleNormal})
	store := staff.NewMemStore()
	return staff.NewDesk(staff.DeskConfig{Accounts: plat, Store: store, World: 1, DevRoles: devRoles,
		Now: func() time.Time { return t0 }}), plat, store
}

func mute(length proto.MuteLength) staff.Request {
	return staff.Request{Action: staff.Mute, Length: length, Found: true,
		Actor:  staff.Person{Session: 1, Name: "Mod", Account: modAcc},
		Target: staff.Person{Session: 2, Name: "Grok", Account: userAcc}}
}

// Each mute length is saved on the account and ends when it should; unmute lifts it.
func TestMutesAreSavedOnTheAccount(t *testing.T) {
	desk, _, store := setup(false)
	ctx := context.Background()
	for _, c := range []struct {
		l    proto.MuteLength
		d    time.Duration
		name string
	}{{proto.MuteLengthHour, time.Hour, "1h"}, {proto.MuteLengthDay, 24 * time.Hour, "24h"}, {proto.MuteLengthWeek, 7 * 24 * time.Hour, "7d"}} {
		d := desk.Decide(ctx, mute(c.l))
		if !d.Done() || d.MuteFor != c.d || d.MutePermanent {
			t.Fatalf("%s: %+v", c.name, d)
		}
		m, err := desk.Mute(ctx, userAcc)
		if err != nil || m.Permanent || !m.Ends.Equal(t0.Add(c.d)) || m.Left(t0) != c.d {
			t.Fatalf("%s: saved %+v %v", c.name, m, err)
		}
		if m, _ := store.Mute(ctx, userAcc, t0.Add(c.d)); m.Active(t0.Add(c.d)) {
			t.Fatalf("%s: still muted when it should end", c.name)
		}
		if e := store.Entries(); e[len(e)-1].MuteLength != c.name {
			t.Fatalf("%s: audited %+v", c.name, e[len(e)-1])
		}
	}
	if d := desk.Decide(ctx, mute(proto.MuteLengthPermanent)); !d.Done() || !d.MutePermanent {
		t.Fatalf("permanent: %+v", d)
	}
	if m, _ := desk.Mute(ctx, userAcc); !m.Permanent || !m.Active(t0.Add(100*365*24*time.Hour)) {
		t.Fatalf("permanent saved %+v", m)
	}
	un := mute(0)
	un.Action = staff.Unmute
	if d := desk.Decide(ctx, un); !d.Done() {
		t.Fatalf("unmute: %+v", d)
	}
	if m, _ := desk.Mute(ctx, userAcc); m.Active(t0) {
		t.Fatalf("still muted after unmute: %+v", m)
	}
}

// If the audit can't be written, nothing happens: the action is refused, and the mute isn't saved.
func TestNothingHappensUnaudited(t *testing.T) {
	desk, _, store := setup(false)
	store.SetFail(true)
	if d := desk.Decide(context.Background(), mute(proto.MuteLengthHour)); d.Outcome != proto.StaffOutcomeUnavailable {
		t.Fatalf("got %+v", d)
	}
	store.SetFail(false)
	if m, _ := desk.Mute(context.Background(), userAcc); m.Active(t0) {
		t.Fatal("muted without an audit row")
	}
	if len(store.Entries()) != 0 {
		t.Fatalf("entries %+v", store.Entries())
	}
}

// Dev players (no account) are normal players unless the dev world turns dev roles on; then their
// ticket's role counts, and a mute of a dev player isn't saved (there's no account to keep it on).
func TestDevRolesCountOnlyWhenOn(t *testing.T) {
	devMod := staff.Person{Session: 1, Name: "Mod", Role: platform.RoleModerator}
	devUser := staff.Person{Session: 2, Name: "Grok", Role: platform.RoleNormal}
	req := staff.Request{Action: staff.Mute, Length: proto.MuteLengthHour, Found: true, Actor: devMod, Target: devUser}
	for _, on := range []bool{false, true} {
		desk, plat, store := setup(on)
		d := desk.Decide(context.Background(), req)
		want := proto.StaffOutcomeNotStaff
		if on {
			want = proto.StaffOutcomeDone
		}
		if d.Outcome != want {
			t.Fatalf("dev roles %v: %+v", on, d)
		}
		if plat.Lookups != 0 {
			t.Fatalf("dev roles %v: looked up a dev player on the platform", on)
		}
		if e := store.Entries(); len(e) != 1 || e[0].ActorAccount != "" || e[0].ActorName != "Mod" {
			t.Fatalf("audit %+v", e)
		}
	}
	// A dev moderator can never act on an account's player above them, and a dev player's claimed
	// role is ignored for accounts: an account is always looked up.
	desk, _, _ := setup(true)
	adminAcc := staff.Person{Session: 3, Name: "Boss", Account: modAcc, Role: platform.RoleNormal}
	if d := desk.Decide(context.Background(), staff.Request{Action: staff.Kick, Found: true, Actor: devMod, Target: adminAcc}); d.Outcome != proto.StaffOutcomeRank {
		t.Fatalf("dev mod on a real moderator: %+v", d)
	}
}

// Submit queues for Run; Run replies with each decision.
func TestRunRepliesToSubmittedRequests(t *testing.T) {
	desk, _, _ := setup(false)
	got := make(chan staff.Decision, 1)
	req := mute(proto.MuteLengthHour)
	req.Reply = func(d staff.Decision) { got <- d }
	if !desk.Submit(req) {
		t.Fatal("refused")
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { desk.Run(ctx); close(done) }()
	d := <-got
	cancel()
	<-done
	if !d.Done() || d.Actor.Name != "Mod" {
		t.Fatalf("got %+v", d)
	}
}

// A full queue refuses without blocking.
func TestAFullQueueRefuses(t *testing.T) {
	desk := staff.NewDesk(staff.DeskConfig{Store: staff.NewMemStore(), Queue: 1})
	if !desk.Submit(staff.Request{}) || desk.Submit(staff.Request{}) {
		t.Fatal("want the first queued and the second refused")
	}
}

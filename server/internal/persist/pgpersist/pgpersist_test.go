package pgpersist_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/api"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/api/pgstore"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/api/storetest"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/content"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/persist"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/persist/persisttest"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/persist/pgpersist"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/platform"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/staff"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/staff/pgstaff"
	"github.com/TomBResearch/UntitledDinosaurGame/server/migrations"
)

// These run only with UDG_TEST_DATABASE_URL set (the slow lane, tools/slow-tests.sh, starts a
// Postgres for them). Each run gets its own schema, dropped afterwards. The API's store (as the admin
// user) makes the characters, and the world's store logs in as udg_world, as in production.

const worldPassword = "test_world_password_0123456789"

type dbs struct {
	admin *pgxpool.Pool // the API's connection
	world *pgxpool.Pool // udg_world's connection
}

func testDBs(t *testing.T) dbs {
	raw := os.Getenv("UDG_TEST_DATABASE_URL")
	if raw == "" {
		t.Skip("UDG_TEST_DATABASE_URL not set (tools/slow-tests.sh runs these)")
	}
	ctx := context.Background()
	schema := fmt.Sprintf("test_%d", time.Now().UnixNano())
	root, err := pgxpool.New(ctx, raw)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := root.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	open := func(u string) *pgxpool.Pool {
		cfg, err := pgxpool.ParseConfig(u)
		if err != nil {
			t.Fatal(err)
		}
		cfg.ConnConfig.RuntimeParams["search_path"] = schema
		p, err := pgxpool.NewWithConfig(ctx, cfg)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	admin := open(raw)
	if _, err := migrations.Apply(ctx, admin); err != nil {
		t.Fatal(err)
	}
	if err := migrations.SetWorldPassword(ctx, admin, worldPassword); err != nil {
		t.Fatal(err)
	}
	u, err := url.Parse(raw)
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword(migrations.WorldRole, worldPassword)
	world := open(u.String())
	t.Cleanup(func() {
		world.Close()
		admin.Close()
		_, _ = root.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
		root.Close()
	})
	return dbs{admin: admin, world: world}
}

var look = api.Appearance{BodyType: "b", SkinTone: "s", HairStyle: "h", HairColour: "c", Beard: "none"}

func hooks(db dbs) persisttest.Hooks {
	apiStore := pgstore.New(db.admin)
	n := 0
	return persisttest.Hooks{
		NewAccount: func(*testing.T) string { return storetest.NewAccount() },
		AddCharacter: func(t *testing.T, acc string) string {
			chars, err := apiStore.Characters(context.Background(), acc)
			if err != nil {
				t.Fatal(err)
			}
			n++
			c, err := apiStore.CreateCharacter(context.Background(), acc, len(chars)+1,
				fmt.Sprintf("Pers%d", n), look, persisttest.T0)
			if err != nil {
				t.Fatal(err)
			}
			return c.ID
		},
		DeleteCharacter: func(t *testing.T, acc, id string) {
			if err := apiStore.DeleteCharacter(context.Background(), acc, id, persisttest.T0); err != nil {
				t.Fatal(err)
			}
		},
		// The API's own reading of the lease: what POST /api/join's already_online, rename and delete
		// go by.
		Online: func(t *testing.T, acc, id string, now time.Time) bool {
			c, err := apiStore.Character(context.Background(), acc, id)
			if err != nil {
				t.Fatal(err)
			}
			return c.Online(now)
		},
		DeleteAccount: func(t *testing.T, acc string, _ ...string) {
			if _, err := apiStore.DeleteAccount(context.Background(), acc, persisttest.T0); err != nil {
				t.Fatal(err)
			}
		},
		// Read as the API's user: the world can only add rows.
		RareDrops: func(t *testing.T) []persisttest.RareRow {
			rows, err := db.admin.Query(context.Background(), `SELECT character_id::text, item, qty, creature, region,
				dropped_at, world_id FROM rare_drops ORDER BY id`)
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			var out []persisttest.RareRow
			for rows.Next() {
				var r persisttest.RareRow
				if err := rows.Scan(&r.CharacterID, &r.Item, &r.Qty, &r.Creature, &r.Region, &r.At, &r.World); err != nil {
					t.Fatal(err)
				}
				r.At = r.At.UTC()
				out = append(out, r)
			}
			if err := rows.Err(); err != nil {
				t.Fatal(err)
			}
			return out
		},
		QuestCompleted: func(t *testing.T, id, quest string) time.Time {
			var at *time.Time
			err := db.admin.QueryRow(context.Background(), "SELECT completed_at FROM character_quests WHERE character_id = $1 AND quest_id = $2",
				id, quest).Scan(&at)
			if err != nil {
				t.Fatal(err)
			}
			if at == nil {
				return time.Time{}
			}
			return at.UTC()
		},
	}
}

func TestPostgresContract(t *testing.T) {
	db := testDBs(t)
	persisttest.Run(t, pgpersist.New(db.world), hooks(db))
}

// While the world holds the lease, the API refuses a second login (already_online), a rename and a
// delete. After the world releases it, the API sees where the character was saved.
func TestTheAPISeesTheWorldsLease(t *testing.T) {
	db := testDBs(t)
	ctx := context.Background()
	apiStore := pgstore.New(db.admin)
	world := pgpersist.New(db.world)
	h := hooks(db)
	acc := h.NewAccount(t)
	id := h.AddCharacter(t, acc)
	other := h.AddCharacter(t, acc)
	now := persisttest.T0.Add(time.Hour)
	lease := persist.NewLease()
	if _, err := world.Claim(ctx, persist.Claim{AccountID: acc, CharacterID: id, World: 1, Lease: lease, Now: now,
		Until: now.Add(persist.LeaseTTL)}); err != nil {
		t.Fatal(err)
	}
	chars, err := apiStore.Characters(ctx, acc)
	if err != nil {
		t.Fatal(err)
	}
	online := 0
	for _, c := range chars {
		if c.Online(now) {
			online++
		}
	}
	if online != 1 {
		t.Fatalf("%d characters online for the API, want 1 (so /api/join answers already_online)", online)
	}
	if _, err := apiStore.RenameCharacter(ctx, acc, id, "Renamed", now); !errors.Is(err, api.ErrOnline) {
		t.Fatalf("rename while online: %v", err)
	}
	if err := apiStore.DeleteCharacter(ctx, acc, id, now); !errors.Is(err, api.ErrOnline) {
		t.Fatalf("delete while online: %v", err)
	}
	if _, err := world.Claim(ctx, persist.Claim{AccountID: acc, CharacterID: other, World: 2, Lease: persist.NewLease(),
		Now: now, Until: now.Add(persist.LeaseTTL)}); !errors.Is(err, persist.ErrOnline) {
		t.Fatalf("a second character on another world: %v", err)
	}

	saved := now.Add(time.Minute)
	if lost, err := world.Write(ctx, 1, []persist.Save{{CharacterID: id, Lease: lease, Region: "test_greybox",
		HP: persist.HPFull, Release: true}}, saved, saved); err != nil || len(lost) > 0 {
		t.Fatalf("release: %v %v", lost, err)
	}
	c, err := apiStore.Character(ctx, acc, id)
	if err != nil {
		t.Fatal(err)
	}
	if c.Online(saved) || c.Region != "test_greybox" || c.LastPlayedAt == nil || !c.LastPlayedAt.Equal(saved) {
		t.Fatalf("after the release the API sees %+v", c)
	}
}

// The deletion hook removes an account while a world holds a lease on one of its characters (the
// player is online). The world's saves then change nothing and can't bring the row back (udg_world
// can only update), its renewal reports the lease lost, so it disconnects the player, and a ticket
// issued just before can't claim the character any more.
func TestDeletingAnOnlineAccount(t *testing.T) {
	db := testDBs(t)
	ctx := context.Background()
	apiStore := pgstore.New(db.admin)
	world := pgpersist.New(db.world)
	h := hooks(db)
	acc := h.NewAccount(t)
	id := h.AddCharacter(t, acc)
	other := h.AddCharacter(t, acc)
	now := persisttest.T0.Add(time.Hour)
	lease := persist.NewLease()
	if _, err := world.Claim(ctx, persist.Claim{AccountID: acc, CharacterID: id, World: 1, Lease: lease, Now: now,
		Until: now.Add(persist.LeaseTTL)}); err != nil {
		t.Fatal(err)
	}

	if n, err := apiStore.DeleteAccount(ctx, acc, now); err != nil || n != 2 {
		t.Fatalf("DeleteAccount: %d %v", n, err)
	}

	later := now.Add(persist.RenewEvery)
	lost, err := world.Write(ctx, 1, []persist.Save{{CharacterID: id, Lease: lease, Region: "test_greybox",
		HP: persist.HPFull}}, later, later.Add(persist.LeaseTTL))
	if err != nil || len(lost) != 1 || lost[0] != id {
		t.Fatalf("save after deletion: lost %v, err %v (want the character lost)", lost, err)
	}
	gone, err := world.Renew(ctx, 1, []string{lease}, later.Add(persist.LeaseTTL))
	if err != nil || len(gone) != 1 || gone[0] != lease {
		t.Fatalf("renew after deletion: lost %v, err %v (want the lease lost)", gone, err)
	}
	var rows int
	if err := db.admin.QueryRow(ctx, "SELECT count(*) FROM characters WHERE account_id = $1", acc).Scan(&rows); err != nil || rows != 0 {
		t.Fatalf("%d character rows after the world saved, err %v", rows, err)
	}
	if _, err := world.Claim(ctx, persist.Claim{AccountID: acc, CharacterID: other, World: 2, Lease: persist.NewLease(),
		Now: later, Until: later.Add(persist.LeaseTTL)}); !errors.Is(err, persist.ErrNotFound) {
		t.Fatalf("claim after deletion: %v, want ErrNotFound", err)
	}
}

// udg_world can do what a world needs and nothing else.
func TestTheWorldRoleIsRestricted(t *testing.T) {
	db := testDBs(t)
	ctx := context.Background()
	h := hooks(db)
	acc := h.NewAccount(t)
	id := h.AddCharacter(t, acc)
	refused := []string{
		"SELECT name FROM characters",
		"SELECT appearance FROM characters",
		"UPDATE characters SET name = 'Hacked' WHERE id = '" + id + "'",
		"UPDATE characters SET deleted_at = now() WHERE id = '" + id + "'",
		"UPDATE characters SET account_id = gen_random_uuid() WHERE id = '" + id + "'",
		"DELETE FROM characters",
		"INSERT INTO characters (account_id, slot, name, created_at) VALUES (gen_random_uuid(), 1, 'X', now())",
		"SELECT * FROM character_names",
		"DELETE FROM character_skills",
		"UPDATE character_skills SET skill = 'strength'",
		"UPDATE character_skills SET character_id = gen_random_uuid()",
		"SELECT * FROM deleted_accounts",
		"SELECT name FROM worlds",
		"SELECT * FROM schema_migrations",
		"CREATE TABLE sneaky (x int)",
		"SELECT * FROM rare_drops",
		"UPDATE rare_drops SET qty = 99",
		"DELETE FROM rare_drops",
		"INSERT INTO rare_drops (id, character_id, item, qty, creature, world_id, region, dropped_at) " +
			"OVERRIDING SYSTEM VALUE VALUES (1, '" + id + "', 'x', 1, 'y', 1, 'r', now())",
		"DELETE FROM character_quests",
		"UPDATE character_quests SET quest_id = 'other'",
		"UPDATE character_quests SET character_id = gen_random_uuid()",
		"SELECT * FROM staff_actions",
		"UPDATE staff_actions SET result = 'done'",
		"DELETE FROM staff_actions",
		"INSERT INTO staff_actions (id, at, world_id, actor_name, action, result) OVERRIDING SYSTEM VALUE " +
			"VALUES (1, now(), 1, 'X', 'kick', 'done')",
	}
	for _, q := range refused {
		_, err := db.world.Exec(ctx, q)
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "42501" {
			t.Errorf("%s: %v, want permission denied", q, err)
		}
	}
	// What it may do.
	if ok, err := pgpersist.New(db.world).WorldExists(ctx, 1); err != nil || !ok {
		t.Fatalf("world 1: %v %v", ok, err)
	}
	if ok, err := pgpersist.New(db.world).WorldExists(ctx, 99); err != nil || ok {
		t.Fatalf("world 99: %v %v", ok, err)
	}
}

func TestSetWorldPasswordRefusesUnsafePasswords(t *testing.T) {
	db := testDBs(t)
	for _, pw := range []string{"short", "has a space in it 0123456789", "quote'0123456789012345678901", ""} {
		if err := migrations.SetWorldPassword(context.Background(), db.admin, pw); err == nil {
			t.Errorf("%q was accepted", pw)
		}
	}
}

// Items saved before the starters were renamed (ADR 0021) come back from Postgres's jsonb (which
// reorders keys and drops spacing) and load under their new ids; saved again they carry the rename
// version, and load unchanged after a second round trip. The bank is renamed the same way.
func TestSavedStartersAreRenamedThroughPostgres(t *testing.T) {
	db := testDBs(t)
	ctx := context.Background()
	c, err := content.Load("../../../../data")
	if err != nil {
		t.Fatal(err)
	}
	world := pgpersist.New(db.world)
	h := hooks(db)
	acc := h.NewAccount(t)
	id := h.AddCharacter(t, acc)
	now := persisttest.T0.Add(time.Hour)
	claim := func() (persist.Character, string) {
		t.Helper()
		lease := persist.NewLease()
		ch, err := world.Claim(ctx, persist.Claim{AccountID: acc, CharacterID: id, World: 1, Lease: lease, Now: now, Until: now.Add(persist.LeaseTTL)})
		if err != nil {
			t.Fatal(err)
		}
		return ch, lease
	}
	write := func(lease string, items, bank []byte) {
		t.Helper()
		if lost, err := world.Write(ctx, 1, []persist.Save{{CharacterID: id, Lease: lease, Region: "test_greybox", HP: persist.HPFull,
			Items: items, Bank: bank, Release: true}}, now, now); err != nil || len(lost) > 0 {
			t.Fatalf("write: %v %v", lost, err)
		}
	}
	_, lease := claim()
	write(lease, []byte(`{"inventory": [{"slot": 0, "item": "antler_pick", "qty": 1}, {"slot": 1, "item": "bone_fishing_spear", "qty": 1}],
		"equipment": [{"slot": "main_hand", "item": "flint_axe", "qty": 1}], "kit": 2}`),
		[]byte(`{"slots": [{"item": "bone_shovel", "qty": 2}]}`))

	for round := 1; round <= 2; round++ {
		ch, lease := claim()
		hold, err := c.Items.Load(ch.Items)
		if err != nil {
			t.Fatalf("round %d: %v (saved %s)", round, err, ch.Items)
		}
		bank, err := c.Items.LoadBank(ch.Bank)
		if err != nil {
			t.Fatalf("round %d: %v (saved %s)", round, err, ch.Bank)
		}
		if hold.Inventory(0).Def.ID != "stone_pick" || hold.Inventory(1).Def.ID != "wooden_fishing_spear" ||
			hold.Equipped(item.MainHand).Def.ID != "stone_axe" || hold.Kit() != 2 {
			t.Fatalf("round %d: loaded %s from %s", round, hold.Marshal(), ch.Items)
		}
		if bank.Slot(0).Def.ID != "stone_shovel" || bank.Slot(0).Qty != 2 {
			t.Fatalf("round %d: bank %s from %s", round, bank.Marshal(), ch.Bank)
		}
		write(lease, hold.Marshal(), bank.Marshal())
	}
	ch, _ := claim()
	var saved struct {
		IDs int `json:"ids"`
	}
	for _, raw := range [][]byte{ch.Items, ch.Bank} {
		if err := json.Unmarshal(raw, &saved); err != nil || saved.IDs != c.Items.RenameVersion() {
			t.Fatalf("saved %s at rename version %d, want %d (%v)", raw, saved.IDs, c.Items.RenameVersion(), err)
		}
	}
}

// The staff store through Postgres as udg_world: mutes are set, replaced, read back with their end
// and lifted; every decision adds an audit row; a mute and its audit row go in together or not at
// all; and deleting the account deletes its mute but keeps the audit.
func TestStaffStoreThroughPostgres(t *testing.T) {
	db := testDBs(t)
	ctx := context.Background()
	h := hooks(db)
	mod, user := h.NewAccount(t), h.NewAccount(t)
	h.AddCharacter(t, user)
	st := pgstaff.New(db.world)
	now := persisttest.T0.Add(time.Hour)
	entry := func(a staff.Action, length, result string) staff.Entry {
		return staff.Entry{At: now, World: 1, ActorAccount: mod, ActorName: "Mod", ActorRole: platform.RoleModerator,
			Action: a, MuteLength: length, TargetAccount: user, TargetName: "Grok", TargetRole: platform.RoleNormal, Result: result}
	}
	if m, err := st.Mute(ctx, user, now); err != nil || m.Active(now) {
		t.Fatalf("a fresh account is muted: %+v %v", m, err)
	}
	ends := now.Add(24 * time.Hour)
	if err := st.Record(ctx, entry(staff.Mute, "24h", "done"), &staff.MuteChange{Account: user, Ends: &ends, By: mod, At: now}); err != nil {
		t.Fatal(err)
	}
	if m, err := st.Mute(ctx, user, now); err != nil || m.Permanent || !m.Ends.Equal(ends) {
		t.Fatalf("24h mute read back as %+v %v", m, err)
	}
	if m, _ := st.Mute(ctx, user, ends); m.Active(ends) {
		t.Fatal("still muted when it ended")
	}
	if err := st.Record(ctx, entry(staff.Mute, "permanent", "done"), &staff.MuteChange{Account: user, By: mod, At: now}); err != nil {
		t.Fatal(err)
	}
	if m, _ := st.Mute(ctx, user, now.Add(1000*time.Hour)); !m.Permanent {
		t.Fatalf("permanent mute read back as %+v", m)
	}
	if err := st.Record(ctx, entry(staff.Unmute, "", "done"), &staff.MuteChange{Account: user, Lift: true, By: mod, At: now}); err != nil {
		t.Fatal(err)
	}
	if m, _ := st.Mute(ctx, user, now); m.Active(now) {
		t.Fatalf("still muted after unmute: %+v", m)
	}
	// A refusal by a dev player (no account, no target found) is audited too.
	if err := st.Record(ctx, staff.Entry{At: now, World: 1, ActorName: "Dev", ActorRole: platform.RoleNormal, Action: staff.Kick,
		Result: "not_staff"}, nil); err != nil {
		t.Fatal(err)
	}
	// An audit row that can't be written (no world 99) takes the mute with it.
	bad := entry(staff.Mute, "1h", "done")
	bad.World = 99
	soon := now.Add(time.Hour)
	if err := st.Record(ctx, bad, &staff.MuteChange{Account: user, Ends: &soon, By: mod, At: now}); err == nil {
		t.Fatal("an audit row for world 99 was written")
	}
	if m, _ := st.Mute(ctx, user, now); m.Active(now) {
		t.Fatal("the mute was saved without its audit row")
	}

	var rows int
	var lastResult string
	var lastActor *string
	if err := db.admin.QueryRow(ctx, `SELECT count(*), (array_agg(result ORDER BY id DESC))[1],
		(array_agg(actor_account::text ORDER BY id DESC))[1] FROM staff_actions`).Scan(&rows, &lastResult, &lastActor); err != nil {
		t.Fatal(err)
	}
	if rows != 4 || lastResult != "not_staff" || lastActor != nil {
		t.Fatalf("%d audit rows, last %q by %v", rows, lastResult, lastActor)
	}

	// Deleting the account deletes its mute, and keeps the audit.
	if err := st.Record(ctx, entry(staff.Mute, "permanent", "done"), &staff.MuteChange{Account: user, By: mod, At: now}); err != nil {
		t.Fatal(err)
	}
	h.DeleteAccount(t, user)
	if m, _ := st.Mute(ctx, user, now); m.Active(now) {
		t.Fatal("a deleted account is still muted")
	}
	if err := db.admin.QueryRow(ctx, `SELECT count(*) FROM staff_actions WHERE target_account = $1`, user).Scan(&rows); err != nil || rows != 4 {
		t.Fatalf("%d audit rows about the deleted account, want 4: %v", rows, err)
	}
}

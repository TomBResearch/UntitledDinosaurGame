// Package persisttest is the contract every persist.Store must keep. The fast check runs it against
// persist.MemStore; the slow lane runs it against Postgres (pgpersist), so the two can't drift apart.
package persisttest

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/persist"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/quest"
)

// T0 is the contract's start time, whole seconds so Postgres (microseconds) keeps it exactly.
var T0 = time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)

// Hooks do what the world never does itself: the API makes and deletes characters, and reads the
// lease to answer already_online.
type Hooks struct {
	// NewAccount is a fresh account id.
	NewAccount func(t *testing.T) string
	// AddCharacter makes a new character on the account and returns its id.
	AddCharacter func(t *testing.T, accountID string) string
	// DeleteCharacter deletes a character, as a player can while it's offline.
	DeleteCharacter func(t *testing.T, accountID, id string)
	// Online is whether the API sees the character as online at now.
	Online func(t *testing.T, accountID, id string, now time.Time) bool
	// DeleteAccount deletes an account and its characters (ids), as the API's deletion hook does.
	DeleteAccount func(t *testing.T, accountID string, ids ...string)
	// RareDrops is every rare drop audit row, in the order added.
	RareDrops func(t *testing.T) []RareRow
	// QuestCompleted is when the character's quest was first saved complete (zero if it isn't).
	QuestCompleted func(t *testing.T, characterID, questID string) time.Time
}

// RareRow is a rare drop audit row and the world that added it.
type RareRow struct {
	persist.RareDrop
	World int
}

// Worlds 1 and 2 exist in every store (the first migration seeds them).
const world1, world2 = 1, 2

// Run checks a store.
func Run(t *testing.T, store persist.Store, h Hooks) {
	ctx := context.Background()
	claim := func(account, id string, world int, now time.Time) (persist.Character, string, error) {
		lease := persist.NewLease()
		c, err := store.Claim(ctx, persist.Claim{AccountID: account, CharacterID: id, World: world, Lease: lease,
			Now: now, Until: now.Add(persist.LeaseTTL)})
		return c, lease, err
	}
	mustClaim := func(t *testing.T, account, id string, world int, now time.Time) (persist.Character, string) {
		t.Helper()
		c, lease, err := claim(account, id, world, now)
		if err != nil {
			t.Fatalf("claim: %v", err)
		}
		return c, lease
	}
	write := func(t *testing.T, world int, now time.Time, saves ...persist.Save) []string {
		t.Helper()
		lost, err := store.Write(ctx, world, saves, now, now.Add(persist.LeaseTTL))
		if err != nil {
			t.Fatal(err)
		}
		return lost
	}

	t.Run("a new character loads with nothing saved", func(t *testing.T) {
		acc := h.NewAccount(t)
		id := h.AddCharacter(t, acc)
		c, _ := mustClaim(t, acc, id, world1, T0)
		if c.ID != id || c.AccountID != acc || c.Region != "" || c.Pos != nil || c.HP != persist.HPFull || c.Items != nil {
			t.Fatalf("new character loaded as %+v", c)
		}
		if !h.Online(t, acc, id, T0) {
			t.Fatal("the API doesn't see the claimed character as online")
		}
	})

	t.Run("only the account's live characters can be claimed", func(t *testing.T) {
		acc, other := h.NewAccount(t), h.NewAccount(t)
		id := h.AddCharacter(t, acc)
		if _, _, err := claim(other, id, world1, T0); !errors.Is(err, persist.ErrNotFound) {
			t.Fatalf("another account's character: %v", err)
		}
		gone := h.AddCharacter(t, acc)
		h.DeleteCharacter(t, acc, gone)
		if _, _, err := claim(acc, gone, world1, T0); !errors.Is(err, persist.ErrNotFound) {
			t.Fatalf("a deleted character: %v", err)
		}
		if _, _, err := claim(acc, "0b7c1e2a-9999-4000-8000-000000000000", world1, T0); !errors.Is(err, persist.ErrNotFound) {
			t.Fatalf("an unknown character: %v", err)
		}
	})

	t.Run("one character per account online, on any world", func(t *testing.T) {
		acc := h.NewAccount(t)
		a, b := h.AddCharacter(t, acc), h.AddCharacter(t, acc)
		mustClaim(t, acc, a, world1, T0)
		for _, tc := range []struct {
			what  string
			id    string
			world int
		}{{"the same character, same world", a, world1}, {"the same character, other world", a, world2},
			{"another character, same world", b, world1}, {"another character, other world", b, world2}} {
			if _, _, err := claim(acc, tc.id, tc.world, T0.Add(time.Second)); !errors.Is(err, persist.ErrOnline) {
				t.Errorf("%s: %v, want ErrOnline", tc.what, err)
			}
		}
		// A different account is unaffected.
		acc2 := h.NewAccount(t)
		mustClaim(t, acc2, h.AddCharacter(t, acc2), world1, T0)
	})

	t.Run("saves are loaded next time, and a release lets the character log in again", func(t *testing.T) {
		acc := h.NewAccount(t)
		id := h.AddCharacter(t, acc)
		_, lease := mustClaim(t, acc, id, world1, T0)
		pos := proto.Pos{X: -600, Y: 125, Z: 1400}
		if lost := write(t, world1, T0.Add(10*time.Second), persist.Save{CharacterID: id, Lease: lease,
			Region: "test_greybox", Pos: proto.Pos{X: 1, Y: 2, Z: 3}, HP: persist.HPFull}); len(lost) > 0 {
			t.Fatalf("lost %v", lost)
		}
		if !h.Online(t, acc, id, T0.Add(10*time.Second)) {
			t.Fatal("a save without release should keep the character online")
		}
		write(t, world1, T0.Add(20*time.Second), persist.Save{CharacterID: id, Lease: lease,
			Region: "test_greybox", Pos: pos, HP: 7, Release: true})
		if h.Online(t, acc, id, T0.Add(20*time.Second)) {
			t.Fatal("still online after the release")
		}
		c, _ := mustClaim(t, acc, id, world2, T0.Add(21*time.Second))
		if c.Region != "test_greybox" || c.Pos == nil || *c.Pos != pos || c.HP != 7 {
			t.Fatalf("loaded %+v, want what was saved", c)
		}
	})

	t.Run("the stance and auto-retaliate are saved and loaded next time", func(t *testing.T) {
		acc := h.NewAccount(t)
		id := h.AddCharacter(t, acc)
		c, lease := mustClaim(t, acc, id, world1, T0)
		if c.Stance != "" || c.AutoRetaliate != nil {
			t.Fatalf("a new character has stance %q and auto-retaliate %v", c.Stance, c.AutoRetaliate)
		}
		write(t, world1, T0, persist.Save{CharacterID: id, Lease: lease, Region: "r", HP: persist.HPFull, Stance: "defend"})
		write(t, world1, T0.Add(time.Second), persist.Save{CharacterID: id, Lease: lease, Region: "r", HP: persist.HPFull, Release: true})
		if c, _ = mustClaim(t, acc, id, world1, T0.Add(2*time.Second)); c.Stance != "defend" ||
			c.AutoRetaliate == nil || *c.AutoRetaliate {
			t.Fatalf("loaded stance %q and auto-retaliate %v, want defend and off", c.Stance, c.AutoRetaliate)
		}
	})

	t.Run("the Hunting task, points and streak are saved, kept by saves without them, and loaded", func(t *testing.T) {
		acc := h.NewAccount(t)
		id := h.AddCharacter(t, acc)
		c, lease := mustClaim(t, acc, id, world1, T0)
		if c.Hunting != nil {
			t.Fatalf("a new character has Hunting state %+v", *c.Hunting)
		}
		task := persist.Hunting{Creature: "small_raptor", KillsLeft: 17, Points: 40, Streak: 9}
		write(t, world1, T0, persist.Save{CharacterID: id, Lease: lease, Region: "r", HP: persist.HPFull, Hunting: &task})
		// A save without Hunting leaves it as it is.
		write(t, world1, T0.Add(time.Second), persist.Save{CharacterID: id, Lease: lease, Region: "r", HP: persist.HPFull, Release: true})
		c, lease = mustClaim(t, acc, id, world1, T0.Add(2*time.Second))
		if c.Hunting == nil || *c.Hunting != task {
			t.Fatalf("loaded Hunting %+v, want %+v", c.Hunting, task)
		}
		// Finishing the task: no task, with the points and streak kept.
		done := persist.Hunting{Points: 90, Streak: 10}
		write(t, world1, T0.Add(3*time.Second), persist.Save{CharacterID: id, Lease: lease, Region: "r", HP: persist.HPFull,
			Hunting: &done, Release: true})
		if c, _ = mustClaim(t, acc, id, world1, T0.Add(4*time.Second)); c.Hunting == nil || *c.Hunting != done {
			t.Fatalf("loaded Hunting %+v, want %+v", c.Hunting, done)
		}
	})

	t.Run("items are saved, kept by saves without them, and loaded next time", func(t *testing.T) {
		acc := h.NewAccount(t)
		id := h.AddCharacter(t, acc)
		_, lease := mustClaim(t, acc, id, world1, T0)
		items := []byte(`{"inventory":[{"slot":3,"item":"shells","qty":2147483647}],"equipment":[{"slot":"legs","item":"pelt_loincloth","qty":1}]}`)
		write(t, world1, T0, persist.Save{CharacterID: id, Lease: lease, Region: "r", HP: persist.HPFull, Items: items})
		write(t, world1, T0.Add(time.Second), persist.Save{CharacterID: id, Lease: lease, Region: "r", HP: persist.HPFull, Release: true})
		c, lease := mustClaim(t, acc, id, world1, T0.Add(2*time.Second))
		if !jsonEqual(t, c.Items, items) {
			t.Fatalf("loaded items %s, want %s", c.Items, items)
		}
		write(t, world1, T0.Add(3*time.Second), persist.Save{CharacterID: id, Lease: lease, Release: true, LeaseOnly: true})
		if c, _ = mustClaim(t, acc, id, world1, T0.Add(4*time.Second)); !jsonEqual(t, c.Items, items) {
			t.Fatalf("a lease-only release changed the items to %s", c.Items)
		}
	})

	t.Run("the bank is saved with the items, kept by saves without it, and loaded next time", func(t *testing.T) {
		acc := h.NewAccount(t)
		id := h.AddCharacter(t, acc)
		c, lease := mustClaim(t, acc, id, world1, T0)
		if c.Bank != nil {
			t.Fatalf("a new character has a bank: %s", c.Bank)
		}
		items := []byte(`{"inventory":[],"equipment":[]}`)
		bank := []byte(`{"slots":[{"item":"shells","qty":250},{"item":"pelt_loincloth","qty":3}]}`)
		write(t, world1, T0, persist.Save{CharacterID: id, Lease: lease, Region: "r", HP: persist.HPFull, Items: items, Bank: bank})
		write(t, world1, T0.Add(time.Second), persist.Save{CharacterID: id, Lease: lease, Region: "r", HP: persist.HPFull,
			Items: items, Release: true})
		c, lease = mustClaim(t, acc, id, world1, T0.Add(2*time.Second))
		if !jsonEqual(t, c.Bank, bank) || !jsonEqual(t, c.Items, items) {
			t.Fatalf("loaded bank %s and items %s, want %s and %s", c.Bank, c.Items, bank, items)
		}
		write(t, world1, T0.Add(3*time.Second), persist.Save{CharacterID: id, Lease: lease, Release: true, LeaseOnly: true})
		if c, _ = mustClaim(t, acc, id, world1, T0.Add(4*time.Second)); !jsonEqual(t, c.Bank, bank) {
			t.Fatalf("a lease-only release changed the bank to %s", c.Bank)
		}
	})

	t.Run("a lease-only release keeps the saved state", func(t *testing.T) {
		acc := h.NewAccount(t)
		id := h.AddCharacter(t, acc)
		_, lease := mustClaim(t, acc, id, world1, T0)
		pos := proto.Pos{X: 5, Y: 6, Z: 7}
		write(t, world1, T0, persist.Save{CharacterID: id, Lease: lease, Region: "r", Pos: pos, HP: persist.HPFull, Release: true})
		_, lease = mustClaim(t, acc, id, world1, T0.Add(time.Second))
		write(t, world1, T0.Add(2*time.Second), persist.Save{CharacterID: id, Lease: lease, Release: true, LeaseOnly: true})
		c, _ := mustClaim(t, acc, id, world1, T0.Add(3*time.Second))
		if c.Pos == nil || *c.Pos != pos || c.Region != "r" {
			t.Fatalf("loaded %+v after a lease-only release", c)
		}
	})

	t.Run("XP is saved and loaded, and a save without XP leaves it alone", func(t *testing.T) {
		acc := h.NewAccount(t)
		id := h.AddCharacter(t, acc)
		c, lease := mustClaim(t, acc, id, world1, T0)
		if len(c.XP) != 0 {
			t.Fatalf("a new character has XP %v", c.XP)
		}
		pos := proto.Pos{X: 1, Y: 2, Z: 3}
		write(t, world1, T0, persist.Save{CharacterID: id, Lease: lease, Region: "r", Pos: pos, HP: persist.HPFull,
			XP: map[string]int64{"lumberjacking": 1805, "digging": 0, "cooking": 200_000_000}})
		write(t, world1, T0.Add(time.Second), persist.Save{CharacterID: id, Lease: lease, Region: "r", Pos: pos, HP: persist.HPFull,
			XP: map[string]int64{"lumberjacking": 1900, "digging": 75, "cooking": 200_000_000}})
		// Without XP: the position changes, the XP stays.
		write(t, world1, T0.Add(2*time.Second), persist.Save{CharacterID: id, Lease: lease, Region: "r", Pos: proto.Pos{X: 4}, HP: persist.HPFull, Release: true})
		c, lease = mustClaim(t, acc, id, world1, T0.Add(3*time.Second))
		want := map[string]int64{"lumberjacking": 1900, "digging": 75, "cooking": 200_000_000}
		if len(c.XP) != len(want) {
			t.Fatalf("loaded XP %v, want %v", c.XP, want)
		}
		for k, v := range want {
			if c.XP[k] != v {
				t.Fatalf("loaded XP %v, want %v", c.XP, want)
			}
		}
		// A lease-only release writes no XP.
		write(t, world1, T0.Add(4*time.Second), persist.Save{CharacterID: id, Lease: lease, Release: true, LeaseOnly: true,
			XP: map[string]int64{"lumberjacking": 1}})
		if c, _ = mustClaim(t, acc, id, world1, T0.Add(5*time.Second)); c.XP["lumberjacking"] != 1900 {
			t.Fatalf("a lease-only release wrote XP: %v", c.XP)
		}
	})

	t.Run("quests and quest points are saved and loaded, and a save without them leaves them alone", func(t *testing.T) {
		acc := h.NewAccount(t)
		id := h.AddCharacter(t, acc)
		c, lease := mustClaim(t, acc, id, world1, T0)
		if len(c.Quests) != 0 || c.QuestPoints != 0 {
			t.Fatalf("a new character has quests %v and %d quest points", c.Quests, c.QuestPoints)
		}
		pos := proto.Pos{X: 1, Y: 2, Z: 3}
		write(t, world1, T0, persist.Save{CharacterID: id, Lease: lease, Region: "r", Pos: pos, HP: persist.HPFull,
			Quests: []persist.Quest{{Quest: "test_den", Stage: 1, Progress: 2, Flags: map[string]int{"gave_fish": 1, "asked": 3}},
				{Quest: "test_premium", Stage: 1}}})
		// The next save has one quest complete and another moved on; quests left out stay as they are.
		write(t, world1, T0.Add(time.Second), persist.Save{CharacterID: id, Lease: lease, Region: "r", Pos: pos, HP: persist.HPFull,
			Quests:      []persist.Quest{{Quest: "test_den", Stage: quest.Done, Flags: map[string]int{"gave_fish": 1}}, {Quest: "test_errand", Stage: 4}},
			QuestPoints: 3})
		// Without quests: they stay.
		write(t, world1, T0.Add(2*time.Second), persist.Save{CharacterID: id, Lease: lease, Region: "r", Pos: proto.Pos{X: 4}, HP: persist.HPFull,
			QuestPoints: 99, Release: true})
		c, lease = mustClaim(t, acc, id, world1, T0.Add(3*time.Second))
		want := []persist.Quest{{Quest: "test_den", Stage: quest.Done, Flags: map[string]int{"gave_fish": 1}},
			{Quest: "test_errand", Stage: 4}, {Quest: "test_premium", Stage: 1}}
		if !reflect.DeepEqual(c.Quests, want) || c.QuestPoints != 3 {
			t.Fatalf("loaded quests %+v and %d quest points, want %+v and 3", c.Quests, c.QuestPoints, want)
		}
		if h.QuestCompleted != nil {
			if at := h.QuestCompleted(t, id, "test_den"); !at.Equal(T0.Add(time.Second)) {
				t.Fatalf("test_den completed at %v, want %v", at, T0.Add(time.Second))
			}
			// Saved complete again later, it keeps when it was first completed.
			write(t, world1, T0.Add(4*time.Second), persist.Save{CharacterID: id, Lease: lease, Region: "r", Pos: pos, HP: persist.HPFull,
				Quests: []persist.Quest{{Quest: "test_den", Stage: quest.Done}}, QuestPoints: 3})
			if at := h.QuestCompleted(t, id, "test_den"); !at.Equal(T0.Add(time.Second)) {
				t.Fatalf("test_den's completion moved to %v", at)
			}
			if at := h.QuestCompleted(t, id, "test_errand"); !at.IsZero() {
				t.Fatalf("test_errand isn't complete, but has completed_at %v", at)
			}
		}
		// A lease-only release writes no quests.
		write(t, world1, T0.Add(5*time.Second), persist.Save{CharacterID: id, Lease: lease, Release: true, LeaseOnly: true,
			Quests: []persist.Quest{{Quest: "test_premium", Stage: quest.Done}}, QuestPoints: 50})
		if c, _ = mustClaim(t, acc, id, world1, T0.Add(6*time.Second)); c.Quests[2].Stage != 1 || c.QuestPoints != 3 {
			t.Fatalf("a lease-only release wrote quests: %+v, %d", c.Quests, c.QuestPoints)
		}
	})

	t.Run("a world that lost its lease can't save quests", func(t *testing.T) {
		acc := h.NewAccount(t)
		id := h.AddCharacter(t, acc)
		_, old := mustClaim(t, acc, id, world1, T0)
		later := T0.Add(persist.LeaseTTL + time.Second)
		_, lease := mustClaim(t, acc, id, world2, later)
		if lost := write(t, world1, later, persist.Save{CharacterID: id, Lease: old, Region: "r", HP: persist.HPFull,
			Quests: []persist.Quest{{Quest: "test_den", Stage: quest.Done}}, QuestPoints: 1}); len(lost) != 1 {
			t.Fatalf("world 1's save: lost %v", lost)
		}
		write(t, world2, later, persist.Save{CharacterID: id, Lease: lease, Release: true, LeaseOnly: true})
		if c, _ := mustClaim(t, acc, id, world1, later.Add(time.Second)); len(c.Quests) != 0 || c.QuestPoints != 0 {
			t.Fatalf("a stale world's quests got through: %v, %d", c.Quests, c.QuestPoints)
		}
	})

	t.Run("a world that lost its lease can't save XP", func(t *testing.T) {
		acc := h.NewAccount(t)
		id := h.AddCharacter(t, acc)
		_, old := mustClaim(t, acc, id, world1, T0)
		later := T0.Add(persist.LeaseTTL + time.Second)
		_, lease := mustClaim(t, acc, id, world2, later)
		if lost := write(t, world1, later, persist.Save{CharacterID: id, Lease: old, Region: "r", HP: persist.HPFull,
			XP: map[string]int64{"strength": 5000}}); len(lost) != 1 {
			t.Fatalf("world 1's save: lost %v", lost)
		}
		write(t, world2, later, persist.Save{CharacterID: id, Lease: lease, Release: true, LeaseOnly: true})
		if c, _ := mustClaim(t, acc, id, world1, later.Add(time.Second)); c.XP["strength"] != 0 {
			t.Fatalf("a stale world's XP got through: %v", c.XP)
		}
	})

	t.Run("a crashed world's lease runs out", func(t *testing.T) {
		acc := h.NewAccount(t)
		id := h.AddCharacter(t, acc)
		mustClaim(t, acc, id, world1, T0)
		// The world stops renewing. Just before the lease ends, the character is still online...
		if _, _, err := claim(acc, id, world2, T0.Add(persist.LeaseTTL-time.Second)); !errors.Is(err, persist.ErrOnline) {
			t.Fatalf("before the lease ran out: %v", err)
		}
		// ...and once it has, another world can take it.
		if h.Online(t, acc, id, T0.Add(persist.LeaseTTL)) {
			t.Fatal("the API still sees an expired lease as online")
		}
		mustClaim(t, acc, id, world2, T0.Add(persist.LeaseTTL))
	})

	t.Run("a world that lost its lease can't save, renew or release", func(t *testing.T) {
		acc := h.NewAccount(t)
		id := h.AddCharacter(t, acc)
		_, old := mustClaim(t, acc, id, world1, T0)
		later := T0.Add(persist.LeaseTTL + time.Second)
		_, lease := mustClaim(t, acc, id, world2, later) // world 1 stalled; world 2 took the character
		kept := proto.Pos{X: 9, Y: 9, Z: 9}
		write(t, world2, later, persist.Save{CharacterID: id, Lease: lease, Region: "r", Pos: kept, HP: persist.HPFull})

		lost := write(t, world1, later, persist.Save{CharacterID: id, Lease: old, Region: "stale", Pos: proto.Pos{}, HP: 1, Release: true})
		if len(lost) != 1 || lost[0] != id {
			t.Fatalf("world 1's save: lost %v, want [%s]", lost, id)
		}
		if lost, err := store.Renew(ctx, world1, []string{old}, later.Add(time.Minute)); err != nil || len(lost) != 1 || lost[0] != old {
			t.Fatalf("world 1's renew: lost %v, %v", lost, err)
		}
		// The wrong world with the right lease id is refused too.
		if lost := write(t, world1, later, persist.Save{CharacterID: id, Lease: lease, Region: "x", HP: persist.HPFull}); len(lost) != 1 {
			t.Fatalf("a save from another world with the lease id: lost %v", lost)
		}
		if !h.Online(t, acc, id, later) {
			t.Fatal("world 2's lease was released by world 1")
		}
		write(t, world2, later, persist.Save{CharacterID: id, Lease: lease, Region: "r", Pos: kept, HP: persist.HPFull, Release: true})
		c, _ := mustClaim(t, acc, id, world1, later.Add(time.Second))
		if c.Region != "r" || *c.Pos != kept {
			t.Fatalf("loaded %+v: world 1's stale save got through", c)
		}
	})

	t.Run("renewing keeps a lease past its first expiry, even one that has just run out", func(t *testing.T) {
		acc := h.NewAccount(t)
		id := h.AddCharacter(t, acc)
		_, lease := mustClaim(t, acc, id, world1, T0)
		at := T0.Add(persist.LeaseTTL + 5*time.Second) // renewals were late, but nobody took it
		if lost, err := store.Renew(ctx, world1, []string{lease}, at.Add(persist.LeaseTTL)); err != nil || len(lost) != 0 {
			t.Fatalf("renew: lost %v, %v", lost, err)
		}
		if !h.Online(t, acc, id, at.Add(persist.LeaseTTL-time.Second)) {
			t.Fatal("not online after renewing")
		}
		if lost, err := store.Renew(ctx, world1, nil, at); err != nil || len(lost) != 0 {
			t.Fatalf("renewing nothing: %v %v", lost, err)
		}
	})

	t.Run("a starting world releases only its own leases", func(t *testing.T) {
		acc1, acc2 := h.NewAccount(t), h.NewAccount(t)
		a, b := h.AddCharacter(t, acc1), h.AddCharacter(t, acc2)
		mustClaim(t, acc1, a, world1, T0)
		mustClaim(t, acc2, b, world2, T0)
		n, err := store.ReleaseWorld(ctx, world1)
		if err != nil || n < 1 {
			t.Fatalf("released %d, %v", n, err)
		}
		if h.Online(t, acc1, a, T0) || !h.Online(t, acc2, b, T0) {
			t.Fatal("ReleaseWorld(1) should free world 1's characters and only those")
		}
		mustClaim(t, acc1, a, world2, T0)
	})

	t.Run("rare drops are audited, skipping deleted characters, and go with their account", func(t *testing.T) {
		if err := store.RecordRareDrops(ctx, world1, nil); err != nil {
			t.Fatal(err)
		}
		acc, other := h.NewAccount(t), h.NewAccount(t)
		id, keep := h.AddCharacter(t, acc), h.AddCharacter(t, other)
		before := len(h.RareDrops(t))
		a := persist.RareDrop{CharacterID: id, Item: "razor_sharp_tooth", Qty: 1, Creature: "small_raptor", Region: "test_greybox", At: T0}
		b := persist.RareDrop{CharacterID: keep, Item: "razor_sharp_tooth", Qty: 2, Creature: "small_raptor", Region: "test_greybox", At: T0.Add(time.Second)}
		gone := a
		gone.CharacterID = persist.NewLease() // a random id: no such character
		if err := store.RecordRareDrops(ctx, world2, []persist.RareDrop{a, gone, b}); err != nil {
			t.Fatal(err)
		}
		rows := h.RareDrops(t)[before:]
		if len(rows) != 2 || rows[0] != (RareRow{a, world2}) || rows[1] != (RareRow{b, world2}) {
			t.Fatalf("rows %+v, want %+v then %+v on world %d", rows, a, b, world2)
		}
		h.DeleteAccount(t, acc, id)
		for _, r := range h.RareDrops(t) {
			if r.CharacterID == id {
				t.Fatal("a deleted account's rare drops are still there")
			}
		}
		if rows := h.RareDrops(t); len(rows) != before+1 || rows[len(rows)-1] != (RareRow{b, world2}) {
			t.Fatalf("another account's row went too: %+v", rows)
		}
	})

	t.Run("two claims for one account at once: exactly one wins", func(t *testing.T) {
		for range 5 {
			acc := h.NewAccount(t)
			ids := []string{h.AddCharacter(t, acc), h.AddCharacter(t, acc), h.AddCharacter(t, acc)}
			var wg sync.WaitGroup
			errs := make([]error, len(ids))
			for i, id := range ids {
				wg.Go(func() { _, _, errs[i] = claim(acc, id, world1+i%2, T0) })
			}
			wg.Wait()
			won := 0
			for _, err := range errs {
				switch {
				case err == nil:
					won++
				case !errors.Is(err, persist.ErrOnline):
					t.Fatal(err)
				}
			}
			if won != 1 {
				t.Fatalf("%d of 3 simultaneous claims won, want 1", won)
			}
		}
	})
}

// jsonEqual compares JSON by value: Postgres's jsonb doesn't keep the original spacing or key order.
func jsonEqual(t *testing.T, a, b []byte) bool {
	t.Helper()
	var x, y any
	if err := json.Unmarshal(a, &x); err != nil {
		t.Fatalf("%s: %v", a, err)
	}
	if err := json.Unmarshal(b, &y); err != nil {
		t.Fatalf("%s: %v", b, err)
	}
	return reflect.DeepEqual(x, y)
}

// Package persist is a world server's side of saving characters (docs/architecture/world-server.md,
// "Saving characters", and ADR 0017): taking and keeping the online lease, loading a character on
// join, writing its position, region, HP and XP, and the audit rows for rare drops.
//
// Store is the database. The world talks to Postgres directly (pgpersist), as the restricted
// udg_world role; MemStore is the same rules in memory, for fast tests. persisttest runs one contract
// against both. Saver sits between the regions and the store: regions hand it saves without ever
// waiting, and it writes them on its own goroutine.
package persist

import (
	"context"
	"errors"
	"time"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/quest"
)

// Quest is one of a character's quests as saved in character_quests: its stage (quest.Done when
// complete), the progress towards it, and its flags.
type Quest = quest.Entry

// HPFull is the HP of a character at full health. Maximum HP comes with combat (M3); until then
// nothing changes HP, and the database stores full HP as null.
const HPFull int32 = -1

// Lease timing (world-server.md): a world renews its leases every RenewEvery, each lasting LeaseTTL.
// A world that crashes stops renewing, so its characters can log in again within LeaseTTL.
const (
	LeaseTTL   = 60 * time.Second
	RenewEvery = 20 * time.Second
)

// Character is what a world loads when a player joins.
type Character struct {
	ID        string
	AccountID string
	// Region is where the character was last saved, or "" if it never has been (a new character).
	Region string
	// Pos is where in Region, or nil if it was never saved.
	Pos *proto.Pos
	// HP is the saved HP, or HPFull.
	HP int32
	// XP is the saved XP by skill id. Skills without any XP may be missing; nil for none at all.
	XP map[string]int64
	// Items are the inventory and equipment as the item module saves them (item.Holder.Marshal), or
	// nil if they never have been: the character then starts with the starting kit.
	Items []byte
	// Bank is the bank as the item module saves it (item.Bank.Marshal), or nil if it never has been
	// (an empty bank).
	Bank []byte
	// Stance is the combat stance ("attack" or "defend"), or "" if it was never saved (attack).
	Stance string
	// AutoRetaliate is whether auto-retaliate is on, or nil if it was never saved (on).
	AutoRetaliate *bool
	// Quests are every quest the character has started or finished (nil for none), and QuestPoints
	// their quest points.
	Quests      []Quest
	QuestPoints int
	// Hunting is the Hunting task, Hunt points and streak, or nil if they were never saved (no task,
	// no points).
	Hunting *Hunting
}

// Hunting is a character's Hunting state (docs/design/skills.md, "Hunting"): the current task's
// creature id ("" for none) and kills left, their Hunt points, and the tasks finished in a row.
type Hunting struct {
	Creature  string
	KillsLeft int32
	Points    int32
	Streak    int32
}

// Claim asks for a character's online lease.
type Claim struct {
	AccountID   string
	CharacterID string
	// World is the world's id in the worlds table.
	World int
	// Lease is the new lease's id: a fresh random UUID (NewLease).
	Lease string
	// Now is the world's clock; the lease lasts until Until.
	Now, Until time.Time
}

// Save is one character's state, or the end of its lease.
type Save struct {
	CharacterID string
	// Lease is the lease id the world took the character with. A save for a lease the world no
	// longer holds changes nothing.
	Lease  string
	Region string
	Pos    proto.Pos
	HP     int32
	// Stance is the combat stance: "attack" or "defend".
	Stance string
	// AutoRetaliate is whether auto-retaliate is on.
	AutoRetaliate bool
	// Hunting is the Hunting state, or nil if it didn't change since the last save (it's left as it
	// is).
	Hunting *Hunting
	// XP is every skill's XP by id, or nil if no XP changed since the last save (it's left as it is).
	// The region hands over a fresh map that nothing else touches.
	XP map[string]int64
	// Items are the inventory and equipment (item.Holder.Marshal), or nil to leave them as they are.
	Items []byte
	// Bank is the bank (item.Bank.Marshal), or nil if it didn't change since the last save (it's left
	// as it is). Items and the bank are written in the same statement, so a deposit can't be saved
	// half done.
	Bank []byte
	// Quests are the character's quests, or nil if none changed since the last save (they're left as
	// they are). Each is written (added or replaced); a quest that isn't listed is left alone. A quest
	// saved as complete for the first time gets its completed_at (now). QuestPoints is written with
	// them.
	Quests      []Quest
	QuestPoints int
	// Release ends the lease after saving: the character is offline.
	Release bool
	// LeaseOnly releases the lease without writing Region, Pos, HP, Stance, XP, Items, Bank or Quests: a lease taken for a
	// player who then never joined a region (the world was stopping).
	LeaseOnly bool
}

// RareDrop is an audit row for a rare drop (docs/design/items-and-bank.md, "Drops and ground items"):
// who got it, what, from which creature, when and where. The world only ever adds them.
type RareDrop struct {
	CharacterID string
	Item        string
	Qty         int32
	Creature    string
	Region      string
	// At is when it dropped, by the world's clock (the Saver sets it).
	At time.Time
}

// Store errors.
var (
	// ErrNotFound: no such live character on that account.
	ErrNotFound = errors.New("persist: character not found")
	// ErrOnline: the character, or another character on the same account, holds an unexpired
	// lease, on any world (one character online per account).
	ErrOnline = errors.New("persist: already online")
)

// Store is the world's database. Times always come from the world's clock, never the database's.
type Store interface {
	// Claim takes the online lease for a character and loads it. It refuses (ErrOnline) if any of
	// the account's characters holds an unexpired lease, on any world, and gives ErrNotFound if the
	// character isn't one of the account's live characters. Two claims for the same account at the
	// same moment can't both succeed.
	Claim(ctx context.Context, c Claim) (Character, error)
	// Write applies saves, in order, for leases this world holds. It records now as the
	// characters' last played time, and extends each kept lease to until. Saves whose lease isn't
	// held (by id, on this world) change nothing: their character ids are returned in lost. All the
	// saves are written in one transaction.
	Write(ctx context.Context, world int, saves []Save, now, until time.Time) (lost []string, err error)
	// Renew extends the given leases (ids) to until. Ids this world no longer holds are returned in
	// lost. A lease that has run out but that nobody else has taken is renewed.
	Renew(ctx context.Context, world int, leases []string, until time.Time) (lost []string, err error)
	// RecordRareDrops adds audit rows for rare drops on the world, in one transaction. A drop for a
	// character that no longer exists (its account was deleted since) is skipped.
	RecordRareDrops(ctx context.Context, world int, drops []RareDrop) error
	// ReleaseWorld ends every lease on the world. A world calls it as it starts: any lease it holds
	// then is left over from a crash. It returns how many it ended.
	ReleaseWorld(ctx context.Context, world int) (int, error)
}

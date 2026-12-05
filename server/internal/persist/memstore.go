package persist

import (
	"context"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/quest"
)

// MemStore is Store in memory, with the same rules as the Postgres store, for fast tests. Characters
// are added with AddCharacter (the API makes them in real life).
type MemStore struct {
	mu    sync.Mutex
	chars map[string]*MemCharacter
	rare  []MemRareDrop
	err   error
	gate  chan struct{}
}

// MemCharacter is a character row as MemStore holds it.
type MemCharacter struct {
	AccountID string
	Deleted   bool
	Region    string
	Pos       *proto.Pos
	HP        int32
	XP        map[string]int64
	Items     []byte   // nil until first saved
	Bank      []byte   // nil until first saved
	Stance    string   // "" until first saved
	Retaliate *bool    // nil until first saved
	Hunting   *Hunting // nil until first saved
	// Quests by id, each with when it was completed (zero while in progress), and the quest points.
	Quests      map[string]MemQuest
	QuestPoints int
	World       int // 0: no lease
	LeaseUntil  time.Time
	Lease       string
	LastPlayed  time.Time
}

// MemQuest is a character_quests row as MemStore holds it.
type MemQuest struct {
	Quest
	CompletedAt time.Time
}

// MemRareDrop is a rare drop audit row as MemStore holds it.
type MemRareDrop struct {
	RareDrop
	World int
}

var _ Store = (*MemStore)(nil)

// NewMemStore makes an empty store.
func NewMemStore() *MemStore { return &MemStore{chars: map[string]*MemCharacter{}} }

// AddCharacter adds a new character, as the API does at character creation.
func (m *MemStore) AddCharacter(accountID, id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.chars[id] = &MemCharacter{AccountID: accountID, HP: HPFull}
}

// DeleteCharacter marks a character deleted, as the API does.
func (m *MemStore) DeleteCharacter(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if c := m.chars[id]; c != nil {
		c.Deleted = true
	}
}

// RemoveCharacter removes a character's row altogether, as the API's account deletion (the
// deletion hook) does, lease, rare drop audit rows and all.
func (m *MemStore) RemoveCharacter(id string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.chars, id)
	m.rare = slices.DeleteFunc(m.rare, func(r MemRareDrop) bool { return r.CharacterID == id })
}

// Get is a copy of a character's row (tests).
func (m *MemStore) Get(id string) (MemCharacter, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	c := m.chars[id]
	if c == nil {
		return MemCharacter{}, false
	}
	out := *c
	out.Items = clone(c.Items)
	out.Bank = clone(c.Bank)
	if c.Pos != nil {
		p := *c.Pos
		out.Pos = &p
	}
	out.XP = maps.Clone(c.XP)
	out.Quests = map[string]MemQuest{}
	for k, q := range c.Quests {
		q.Flags = maps.Clone(q.Flags)
		out.Quests[k] = q
	}
	return out, true
}

// SetXP sets a character's saved XP in a skill (tests).
func (m *MemStore) SetXP(id, skill string, xp int64) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if c := m.chars[id]; c != nil {
		if c.XP == nil {
			c.XP = map[string]int64{}
		}
		c.XP[skill] = xp
	}
}

// Online reports whether the character holds an unexpired lease at now, and on which world, the way
// the API reads it.
func (m *MemStore) Online(id string, now time.Time) (int, bool) {
	c, ok := m.Get(id)
	if !ok || c.World == 0 || !now.Before(c.LeaseUntil) {
		return 0, false
	}
	return c.World, true
}

// Fail makes every later call return err (nil to stop), like a database that's down.
func (m *MemStore) Fail(err error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.err = err
}

// Block makes every later call wait until Unblock (or its context ends), like a database that has
// stopped answering.
func (m *MemStore) Block() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.gate == nil {
		m.gate = make(chan struct{})
	}
}

// Unblock lets blocked calls go on.
func (m *MemStore) Unblock() {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.gate != nil {
		close(m.gate)
		m.gate = nil
	}
}

// enter waits out Block and returns Fail's error; on nil, the caller holds m.mu.
func (m *MemStore) enter(ctx context.Context) error {
	m.mu.Lock()
	gate := m.gate
	m.mu.Unlock()
	if gate != nil {
		select {
		case <-gate:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	m.mu.Lock()
	if m.err != nil {
		err := m.err
		m.mu.Unlock()
		return err
	}
	return nil
}

func (m *MemStore) Claim(ctx context.Context, c Claim) (Character, error) {
	if err := m.enter(ctx); err != nil {
		return Character{}, err
	}
	defer m.mu.Unlock()
	row := m.chars[c.CharacterID]
	if row == nil || row.Deleted || row.AccountID != c.AccountID {
		return Character{}, ErrNotFound
	}
	for _, other := range m.chars {
		if other.AccountID == c.AccountID && other.World != 0 && c.Now.Before(other.LeaseUntil) {
			return Character{}, ErrOnline
		}
	}
	row.World, row.LeaseUntil, row.Lease = c.World, c.Until, c.Lease
	out := Character{ID: c.CharacterID, AccountID: c.AccountID, Region: row.Region, HP: row.HP, XP: maps.Clone(row.XP),
		Items: clone(row.Items), Bank: clone(row.Bank), Stance: row.Stance, AutoRetaliate: cloneBool(row.Retaliate)}
	if row.Hunting != nil {
		h := *row.Hunting
		out.Hunting = &h
	}
	if row.Pos != nil {
		p := *row.Pos
		out.Pos = &p
	}
	out.QuestPoints = row.QuestPoints
	for _, id := range slices.Sorted(maps.Keys(row.Quests)) {
		q := row.Quests[id].Quest
		q.Flags = maps.Clone(q.Flags)
		out.Quests = append(out.Quests, q)
	}
	return out, nil
}

// held finds the character holding lease on world.
func (m *MemStore) held(world int, characterID, lease string) *MemCharacter {
	row := m.chars[characterID]
	if row == nil || row.World != world || row.Lease != lease || lease == "" {
		return nil
	}
	return row
}

func (m *MemStore) Write(ctx context.Context, world int, saves []Save, now, until time.Time) ([]string, error) {
	if err := m.enter(ctx); err != nil {
		return nil, err
	}
	defer m.mu.Unlock()
	var lost []string
	for _, s := range saves {
		row := m.held(world, s.CharacterID, s.Lease)
		if row == nil {
			lost = append(lost, s.CharacterID)
			continue
		}
		if !s.LeaseOnly {
			p := s.Pos
			row.Region, row.Pos, row.HP, row.LastPlayed = s.Region, &p, s.HP, now
			if s.XP != nil {
				if row.XP == nil {
					row.XP = map[string]int64{}
				}
				maps.Copy(row.XP, s.XP)
			}
			if s.Items != nil {
				row.Items = clone(s.Items)
			}
			if s.Bank != nil {
				row.Bank = clone(s.Bank)
			}
			if s.Stance != "" {
				row.Stance = s.Stance
			}
			on := s.AutoRetaliate
			row.Retaliate = &on
			if s.Hunting != nil {
				h := *s.Hunting
				row.Hunting = &h
			}
			if s.Quests != nil {
				if row.Quests == nil {
					row.Quests = map[string]MemQuest{}
				}
				for _, q := range s.Quests {
					mq := MemQuest{Quest: q, CompletedAt: row.Quests[q.Quest].CompletedAt}
					mq.Flags = maps.Clone(q.Flags)
					switch {
					case q.Stage != quest.Done:
						mq.CompletedAt = time.Time{}
					case mq.CompletedAt.IsZero():
						mq.CompletedAt = now
					}
					row.Quests[q.Quest] = mq
				}
				row.QuestPoints = s.QuestPoints
			}
		}
		if s.Release {
			row.World, row.LeaseUntil, row.Lease = 0, time.Time{}, ""
		} else {
			row.LeaseUntil = until
		}
	}
	return lost, nil
}

func (m *MemStore) Renew(ctx context.Context, world int, leases []string, until time.Time) ([]string, error) {
	if err := m.enter(ctx); err != nil {
		return nil, err
	}
	defer m.mu.Unlock()
	var lost []string
	for _, lease := range leases {
		found := false
		for _, row := range m.chars {
			if row.World == world && row.Lease == lease {
				row.LeaseUntil, found = until, true
			}
		}
		if !found {
			lost = append(lost, lease)
		}
	}
	slices.Sort(lost)
	return lost, nil
}

func (m *MemStore) RecordRareDrops(ctx context.Context, world int, drops []RareDrop) error {
	if err := m.enter(ctx); err != nil {
		return err
	}
	defer m.mu.Unlock()
	for _, d := range drops {
		if m.chars[d.CharacterID] != nil {
			m.rare = append(m.rare, MemRareDrop{RareDrop: d, World: world})
		}
	}
	return nil
}

// RareDrops is every rare drop audit row, in the order written.
func (m *MemStore) RareDrops() []MemRareDrop {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.rare)
}

func (m *MemStore) ReleaseWorld(ctx context.Context, world int) (int, error) {
	if err := m.enter(ctx); err != nil {
		return 0, err
	}
	defer m.mu.Unlock()
	n := 0
	for _, row := range m.chars {
		if row.World == world {
			row.World, row.LeaseUntil, row.Lease = 0, time.Time{}, ""
			n++
		}
	}
	return n, nil
}

func clone(b []byte) []byte {
	if b == nil {
		return nil
	}
	return append([]byte{}, b...)
}

func cloneBool(b *bool) *bool {
	if b == nil {
		return nil
	}
	v := *b
	return &v
}

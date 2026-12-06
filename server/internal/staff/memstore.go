package staff

import (
	"context"
	"errors"
	"sync"
	"time"
)

// MemStore is the Store in memory: for tests, and for a dev world with no database (cmd/world
// without DATABASE_URL), where the audit is only the log.
type MemStore struct {
	mu      sync.Mutex
	mutes   map[string]MuteState
	entries []Entry
	fail    bool
}

// NewMemStore makes an empty store.
func NewMemStore() *MemStore { return &MemStore{mutes: map[string]MuteState{}} }

var errDown = errors.New("staff: store down")

// Mute is the account's mute at now.
func (s *MemStore) Mute(_ context.Context, account string, now time.Time) (MuteState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail {
		return MuteState{}, errDown
	}
	m := s.mutes[account]
	if !m.Active(now) {
		return MuteState{}, nil
	}
	return m, nil
}

// Record adds the entry and makes the change.
func (s *MemStore) Record(_ context.Context, e Entry, change *MuteChange) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.fail {
		return errDown
	}
	s.entries = append(s.entries, e)
	switch {
	case change == nil:
	case change.Lift:
		delete(s.mutes, change.Account)
	case change.Ends == nil:
		s.mutes[change.Account] = MuteState{Permanent: true}
	default:
		s.mutes[change.Account] = MuteState{Ends: *change.Ends}
	}
	return nil
}

// SetFail makes every call fail (or work again), as if the database were down.
func (s *MemStore) SetFail(fail bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.fail = fail
}

// Entries is every audit row so far, oldest first.
func (s *MemStore) Entries() []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Entry(nil), s.entries...)
}

// SetMute stores a mute directly (tests: a player who was muted before they joined).
func (s *MemStore) SetMute(account string, m MuteState) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mutes[account] = m
}

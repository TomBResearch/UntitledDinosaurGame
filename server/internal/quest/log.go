package quest

import "maps"

// Entry is a player's progress in one quest, as it's saved (character_quests) and loaded.
type Entry struct {
	Quest string
	// Stage is 1..N in progress, or Done.
	Stage int
	// Progress counts towards the current stage's trigger (kills so far). It goes back to 0 when the
	// stage moves on.
	Progress int
	// Flags are small numbers dialogue keeps with the quest (ValidFlag names). Nil for none.
	Flags map[string]int
}

// Log is one player's quests: the ones they've started or finished, and their quest points. The
// region changes it; Version tells the region's saves when it has changed. The zero Log is empty.
type Log struct {
	entries []Entry // in the order they were started (or loaded)
	points  int
	version uint64
}

// Load fills an empty log from a save. Entries for quests that aren't in the catalog (any more) are
// left out: their saved rows stay as they are, since saves only write quests that changed. A saved
// stage past a quest's last one (its data shrank) is put back to its last stage.
func (l *Log) Load(c *Catalog, saved []Entry, points int) {
	l.entries, l.points = l.entries[:0], max(0, points)
	for _, e := range saved {
		q := c.Get(e.Quest)
		if q == nil || e.Stage < 1 || l.find(e.Quest) >= 0 {
			continue
		}
		if e.Stage != Done && e.Stage > len(q.Stages) {
			e.Stage = len(q.Stages)
		}
		e.Flags = maps.Clone(e.Flags)
		l.entries = append(l.entries, e)
	}
}

func (l *Log) find(id string) int {
	for i := range l.entries {
		if l.entries[i].Quest == id {
			return i
		}
	}
	return -1
}

// Stage is the stage of a quest: 0 not started, 1..N in progress, or Done.
func (l *Log) Stage(id string) int {
	if i := l.find(id); i >= 0 {
		return l.entries[i].Stage
	}
	return 0
}

// Progress is the count towards the current stage's trigger (0 for a quest not in progress).
func (l *Log) Progress(id string) int {
	if i := l.find(id); i >= 0 {
		return l.entries[i].Progress
	}
	return 0
}

// Flag is a quest's flag (0 if unset or the quest isn't started).
func (l *Log) Flag(id, name string) int {
	if i := l.find(id); i >= 0 {
		return l.entries[i].Flags[name]
	}
	return 0
}

// Points is the player's quest points.
func (l *Log) Points() int { return l.points }

// Version changes whenever anything in the log does.
func (l *Log) Version() uint64 { return l.version }

// Entries is every quest started or finished, in the order they were started. The caller mustn't
// change them.
func (l *Log) Entries() []Entry { return l.entries }

// Saved is a copy of every entry, for a save.
func (l *Log) Saved() []Entry {
	out := make([]Entry, len(l.entries))
	for i, e := range l.entries {
		e.Flags = maps.Clone(e.Flags)
		out[i] = e
	}
	return out
}

// Start puts a quest at stage 1. It's for a quest that isn't started (the caller checks CanStart).
func (l *Log) Start(id string) {
	if l.find(id) >= 0 {
		return
	}
	l.entries = append(l.entries, Entry{Quest: id, Stage: 1})
	l.version++
}

// SetStage moves a quest to stage (or Done), resetting its progress. It's for a started quest.
func (l *Log) SetStage(id string, stage int) {
	if i := l.find(id); i >= 0 {
		l.entries[i].Stage, l.entries[i].Progress = stage, 0
		l.version++
	}
}

// AddProgress adds one to a quest's progress and returns the new count.
func (l *Log) AddProgress(id string) int {
	i := l.find(id)
	if i < 0 {
		return 0
	}
	l.entries[i].Progress++
	l.version++
	return l.entries[i].Progress
}

// SetFlag sets a started quest's flag (0 removes it). It refuses a bad name, a quest that isn't
// started, or a new flag past MaxFlags.
func (l *Log) SetFlag(id, name string, v int) bool {
	i := l.find(id)
	if i < 0 || !ValidFlag(name) {
		return false
	}
	e := &l.entries[i]
	if old, ok := e.Flags[name]; ok && old == v || !ok && v == 0 {
		return true
	}
	if v == 0 {
		delete(e.Flags, name)
	} else {
		if _, ok := e.Flags[name]; !ok && len(e.Flags) >= MaxFlags {
			return false
		}
		if e.Flags == nil {
			e.Flags = map[string]int{}
		}
		e.Flags[name] = v
	}
	l.version++
	return true
}

// AddPoints adds quest points.
func (l *Log) AddPoints(n int) {
	if n > 0 {
		l.points += n
		l.version++
	}
}

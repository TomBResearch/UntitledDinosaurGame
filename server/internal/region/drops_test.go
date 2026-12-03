package region

import (
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/persist"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// Drop tables through Region.Step on the greybox's real raptors (docs/architecture/world-server.md,
// "Drop tables"). The rates themselves are tested in the drops package.

// fakeRareLog records the rare drop audit rows a region hands over.
type fakeRareLog struct{ rows []persist.RareDrop }

func (f *fakeRareLog) RecordRareDrop(d persist.RareDrop) { f.rows = append(f.rows, d) }

// killFor kills a live raptor as if player s had done all the damage, and steps once so its drops
// land. It returns the raptor's creature id.
func (h *harness) killFor(s SessionID) string {
	h.t.Helper()
	raps := h.raptors()
	if len(raps) == 0 {
		h.t.Fatal("no live raptor")
	}
	rap := raps[0]
	rap.creature.hurtBy(h.entity(s).key, 1)
	rap.hp = 0
	h.r.die(rap)
	h.r.Step()
	return rap.typeID
}

func groundIDs(msgs []proto.Message) []string {
	var out []string
	for _, g := range all[*proto.GroundItem](msgs) {
		out = append(out, g.ItemID)
	}
	return out
}

// A saved character's rare drop lands like any other, is announced only to them, and gets an audit
// row (who, what, which creature, where; the saver adds when and which world).
func TestARareDropIsAnnouncedAndAudited(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.r.cfg.IdleTicks = 0
	audit := &fakeRareLog{}
	h.r.cfg.RareDrops = audit
	ledger := &countLedger{}
	h.r.cfg.Ledger = ledger
	cl := h.joinFighter(1, c, nil)
	other := h.join(2, "Ugg")
	h.place(2, h.spawnPos())
	cl.take()
	other.take()

	h.entity(1).devLucky = true // as the dev command would, for a dev player
	creature := h.killFor(1)
	msgs := cl.take()
	if got := groundIDs(msgs); len(got) != 2 || got[0] != "bones" || got[1] != "razor_sharp_tooth" {
		t.Fatalf("ground items %v, want bones and the razor-sharp tooth", got)
	}
	rd, ok := first[*proto.RareDrop](msgs)
	if !ok || rd.ItemID != "razor_sharp_tooth" || rd.Qty != 1 {
		t.Fatalf("rare_drop %+v (%v)", rd, ok)
	}
	if _, ok := first[*proto.RareDrop](other.take()); ok {
		t.Fatal("someone else was told about the rare drop")
	}
	want := persist.RareDrop{CharacterID: "char-1", Item: "razor_sharp_tooth", Qty: 1, Creature: creature, Region: h.r.id}
	if len(audit.rows) != 1 || audit.rows[0] != want {
		t.Fatalf("audit rows %+v, want %+v", audit.rows, want)
	}
	if h.r.Stats.RareDrops != 1 || h.entity(1).devLucky {
		t.Fatalf("rare drops %d, still lucky %v", h.r.Stats.RareDrops, h.entity(1).devLucky)
	}
	// Both came from the item module as loot (the invariant's ledger sees them).
	if ledger.reasons[item.ReasonLoot] != 2 || ledger.created["razor_sharp_tooth"] != 1 {
		t.Fatalf("ledger %+v", ledger)
	}

	// An ordinary kill is never announced or audited unless it rolls the tooth.
	for range 20 {
		h.killFor(1)
		for _, rd := range all[*proto.RareDrop](cl.take()) {
			if rd.ItemID != "razor_sharp_tooth" {
				t.Fatalf("announced %+v", rd)
			}
		}
		if len(h.raptors()) == 0 {
			h.steps(int(h.r.cfg.Creatures.Get("small_raptor").RespawnTicks))
		}
	}
	if uint64(len(audit.rows)) != h.r.Stats.RareDrops {
		t.Fatalf("%d audit rows for %d rare drops", len(audit.rows), h.r.Stats.RareDrops)
	}
}

// The killer may have left by the time the creature dies: the drop is still theirs, and still audited,
// but nobody is told.
func TestARareDropForAPlayerWhoLeftIsStillAudited(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	audit := &fakeRareLog{}
	h.r.cfg.RareDrops = audit
	h.joinFighter(1, c, nil)
	key := h.entity(1).key
	rap := h.raptors()[0]
	rap.creature.hurtBy(key, 1)
	h.send(Input{Kind: InputLeave, Session: 1})
	h.r.Step()
	// Roll until the tooth drops (seeded: the same kill every run).
	for range 2000 {
		if len(audit.rows) > 0 {
			break
		}
		rap.hp = 0
		h.r.dropLoot(key, rap)
		h.r.placeGround()
	}
	if len(audit.rows) != 1 || audit.rows[0].CharacterID != "char-1" {
		t.Fatalf("audit rows %+v", audit.rows)
	}
}

// Dev players (never saved) can force a rare drop with "::lucky" when dev commands are on. They're
// told about it, but there's no audit row: they aren't characters. A saved character can't use it.
func TestLuckyIsADevAidOnly(t *testing.T) {
	c, _ := testData(t)
	h := newCreaturesHarness(t)
	h.r.cfg.IdleTicks = 0
	audit := &fakeRareLog{}
	h.r.cfg.RareDrops = audit
	h.r.cfg.DevCommands = true
	dev := h.join(1, "Dev")
	h.joinFighter(2, c, nil)
	saved := h.clients[2]
	h.say(1, "::lucky")
	h.say(2, "::lucky")
	h.r.Step()
	if !h.entity(1).devLucky || h.entity(2).devLucky {
		t.Fatalf("lucky: dev %v, saved %v", h.entity(1).devLucky, h.entity(2).devLucky)
	}
	dev.take()
	h.killFor(1)
	if rd, ok := first[*proto.RareDrop](dev.take()); !ok || rd.ItemID != "razor_sharp_tooth" {
		t.Fatal("the dev player's lucky kill wasn't rare")
	}
	if len(audit.rows) != 0 {
		t.Fatalf("a dev player was audited: %+v", audit.rows)
	}
	saved.take()

	// Off, it's just chat (and a saved character's "::lucky" always was).
	h.r.cfg.DevCommands = false
	h.say(1, "::lucky")
	h.r.Step()
	if h.entity(1).devLucky {
		t.Fatal("::lucky worked with dev commands off")
	}
}

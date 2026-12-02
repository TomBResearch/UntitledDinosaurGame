package region

import (
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/persist"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// XP and levels in the region, tick-stepped.

func (h *harness) skill(id string) int {
	h.t.Helper()
	i, ok := h.r.cfg.Skills.Index(id)
	if !ok {
		h.t.Fatalf("no skill %q", id)
	}
	return i
}

func TestASavedCharacterJoinsWithItsXP(t *testing.T) {
	h, _ := saverHarness(t)
	c := &fakeClient{t: t, r: h.r}
	h.clients[1] = c
	h.send(Input{Kind: InputJoin, Session: 1, Client: c, Name: "Grug", Character: "c1", Lease: "l1", HP: persist.HPFull,
		XP: map[string]int64{"lumberjacking": 1805, "cooking": 999_999_999, "retired_skill": 50, "digging": -4}})
	h.r.Step()
	msgs := c.take()
	sk, ok := first[*proto.Skills](msgs)
	if !ok {
		t.Fatalf("no skills in %v", msgs)
	}
	h.ids[1] = EntityID(msgs[0].(*proto.Welcome).Entity)
	tab := h.r.cfg.Skills.Table()
	for i, xp := range sk.XP {
		want := uint32(0)
		switch h.r.cfg.Skills.ID(i) {
		case "lumberjacking":
			want = 1805
		case "cooking":
			want = uint32(tab.MaxXP) // clamped
		case "hitpoints":
			want = 1805 // raised to level 10
		}
		if xp != want {
			t.Errorf("%s: %d XP, want %d", h.r.cfg.Skills.ID(i), xp, want)
		}
	}
	e := h.entity(1)
	if l, _ := h.r.levelOf(e, "lumberjacking"); l != 10 {
		t.Errorf("lumberjacking level %d, want 10", l)
	}
	if l, _ := h.r.levelOf(e, "cooking"); l != 100 {
		t.Errorf("cooking level %d, want 100", l)
	}
	if _, ok := h.r.levelOf(e, "retired_skill"); ok {
		t.Error("a skill that isn't in data/skills.json has a level")
	}
	if got, want := h.r.totalLevel(e), 10+100+10+11; got != want {
		t.Errorf("total level %d, want %d", got, want)
	}
}

func TestGrantingXPSendsXPGainedAndLevelUp(t *testing.T) {
	h := newHarness(t)
	c := h.join(1, "Ugg")
	c.take()
	e := h.entity(1)
	lj := h.skill("lumberjacking")

	g := h.r.grantXP(e, lj, 50) // 50 of the 75 for level 2
	h.r.Step()
	msgs := c.take()
	if len(msgs) != 1 || g.LevelledUp() {
		t.Fatalf("50 XP: got %v (gain %+v), want one xp_gained and no level_up", msgs, g)
	}
	if x := msgs[0].(*proto.XPGained); x.Skill != uint8(lj) || x.Amount != 50 || x.XP != 50 {
		t.Fatalf("xp_gained %+v", x)
	}

	h.r.grantXP(e, lj, 1805-50) // straight to level 10: one level_up, carrying 10
	h.r.Step()
	msgs = c.take()
	if len(msgs) != 2 {
		t.Fatalf("got %v, want xp_gained then level_up", msgs)
	}
	if x, ok := msgs[0].(*proto.XPGained); !ok || x.XP != 1805 || x.Amount != 1755 {
		t.Fatalf("xp_gained %+v", msgs[0])
	}
	if l, ok := msgs[1].(*proto.LevelUp); !ok || l.Skill != uint8(lj) || l.Level != 10 {
		t.Fatalf("level_up %+v", msgs[1])
	}
	if h.r.Stats.XPGrants != 2 || h.r.Stats.LevelUps != 1 {
		t.Fatalf("stats %+v", h.r.Stats)
	}

	// Nothing granted, nothing sent.
	h.r.grantXP(e, lj, 0)
	h.r.grantXP(e, lj, -100)
	h.r.Step()
	if msgs := c.take(); len(msgs) != 0 {
		t.Fatalf("empty grants sent %v", msgs)
	}
}

// Every level from 2 to 100 is announced exactly once, and nothing more at the caps.
func TestLevelUpsFireOncePerLevelAndXPCaps(t *testing.T) {
	h := newHarness(t)
	c := h.join(1, "Ugg")
	c.take()
	e := h.entity(1)
	sk := h.skill("digging")
	tab := h.r.cfg.Skills.Table()
	seen := map[uint8]int{}
	grant := func(amount int64) {
		h.r.grantXP(e, sk, amount)
		h.r.Step()
		for _, l := range all[*proto.LevelUp](c.take()) {
			seen[l.Level]++
		}
	}
	for level := 2; level <= tab.MaxLevel; level++ {
		// Up to one XP short, then the last XP, then a little more within the level.
		short := tab.XPForLevel(level) - 1 - e.skills.XP(sk)
		if short > 0 {
			grant(short)
		}
		if seen[uint8(level)] != 0 {
			t.Fatalf("level %d announced one XP early", level)
		}
		grant(1)
		grant(1)
		if seen[uint8(level)] != 1 {
			t.Fatalf("level %d announced %d times", level, seen[uint8(level)])
		}
	}
	if len(seen) != tab.MaxLevel-1 {
		t.Fatalf("announced %d levels, want %d", len(seen), tab.MaxLevel-1)
	}
	// Past level 100, XP keeps counting to the cap, with no more level-ups.
	grant(tab.MaxXP) // way over
	if xp := e.skills.XP(sk); xp != tab.MaxXP {
		t.Fatalf("XP %d, want the cap %d", xp, tab.MaxXP)
	}
	if l, _ := h.r.levelOf(e, "digging"); l != tab.MaxLevel {
		t.Fatalf("level %d at the cap", l)
	}
	if len(seen) != tab.MaxLevel-1 {
		t.Fatalf("a level past %d was announced: %v", tab.MaxLevel, seen)
	}
	// At the cap nothing is added, so nothing is sent.
	h.r.grantXP(e, sk, 1000)
	h.r.Step()
	if msgs := c.take(); len(msgs) != 0 {
		t.Fatalf("a grant at the cap sent %v", msgs)
	}
}

func TestXPIsSavedOnlyWhenItChanged(t *testing.T) {
	h, f := saverHarness(t)
	saved := quantise(h.ground(-6, 14))
	h.joinSaved(1, "c1", &saved, persist.HPFull)
	every := int(h.r.cfg.SaveEvery)
	h.steps(every)
	if saves := f.take(); len(saves) != 0 {
		t.Fatalf("an unchanged player was saved: %+v", saves)
	}
	e := h.entity(1)
	h.r.grantXP(e, h.skill("angling"), 120)
	h.steps(every)
	saves := f.take()
	if len(saves) != 1 || saves[0].XP == nil || saves[0].XP["angling"] != 120 || len(saves[0].XP) != h.r.cfg.Skills.Len() {
		t.Fatalf("saves %+v: want one save with every skill's XP", saves)
	}
	// Only XP changed, so the position is the same as before.
	if saves[0].Pos != saved {
		t.Fatalf("saved at %v, want %v", saves[0].Pos, saved)
	}
	// Leaving with no new XP saves no XP.
	h.send(Input{Kind: InputLeave, Session: 1})
	h.r.Step()
	saves = f.take()
	if len(saves) != 1 || !saves[0].Release || saves[0].XP != nil {
		t.Fatalf("leave saves %+v: want a release without XP", saves)
	}
}

func TestDevCommandsGrantXPOnlyToDevPlayersWhenOn(t *testing.T) {
	h, _ := saverHarness(t)
	h.r.cfg.DevCommands = true
	dev := h.join(1, "Ugg")
	saved := quantise(h.ground(-6, 14))
	char := h.joinSaved(2, "c2", &saved, persist.HPFull)
	dev.take()
	char.take()
	say := func(s SessionID, text string) {
		h.send(Input{Kind: InputIntent, Session: s, Msg: &proto.ChatSay{Text: text}})
		h.r.Step()
	}

	say(1, "::xp lumberjacking 1805")
	msgs := dev.take()
	if l, ok := first[*proto.LevelUp](msgs); !ok || l.Level != 10 {
		t.Fatalf("dev player's ::xp: %v", msgs)
	}
	if len(all[*proto.Chat](msgs))+len(all[*proto.Chat](char.take())) != 0 {
		t.Fatal("a dev command was sent as chat")
	}
	say(1, "::xp all 75")
	if n := len(all[*proto.LevelUp](dev.take())); n != h.r.cfg.Skills.Len()-2 {
		t.Fatalf("::xp all gave %d level-ups, want %d (every skill but lumberjacking and hitpoints)", n, h.r.cfg.Skills.Len()-2)
	}
	h.steps(int(h.r.cfg.ChatLimit.Burst) * h.hz) // let the chat rate limit refill
	dev.take()
	for _, bad := range []string{"::xp nope 5", "::xp digging -5", "::xp digging lots", "::fly"} {
		say(1, bad)
	}
	if msgs := dev.take(); len(all[*proto.XPGained](msgs))+len(all[*proto.Chat](msgs)) != 0 {
		t.Fatalf("bad commands did something: %v", msgs)
	}

	// A saved character's "::xp" is just chat.
	h.steps(int(h.r.cfg.ChatLimit.Burst) * h.hz)
	say(2, "::xp lumberjacking 1805")
	msgs = char.take()
	if _, ok := first[*proto.XPGained](msgs); ok {
		t.Fatal("a saved character granted itself XP")
	}
	if _, ok := first[*proto.Chat](msgs); !ok {
		t.Fatalf("a saved character's line wasn't chat: %v", msgs)
	}

	// With dev commands off, a dev player's "::xp" is chat too.
	h.r.cfg.DevCommands = false
	h.steps(int(h.r.cfg.ChatLimit.Burst) * h.hz)
	dev.take()
	say(1, "::xp lumberjacking 1805")
	msgs = dev.take()
	if _, ok := first[*proto.XPGained](msgs); ok {
		t.Fatal("::xp worked with dev commands off")
	}
}

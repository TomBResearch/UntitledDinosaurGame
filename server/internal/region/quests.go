package region

import (
	"errors"
	"slices"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/navmesh"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/persist"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/quest"
)

// Quests (docs/design/quests.md; docs/architecture/world-server.md, "Quests"). Each player has a
// quest.Log: the stage of every quest they've started or finished, the progress towards it, flags
// dialogue keeps, and their quest points. The region moves a stage on when its trigger happens:
//
//   - talk and bring: the dialogue engine reports the player talked to an NPC (QuestTalked);
//   - kill: a creature died, with its drops going to the player, inside the area if there is one;
//   - have and reach: checked every tick for players on such a stage (holding the items, standing in
//     the area);
//   - use: item_use_on, once the player has walked up to the target.
//
// A stage with no trigger moves on only through the dialogue engine's hooks (QuestSetStage,
// QuestAdvance). Moving past the last stage completes the quest and gives its rewards, then saves the
// player straight away. Nothing the client sends can change a stage except by doing these things.

// questWatch is what a player's quests need checked every tick.
type questWatch uint8

const (
	watchHave questWatch = 1 << iota
	watchReach
)

// joinQuests loads a joining player's quests (none for a dev player) and sends them.
func (r *Region) joinQuests(e *entity, in Input) {
	e.premium = in.Premium
	if in.Character != "" {
		e.quests.Load(r.cfg.Quests, in.Quests, in.QuestPoints)
	}
	e.savedQuests = e.quests.Version()
	r.mQuests.Quests = r.mQuests.Quests[:0]
	for _, q := range e.quests.Entries() {
		r.mQuests.Quests = append(r.mQuests.Quests, questState(q))
	}
	r.mQuests.QuestPoints = uint16(min(e.quests.Points(), 65535))
	e.out = mustAppend(e.out, &r.mQuests)
	r.rewatch(e)
}

func questState(q quest.Entry) proto.QuestState {
	return proto.QuestState{QuestID: q.Quest, Stage: uint8(q.Stage), Progress: uint16(min(q.Progress, 65535))}
}

// sendQuest tells the player where they are in one quest.
func (r *Region) sendQuest(e *entity, id string) {
	r.mQuestChanged.Quest = proto.QuestState{QuestID: id, Stage: uint8(e.quests.Stage(id)),
		Progress: uint16(min(e.quests.Progress(id), 65535))}
	e.out = mustAppend(e.out, &r.mQuestChanged)
}

// player is the player with this id, or nil.
func (r *Region) player(id EntityID) *entity {
	if e := r.get(id); e != nil && e.kind == proto.EntityKindPlayer {
		return e
	}
	return nil
}

// current is the stage a player is on in a quest, or nil if it isn't in progress.
func (r *Region) current(e *entity, q *quest.Quest) *quest.Stage {
	s := e.quests.Stage(q.ID)
	if s < 1 || s > len(q.Stages) {
		return nil
	}
	return &q.Stages[s-1]
}

// The hooks the dialogue engine calls (docs/architecture/world-server.md, "Quests"). Each takes the
// talking player's entity id; an unknown player or quest is refused, never a panic.

// QuestStage is a player's stage in a quest: 0 not started, 1..N in progress, quest.Done complete.
func (r *Region) QuestStage(player EntityID, questID string) int {
	e := r.player(player)
	if e == nil {
		return 0
	}
	return e.quests.Stage(questID)
}

// QuestCanStart reports whether the player can start the quest now: it isn't started, and they meet
// its requirements (base skill levels, earlier quests, Premium for a premium quest). If they can't,
// it tells them why (quest_message): dialogue asks just before an option would start it, and shows
// the line again when the answer is no.
func (r *Region) QuestCanStart(player EntityID, questID string) bool {
	e, q := r.player(player), r.cfg.Quests.Get(questID)
	if e == nil || q == nil {
		return false
	}
	why := q.WhyNot(&e.quests, e.levels(), e.premium)
	if why.Reason == quest.CanStart {
		return true
	}
	m := proto.QuestMessage{QuestID: q.ID}
	switch why.Reason {
	case quest.AlreadyStarted:
		m.Note = proto.QuestNoteAlreadyStarted
	case quest.NeedsPremium:
		m.Note = proto.QuestNoteNeedsPremium
	case quest.NeedsLevel:
		m.Note, m.Skill, m.Level = proto.QuestNoteNeedsLevel, why.Skill, uint8(min(why.Level, 255))
	case quest.NeedsQuest:
		m.Note, m.Need = proto.QuestNoteNeedsQuest, why.Quest
	}
	r.mQuestMsg = m
	e.out = mustAppend(e.out, &r.mQuestMsg)
	return false
}

// QuestStart starts a quest at stage 1, if the player can (QuestCanStart).
func (r *Region) QuestStart(player EntityID, questID string) bool {
	e, q := r.player(player), r.cfg.Quests.Get(questID)
	if e == nil || q == nil || !q.CanStart(&e.quests, e.levels(), e.premium) {
		return false
	}
	r.Stats.QuestsStarted++
	e.quests.Start(q.ID)
	r.enterStage(e, q)
	return true
}

// QuestSetStage moves a started quest forward to stage; a stage past the last (or quest.Done)
// completes it and gives the rewards. It refuses to move back, or a quest that isn't in progress.
func (r *Region) QuestSetStage(player EntityID, questID string, stage int) bool {
	e, q := r.player(player), r.cfg.Quests.Get(questID)
	if e == nil || q == nil {
		return false
	}
	now := e.quests.Stage(q.ID)
	if now < 1 || now == quest.Done || stage <= now {
		return false
	}
	r.setStage(e, q, stage)
	return true
}

// QuestAdvance moves a quest in progress on one stage (completing it after the last).
func (r *Region) QuestAdvance(player EntityID, questID string) bool {
	return r.QuestSetStage(player, questID, r.QuestStage(player, questID)+1)
}

// QuestFlag is one of a quest's flags for the player (0 if unset).
func (r *Region) QuestFlag(player EntityID, questID, flag string) int {
	e := r.player(player)
	if e == nil {
		return 0
	}
	return e.quests.Flag(questID, flag)
}

// QuestSetFlag sets one of a started quest's flags (0 clears it). Flags are saved with the quest.
func (r *Region) QuestSetFlag(player EntityID, questID, flag string, v int) bool {
	e := r.player(player)
	return e != nil && r.cfg.Quests.Get(questID) != nil && e.quests.SetFlag(questID, flag, v)
}

// QuestTalked is the dialogue engine's event: the player started talking to NPC npc (its data/npcs
// id; option "") or picked one of its options (option, the option's id or number). Starting to talk
// moves on every quest of theirs on a talk stage for that NPC that names no option, and every one on
// a bring stage for that NPC whose items they hold (taking them). Picking an option moves on only
// talk stages that name that option, so an option that starts a quest can't also finish its first
// stage, and items are only ever taken when a conversation starts.
func (r *Region) QuestTalked(player EntityID, npc, option string) {
	e := r.player(player)
	if e == nil || npc == "" {
		return
	}
	r.eachStage(e, func(q *quest.Quest, s *quest.Stage) {
		t := &s.Until
		switch {
		case t.Kind == quest.Talk && t.NPC == npc && t.Option == option:
			r.setStage(e, q, e.quests.Stage(q.ID)+1)
		case t.Kind == quest.Bring && t.NPC == npc && option == "" && e.items.HasAll(t.Items):
			if err := e.items.Make(t.Items, nil, item.ReasonQuest, r.cfg.Ledger); err != nil {
				return // HasAll said they were there
			}
			r.itemsChanged(e)
			r.setStage(e, q, e.quests.Stage(q.ID)+1)
		}
	})
}

// questDialogue fits the quest engine to dialogue (dialogue.go): it's the region's QuestHooks, and
// a DialogueListener that turns conversations into talk and bring triggers. New registers it when
// the region has quests.
type questDialogue struct{ r *Region }

func (q questDialogue) Stage(p EntityID, id string) int     { return q.r.QuestStage(p, id) }
func (q questDialogue) CanStart(p EntityID, id string) bool { return q.r.QuestCanStart(p, id) }
func (q questDialogue) Start(p EntityID, id string)         { q.r.QuestStart(p, id) }

// SetStage moves a quest forward (past the last stage, or to quest.Done or beyond, completes it).
// A stage that isn't forward, or a quest that isn't in progress, is left as it is: dialogue's
// conditions should only offer set_stage where it makes sense.
func (q questDialogue) SetStage(p EntityID, id string, stage int) {
	q.r.QuestSetStage(p, id, stage)
}
func (q questDialogue) Talked(p EntityID, npc string)      { q.r.QuestTalked(p, npc, "") }
func (q questDialogue) Chose(p EntityID, c DialogueChoice) { q.r.QuestTalked(p, c.NPC, c.Option) }

// registerQuestHooks gives dialogue the quest engine, unless the config brought its own (tests).
func (r *Region) registerQuestHooks() {
	if r.cfg.Quests == nil || r.hooks.Quests != nil {
		return
	}
	qd := questDialogue{r}
	r.hooks.Quests = qd
	r.hooks.Listeners = append(slices.Clip(r.hooks.Listeners), qd)
}

// eachStage calls f for each of the player's quests in progress, with its current stage. Quests
// that f moves on aren't visited again in the same call.
func (r *Region) eachStage(e *entity, f func(*quest.Quest, *quest.Stage)) {
	// Entries may grow while f runs (a stage starting another quest can't, but be safe): visit only
	// the ones there now.
	n := len(e.quests.Entries())
	for i := range n {
		id := e.quests.Entries()[i].Quest
		q := r.cfg.Quests.Get(id)
		if q == nil {
			continue
		}
		if s := r.current(e, q); s != nil {
			f(q, s)
		}
	}
}

// setStage moves a quest to stage, completing it past the last one.
func (r *Region) setStage(e *entity, q *quest.Quest, stage int) {
	if stage > len(q.Stages) {
		r.complete(e, q)
		return
	}
	e.quests.SetStage(q.ID, stage)
	r.enterStage(e, q)
}

// enterStage tells the player about the stage they're now on, and checks at once whether a have or
// reach stage is already done.
func (r *Region) enterStage(e *entity, q *quest.Quest) {
	r.Stats.QuestStages++
	r.sendQuest(e, q.ID)
	r.rewatch(e)
	if s := r.current(e, q); s != nil && r.met(e, &s.Until) {
		r.setStage(e, q, e.quests.Stage(q.ID)+1)
	}
}

// rewatch works out what the player's quests need checked every tick.
func (r *Region) rewatch(e *entity) {
	e.questWatch = 0
	r.eachStage(e, func(_ *quest.Quest, s *quest.Stage) {
		switch s.Until.Kind {
		case quest.Have:
			e.questWatch |= watchHave
		case quest.Reach:
			e.questWatch |= watchReach
		}
	})
	e.questItems = e.items.Version()
}

// met reports whether a have or reach trigger is met now.
func (r *Region) met(e *entity, t *quest.Trigger) bool {
	switch t.Kind {
	case quest.Have:
		return e.items.HasAll(t.Items)
	case quest.Reach:
		return !e.dead && r.inArea(t.Area, e.pos)
	}
	return false
}

func (r *Region) inArea(id string, p navmesh.Vec3) bool {
	a := r.areas[id]
	return a != nil && a.Contains(p)
}

// watchQuests runs every tick for each player (timers): a have stage is checked when their items
// change, and a reach stage wherever they are.
func (r *Region) watchQuests(e *entity) {
	if e.questWatch == 0 {
		return
	}
	have := e.questWatch&watchHave != 0 && e.items.Version() != e.questItems
	if !have && e.questWatch&watchReach == 0 {
		return
	}
	e.questItems = e.items.Version()
	r.eachStage(e, func(q *quest.Quest, s *quest.Stage) {
		if (s.Until.Kind == quest.Have && have || s.Until.Kind == quest.Reach) && r.met(e, &s.Until) {
			r.setStage(e, q, e.quests.Stage(q.ID)+1)
		}
	})
}

// questKill counts a dead creature for the player it dropped its loot for (owner, a key), if they're
// here: each of their quests on a kill stage for that creature, inside the stage's area if it has one
// (where the creature died), makes progress, and moves on at the count.
func (r *Region) questKill(owner string, c *entity) {
	e := r.playerByKey(owner)
	if e == nil {
		return
	}
	r.eachStage(e, func(q *quest.Quest, s *quest.Stage) {
		t := &s.Until
		if t.Kind != quest.Kill || t.Creature != c.creature.def.ID || t.Area != "" && !r.inArea(t.Area, c.pos) {
			return
		}
		r.Stats.QuestKills++
		if e.quests.AddProgress(q.ID) >= t.Count {
			r.setStage(e, q, e.quests.Stage(q.ID)+1)
			return
		}
		r.sendQuest(e, q.ID)
	})
}

// useOnIntent handles item_use_on: the slot must hold the item the client named, and the target must
// be an NPC, a creature or a resource node within click range (or 0, the ground where they stand).
// The player walks up to it, then uses the item on it (useOn).
func (r *Region) useOnIntent(e *entity, m *proto.ItemUseOn) {
	if !e.itemTokens.take(r.cfg.ItemLimit, r.tick, r.ticksPerMinute) {
		r.Stats.ItemRateLimited++
		r.invalid(e)
		return
	}
	st := e.items.Inventory(int(m.Slot))
	if st.Empty() || st.Def.ID != m.ItemID {
		r.Stats.ItemInvalid++
		r.invalid(e)
		return
	}
	g := goal{kind: goalUseOn, target: EntityID(m.Target), with: st.Def}
	if m.Target == 0 {
		e.goal, e.pendingMove = goal{}, false
		if e.moving {
			e.pos, _ = e.positionAt(r.tick, r.cfg.TickHz)
			r.stop(e, true)
		}
		r.useOn(e, g)
		return
	}
	t := r.get(g.target)
	if t == nil || t.kind != proto.EntityKindNPC && t.kind != proto.EntityKindCreature && t.kind != proto.EntityKindResourceNode ||
		t.pos.Dist(e.pos) > r.cfg.MaxClickDistance {
		r.Stats.ItemInvalid++
		r.invalid(e)
		return
	}
	r.approach(e, g, t.pos)
}

// useOn uses an item on the goal's target (0: the ground where the player stands), once they're in
// reach: the first quest of theirs on a use stage that matches moves on, using the item up if the
// stage says so. If none matches, nothing interesting happens.
func (r *Region) useOn(e *entity, g goal) {
	if e.items.Count(g.with) == 0 {
		return // it's gone from the inventory since (dropped, eaten, banked)
	}
	t := r.get(g.target)
	if g.target != 0 && (t == nil || t.dead) {
		r.refuseItem(e, proto.ItemRefused{Reason: proto.ItemRefusalGone})
		return
	}
	done := false
	r.eachStage(e, func(q *quest.Quest, s *quest.Stage) {
		u := &s.Until
		if done || u.Kind != quest.Use || u.Item != g.with || !r.usedOn(e, u, t) {
			return
		}
		if u.Consume {
			if err := e.items.Make([]item.Stack{{Def: g.with, Qty: 1}}, nil, item.ReasonQuest, r.cfg.Ledger); err != nil {
				return
			}
			r.itemsChanged(e)
		}
		done = true
		r.Stats.QuestUses++
		r.setStage(e, q, e.quests.Stage(q.ID)+1)
	})
	if !done {
		r.mQuestMsg = proto.QuestMessage{Note: proto.QuestNoteNothingHappens}
		e.out = mustAppend(e.out, &r.mQuestMsg)
	}
}

// usedOn reports whether a use trigger's target is t (nil: the ground where the player stands).
func (r *Region) usedOn(e *entity, u *quest.Trigger, t *entity) bool {
	switch {
	case t == nil:
		return u.Area != "" && r.inArea(u.Area, e.pos)
	case t.kind == proto.EntityKindNPC:
		return u.NPC != "" && u.NPC == t.typeID
	case t.creature != nil:
		return u.Creature != "" && u.Creature == t.creature.def.ID
	case t.node != nil:
		return u.Node != "" && u.Node == t.typeID
	}
	return false
}

// complete finishes a quest: the journal says so, then the rewards (quest points, XP, items), and the
// player is saved at once. Items that don't fit in the inventory go to the bank, and any the bank
// can't take land on the ground at the player's feet, theirs alone (docs/design/quests.md).
func (r *Region) complete(e *entity, q *quest.Quest) {
	r.Stats.QuestsCompleted++
	e.quests.SetStage(q.ID, quest.Done)
	e.quests.AddPoints(q.Points)
	r.sendQuest(e, q.ID)
	r.rewatch(e)
	for _, x := range q.XP {
		if i, ok := e.skills.Catalog().Index(x.Skill); ok {
			r.grantXP(e, i, x.XP)
		}
	}
	r.mQuestComplete = proto.QuestComplete{QuestID: q.ID, QuestPoints: uint16(min(e.quests.Points(), 65535))}
	if len(q.Items) > 0 {
		if err := e.items.Make(nil, q.Items, item.ReasonQuest, r.cfg.Ledger); err != nil {
			// Not all at once: each stack where it fits.
			for _, st := range q.Items {
				r.reward(e, st)
			}
		}
		r.itemsChanged(e)
		if e.bankOpen {
			r.sendBank(e, false)
		}
	}
	e.out = mustAppend(e.out, &r.mQuestComplete)
	r.save(e, false)
}

// reward gives one stack of a quest's reward items: in the inventory if it fits, else the bank, else
// the ground. It notes where in mQuestComplete.
func (r *Region) reward(e *entity, st item.Stack) {
	if err := e.items.Add(st.Def, st.Qty, item.ReasonQuest, r.cfg.Ledger); err == nil {
		return
	}
	if !st.Def.Stackable {
		// One at a time: as many as fit in the inventory, then the rest.
		left := st.Qty
		for left > 0 && e.items.Add(st.Def, 1, item.ReasonQuest, r.cfg.Ledger) == nil {
			left--
		}
		st.Qty = left
	}
	if err := e.bank.Add(st.Def, st.Qty, item.ReasonQuest, r.cfg.Ledger); err == nil {
		r.mQuestComplete.Bank = true
		return
	} else if !errors.Is(err, item.ErrBankFull) {
		return // never: the reward is checked
	}
	n, each := int32(1), st.Qty
	if !st.Def.Stackable {
		n, each = st.Qty, 1
	}
	for range n {
		g, err := item.Spawn(st.Def, each, item.ReasonQuest, r.cfg.Ledger)
		if err != nil {
			return
		}
		r.land(g, e.pos, e.key)
	}
	r.mQuestComplete.Ground = true
}

// questSave is what a save writes for the player's quests: all of them if any changed since the last
// save, else nil.
func (e *entity) questSave() ([]persist.Quest, bool) {
	if e.quests.Version() == e.savedQuests {
		return nil, false
	}
	return e.quests.Saved(), true
}

package region

import (
	"errors"
	"fmt"
	"math"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/dialogue"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/navmesh"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// NPCs and dialogue (docs/architecture/world-server.md, "NPCs and dialogue"; the design is
// docs/design/quests.md, "Dialogue").
//
// NPCs are entities of kind npc, made from the region file's markers when the region starts. They
// stand still, facing the way the scene placed them. A player who sends talk_to walks up to one like
// to anything else they use (goalTalk, in interact.go), and once in reach the conversation starts:
// the region resolves the NPC's dialogue (data/dialogue/) to its first line and sends it (dialogue).
// The player answers with dialogue_reply, naming the line's step: continue (a line with no
// options), an option as numbered (only the options whose conditions held are offered and
// numbered), or close. An option's conditions are checked again when it's picked, and its effects
// happen all together or not at all. Walking away, closing the box, dying, fighting, or doing
// anything else ends the conversation (dialogue_closed).
//
// Quests, Hunting and anything else reach into conversations only through DialogueHooks.

// QuestHooks is how dialogue reads and changes a player's quests. The quest engine implements it.
// Every method is called on the region's tick goroutine, for a player who is in the region (p is
// their entity id), so an implementation in this package can look them up with r.get(p).
type QuestHooks interface {
	// Stage is the player's stage in a quest: 0 if they haven't started it (or there's no such quest).
	Stage(p EntityID, quest string) int
	// CanStart says whether the player can start a quest now (its requirements are met and it isn't
	// started). Dialogue checks it before doing any of an option's effects, so a start_quest that
	// can't happen stops the whole option.
	CanStart(p EntityID, quest string) bool
	// Start starts a quest: its first stage, and whatever that brings (the journal). Only called
	// after CanStart said yes, in the same tick.
	Start(p EntityID, quest string)
	// SetStage moves a quest to a stage (1..dialogue.MaxStage), and whatever that brings (the journal,
	// or the rewards if it's the last stage).
	SetStage(p EntityID, quest string, stage int)
}

// DialogueListener hears about conversations: the quest engine moves stages on "talk to an NPC"
// through it. Called on the region's tick goroutine.
type DialogueListener interface {
	// Talked: player p started a conversation with an NPC of this type (data/npcs/ id), before its
	// first line is chosen.
	Talked(p EntityID, npc string)
	// Chose: player p picked an option, after its effects happened.
	Chose(p EntityID, c DialogueChoice)
}

// DialogueChoice is an option a player picked.
type DialogueChoice struct {
	// NPC is the NPC type, Dialogue the dialogue id and Node the node id of the line.
	NPC, Dialogue, Node string
	// Option is the option's id in the data, or its number ("1"-"4") if it has none.
	Option string
}

// DialogueAction is a named effect another engine registers ({"action": "hunting_assign"}).
type DialogueAction struct {
	// CanDo says whether Do would work now. Dialogue checks every effect's before doing any of them;
	// if it says no, nothing happens, and CanDo should tell the player why (its own message).
	CanDo func(p EntityID) bool
	// Do does it.
	Do func(p EntityID)
}

// DialogueHooks are dialogue's ways into the other engines. A nil Quests or a missing name is fine
// as long as no dialogue uses it: New refuses to start a region whose dialogue (Config.Dialogue)
// uses a hook nobody registered. Engines in this package that need the region add theirs to
// r.hooks in New, before checkDialogueHooks runs.
type DialogueHooks struct {
	Quests    QuestHooks
	Listeners []DialogueListener
	// Checks are named conditions ({"check": "hunting_has_task"}).
	Checks map[string]func(p EntityID) bool
	// Actions are named effects ({"action": "hunting_assign"}).
	Actions map[string]DialogueAction
	// Texts fill in named placeholders in lines ("Your task is {hunting_task}."). {player}, the
	// player's name, is built in.
	Texts map[string]func(p EntityID) string
}

// npcState is an NPC's part of an entity.
type npcState struct {
	def *dialogue.NPC
	// yaw is which way it faces, in 256ths of a turn (npc_facing).
	yaw uint8
}

// talkState is a player's conversation (npc 0: none).
type talkState struct {
	npc  EntityID
	node *dialogue.Node
	// shown[i] is the index in node.Options of the option offered as number i+1; offered is how many.
	shown   [dialogue.MaxOptions]uint8
	offered int
}

// maxDevNPCs is how many NPCs the "::npc" dev command can add to a region.
const maxDevNPCs = 16

// devNPCDistM is how far from the player "::npc" puts the NPC.
const devNPCDistM = 1.5

// spawnNPCs makes an entity for every NPC marker.
func (r *Region) spawnNPCs(rf *navmesh.Region) error {
	if len(rf.NPCs) > 0 && r.cfg.Dialogue == nil {
		return fmt.Errorf("region %s: NPCs but no NPC data", rf.ID)
	}
	for i, m := range rf.NPCs {
		def := r.cfg.Dialogue.NPC(m.NPCID)
		if def == nil {
			return fmt.Errorf("region %s: npcs[%d] is unknown NPC %q", rf.ID, i, m.NPCID)
		}
		r.addNPC(def, m.Pos, m.Yaw)
	}
	return nil
}

func (r *Region) addNPC(def *dialogue.NPC, at navmesh.Vec3, yaw float64) *entity {
	e := r.alloc()
	e.kind = proto.EntityKindNPC
	e.typeID = def.ID
	e.name = def.Name
	e.pos = dequantise(quantise(at))
	e.npc = &npcState{def: def, yaw: yawByte(yaw)}
	r.grid.insert(r, e)
	return e
}

// yawByte turns radians into 256ths of a turn.
func yawByte(yaw float64) uint8 {
	turns := yaw / (2 * math.Pi)
	return uint8(int64(math.Round((turns-math.Floor(turns))*256)) & 0xff)
}

// checkDialogueHooks refuses dialogue that uses a hook nobody registered, so a missing engine is
// found when the region starts, not when someone talks.
func (r *Region) checkDialogueHooks() error {
	if r.cfg.Dialogue == nil {
		return nil
	}
	var problems []error
	for _, d := range r.cfg.Dialogue.Dialogues() {
		u := d.Uses()
		if u.Quests && r.hooks.Quests == nil {
			problems = append(problems, fmt.Errorf("dialogue %s uses quests, but there's no quest engine", d.ID))
		}
		for _, name := range u.Checks {
			if r.hooks.Checks[name] == nil {
				problems = append(problems, fmt.Errorf("dialogue %s uses check %q, which nothing registered", d.ID, name))
			}
		}
		for _, name := range u.Actions {
			if a := r.hooks.Actions[name]; a.CanDo == nil || a.Do == nil {
				problems = append(problems, fmt.Errorf("dialogue %s uses action %q, which nothing registered", d.ID, name))
			}
		}
		for _, name := range u.Texts {
			if r.hooks.Texts[name] == nil {
				problems = append(problems, fmt.Errorf("dialogue %s uses text {%s}, which nothing registered", d.ID, name))
			}
		}
	}
	if len(problems) > 0 {
		return fmt.Errorf("region %s: %w", r.id, errors.Join(problems...))
	}
	return nil
}

// talkIntent handles talk_to: the entity must be an NPC within click range. It replaces whatever
// the player was doing, and walks them up to the NPC unless they're already in reach.
func (r *Region) talkIntent(e *entity, m *proto.TalkTo) {
	if !e.moveTokens.take(r.cfg.MoveLimit, r.tick, r.ticksPerMinute) {
		r.Stats.MoveRateLimited++
		r.invalid(e)
		return
	}
	n := r.get(EntityID(m.Entity))
	if n == nil || n.npc == nil || n.pos.Dist(e.pos) > r.cfg.MaxClickDistance {
		r.Stats.TalkInvalid++
		r.invalid(e)
		return
	}
	r.interrupt(e)
	r.setTarget(e, 0)
	r.approach(e, goal{kind: goalTalk, target: n.id}, n.pos)
}

// startTalk: the player is in reach of NPC n. The conversation opens on its dialogue's first line.
func (r *Region) startTalk(e, n *entity) {
	r.endTalk(e, false)
	r.Stats.Talks++
	e.talk = talkState{npc: n.id}
	for _, l := range r.hooks.Listeners {
		l.Talked(e.id, n.npc.def.ID)
	}
	if e.talk.npc != n.id {
		return // a listener ended it
	}
	r.showLine(e, n, n.npc.def.Dialogue.Start)
}

// showLine moves the conversation to node (resolving branches) and sends the line, with the options
// whose conditions hold, as a new step. A nil node ends the conversation.
func (r *Region) showLine(e, n *entity, node *dialogue.Node) {
	p := r.talker(e)
	node = node.Resolve(p)
	if node == nil {
		r.endTalk(e, true)
		return
	}
	t := &e.talk
	t.node, t.offered = node, 0
	e.talkStep++
	r.mDialogue = proto.Dialogue{NPC: uint32(n.id), Name: n.name, Step: e.talkStep, Options: r.mDialogue.Options[:0]}
	r.mDialogue.Text = dialogue.Expand(node.Text, func(name string) string {
		if name == dialogue.PlaceholderPlayer {
			return e.name
		}
		if f := r.hooks.Texts[name]; f != nil {
			return f(e.id)
		}
		return ""
	})
	for i, o := range node.Options {
		if dialogue.AllHold(o.If, p) {
			t.shown[t.offered] = uint8(i)
			t.offered++
			r.mDialogue.Options = append(r.mDialogue.Options, o.Text)
		}
	}
	r.Stats.DialogueLines++
	e.out = mustAppend(e.out, &r.mDialogue)
	r.mDialogue.Text = ""
}

// replyIntent handles dialogue_reply.
func (r *Region) replyIntent(e *entity, m *proto.DialogueReply) {
	if !e.itemTokens.take(r.cfg.ItemLimit, r.tick, r.ticksPerMinute) {
		r.Stats.ItemRateLimited++
		r.invalid(e)
		return
	}
	n := r.get(e.talk.npc)
	if n == nil || m.Step != e.talkStep {
		// The conversation already ended, or this answers an older line (a double press): not unfair,
		// just late.
		r.Stats.DialogueStale++
		return
	}
	if m.Close {
		r.endTalk(e, true)
		return
	}
	t := &e.talk
	node := t.node
	switch {
	case m.Option == 0 && t.offered == 0:
		r.showLine(e, n, node.Next)
		return
	case m.Option == 0 || int(m.Option) > t.offered:
		// A fair client only continues a line with no options, and only picks an option it was shown.
		r.Stats.DialogueInvalid++
		r.invalid(e)
		return
	}
	o := node.Options[t.shown[m.Option-1]]
	if !dialogue.AllHold(o.If, r.talker(e)) {
		// It held when the line was shown, and something changed since: show the line again, with
		// what can be picked now.
		r.Stats.DialogueRefused++
		r.dialogueMessage(e, proto.DialogueMessage{Note: proto.DialogueNoteNotNow})
		r.showLine(e, n, node)
		return
	}
	if !r.doEffects(e, o.Do) {
		r.Stats.DialogueRefused++
		r.showLine(e, n, node)
		return
	}
	r.Stats.DialogueChoices++
	for _, l := range r.hooks.Listeners {
		l.Chose(e.id, DialogueChoice{NPC: n.npc.def.ID, Dialogue: node.Dialogue.ID, Node: node.ID, Option: o.Label})
	}
	if e.talk.npc != n.id || e.talk.node != node {
		return // an effect or a listener ended or moved the conversation
	}
	r.showLine(e, n, o.Next)
}

// doEffects does an option's effects, all of them or none: every hook that can say no is asked
// first, then the items move in one step (item.Holder.Make), then the quest changes and actions
// happen in data order. False if nothing happened (the player was told why).
func (r *Region) doEffects(e *entity, effects []dialogue.Effect) bool {
	if len(effects) == 0 {
		return true
	}
	takes, gives := r.takeBuf[:0], r.giveBuf[:0]
	for _, ef := range effects {
		switch ef.Kind {
		case dialogue.EffectTake:
			takes = append(takes, item.Stack{Def: ef.Item, Qty: ef.Qty})
		case dialogue.EffectGive:
			gives = append(gives, item.Stack{Def: ef.Item, Qty: ef.Qty})
		case dialogue.EffectStartQuest:
			if !r.hooks.Quests.CanStart(e.id, ef.Quest) {
				return false // the quest engine said why
			}
		case dialogue.EffectAction:
			if !r.hooks.Actions[ef.Action].CanDo(e.id) {
				return false // the action said why
			}
		}
	}
	r.takeBuf, r.giveBuf = takes, gives
	if len(takes)+len(gives) > 0 {
		err := e.items.Make(takes, gives, item.ReasonDialogue, r.cfg.Ledger)
		switch {
		case errors.Is(err, item.ErrMissing):
			id := ""
			for _, s := range takes {
				if !e.items.HasAll([]item.Stack{s}) {
					id = s.Def.ID
					break
				}
			}
			r.dialogueMessage(e, proto.DialogueMessage{Note: proto.DialogueNoteMissingItems, ItemID: id})
			return false
		case errors.Is(err, item.ErrNoRoom):
			r.dialogueMessage(e, proto.DialogueMessage{Note: proto.DialogueNoteInventoryFull})
			return false
		case err != nil:
			panic(fmt.Errorf("region: dialogue effects checked at load: %w", err))
		}
		r.itemsChanged(e)
	}
	for _, ef := range effects {
		switch ef.Kind {
		case dialogue.EffectStartQuest:
			r.hooks.Quests.Start(e.id, ef.Quest)
		case dialogue.EffectSetStage:
			r.hooks.Quests.SetStage(e.id, ef.Quest, ef.Stage)
		case dialogue.EffectAction:
			r.hooks.Actions[ef.Action].Do(e.id)
		}
	}
	return true
}

// endTalk ends the player's conversation, if they're in one, telling them if tell is set.
func (r *Region) endTalk(e *entity, tell bool) {
	if e.talk.npc == 0 {
		return
	}
	e.talk = talkState{}
	r.Stats.TalksEnded++
	if tell {
		e.out = mustAppend(e.out, &r.mDialogueClosed)
	}
}

// keepsTalk says whether an intent leaves a conversation going: answering it, chat, the combat
// settings and rearranging the inventory. Anything else is doing something else, which ends it.
func keepsTalk(msg proto.Message) bool {
	switch msg.(type) {
	case *proto.DialogueReply, *proto.ChatSay, *proto.SetStance, *proto.SetAutoRetaliate, *proto.ItemMove,
		*proto.StaffOpen, *proto.StaffMute, *proto.StaffKick, *proto.StaffViewItems, *proto.ReportPlayer:
		return true
	}
	return false
}

// checkTalk runs every tick for a player in a conversation: it ends if the NPC has gone, or the
// player is dead, fighting, or further than Reach from the NPC.
func (r *Region) checkTalk(e *entity) {
	n := r.get(e.talk.npc)
	if n == nil || n.npc == nil || e.dead || e.target != 0 || !r.inReach(e, n.pos) {
		r.endTalk(e, true)
	}
}

func (r *Region) dialogueMessage(e *entity, m proto.DialogueMessage) {
	r.mDialogueMsg = m
	e.out = mustAppend(e.out, &r.mDialogueMsg)
}

// talker is what a player's conversation conditions see.
type talker struct {
	r *Region
	e *entity
}

func (r *Region) talker(e *entity) dialogue.Player { return talker{r, e} }

func (t talker) QuestStage(quest string) int {
	if t.r.hooks.Quests == nil {
		return 0
	}
	return t.r.hooks.Quests.Stage(t.e.id, quest)
}

func (t talker) ItemCount(d *item.Def, anywhere bool) int64 {
	if anywhere {
		return t.e.items.Count(d) + t.e.bank.Count(d)
	}
	var n int64
	for i := range item.InventorySize {
		if s := t.e.items.Inventory(i); s.Def == d {
			n += int64(s.Qty)
		}
	}
	return n
}

func (t talker) Level(skill string) int {
	l, _ := t.e.skills.LevelOf(skill)
	return l
}

func (t talker) Check(name string) bool {
	f := t.r.hooks.Checks[name]
	return f != nil && f(t.e.id)
}

// devNPC is the "::npc <id>" dev command: an NPC of that type 1.5 m north (-Z) of the player,
// facing them, until the region stops.
func (r *Region) devNPC(e *entity, id string) {
	def := r.cfg.Dialogue.NPC(id)
	if def == nil || r.devNPCs >= maxDevNPCs {
		return
	}
	r.devNPCs++
	at := r.here(e)
	at.Z -= devNPCDistM
	r.addNPC(def, at, math.Pi)
}

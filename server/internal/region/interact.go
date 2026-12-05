package region

import (
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/navmesh"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// Walking up to something to use it (a bank, an item on the ground; later resource nodes, NPCs and
// creatures): the player's intent names the target, the region walks them there, and acts when the
// walk ends, if they're within reach (Config.Reach) of it. Clicking to walk anywhere else, or using
// something else, cancels it.

type goalKind uint8

const (
	goalNone goalKind = iota
	// goalBank opens bank goal.bank.
	goalBank
	// goalTake picks up the ground item goal.target.
	goalTake
	// goalGather starts gathering from the resource node goal.target.
	goalGather
	// goalStation opens the make menu at goal.station (for goal.with, if they used an item on it).
	goalStation
	// goalTalk starts a conversation with the NPC goal.target.
	goalTalk
	// goalUseOn uses the item goal.with on goal.target, for a quest (quests.go).
	goalUseOn
)

// goal is what a player is walking to, to use when they get there.
type goal struct {
	kind    goalKind
	bank    int
	target  EntityID
	station stationRef
	with    *item.Def
}

// approach uses g now if the player is within reach of at (stopping them if they're walking), or
// walks them to at and uses it on arrival. A resource node or a station is walked to StandM from it,
// on the player's side, rather than into it.
func (r *Region) approach(e *entity, g goal, at navmesh.Vec3) {
	if r.inReach(e, at) {
		e.goal, e.pendingMove = goal{}, false
		if e.moving {
			e.pos, _ = e.positionAt(r.tick, r.cfg.TickHz)
			r.stop(e, true)
		}
		r.use(e, g)
		return
	}
	e.goal = g
	if !e.pendingMove {
		e.pendingMove = true
		r.pending = append(r.pending, e.id)
	}
	e.moveTarget = at
	if g.kind == goalGather || g.kind == goalStation || g.kind == goalUseOn || g.kind == goalTalk {
		e.moveTarget = r.standPoint(e, at)
	}
}

func (r *Region) inReach(e *entity, at navmesh.Vec3) bool {
	return e.pos.DistSq(at) <= r.cfg.Reach*r.cfg.Reach
}

// arrived is called when a player's walk ends (or a click didn't move them): if they were walking to
// something, they use it if they reached it, or are told they couldn't.
func (r *Region) arrived(e *entity) {
	g := e.goal
	if g.kind == goalNone {
		return
	}
	e.goal = goal{}
	at, ok := r.goalPos(e, g)
	switch {
	case g.kind == goalGather && !r.inReach(e, at):
		r.endGathering(e, proto.GatherMessage{Note: proto.GatherNoteCantReach, NodeID: r.get(g.target).typeID})
	case g.kind == goalStation && !r.inReach(e, at):
		r.makeMessage(e, proto.MakeMessage{Note: proto.MakeNoteCantReach})
	case g.kind == goalTalk && (!ok || !r.inReach(e, at)):
		r.dialogueMessage(e, proto.DialogueMessage{Note: proto.DialogueNoteCantReach})
	case !ok:
		r.refuseItem(e, proto.ItemRefused{Reason: proto.ItemRefusalGone})
	case !r.inReach(e, at):
		r.refuseItem(e, proto.ItemRefused{Reason: proto.ItemRefusalCantReach})
	default:
		r.use(e, g)
	}
}

// goalPos is where a goal's target is, and false if it's gone.
func (r *Region) goalPos(e *entity, g goal) (navmesh.Vec3, bool) {
	switch g.kind {
	case goalBank:
		return r.banks[g.bank], true
	case goalTake:
		if t := r.get(g.target); t != nil && t.kind == proto.EntityKindGroundItem && t.owner == e.key {
			return t.pos, true
		}
	case goalGather:
		if n := r.get(g.target); n != nil && n.node != nil {
			return n.pos, true
		}
	case goalStation:
		return r.stationPos(g.station.kind, g.station.index)
	case goalTalk:
		if n := r.get(g.target); n != nil && n.npc != nil {
			return n.pos, true
		}
	case goalUseOn:
		if t := r.get(g.target); t != nil {
			return t.pos, true
		}
	}
	return navmesh.Vec3{}, false
}

// use does a goal the player is in reach of.
func (r *Region) use(e *entity, g goal) {
	switch g.kind {
	case goalBank:
		r.openBank(e, g.bank)
	case goalTake:
		r.take(e, g.target)
	case goalGather:
		r.startGathering(e, r.get(g.target))
	case goalStation:
		r.openMenu(e, g.station, g.with)
	case goalTalk:
		r.startTalk(e, r.get(g.target))
	case goalUseOn:
		r.useOn(e, g)
	}
}

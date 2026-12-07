package region

import (
	"errors"
	"fmt"
	"math"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/gather"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/navmesh"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// Gathering (docs/architecture/world-server.md, "Gathering"; the rules are docs/design/skills.md).
//
// Resource nodes are entities of kind resource_node, made from the region file's markers when the
// region starts. Each has its type from data/nodes/, how many more successes it gives, and the tick
// it comes back if it's used up. A player who sends gather walks up to the node like to anything
// else they use (approach, with goalGather, in interact.go), then attempts every AttemptTicks
// (gatherNode set, gathering true) until their inventory is full, the node is used up, or they move,
// gather elsewhere, or use an item, a bank or an item on the ground.

// nodeState is a resource node's part of an entity.
type nodeState struct {
	def *gather.Node
	// left is how many more successes it gives. 0: used up until back.
	left int
	back uint32
}

// spawnNodes makes an entity for every resource node marker.
func (r *Region) spawnNodes(rf *navmesh.Region) error {
	if len(rf.ResourceNodes) > 0 && r.cfg.Nodes == nil {
		return fmt.Errorf("region %s: resource nodes but no node data", rf.ID)
	}
	for i, m := range rf.ResourceNodes {
		def := r.cfg.Nodes.Get(m.NodeID)
		if def == nil {
			return fmt.Errorf("region %s: resource_nodes[%d] is unknown node %q", rf.ID, i, m.NodeID)
		}
		e := r.alloc()
		e.kind = proto.EntityKindResourceNode
		e.typeID = def.ID
		e.pos = dequantise(quantise(m.Pos))
		e.node = &nodeState{def: def, left: r.yield(def)}
		r.nodes = append(r.nodes, e.id)
		r.grid.insert(r, e)
	}
	return nil
}

func (r *Region) yield(def *gather.Node) int {
	return def.YieldMin + r.rng.IntN(def.YieldMax-def.YieldMin+1)
}

// gatherIntent handles gather: the entity must be a node within click range. It replaces whatever
// the player was doing, and walks them to the node unless they're already in reach.
func (r *Region) gatherIntent(e *entity, m *proto.Gather) {
	if !e.moveTokens.take(r.cfg.MoveLimit, r.tick, r.ticksPerMinute) {
		r.Stats.MoveRateLimited++
		r.invalid(e)
		return
	}
	n := r.get(EntityID(m.Entity))
	if n == nil || n.node == nil || n.pos.Dist(e.pos) > r.cfg.MaxClickDistance {
		r.Stats.GatherInvalid++
		r.invalid(e)
		return
	}
	r.stopGathering(e)
	r.approach(e, goal{kind: goalGather, target: n.id}, n.pos)
}

// standPoint is where a player walks to gather from a node at: StandM from it, on their side.
func (r *Region) standPoint(e *entity, at navmesh.Vec3) navmesh.Vec3 {
	dx, dz := e.pos.X-at.X, e.pos.Z-at.Z
	d := math.Hypot(dx, dz)
	if d < 1e-6 {
		dx, dz, d = 0, 1, 1
	}
	return navmesh.Vec3{X: at.X + dx/d*r.cfg.StandM, Y: at.Y, Z: at.Z + dz/d*r.cfg.StandM}
}

// gather runs after movement each tick: used-up nodes that are due come back, and players whose
// attempt is due make it. (Players start when their walk ends, in arrived.)
func (r *Region) gather() {
	for _, id := range r.nodes {
		n := r.get(id)
		if n.node.left == 0 && r.tick >= n.node.back {
			n.node.left = r.yield(n.node.def)
			r.mNode = proto.NodeState{Entity: uint32(n.id)}
			r.broadcast(n, &r.mNode)
		}
	}
	for i := range r.ents {
		e := &r.ents[i]
		if e.id == 0 || !e.gathering || r.tick < e.nextAttempt {
			continue
		}
		r.attempt(e, r.get(e.gatherNode))
	}
}

// startGathering: the player is in reach of node n. If everything is in order they start, and their
// first attempt comes AttemptTicks later.
func (r *Region) startGathering(e, n *entity) {
	speed, tool, ok := r.canGather(e, n)
	if !ok {
		return
	}
	e.gatherNode, e.gathering = n.id, true
	e.nextAttempt = r.tick + n.node.def.AttemptTicks(speed, r.cfg.TickHz)
	r.Stats.GatherStarted++
	r.showGathering(e, tool)
}

// showGathering tells everyone who can see e that they're gathering, with tool (an item id, "" by
// hand) in their hand: when they start, and again when the tool they gather with changes.
func (r *Region) showGathering(e *entity, tool string) {
	e.gatherTool = tool
	r.mGatherStarted = proto.GatherStarted{Entity: uint32(e.id), Node: uint32(e.gatherNode), ToolID: tool}
	r.broadcast(e, &r.mGatherStarted)
}

// canGather checks the node, the player's level, their tools and their inventory, and returns the
// speed_pct they'd gather at and the tool they'd use: their tool's speed and id, or 100 and "" by
// hand for a node that needs no tool. If something's wrong it ends their gathering with a message
// saying what.
func (r *Region) canGather(e, n *entity) (int, string, bool) {
	def := n.node.def
	msg := proto.GatherMessage{NodeID: def.ID}
	level := e.skills.Level(def.Skill)
	var tools gather.Tools
	if !def.NoTool {
		tools = gather.BestTool(def, &e.items, level)
	}
	switch {
	case n.node.left == 0:
		msg.Note = proto.GatherNoteDepleted
	case level < def.Level:
		msg.Note, msg.Skill, msg.Level = proto.GatherNoteLevelTooLow, def.SkillID, uint8(def.Level)
	case def.NoTool || tools.Use != nil:
		if !gather.Fits(def, &e.items) {
			msg.Note = proto.GatherNoteInventoryFull
			break
		}
		if def.NoTool {
			return 100, "", true
		}
		return tools.Use.Tool.SpeedPct, tools.Use.ID, true
	case tools.TooWeak != nil:
		msg.Note, msg.ItemID = proto.GatherNoteToolTier, tools.TooWeak.ID
	case tools.TooHigh != nil:
		msg.Note, msg.ItemID = proto.GatherNoteToolLevel, tools.TooHigh.ID
		msg.Skill, msg.Level = def.SkillID, uint8(tools.TooHigh.Tool.Level)
	default:
		msg.Note = proto.GatherNoteNoTool
	}
	r.endGathering(e, msg)
	return 0, "", false
}

// attempt is one gathering attempt. Everything is checked again first: the tools or inventory may
// have changed, or another player may have used the node up.
func (r *Region) attempt(e, n *entity) {
	speed, tool, ok := r.canGather(e, n)
	if !ok {
		return
	}
	if tool != e.gatherTool {
		r.showGathering(e, tool) // a better tool picked up, or the one in use dropped
	}
	def := n.node.def
	r.Stats.GatherAttempts++
	e.nextAttempt = r.tick + def.AttemptTicks(speed, r.cfg.TickHz)
	if r.rng.IntN(10_000) >= def.ChanceBP(e.skills.Level(def.Skill)) {
		return
	}
	give := def.Pick(r.rng.IntN(def.TotalWeight))
	if err := e.items.Add(give.Def, give.Qty, item.ReasonGather, r.cfg.Ledger); err != nil {
		if !errors.Is(err, item.ErrNoRoom) {
			panic(fmt.Errorf("region: gathering %s: %w", give.Def.ID, err)) // data/ is checked: a bug
		}
		// Another of the node's finds would have fitted, but not this one.
		r.endGathering(e, proto.GatherMessage{Note: proto.GatherNoteInventoryFull, NodeID: def.ID})
		return
	}
	r.Stats.GatherSuccesses++
	inv, equip := e.items.TakeDirty()
	r.sendItems(e, inv, equip, false)
	r.grantXP(e, def.Skill, def.XP)
	if n.node.left--; n.node.left == 0 {
		r.deplete(n)
	} else if !gather.Fits(def, &e.items) {
		r.endGathering(e, proto.GatherMessage{Note: proto.GatherNoteInventoryFull, NodeID: def.ID})
	}
}

// deplete uses node n up: everyone who can see it is told, and everyone gathering from it stops.
// Players still walking to it find out when they get there.
func (r *Region) deplete(n *entity) {
	n.node.back = r.tick + n.node.def.RespawnTicks(r.cfg.TickHz)
	r.Stats.NodesDepleted++
	r.mNode = proto.NodeState{Entity: uint32(n.id), Depleted: true}
	r.broadcast(n, &r.mNode)
	for i := range r.ents {
		if e := &r.ents[i]; e.id != 0 && e.gathering && e.gatherNode == n.id {
			r.endGathering(e, proto.GatherMessage{Note: proto.GatherNoteDepleted, NodeID: n.typeID})
		}
	}
}

// endGathering stops the player gathering and tells them why.
func (r *Region) endGathering(e *entity, msg proto.GatherMessage) {
	r.stopGathering(e)
	r.mGatherMsg = msg
	e.out = mustAppend(e.out, &r.mGatherMsg)
}

// stopGathering stops the player gathering (or walking to gather), quietly: they moved or did
// something else. Everyone who saw them start sees them stop.
func (r *Region) stopGathering(e *entity) {
	if e.gathering {
		r.mGatherStopped = proto.GatherStopped{Entity: uint32(e.id)}
		r.broadcast(e, &r.mGatherStopped)
	}
	if e.goal.kind == goalGather {
		e.goal = goal{}
	}
	e.gatherNode, e.gathering, e.nextAttempt, e.gatherTool = 0, false, 0, ""
}

// sendNodeEnter follows a node's entity_enter with node_state if it's used up.
func (r *Region) sendNodeEnter(to, n *entity) {
	if n.node.left == 0 {
		r.mNode = proto.NodeState{Entity: uint32(n.id), Depleted: true}
		to.out = mustAppend(to.out, &r.mNode)
	}
}

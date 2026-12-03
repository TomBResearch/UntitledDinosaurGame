package region

import (
	"errors"
	"fmt"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/navmesh"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/recipe"
)

// Making things at stations (docs/architecture/world-server.md, "Cooking"; the rules are
// docs/design/skills.md): cooking at camp fires, Weapon-Crafting at knapping
// stones, and any other station in data/stations.json.
//
// Stations are fixed points from the region file, numbered per kind in scene-tree order. A player
// who sends station_use walks up to one like to anything else (goalStation, in interact.go), and
// once in reach is sent make_menu: the recipes there they have the inputs for. The menu stays open
// (entity.menu) until they do something else. make then makes one of those recipes: an action every
// ActionTicks (entity.making) until they've made as many as they asked for, the inputs run out, or
// they do something else. Each action uses up the inputs and gives the outputs and XP, or, if it
// fails (burnt food), the fail outputs and no XP.

// stationRef names one station in the region: its kind and its index among that kind.
type stationRef struct {
	kind  proto.StationKind
	index int
	set   bool
}

// stationPos is where a station is, and false if the region has no such station.
func (r *Region) stationPos(kind proto.StationKind, index int) (navmesh.Vec3, bool) {
	if int(kind) < len(r.stations) && index >= 0 && index < len(r.stations[kind]) {
		return r.stations[kind][index], true
	}
	return navmesh.Vec3{}, false
}

// stationIntent handles station_use: the station must exist and be within click range, and an item
// used on it must be in the slot named and have the use option. It replaces whatever the player was
// doing, and walks them to the station unless they're already in reach.
func (r *Region) stationIntent(e *entity, m *proto.StationUse) {
	if !e.itemTokens.take(r.cfg.ItemLimit, r.tick, r.ticksPerMinute) {
		r.Stats.ItemRateLimited++
		r.invalid(e)
		return
	}
	at, ok := r.stationPos(m.Station, int(m.Index))
	var with *item.Def
	if m.ItemID != "" {
		st := e.items.Inventory(int(m.Slot))
		if st.Empty() || st.Def.ID != m.ItemID || !st.Def.Has(item.OptionUse) {
			ok = false
		}
		with = st.Def
	}
	if !ok || at.Dist(e.pos) > r.cfg.MaxClickDistance {
		r.Stats.ItemInvalid++
		r.invalid(e)
		return
	}
	r.interrupt(e)
	r.approach(e, goal{kind: goalStation, station: stationRef{kind: m.Station, index: int(m.Index), set: true}, with: with}, at)
}

// openMenu: the player is in reach of a station. They're sent the recipes there they have the inputs
// for (only those using `with`, if they used an item on it), or told there's nothing to make.
func (r *Region) openMenu(e *entity, at stationRef, with *item.Def) {
	r.mMenu = proto.MakeMenu{Station: at.kind, Index: uint8(at.index), Recipes: r.mMenu.Recipes[:0]}
	if r.cfg.Recipes != nil {
		for _, rc := range r.cfg.Recipes.All() {
			if rc.Station.Index == int(at.kind) && (with == nil || rc.Uses(with)) && e.items.HasAll(rc.Inputs) {
				r.mMenu.Recipes = append(r.mMenu.Recipes, rc.ID)
			}
		}
	}
	if len(r.mMenu.Recipes) == 0 {
		r.makeMessage(e, proto.MakeMessage{Note: proto.MakeNoteNothingToMake})
		return
	}
	e.menu = at
	r.Stats.MakeMenus++
	e.out = mustAppend(e.out, &r.mMenu)
}

// makeIntent handles make: the recipe must exist and the count be above 0 (or it's invalid). The
// player must still be at the station whose menu they were sent, have the level and the inputs;
// otherwise they're told why.
func (r *Region) makeIntent(e *entity, m *proto.Make) {
	if !e.itemTokens.take(r.cfg.ItemLimit, r.tick, r.ticksPerMinute) {
		r.Stats.ItemRateLimited++
		r.invalid(e)
		return
	}
	var rc *recipe.Recipe
	if r.cfg.Recipes != nil {
		rc = r.cfg.Recipes.Get(m.Recipe)
	}
	if rc == nil || m.Count == 0 {
		r.Stats.ItemInvalid++
		r.invalid(e)
		return
	}
	r.stopMaking(e)
	msg := proto.MakeMessage{Recipe: rc.ID}
	at, ok := r.stationPos(e.menu.kind, e.menu.index)
	switch {
	case !e.menu.set || rc.Station.Index != int(e.menu.kind) || !ok || !r.inReach(e, at):
		msg.Note = proto.MakeNoteCantReach
	case e.skills.Level(rc.Skill) < rc.Level:
		msg.Note, msg.Skill, msg.Level = proto.MakeNoteLevelTooLow, rc.SkillID, uint8(rc.Level)
	case !e.items.HasAll(rc.Inputs):
		msg.Note, msg.Recipe = proto.MakeNoteNothingToMake, ""
	default:
		e.making, e.makeLeft = rc, m.Count
		e.nextMake = r.tick + rc.ActionTicks(r.cfg.TickHz)
		r.Stats.MakeStarted++
		r.mMakeStarted = proto.MakeStarted{Entity: uint32(e.id), Station: e.menu.kind, Index: uint8(e.menu.index), Recipe: rc.ID}
		r.broadcast(e, &r.mMakeStarted)
		return
	}
	r.makeMessage(e, msg)
}

// makeTick runs after gathering each tick: players whose next action is due make it.
func (r *Region) makeTick() {
	for i := range r.ents {
		if e := &r.ents[i]; e.id != 0 && e.making != nil && r.tick >= e.nextMake {
			r.makeOne(e)
		}
	}
}

// makeOne is one action. The inputs are checked again first: the player may have dropped or banked
// them since.
func (r *Region) makeOne(e *entity) {
	rc := e.making
	if !e.items.HasAll(rc.Inputs) {
		r.stopMaking(e)
		return
	}
	failed := rc.CanFail && r.rng.IntN(10_000) < rc.FailBP(e.skills.Level(rc.Skill))
	outs, note := rc.Outputs, proto.MakeNoteMade
	if failed {
		outs, note = rc.FailOutputs, proto.MakeNoteFailed
	}
	if err := e.items.Make(rc.Inputs, outs, item.ReasonMake, r.cfg.Ledger); err != nil {
		if !errors.Is(err, item.ErrNoRoom) {
			panic(fmt.Errorf("region: making %s: %w", rc.ID, err)) // inputs were checked, data/ is checked: a bug
		}
		r.stopMaking(e)
		r.makeMessage(e, proto.MakeMessage{Note: proto.MakeNoteInventoryFull, Recipe: rc.ID})
		return
	}
	inv, equip := e.items.TakeDirty()
	r.sendItems(e, inv, equip, false)
	r.makeMessage(e, proto.MakeMessage{Note: note, Recipe: rc.ID})
	if failed {
		r.Stats.MakeFailed++
	} else {
		r.Stats.Made++
		r.grantXP(e, rc.Skill, rc.XP)
	}
	if e.makeLeft--; e.makeLeft == 0 || !e.items.HasAll(rc.Inputs) {
		r.stopMaking(e)
		return
	}
	e.nextMake += rc.ActionTicks(r.cfg.TickHz)
}

func (r *Region) makeMessage(e *entity, m proto.MakeMessage) {
	r.mMakeMsg = m
	e.out = mustAppend(e.out, &r.mMakeMsg)
}

// stopMaking stops the player making things, quietly. Everyone who saw them start sees them stop.
func (r *Region) stopMaking(e *entity) {
	if e.making != nil {
		r.mMakeStopped = proto.MakeStopped{Entity: uint32(e.id)}
		r.broadcast(e, &r.mMakeStopped)
	}
	e.making, e.makeLeft, e.nextMake = nil, 0, 0
}

// interrupt stops whatever the player was doing at a node or a station, and walking up to one: they
// moved, or used something else. Their make menu closes.
func (r *Region) interrupt(e *entity) {
	r.stopGathering(e)
	r.stopMaking(e)
	if e.goal.kind == goalStation {
		e.goal = goal{}
	}
	e.menu = stationRef{}
}

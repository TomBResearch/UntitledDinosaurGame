package region

import (
	"strconv"
	"strings"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/quest"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/shape"
)

// Dev commands: chat lines starting with "::" from dev players, when Config.DevCommands is on
// (cmd/world -dev-commands). They're aids for trying features locally before the features that drive
// them exist, never staff tools: a saved character (a real join ticket) can't use them, whatever the
// setting, and dev players are never saved, so nothing they do lasts. A command line isn't chat:
// nobody hears it. Unknown or malformed commands do nothing.
//
//	::xp <skill id|all> <amount>   grant XP (e.g. "::xp lumberjacking 500")
//	::hp <amount>                  set your HP, 1 to your maximum (e.g. "::hp 5", to try dying)
//	::lucky                        the next creature whose loot is yours drops its rarest drop
//	::item <item id> [qty]         put items in your inventory (1 by default), as far as they fit
//	::shape <circle|cone|line|ring> [warn ms]
//	                               a ground shape you're standing in, landing after the minimum warning
//	                               (or longer) for devShapeDamage, from nobody: practice dashing out
//	::npc <npc id>                 an NPC of that type (data/npcs/) 1.5 m north of you, to talk to
//	::quest start <id>             start a quest, if you meet its requirements
//	::quest stage <id> <n|done>    move a quest you're on forward to stage n, or finish it
//	::quest talk <npc> [option]    as if you'd talked to an NPC (and picked an option)

// devCommand runs a dev command line (without its "::"). It reports whether the line was one.
func (r *Region) devCommand(e *entity, text []rune) bool {
	if !r.cfg.DevCommands || e.character != "" || len(text) < 2 || text[0] != ':' || text[1] != ':' {
		return false
	}
	args := strings.Fields(string(text[2:]))
	if len(args) == 3 && args[0] == "xp" {
		amount, err := strconv.ParseInt(args[2], 10, 64)
		if err != nil || amount < 1 {
			return true
		}
		if args[1] == "all" {
			for i := range r.cfg.Skills.Len() {
				r.grantXP(e, i, amount)
			}
		} else if i, ok := r.cfg.Skills.Index(args[1]); ok {
			r.grantXP(e, i, amount)
		}
	}
	if len(args) == 2 && args[0] == "hp" && !e.dead {
		hp, err := strconv.ParseInt(args[1], 10, 32)
		if err != nil || hp < 1 {
			return true
		}
		e.hp = int32(min(hp, int64(e.maxHP)))
		r.mHPChanged = proto.HPChanged{Entity: uint32(e.id), HP: hpFraction(e)}
		r.broadcast(e, &r.mHPChanged)
		r.sendOwnHP(e)
	}
	if (len(args) == 2 || len(args) == 3) && args[0] == "item" {
		r.devItem(e, args[1:])
	}
	if len(args) == 1 && args[0] == "lucky" {
		e.devLucky = true
	}
	if len(args) == 2 && args[0] == "npc" {
		r.devNPC(e, args[1])
	}
	if (len(args) == 2 || len(args) == 3) && args[0] == "shape" && !e.dead {
		r.devShape(e, args[1:])
	}
	if len(args) >= 3 && args[0] == "quest" {
		r.devQuest(e, args[1:])
	}
	return true
}

// devItem runs "::item <item id> [qty]": the items go in the inventory (ReasonDev, through the
// ledger like any item), one at a time for items that don't stack, until it's full.
func (r *Region) devItem(e *entity, args []string) {
	if r.cfg.Items == nil {
		return
	}
	d := r.cfg.Items.Get(args[0])
	qty := int64(1)
	if len(args) == 2 {
		var err error
		if qty, err = strconv.ParseInt(args[1], 10, 32); err != nil || qty < 1 {
			return
		}
	}
	if d == nil {
		return
	}
	if d.Stackable {
		_ = e.items.Add(d, int32(qty), item.ReasonDev, r.cfg.Ledger) // no room: nothing
	} else {
		for range min(qty, item.InventorySize) {
			if e.items.Add(d, 1, item.ReasonDev, r.cfg.Ledger) != nil {
				break
			}
		}
	}
	inv, equip := e.items.TakeDirty()
	r.sendItems(e, inv, equip, false)
}

// devQuest runs "::quest start|stage|talk ...".
func (r *Region) devQuest(e *entity, args []string) {
	switch {
	case args[0] == "start" && len(args) == 2:
		r.QuestStart(e.id, args[1])
	case args[0] == "stage" && len(args) == 3:
		stage := quest.Done
		if args[2] != "done" {
			n, err := strconv.Atoi(args[2])
			if err != nil {
				return
			}
			stage = n
		}
		r.QuestSetStage(e.id, args[1], stage)
	case args[0] == "talk" && (len(args) == 2 || len(args) == 3):
		option := ""
		if len(args) == 3 {
			option = args[2]
		}
		r.QuestTalked(e.id, args[1], option)
	}
}

// The "::shape" dev command's shapes. They're a dev aid, not content: real attacks' shapes come from
// their creatures' data.
const (
	devShapeDamage = 10
	devCircleM     = 3.0
	devConeM       = 5.0
	devConeDeg     = 90
	devLineM       = 8.0
	devLineWidthM  = 2.0
	devRingInnerM  = 2.0
	devRingM       = 5.0
)

// devShape casts a dev shape that player e is standing in, facing +X: a circle round them, a cone and
// a line from 2 m behind them, and a ring centred 3.5 m behind them, so they're in its band.
func (r *Region) devShape(e *entity, args []string) {
	kind, ok := shape.Parse(args[0])
	if !ok {
		return
	}
	warn := r.cfg.Abilities.MinWarnTicks
	if len(args) == 2 {
		ms, err := strconv.Atoi(args[1])
		if err != nil || ms < 0 || ms > 60_000 {
			return
		}
		warn = max(warn, uint32((ms*r.cfg.TickHz+999)/1000))
	}
	p := r.here(e)
	s := shape.Shape{Kind: kind, Origin: p}
	switch kind {
	case shape.Circle:
		s.Radius = devCircleM
	case shape.Cone:
		s.Origin.X -= 2
		s.Radius, s.AngleDeg = devConeM, devConeDeg
	case shape.Line:
		s.Origin.X -= 2
		s.Length, s.Width = devLineM, devLineWidthM
	case shape.Ring:
		s.Origin.X -= (devRingInnerM + devRingM) / 2
		s.Radius, s.Inner = devRingM, devRingInnerM
	}
	_, _ = r.castShape(e, 0, "", s, warn, devShapeDamage) // valid by construction
}

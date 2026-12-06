package region

import (
	"math"
	"time"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/platform"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/staff"
)

// Staff actions (docs/architecture/world-server.md, "Staff actions"): the staff menu, mute, kick,
// teleport and viewing items. The region decides none of them. It hands each one to the staff Desk
// (Config.Staff), which checks both players' fresh roles with the account platform, saves a mute
// and audits the attempt off the tick; the decision comes back through the inbox (InputStaff), and
// only then does the region act on it, on whoever is still here.

// StaffDesk decides staff actions without blocking the tick: Submit queues the request (false: the
// queue is full) and the decision arrives later through req.Reply. staff.Desk is one; staff.Inline
// decides at once, for tests.
type StaffDesk interface {
	Submit(req staff.Request) bool
}

// staffIntent hands a staff intent to the desk. Over the rate limit it's invalid, and not audited:
// that's what keeps a flood off the platform and the database.
func (r *Region) staffIntent(e *entity, msg proto.Message) {
	if !e.staffTokens.take(r.cfg.StaffLimit, r.tick, r.ticksPerMinute) {
		r.Stats.StaffRateLimited++
		r.invalid(e)
		return
	}
	req := staff.Request{Actor: r.person(e), ActorDead: e.dead}
	var target uint32
	switch m := msg.(type) {
	case *proto.StaffOpen:
		req.Action, target = staff.Open, m.Entity
	case *proto.StaffMute:
		req.Action, req.Length, target = staff.Mute, m.Length, m.Entity
		if m.Length == proto.MuteLengthUnmute {
			req.Action = staff.Unmute
		}
	case *proto.StaffKick:
		req.Action, target = staff.Kick, m.Entity
	case *proto.StaffTeleport:
		req.Action, target = staff.Teleport, m.Entity
	case *proto.StaffViewItems:
		req.Action, target = staff.ViewItems, m.Entity
	}
	if t := r.get(EntityID(target)); t != nil && t.kind == proto.EntityKindPlayer {
		req.Target, req.Found = r.person(t), true
	}
	r.Stats.StaffAsked++
	if r.cfg.Staff == nil {
		r.staffResult(e, req.Action, proto.StaffOutcomeUnavailable, req.Target.Name, req.Length)
		return
	}
	inbox := r.inbox
	req.Reply = func(d staff.Decision) {
		select {
		case inbox <- Input{Kind: InputStaff, Staff: &d}:
		default: // the region is drowning; the actor can ask again
		}
	}
	if !r.cfg.Staff.Submit(req) {
		r.staffResult(e, req.Action, proto.StaffOutcomeUnavailable, req.Target.Name, req.Length)
	}
}

// person is a player as a staff request names them.
func (r *Region) person(e *entity) staff.Person {
	p := staff.Person{Session: uint64(e.session), Name: e.name, Account: e.account}
	if int(e.role) < len(platform.Roles) {
		p.Role = platform.Roles[e.role]
	}
	return p
}

// staffDecided acts on the desk's decision: for whoever is still here (by session: entity ids are
// reused), the actor gets the answer and a done action happens.
func (r *Region) staffDecided(d *staff.Decision) {
	var actor, target *entity
	if id, ok := r.sessions[SessionID(d.Actor.Session)]; ok {
		actor = r.get(id)
	}
	if d.Found {
		if id, ok := r.sessions[SessionID(d.Target.Session)]; ok {
			target = r.get(id)
		}
	}
	outcome := d.Outcome
	if d.Done() {
		r.Stats.StaffDone++
		outcome = r.staffDo(d, actor, target)
	} else {
		r.Stats.StaffRefused++
	}
	if actor == nil {
		return
	}
	if outcome == proto.StaffOutcomeDone && (d.Action == staff.Open || d.Action == staff.ViewItems) {
		return // the panel or the items were the answer
	}
	r.staffResult(actor, d.Action, outcome, d.Target.Name, d.Length)
}

// staffDo carries out an allowed action, and says how it went: gone if the target (or, to teleport,
// the actor) has left the region since it was asked. A mute is already saved on the account by then,
// so it holds from their next join even if they've gone.
func (r *Region) staffDo(d *staff.Decision, actor, target *entity) proto.StaffOutcome {
	switch d.Action {
	case staff.Mute, staff.Unmute:
		if target == nil {
			if d.Target.Account != "" {
				return proto.StaffOutcomeDone // saved: it holds from their next join
			}
			return proto.StaffOutcomeGone
		}
		note := proto.MuteNoteMuted
		if d.Action == staff.Unmute {
			note = proto.MuteNoteUnmuted
			target.mutePermanent, target.muteEnds = false, 0
		} else {
			r.setMute(target, d.MutePermanent, d.MuteFor)
		}
		r.sendMute(target, note)
		return proto.StaffOutcomeDone
	}
	if target == nil {
		return proto.StaffOutcomeGone
	}
	switch d.Action {
	case staff.Open:
		if actor != nil {
			r.mStaffPanel = proto.StaffPanel{Entity: uint32(target.id), Name: target.name, Role: target.role}
			r.mStaffPanel.Muted, r.mStaffPanel.MutePermanent, r.mStaffPanel.MuteSeconds = r.muteLeft(target)
			actor.out = mustAppend(actor.out, &r.mStaffPanel)
		}
	case staff.Kick:
		r.Stats.Kicked++
		r.drop(target, DisconnectKicked)
	case staff.Teleport:
		if actor == nil {
			return proto.StaffOutcomeGone
		}
		if actor.dead {
			return proto.StaffOutcomeDead
		}
		r.teleport(actor, target)
	case staff.ViewItems:
		if actor != nil {
			r.sendStaffItems(actor, target)
		}
	}
	return proto.StaffOutcomeDone
}

func (r *Region) staffResult(e *entity, a staff.Action, o proto.StaffOutcome, name string, l proto.MuteLength) {
	if a != staff.Mute {
		l = 0
	}
	r.mStaffResult = proto.StaffResult{Action: a.Proto(), Outcome: o, Name: name, Length: l}
	e.out = mustAppend(e.out, &r.mStaffResult)
}

// teleport puts e where t stands: it stops whatever e was doing, as a click would, and everyone who
// could see it sees it stop there (a long way off, clients snap rather than slide). The interest
// grid moves it at the end of the tick.
func (r *Region) teleport(e, t *entity) {
	r.interrupt(e)
	r.setTarget(e, 0)
	r.closeBank(e)
	if e.talk.npc != 0 {
		r.endTalk(e, true)
	}
	e.goal, e.pendingMove = goal{}, false
	e.lungeUntil = 0
	e.pos = t.pos
	r.stop(e, true)
	r.Stats.Teleports++
}

// sendStaffItems sends to staff the target's inventory, equipment and bank, read-only.
func (r *Region) sendStaffItems(to, t *entity) {
	m := &r.mStaffItems
	*m = proto.StaffItems{Entity: uint32(t.id), Name: t.name, Inventory: m.Inventory[:0], Equipment: m.Equipment[:0], Bank: m.Bank[:0]}
	for i := range item.InventorySize {
		if st := t.items.Inventory(i); !st.Empty() {
			m.Inventory = append(m.Inventory, proto.InventorySlot{Slot: uint8(i), ItemID: st.Def.ID, Qty: uint32(st.Qty)})
		}
	}
	for s := range item.Slot(item.NumSlots) {
		if st := t.items.Equipped(s); !st.Empty() {
			m.Equipment = append(m.Equipment, proto.EquipmentSlot{Slot: proto.EquipSlot(s), ItemID: st.Def.ID, Qty: uint32(st.Qty)})
		}
	}
	for i := range t.bank.Len() {
		if st := t.bank.Slot(i); !st.Empty() {
			m.Bank = append(m.Bank, proto.BankSlot{Slot: uint16(i), ItemID: st.Def.ID, Qty: uint32(st.Qty)})
		}
	}
	to.out = mustAppend(to.out, m)
}

// setMute mutes e for d (or for good), from this tick.
func (r *Region) setMute(e *entity, permanent bool, d time.Duration) {
	e.mutePermanent = permanent
	e.muteEnds = 0
	if !permanent {
		ticks := math.Ceil(d.Seconds() * float64(r.cfg.TickHz))
		e.muteEnds = uint32(min(float64(r.tick)+ticks, math.MaxUint32))
	}
}

// muted reports whether e's chat is refused now.
func (r *Region) muted(e *entity) bool { return e.mutePermanent || r.tick < e.muteEnds }

// muteLeft is e's mute as staff_panel and mute_state send it: muted, permanent, and the seconds left.
func (r *Region) muteLeft(e *entity) (bool, bool, uint32) {
	if !r.muted(e) {
		return false, false, 0
	}
	if e.mutePermanent {
		return true, true, 0
	}
	hz := uint32(r.cfg.TickHz)
	return true, false, (e.muteEnds - r.tick + hz - 1) / hz
}

// sendMute tells e about their mute.
func (r *Region) sendMute(e *entity, note proto.MuteNote) {
	_, permanent, secs := r.muteLeft(e)
	r.mMute = proto.MuteState{Note: note, Permanent: permanent, Seconds: secs}
	e.out = mustAppend(e.out, &r.mMute)
}

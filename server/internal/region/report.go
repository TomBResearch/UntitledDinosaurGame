package region

import (
	"time"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/chat"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/report"
)

// Reports (docs/architecture/security.md, "Reports"): a player reports another, from the right-click
// menu or a name in the chat box. The region checks what only it knows: that the target is a real
// character (a player here, or the speaker of a chat line the reporter was sent) and isn't the
// reporter. Then it copies the reporter's last chat lines and hands the report to the report Desk
// (Config.Reports), which keeps the hourly limit and sends it to the account platform off the tick;
// the answer comes back through the inbox (InputReport) and the reporter is told.

// ReportDesk sends reports without blocking the tick: Submit queues the request (false: the queue is
// full) and the decision arrives later through req.Reply. report.Desk is one; report.Inline decides
// at once, for tests.
type ReportDesk interface {
	Submit(req report.Request) bool
}

// heardLine is a chat line a player was sent.
type heardLine struct {
	tick uint32
	// speaker is who said it: their session, name and account ("" for a dev player).
	speaker SessionID
	name    string
	account string
	text    string
}

// heard is a player's last chat lines, a ring of fixed size. Held in memory only, while they're in
// the region; it goes when they do.
type heard struct {
	lines []heardLine
	next  int // where the next line goes
	full  bool
}

func newHeard(n int) *heard { return &heard{lines: make([]heardLine, n)} }

// add keeps a line, dropping the oldest once full. A nil heard keeps nothing.
func (h *heard) add(l heardLine) {
	if h == nil {
		return
	}
	h.lines[h.next] = l
	h.next++
	if h.next == len(h.lines) {
		h.next, h.full = 0, true
	}
}

// each calls f on every line kept, oldest first.
func (h *heard) each(f func(*heardLine)) {
	if h == nil {
		return
	}
	if h.full {
		for i := h.next; i < len(h.lines); i++ {
			f(&h.lines[i])
		}
	}
	for i := range h.next {
		f(&h.lines[i])
	}
}

// reportIntent handles report_player: the rate limit, the details, finding the target, refusing
// yourself, then the desk.
func (r *Region) reportIntent(e *entity, m *proto.ReportPlayer) {
	if !e.reportTokens.take(r.cfg.ReportLimit, r.tick, r.ticksPerMinute) {
		r.Stats.ReportRateLimited++
		r.invalid(e)
		return
	}
	details := chat.Clean(r.chatRunes[:0], m.Details)
	r.chatRunes = details
	if len(details) > r.cfg.ReportDetailsMaxChars || report.ReasonName(m.Reason) == "" {
		// A real client stops at the limit and offers only the platform's reasons.
		r.invalid(e)
		return
	}
	target, session, found := r.reportTarget(e, m)
	switch {
	case !found:
		r.Stats.ReportRefused++
		r.reportResult(e, proto.ReportOutcomeUnknown, m.Name)
		return
	case session == e.session || target.Name == e.name || (e.account != "" && target.Account == e.account):
		r.Stats.ReportRefused++
		r.reportResult(e, proto.ReportOutcomeYourself, m.Name)
		return
	}
	req := report.Request{
		Reporter: report.Person{Session: uint64(e.session), Name: e.name, Account: e.account},
		Target:   target,
		Reason:   m.Reason,
		Details:  string(details),
	}
	hz := time.Duration(r.cfg.TickHz)
	e.heard.each(func(l *heardLine) {
		req.Lines = append(req.Lines, report.Line{Ago: time.Duration(r.tick-l.tick) * time.Second / hz, Name: l.name, Text: l.text})
	})
	r.Stats.ReportAsked++
	if r.cfg.Reports == nil {
		r.reportResult(e, proto.ReportOutcomeFailed, m.Name)
		return
	}
	inbox := r.inbox
	req.Reply = func(d report.Decision) {
		select {
		case inbox <- Input{Kind: InputReport, Report: &d}:
		default: // the region is drowning; the reporter isn't told, but the report was decided
		}
	}
	if !r.cfg.Reports.Submit(req) {
		r.reportResult(e, proto.ReportOutcomeFailed, m.Name)
	}
}

// reportTarget finds who a report is about: the entity named, if it's still the player called that;
// otherwise the player here with that name; otherwise the speaker of the newest chat line the
// reporter was sent under that name (so someone who said something and left can still be reported).
// It returns them, their session (0 if they're no longer here and didn't say it from here), and
// whether they were found.
func (r *Region) reportTarget(e *entity, m *proto.ReportPlayer) (report.Person, SessionID, bool) {
	if m.Name == "" {
		return report.Person{}, 0, false
	}
	if t := r.get(EntityID(m.Entity)); t != nil && t.kind == proto.EntityKindPlayer && t.name == m.Name {
		return report.Person{Name: t.name, Account: t.account}, t.session, true
	}
	for _, id := range r.sessions {
		if t := r.get(id); t != nil && t.name == m.Name {
			return report.Person{Name: t.name, Account: t.account}, t.session, true
		}
	}
	var p report.Person
	var s SessionID
	found := false
	e.heard.each(func(l *heardLine) { // oldest first, so the newest line wins
		if l.name == m.Name {
			p, s, found = report.Person{Name: l.name, Account: l.account}, l.speaker, true
		}
	})
	return p, s, found
}

// reportDecided tells the reporter, if they're still here, what came of their report.
func (r *Region) reportDecided(d *report.Decision) {
	if d.Outcome == proto.ReportOutcomeSent {
		r.Stats.ReportSent++
	}
	id, ok := r.sessions[SessionID(d.Reporter.Session)]
	if !ok {
		return
	}
	if e := r.get(id); e != nil {
		r.reportResult(e, d.Outcome, d.Target.Name)
	}
}

func (r *Region) reportResult(e *entity, o proto.ReportOutcome, name string) {
	r.mReport = proto.ReportResult{Outcome: o, Name: name}
	e.out = mustAppend(e.out, &r.mReport)
}

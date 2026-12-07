// Package report sends players' reports to the account platform (docs/architecture/security.md,
// "Reports"): a player reports another from the right-click menu or a name in the chat box, and the
// platform keeps it, with the chat the reporter was sent, for staff to read in its admin tools.
//
// A region never sends one itself. It checks what only it knows (the target is a real character and
// isn't the reporter), copies the reporter's last chat lines, and hands the Desk a Request; the
// Decision comes back later through the request's Reply. The Desk keeps each reporter's hourly limit
// (reports.per_hour, like the platform's own limit for players) across the whole world, so leaving
// and joining again doesn't reset it, and POSTs the report to the platform's service API off the
// tick.
//
// Chat text is held only in memory, for as long as the request is queued, and goes nowhere but the
// platform: it's never logged (CLAUDE.md, "we don't log chat text"), and neither are the details.
//
// Decide is synchronous, so tests drive it directly (CLAUDE.md rule 5); Run is the worker goroutine
// cmd/world starts, so the tick never waits for the platform.
package report

import (
	"context"
	"crypto/sha1"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/platform"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// Reasons are the platform's report reasons, by the protocol's ReportReason.
var reasons = map[proto.ReportReason]string{
	proto.ReportReasonCheating:          "cheating",
	proto.ReportReasonHarassment:        "harassment",
	proto.ReportReasonOffensiveName:     "offensive_name",
	proto.ReportReasonInappropriateChat: "inappropriate_chat",
	proto.ReportReasonOther:             "other",
}

// ReasonName is the platform's name for a reason ("" for none).
func ReasonName(r proto.ReportReason) string { return reasons[r] }

// The platform's limits on a chat line (src/routes/service.ts), in characters.
const (
	maxUsername = 32
	maxText     = 500
)

// Person is a player in a report.
type Person struct {
	// Session is the reporter's connection (region.SessionID), which the region finds them by again
	// when the decision comes back. Unused for the target.
	Session uint64
	Name    string
	// Account is their platform account id, or "" for a dev player (dev tickets), who has none.
	Account string
}

// Line is one chat line the reporter was sent.
type Line struct {
	// Ago is how long before the report it was said.
	Ago  time.Duration
	Name string
	Text string
}

// Request is a report a player sent. The region fills it in on its tick.
type Request struct {
	Reporter Person
	Target   Person
	Reason   proto.ReportReason
	// Details are the reporter's own words, cleaned (chat.Clean) and within reports.details_max_chars.
	Details string
	// Lines are the last chat lines the reporter was sent, oldest first: theirs alone, which the
	// region copied for this request.
	Lines []Line
	// Reply gets the decision, once, from the Desk's goroutine (or straight away, for Inline). It must
	// not block: the region's is a send to its inbox.
	Reply func(Decision)
}

// Decision is the Desk's answer.
type Decision struct {
	Request
	Outcome proto.ReportOutcome
}

// DeskConfig is a Desk's settings.
type DeskConfig struct {
	// Sink files reports with the platform (platform.Reports). Nil: none can be sent, and every
	// report fails.
	Sink platform.ReportSink
	// World is the world's id, sent as the report's instanceId.
	World string
	// PerHour is how many reports a player may send in an hour (data/progression.json
	// reports.per_hour). Required.
	PerHour int
	// DevIDs gives dev players (no account) a made-up account id, derived from their name, so a dev
	// world's reports reach a stand-in platform (cmd/world's -dev-commands with dev tickets, never
	// with join tickets). Off, a report about a dev player can't be sent.
	DevIDs bool
	// Now is the clock for the hourly limit and the lines' times (tests set it). Nil means time.Now.
	Now func() time.Time
	// Timeout bounds each POST. 0 means 5 s.
	Timeout time.Duration
	// Queue is how many requests may wait for the worker. 0 means 64.
	Queue int
	Log   *slog.Logger
}

// Desk sends reports.
type Desk struct {
	cfg   DeskConfig
	queue chan Request

	mu sync.Mutex
	// sent is when each reporter (by key) sent their reports in the last hour, oldest first.
	sent      map[string][]time.Time
	nextSweep time.Time
}

// NewDesk makes a Desk. Start Run on its own goroutine to use Submit.
func NewDesk(cfg DeskConfig) *Desk {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = 5 * time.Second
	}
	if cfg.Queue == 0 {
		cfg.Queue = 64
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	return &Desk{cfg: cfg, queue: make(chan Request, cfg.Queue), sent: map[string][]time.Time{}}
}

// Submit queues a request for Run without blocking. False means the queue is full: the region
// answers failed.
func (d *Desk) Submit(req Request) bool {
	select {
	case d.queue <- req:
		return true
	default:
		d.cfg.Log.Warn("report dropped: the queue is full", "reporter", req.Reporter.Name)
		return false
	}
}

// Run sends queued reports, one at a time, until ctx ends.
func (d *Desk) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case req := <-d.queue:
			dec := d.Decide(ctx, req)
			if req.Reply != nil {
				req.Reply(dec)
			}
		}
	}
}

// Decide sends one report: refused if the reporter has sent PerHour in the last hour, otherwise
// POSTed to the platform. Only a report the platform took counts towards the limit, so one that
// failed can be sent again.
func (d *Desk) Decide(ctx context.Context, req Request) Decision {
	dec := Decision{Request: req}
	now := d.cfg.Now()
	key := reporterKey(req.Reporter)
	if !d.allowed(key, now) {
		dec.Outcome = proto.ReportOutcomeRateLimited
		d.cfg.Log.Info("report refused: rate limited", "reporter", req.Reporter.Name, "reporter_account", req.Reporter.Account)
		return dec
	}
	target := d.accountOf(req.Target)
	reason := ReasonName(req.Reason)
	if d.cfg.Sink == nil || target == "" || reason == "" {
		dec.Outcome = proto.ReportOutcomeFailed
		d.cfg.Log.Warn("report not sent: no platform, or nobody to report", "reporter", req.Reporter.Name,
			"target", req.Target.Name, "platform", d.cfg.Sink != nil)
		return dec
	}
	rep := platform.Report{
		ReporterID: d.accountOf(req.Reporter),
		TargetID:   target,
		GameID:     platform.GameID,
		InstanceID: d.cfg.World,
		Reason:     reason,
		Details:    req.Details,
		Context:    make([]platform.ChatLine, len(req.Lines)),
	}
	for i, l := range req.Lines {
		rep.Context[i] = platform.ChatLine{At: platform.FormatChatTime(now.Add(-l.Ago)),
			Username: truncate(l.Name, maxUsername), Text: truncate(l.Text, maxText)}
	}
	ctx, cancel := context.WithTimeout(ctx, d.cfg.Timeout)
	defer cancel()
	if err := d.cfg.Sink.Report(ctx, rep); err != nil {
		dec.Outcome = proto.ReportOutcomeFailed
		if errors.Is(err, platform.ErrNoAccount) {
			dec.Outcome = proto.ReportOutcomeUnknown // their account has gone
		}
		// The error never holds the report's text (platform.Reports.Report).
		d.cfg.Log.Warn("report not sent", "reporter", req.Reporter.Name, "target", req.Target.Name, "err", err)
		return dec
	}
	d.record(key, now)
	dec.Outcome = proto.ReportOutcomeSent
	// Who, about whom and why, but never what was said: neither the details nor the chat lines.
	d.cfg.Log.Info("report sent", "reporter", req.Reporter.Name, "reporter_account", req.Reporter.Account,
		"target", req.Target.Name, "target_account", req.Target.Account, "reason", reason, "chat_lines", len(req.Lines))
	return dec
}

// allowed reports whether key may send another report at now, dropping its sends over an hour old,
// and now and then everyone's.
func (d *Desk) allowed(key string, now time.Time) bool {
	d.mu.Lock()
	defer d.mu.Unlock()
	cut := now.Add(-time.Hour)
	if !now.Before(d.nextSweep) {
		for k, ts := range d.sent {
			if len(ts) == 0 || !ts[len(ts)-1].After(cut) {
				delete(d.sent, k)
			}
		}
		d.nextSweep = now.Add(time.Hour)
	}
	ts := d.sent[key]
	n := 0
	for n < len(ts) && !ts[n].After(cut) {
		n++
	}
	ts = ts[n:]
	d.sent[key] = ts
	return len(ts) < d.cfg.PerHour
}

func (d *Desk) record(key string, now time.Time) {
	d.mu.Lock()
	d.sent[key] = append(d.sent[key], now)
	d.mu.Unlock()
}

// reporterKey is who the hourly limit counts: the account, or a dev player's name.
func reporterKey(p Person) string {
	if p.Account != "" {
		return p.Account
	}
	return "dev:" + p.Name
}

// accountOf is the account id a report names p by: theirs, or for a dev player one made up from
// their name with DevIDs ("" without).
func (d *Desk) accountOf(p Person) string {
	if p.Account != "" || !d.cfg.DevIDs {
		return p.Account
	}
	return DevAccountID(p.Name)
}

// DevAccountID is the made-up account id a dev world reports a dev player by: a version 5 style UUID
// from the name, the same every time.
func DevAccountID(name string) string {
	h := sha1.Sum([]byte("udg-dev-player:" + name))
	h[6] = h[6]&0x0f | 0x50
	h[8] = h[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", h[0:4], h[4:6], h[6:8], h[8:10], h[10:16])
}

// truncate cuts s to at most n characters (code points).
func truncate(s string, n int) string {
	i := 0
	for j := range s {
		if i == n {
			return s[:j]
		}
		i++
	}
	return s
}

// Inline is a Desk whose Submit decides at once and replies before returning, for tick-stepped tests:
// the decision is in the region's inbox for the next Step.
type Inline struct{ *Desk }

// Submit decides req now.
func (i Inline) Submit(req Request) bool {
	dec := i.Decide(context.Background(), req)
	if req.Reply != nil {
		req.Reply(dec)
	}
	return true
}

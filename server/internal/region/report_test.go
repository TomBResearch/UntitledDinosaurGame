package region

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/navmesh"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/platform"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/report"
)

// fakeSink is a stand-in for the platform's POST /service/reports: it keeps what it was sent, or
// fails with err.
type fakeSink struct {
	mu      sync.Mutex
	reports []platform.Report
	err     error
}

func (s *fakeSink) Report(_ context.Context, r platform.Report) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return s.err
	}
	s.reports = append(s.reports, r)
	return nil
}

func (s *fakeSink) sent() []platform.Report {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]platform.Report(nil), s.reports...)
}

// reportWorld is a region whose report desk decides at once (report.Inline) against a fakeSink, so
// every test is tick-stepped: the answer is in the inbox for the next Step. Chat and report intents
// aren't rate limited here, except where a test says so.
type reportWorld struct {
	*harness
	sink *fakeSink
	desk *report.Desk
	now  time.Time
	log  *bytes.Buffer
}

func newReportWorld(t *testing.T) *reportWorld {
	t.Helper()
	w := &reportWorld{harness: newHarness(t), sink: &fakeSink{}, now: time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC),
		log: &bytes.Buffer{}}
	w.desk = report.NewDesk(report.DeskConfig{Sink: w.sink, World: "1", PerHour: 10,
		Now: func() time.Time { return w.now }, Log: slog.New(slog.NewJSONHandler(w.log, nil))})
	w.r.cfg.Reports = report.Inline{Desk: w.desk}
	w.r.cfg.ChatLimit = Limit{PerMinute: 1 << 20, Burst: 1 << 10}
	w.r.cfg.ReportLimit = Limit{PerMinute: 1 << 20, Burst: 1 << 10}
	if w.r.cfg.ReportChatLines != 50 || w.r.cfg.ReportDetailsMaxChars != 200 {
		t.Fatalf("the tests assume data/progression.json reports.chat_lines 50 and details_max_chars 200, got %d and %d",
			w.r.cfg.ReportChatLines, w.r.cfg.ReportDetailsMaxChars)
	}
	return w
}

func account(n int) string { return fmt.Sprintf("00000000-0000-4000-8000-%012d", n) }

// player joins a player with account account(int(s)) at the spawn, and discards their join frame.
func (w *reportWorld) player(s SessionID, name string) *fakeClient {
	w.t.Helper()
	c := &fakeClient{t: w.t, r: w.r}
	w.clients[s] = c
	w.send(Input{Kind: InputJoin, Session: s, Client: c, Name: name, Account: account(int(s))})
	w.r.Step()
	wel, ok := first[*proto.Welcome](c.take())
	if !ok {
		w.t.Fatalf("%s got no welcome", name)
	}
	w.ids[s] = EntityID(wel.Entity)
	return c
}

// report sends report_player from s and steps twice: once to hand it to the desk, once for the
// answer. It returns the answers s got (none if the intent was invalid).
func (w *reportWorld) report(s SessionID, target EntityID, name string, reason proto.ReportReason, details string) []*proto.ReportResult {
	w.t.Helper()
	w.send(Input{Kind: InputIntent, Session: s, Msg: &proto.ReportPlayer{Entity: uint32(target), Name: name, Reason: reason, Details: details}})
	w.r.Step()
	w.r.Step()
	return all[*proto.ReportResult](w.clients[s].take())
}

func (w *reportWorld) wantResult(got []*proto.ReportResult, want proto.ReportOutcome, name string) {
	w.t.Helper()
	if len(got) != 1 || *got[0] != (proto.ReportResult{Outcome: want, Name: name}) {
		w.t.Fatalf("report_result %v, want %v about %q", got, want, name)
	}
}

// The report reaches the platform with the world, the reporter, the target, the reason, the details
// and the chat lines the reporter was sent, oldest first, with when each was said: their own and
// those within the chat radius, but never a line they weren't sent.
func TestAReportCarriesTheChatTheReporterWasSent(t *testing.T) {
	w := newReportWorld(t)
	w.player(1, "Ugg")
	w.player(2, "Grok")
	w.player(3, "Zog")
	s := w.r.spawns[0]
	w.place(3, s.Add(navmesh.Vec3{X: 45})) // beyond Ugg's chat radius (40 m), still in view
	w.say(2, "Give me your shells")
	w.say(3, "Ugg can't hear this")
	w.r.Step()
	w.steps(2*w.hz - 1)
	w.say(1, "No") // two seconds later
	w.r.Step()
	w.steps(w.hz - 1) // and the report a second after that
	for _, c := range w.clients {
		c.take()
	}

	got := w.report(1, w.ids[2], "Grok", proto.ReportReasonHarassment, "  He keeps   following me\n")
	w.wantResult(got, proto.ReportOutcomeSent, "Grok")
	sent := w.sink.sent()
	if len(sent) != 1 {
		t.Fatalf("the platform got %d reports", len(sent))
	}
	rep := sent[0]
	at := func(ago time.Duration) string { return w.now.Add(-ago).Format("2006-01-02T15:04:05.000Z07:00") }
	want := platform.Report{ReporterID: account(1), TargetID: account(2), GameID: "dinosaur", InstanceID: "1",
		Reason: "harassment", Details: "He keeps following me", Context: []platform.ChatLine{
			{At: at(3 * time.Second), Username: "Grok", Text: "Give me your shells"},
			{At: at(time.Second), Username: "Ugg", Text: "No"},
		}}
	if fmt.Sprint(rep) != fmt.Sprint(want) {
		t.Fatalf("sent\n%+v\nwant\n%+v", rep, want)
	}
	if w.r.Stats.ReportAsked != 1 || w.r.Stats.ReportSent != 1 {
		t.Fatalf("stats %+v", w.r.Stats)
	}

	// Zog was sent his own line, so his report has it.
	w.wantResult(w.report(3, w.ids[2], "Grok", proto.ReportReasonOther, ""), proto.ReportOutcomeSent, "Grok")
	if ctx := w.sink.sent()[1].Context; len(ctx) != 1 || ctx[0].Text != "Ugg can't hear this" {
		t.Fatalf("Zog's report's chat %+v", ctx)
	}

	// What was said and the details go to the platform only: never into the log.
	for _, secret := range []string{"shells", "No\"", "following", "hear this"} {
		if strings.Contains(w.log.String(), secret) {
			t.Fatalf("the log has %q: %s", secret, w.log.String())
		}
	}
	if !strings.Contains(w.log.String(), `"msg":"report sent"`) {
		t.Fatalf("the log doesn't say a report was sent: %s", w.log.String())
	}
}

// Only the last 50 lines go: the oldest are dropped as new ones arrive.
func TestAReportCarriesAtMostTheLast50Lines(t *testing.T) {
	w := newReportWorld(t)
	w.player(1, "Ugg")
	w.player(2, "Grok")
	for i := range 60 {
		w.say(2, fmt.Sprintf("line %d", i))
		w.r.Step()
	}
	w.clients[1].take()
	w.wantResult(w.report(1, w.ids[2], "Grok", proto.ReportReasonInappropriateChat, ""), proto.ReportOutcomeSent, "Grok")
	ctx := w.sink.sent()[0].Context
	if len(ctx) != 50 || ctx[0].Text != "line 10" || ctx[49].Text != "line 59" {
		t.Fatalf("%d lines, from %+v to %+v", len(ctx), ctx[0], ctx[len(ctx)-1])
	}
}

// You can't report yourself, by your entity or by your name from a chat line, and nothing is sent.
func TestYouCantReportYourself(t *testing.T) {
	w := newReportWorld(t)
	w.player(1, "Ugg")
	w.say(1, "hello")
	w.r.Step()
	w.wantResult(w.report(1, w.ids[1], "Ugg", proto.ReportReasonCheating, ""), proto.ReportOutcomeYourself, "Ugg")
	w.wantResult(w.report(1, 0, "Ugg", proto.ReportReasonCheating, ""), proto.ReportOutcomeYourself, "Ugg")
	if n := len(w.sink.sent()); n != 0 || w.r.Stats.ReportRefused != 2 {
		t.Fatalf("%d sent, stats %+v", n, w.r.Stats)
	}
}

// The target must be a real character: a player here (by entity if it's still them, otherwise by
// name), or the speaker of a line the reporter was sent, who may have left since. Anyone else is
// unknown, and nothing is sent.
func TestTheTargetMustBeARealCharacter(t *testing.T) {
	w := newReportWorld(t)
	w.player(1, "Ugg")
	w.player(2, "Grok")
	w.player(3, "Zog")

	// Nobody by that name, and an entity id that isn't them.
	w.wantResult(w.report(1, 0, "Nobody", proto.ReportReasonOther, ""), proto.ReportOutcomeUnknown, "Nobody")
	w.wantResult(w.report(1, w.ids[2], "Nobody", proto.ReportReasonOther, ""), proto.ReportOutcomeUnknown, "Nobody")
	w.wantResult(w.report(1, 0, "", proto.ReportReasonOther, ""), proto.ReportOutcomeUnknown, "")
	if n := len(w.sink.sent()); n != 0 {
		t.Fatalf("%d reports sent", n)
	}

	// A stale entity id with the right name still finds them by name.
	w.wantResult(w.report(1, w.ids[2], "Zog", proto.ReportReasonOther, ""), proto.ReportOutcomeSent, "Zog")
	if got := w.sink.sent()[0].TargetID; got != account(3) {
		t.Fatalf("reported %s, want Zog's account", got)
	}

	// Grok says something and leaves: he can still be reported from the chat line.
	w.say(2, "bye losers")
	w.r.Step()
	w.send(Input{Kind: InputLeave, Session: 2})
	w.r.Step()
	w.wantResult(w.report(1, 0, "Grok", proto.ReportReasonHarassment, ""), proto.ReportOutcomeSent, "Grok")
	if got := w.sink.sent()[1]; got.TargetID != account(2) || len(got.Context) != 1 {
		t.Fatalf("reported %+v", got)
	}
	// A player who joins after Grok left was never sent his line, so can't report him by name.
	w.player(4, "Mog")
	w.wantResult(w.report(4, 0, "Grok", proto.ReportReasonHarassment, ""), proto.ReportOutcomeUnknown, "Grok")
}

// Ten reports an hour, like the platform: the 11th is refused without being sent, wherever the
// reporter is (leaving and joining again doesn't reset it), until the oldest is an hour old.
func TestReportsAreLimitedToTenAnHour(t *testing.T) {
	w := newReportWorld(t)
	w.player(1, "Ugg")
	w.player(2, "Grok")
	for range 10 {
		w.wantResult(w.report(1, w.ids[2], "Grok", proto.ReportReasonOther, ""), proto.ReportOutcomeSent, "Grok")
		w.now = w.now.Add(time.Minute)
	}
	w.wantResult(w.report(1, w.ids[2], "Grok", proto.ReportReasonOther, ""), proto.ReportOutcomeRateLimited, "Grok")
	w.send(Input{Kind: InputLeave, Session: 1})
	w.r.Step()
	w.player(5, "Mog")
	// Ugg joins again, on the same account.
	c := &fakeClient{t: w.t, r: w.r}
	w.clients[6] = c
	w.send(Input{Kind: InputJoin, Session: 6, Client: c, Name: "Ugg", Account: account(1)})
	w.r.Step()
	c.take()
	w.wantResult(w.report(6, w.ids[2], "Grok", proto.ReportReasonOther, ""), proto.ReportOutcomeRateLimited, "Grok")
	if n := len(w.sink.sent()); n != 10 {
		t.Fatalf("%d sent", n)
	}
	// Someone else isn't limited by Ugg's reports.
	w.wantResult(w.report(5, w.ids[2], "Grok", proto.ReportReasonOther, ""), proto.ReportOutcomeSent, "Grok")

	// An hour after the first, one more may go.
	w.now = w.now.Add(50 * time.Minute) // the first was at 0, now it's 60 minutes on
	w.wantResult(w.report(6, w.ids[2], "Grok", proto.ReportReasonOther, ""), proto.ReportOutcomeSent, "Grok")
	w.wantResult(w.report(6, w.ids[2], "Grok", proto.ReportReasonOther, ""), proto.ReportOutcomeRateLimited, "Grok")
}

// When the platform fails, the reporter is told it couldn't be sent, and it doesn't count towards
// the limit. A target whose account has gone is unknown.
func TestAFailedReportIsToldAndNotCounted(t *testing.T) {
	w := newReportWorld(t)
	w.player(1, "Ugg")
	w.player(2, "Grok")
	w.sink.err = platform.ErrUnavailable
	for range 12 {
		w.wantResult(w.report(1, w.ids[2], "Grok", proto.ReportReasonOther, ""), proto.ReportOutcomeFailed, "Grok")
	}
	w.sink.err = platform.ErrNoAccount
	w.wantResult(w.report(1, w.ids[2], "Grok", proto.ReportReasonOther, ""), proto.ReportOutcomeUnknown, "Grok")
	w.sink.err = nil
	w.wantResult(w.report(1, w.ids[2], "Grok", proto.ReportReasonOther, ""), proto.ReportOutcomeSent, "Grok")

	// With no platform at all (no service key), every report fails.
	w.r.cfg.Reports = nil
	w.wantResult(w.report(1, w.ids[2], "Grok", proto.ReportReasonOther, ""), proto.ReportOutcomeFailed, "Grok")
	// A full queue fails too.
	w.r.cfg.Reports = fullDesk{}
	w.wantResult(w.report(1, w.ids[2], "Grok", proto.ReportReasonOther, ""), proto.ReportOutcomeFailed, "Grok")
}

type fullDesk struct{}

func (fullDesk) Submit(report.Request) bool { return false }

// A dev player has no account: a report about one can't be sent, unless the desk gives dev players
// made-up ids (dev worlds only).
func TestADevPlayerHasNoAccountToReport(t *testing.T) {
	w := newReportWorld(t)
	w.player(1, "Ugg")
	w.join(2, "Dev")
	w.r.Step()
	w.wantResult(w.report(1, w.ids[2], "Dev", proto.ReportReasonOther, ""), proto.ReportOutcomeFailed, "Dev")
	if n := len(w.sink.sent()); n != 0 {
		t.Fatalf("%d sent", n)
	}
	devDesk := report.NewDesk(report.DeskConfig{Sink: w.sink, World: "dev", PerHour: 10, DevIDs: true})
	w.r.cfg.Reports = report.Inline{Desk: devDesk}
	w.wantResult(w.report(1, w.ids[2], "Dev", proto.ReportReasonOther, ""), proto.ReportOutcomeSent, "Dev")
	if got := w.sink.sent()[0].TargetID; got != report.DevAccountID("Dev") || !platform.ValidAccountID(got) {
		t.Fatalf("target %q", got)
	}
}

// What a fair client never sends is invalid, with no answer: details over the limit, and reports
// faster than the intent's own rate limit.
func TestUnfairReportsAreInvalid(t *testing.T) {
	w := newReportWorld(t)
	w.player(1, "Ugg")
	w.player(2, "Grok")
	if got := w.report(1, w.ids[2], "Grok", proto.ReportReasonOther, strings.Repeat("é", 201)); len(got) != 0 {
		t.Fatalf("answered %v", got)
	}
	w.wantResult(w.report(1, w.ids[2], "Grok", proto.ReportReasonOther, strings.Repeat("é", 200)), proto.ReportOutcomeSent, "Grok")

	w.r.cfg.ReportLimit = DefaultConfig(20, 4).ReportLimit
	w.entity(1).reportTokens.fill(w.r.cfg.ReportLimit, w.r.tick, w.r.ticksPerMinute)
	answered := 0
	for range 5 {
		answered += len(w.report(1, w.ids[2], "Grok", proto.ReportReasonOther, ""))
	}
	if answered != w.r.cfg.ReportLimit.Burst || w.r.Stats.ReportRateLimited != 2 {
		t.Fatalf("%d answered, stats %+v", answered, w.r.Stats)
	}
}

// The dead can report (and their conversation with an NPC carries on).
func TestTheDeadCanReport(t *testing.T) {
	w := newReportWorld(t)
	w.player(1, "Ugg")
	w.player(2, "Grok")
	w.entity(1).dead = true
	w.wantResult(w.report(1, w.ids[2], "Grok", proto.ReportReasonCheating, ""), proto.ReportOutcomeSent, "Grok")
}

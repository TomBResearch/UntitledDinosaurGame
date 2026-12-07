package world

import (
	"context"
	"sync"
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/platform"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/region"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/report"
)

// recordingSink is a stand-in platform for reports.
type recordingSink struct {
	mu   sync.Mutex
	sent []platform.Report
}

func (s *recordingSink) Report(_ context.Context, r platform.Report) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sent = append(s.sent, r)
	return nil
}

// Over the wire on a dev world (made-up ids for dev players): Grok says something, Ugg reports him,
// and the report reaches the platform with Grok's line; Ugg is told it was sent. Reporting yourself
// is refused.
func TestAReportOverTheWire(t *testing.T) {
	sink := &recordingSink{}
	desk := report.NewDesk(report.DeskConfig{Sink: sink, World: "dev", PerHour: 10, DevIDs: true})
	ctx, stop := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { desk.Run(ctx); close(done) }()
	t.Cleanup(func() { stop(); <-done })
	w := startWorldWith(t, nil, func(c *region.Config) { c.Reports = desk })
	tctx := testCtx(t)
	ugg, uggID, _ := joinDev(t, tctx, w, "dev:Ugg")
	grok, grokID, _ := joinDev(t, tctx, w, "dev:Grok")

	send(t, tctx, grok, &proto.ChatSay{Text: "you smell"})
	if c := readUntil[*proto.Chat](t, tctx, ugg); c.Text != "you smell" || c.Entity != grokID {
		t.Fatalf("Ugg was sent %+v", c)
	}
	send(t, tctx, ugg, &proto.ReportPlayer{Entity: grokID, Name: "Grok", Reason: proto.ReportReasonInappropriateChat, Details: "rude"})
	if r := readUntil[*proto.ReportResult](t, tctx, ugg); *r != (proto.ReportResult{Outcome: proto.ReportOutcomeSent, Name: "Grok"}) {
		t.Fatalf("Ugg was told %+v", r)
	}
	send(t, tctx, ugg, &proto.ReportPlayer{Entity: uggID, Name: "Ugg", Reason: proto.ReportReasonOther})
	if r := readUntil[*proto.ReportResult](t, tctx, ugg); r.Outcome != proto.ReportOutcomeYourself {
		t.Fatalf("Ugg was told %+v", r)
	}
	sink.mu.Lock()
	defer sink.mu.Unlock()
	if len(sink.sent) != 1 {
		t.Fatalf("%d reports", len(sink.sent))
	}
	r := sink.sent[0]
	if r.TargetID != report.DevAccountID("Grok") || r.ReporterID != report.DevAccountID("Ugg") || r.InstanceID != "dev" ||
		r.Reason != "inappropriate_chat" || r.Details != "rude" || len(r.Context) != 1 || r.Context[0].Text != "you smell" ||
		r.Context[0].Username != "Grok" {
		t.Fatalf("sent %+v", r)
	}
}

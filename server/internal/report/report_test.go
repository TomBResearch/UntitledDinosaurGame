package report

import (
	"testing"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/platform"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

func TestDevAccountIDLooksLikeAnAccount(t *testing.T) {
	a, b := DevAccountID("Grug"), DevAccountID("Ugg")
	if !platform.ValidAccountID(a) || !platform.ValidAccountID(b) || a == b || a != DevAccountID("Grug") {
		t.Fatalf("%q %q", a, b)
	}
	if a[14] != '5' {
		t.Fatalf("%q isn't version 5", a)
	}
}

func TestEveryReasonHasThePlatformsName(t *testing.T) {
	want := map[proto.ReportReason]string{proto.ReportReasonCheating: "cheating", proto.ReportReasonHarassment: "harassment",
		proto.ReportReasonOffensiveName: "offensive_name", proto.ReportReasonInappropriateChat: "inappropriate_chat",
		proto.ReportReasonOther: "other"}
	for r, name := range want {
		if ReasonName(r) != name {
			t.Errorf("%v: %q, want %q", r, ReasonName(r), name)
		}
	}
	if len(reasons) != len(want) {
		t.Fatalf("%d reasons", len(reasons))
	}
}

func TestTruncateCountsCharacters(t *testing.T) {
	for _, c := range []struct {
		s    string
		n    int
		want string
	}{{"abc", 5, "abc"}, {"abcdef", 3, "abc"}, {"ééé", 2, "éé"}, {"", 0, ""}, {"ab", 0, ""}} {
		if got := truncate(c.s, c.n); got != c.want {
			t.Errorf("truncate(%q, %d) = %q", c.s, c.n, got)
		}
	}
}

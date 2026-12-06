package platform

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
)

// The report is POSTed as the platform's /service/reports takes it (TomBResearch/UntitledAccountSystem,
// src/routes/service.ts, which allows no other properties): with the service key, and only the
// fields it knows.
func TestReportsPostsThePlatformsShape(t *testing.T) {
	var got map[string]any
	var auth, ctype, path, method string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		method, path, auth, ctype = r.Method, r.URL.Path, r.Header.Get("Authorization"), r.Header.Get("Content-Type")
		b, _ := io.ReadAll(r.Body)
		got = nil
		if err := json.Unmarshal(b, &got); err != nil {
			t.Error(err)
		}
		w.WriteHeader(http.StatusCreated)
		_, _ = w.Write([]byte(`{"id":"8c0d0f5e-0000-4000-8000-000000000000"}`))
	}))
	defer srv.Close()
	c := NewReports(srv.URL, "secret-key")
	at := time.Date(2026, 12, 6, 12, 0, 1, 250e6, time.FixedZone("x", 3600))
	err := c.Report(context.Background(), Report{ReporterID: "00000000-0000-4000-8000-000000000001",
		TargetID: "00000000-0000-4000-8000-000000000002", GameID: GameID, InstanceID: "1", Reason: "harassment",
		Details: "rude", Context: []ChatLine{{At: FormatChatTime(at), Username: "Grok", Text: "hi"}}})
	if err != nil {
		t.Fatal(err)
	}
	if method != http.MethodPost || path != "/service/reports" || auth != "Service secret-key" || ctype != "application/json" {
		t.Fatalf("%s %s, Authorization %q, Content-Type %q", method, path, auth, ctype)
	}
	var keys []string
	for k := range got {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	if want := []string{"context", "details", "gameId", "instanceId", "reason", "reporterId", "targetId"}; !slices.Equal(keys, want) {
		t.Fatalf("keys %v, want %v", keys, want)
	}
	line := got["context"].([]any)[0].(map[string]any)
	if len(line) != 3 || line["at"] != "2026-12-06T11:00:01.250Z" || line["username"] != "Grok" || line["text"] != "hi" {
		t.Fatalf("context line %v", line)
	}
	if got["gameId"] != "dinosaur" {
		t.Fatalf("gameId %v", got["gameId"])
	}

	// Nothing optional that's empty is sent: a dev reporter has no account, and there may be no chat.
	if err := c.Report(context.Background(), Report{TargetID: "00000000-0000-4000-8000-000000000002", GameID: GameID, Reason: "other"}); err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("sent %v", got)
	}
}

func TestReportsErrors(t *testing.T) {
	status := http.StatusInternalServerError
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = w.Write([]byte(`{"error":"echo of the chat text"}`))
	}))
	c := NewReports(srv.URL, "k")
	r := Report{TargetID: "00000000-0000-4000-8000-000000000002", GameID: GameID, Reason: "other"}
	for _, tc := range []struct {
		status int
		want   error
	}{{500, ErrUnavailable}, {400, ErrUnavailable}, {401, ErrUnavailable}, {404, ErrNoAccount}} {
		status = tc.status
		err := c.Report(context.Background(), r)
		if !errors.Is(err, tc.want) {
			t.Fatalf("HTTP %d: %v, want %v", tc.status, err, tc.want)
		}
		if err != nil && strings.Contains(err.Error(), "echo") {
			t.Fatalf("the error holds the body: %v", err)
		}
	}
	srv.Close()
	if err := c.Report(context.Background(), r); !errors.Is(err, ErrUnavailable) {
		t.Fatalf("down: %v", err)
	}
}

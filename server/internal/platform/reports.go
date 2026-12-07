package platform

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// GameID is this game on the account platform: what its reports are filed under.
const GameID = "dinosaur"

// Report is a player's report as the platform's POST /service/reports takes it
// (TomBResearch/UntitledAccountSystem, src/routes/service.ts). The platform keeps it for staff to
// read in its admin tools.
type Report struct {
	// ReporterID is the reporting player's account (omitted for none).
	ReporterID string `json:"reporterId,omitempty"`
	// TargetID is the reported player's account. Required.
	TargetID string `json:"targetId"`
	GameID   string `json:"gameId"`
	// InstanceID is the world it was sent from.
	InstanceID string `json:"instanceId,omitempty"`
	// Reason is one of the platform's reasons: cheating, harassment, offensive_name,
	// inappropriate_chat or other.
	Reason string `json:"reason"`
	// Details are the player's own words (at most 1,000 characters on the platform).
	Details string `json:"details,omitempty"`
	// Context is the chat the reporter was sent, oldest first (at most 50 lines).
	Context []ChatLine `json:"context,omitempty"`
}

// ChatLine is one line of a report's chat context.
type ChatLine struct {
	// At is when it was said, RFC 3339 to the millisecond (at most 40 characters).
	At string `json:"at"`
	// Username is the speaker's name (at most 32 characters).
	Username string `json:"username"`
	// Text is what they said (at most 500 characters).
	Text string `json:"text"`
}

// FormatChatTime is a time as ChatLine.At wants it.
func FormatChatTime(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z07:00") }

// ReportSink files reports with the platform.
type ReportSink interface {
	Report(ctx context.Context, r Report) error
}

// Reports is the service API client for reports. It holds no cache: every report is a POST.
type Reports struct {
	// BaseURL is the platform, for example http://accounts:3100 inside Docker.
	BaseURL string
	// Key is this game's service key (DINOSAUR_SERVICE_KEY). Never logged.
	Key  string
	HTTP *http.Client
}

// NewReports makes a client with a 5 s timeout.
func NewReports(baseURL, key string) *Reports {
	return &Reports{BaseURL: baseURL, Key: key, HTTP: &http.Client{Timeout: 5 * time.Second}}
}

// Report files r. Any answer but 201 is ErrUnavailable (with the status): a bad request means a bug
// here, and the player is told it couldn't be sent either way. The error never holds the body, which
// could echo chat text into a log.
func (c *Reports) Report(ctx context.Context, r Report) error {
	body, err := json.Marshal(r)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.BaseURL+"/service/reports", bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	req.Header.Set("Authorization", "Service "+c.Key)
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	switch resp.StatusCode {
	case http.StatusCreated, http.StatusOK:
		return nil
	case http.StatusNotFound:
		return ErrNoAccount // the target's account is gone
	}
	return fmt.Errorf("%w: HTTP %d", ErrUnavailable, resp.StatusCode)
}

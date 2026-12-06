// Package staff decides staff actions (docs/architecture/security.md, "Staff actions"): mute, kick,
// teleport to a player and view their items, and opening the staff menu that offers them.
//
// A region never decides one itself. It hands the Desk a Request naming who asked and who it's
// about, and gets a Decision back later, through the request's Reply. The Desk asks the account
// platform's service API for both players' fresh roles (platform.Accounts caches them for at most
// 30 s), refuses anyone who isn't staff and anyone acting on an equal or higher rank, saves a mute,
// and audits every attempt, allowed or refused, in the same transaction. Hiding the menu in the
// client is never the protection.
//
// Decide is synchronous, so tests drive it directly (CLAUDE.md rule 5); Run is the worker goroutine
// cmd/world starts, so the tick never waits for the platform or the database.
package staff

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/platform"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// Action is a staff action, as audited.
type Action uint8

// The actions. Open is opening the staff menu, which shows whether the player is muted.
const (
	Open Action = iota
	Mute
	Unmute
	Kick
	Teleport
	ViewItems
)

var actionNames = [...]string{"open", "mute", "unmute", "kick", "teleport", "view_items"}

func (a Action) String() string {
	if int(a) < len(actionNames) {
		return actionNames[a]
	}
	return fmt.Sprintf("Action(%d)", uint8(a))
}

// Proto is the action as staff_result reports it.
func (a Action) Proto() proto.StaffAction { return proto.StaffAction(a) }

// Lengths of a mute (the owner's choice, 2026-12-06): an hour, 24 hours, 7 days, or permanent.
var lengths = map[proto.MuteLength]struct {
	d    time.Duration
	name string
}{
	proto.MuteLengthHour:      {time.Hour, "1h"},
	proto.MuteLengthDay:       {24 * time.Hour, "24h"},
	proto.MuteLengthWeek:      {7 * 24 * time.Hour, "7d"},
	proto.MuteLengthPermanent: {0, "permanent"},
}

// Person is one side of a staff action: a player in a region.
type Person struct {
	// Session is the player's connection (region.SessionID), which the region finds them by again
	// when the decision comes back.
	Session uint64
	Name    string
	// Account is their platform account id, or "" for a dev player (dev tickets), who has none.
	Account string
	// Role is a dev player's role from their dev ticket, which counts only with DeskConfig.DevRoles.
	// Players with an account are always looked up afresh, whatever this says.
	Role platform.Role
}

// Request is a staff action a player asked for. The region fills it in on its tick.
type Request struct {
	Action Action
	// Length is how long, for Mute.
	Length proto.MuteLength
	Actor  Person
	Target Person
	// Found: the target was a player in the actor's region (otherwise Target is empty but for what
	// the region knows).
	Found bool
	// ActorDead: the actor is dead (they can't teleport).
	ActorDead bool
	// Reply gets the decision, once, from the Desk's goroutine (or straight away, for Inline). It must
	// not block: the region's is a send to its inbox.
	Reply func(Decision)
}

// Decision is the Desk's answer.
type Decision struct {
	Request
	Outcome proto.StaffOutcome
	// MuteFor is how long a mute that was done lasts (0 with MutePermanent).
	MuteFor       time.Duration
	MutePermanent bool
}

// Done reports whether the action was allowed (and, for a mute, saved).
func (d Decision) Done() bool { return d.Outcome == proto.StaffOutcomeDone }

// MuteState is an account's mute: not muted (the zero value), permanent, or until Ends.
type MuteState struct {
	Permanent bool
	Ends      time.Time
}

// Active reports whether the mute holds at now.
func (m MuteState) Active(now time.Time) bool { return m.Permanent || now.Before(m.Ends) }

// Left is how long the mute has to go at now (0 if it has ended, or is permanent).
func (m MuteState) Left(now time.Time) time.Duration {
	if m.Permanent || !now.Before(m.Ends) {
		return 0
	}
	return m.Ends.Sub(now)
}

// Entry is one audit row (migration 0011, staff_actions).
type Entry struct {
	At            time.Time
	World         int
	ActorAccount  string // "" for a dev player
	ActorName     string
	ActorRole     platform.Role // "" when it couldn't be checked
	Action        Action
	MuteLength    string // "1h", "24h", "7d", "permanent", or "" for other actions
	TargetAccount string
	TargetName    string        // "" when the target wasn't found
	TargetRole    platform.Role // "" when it wasn't looked up
	Result        string        // done, not_staff, rank, gone, unavailable or dead
}

// MuteChange is what a mute or unmute writes: Lift deletes the account's mute; otherwise it's set to
// end at Ends (nil: permanent).
type MuteChange struct {
	Account string
	Lift    bool
	Ends    *time.Time
	By      string
	At      time.Time
}

// Store keeps mutes and the audit (pgstaff in production, MemStore for tests and dev worlds).
type Store interface {
	// Mute is the account's mute as it stands at now (the zero MuteState for none, or one that ended).
	Mute(ctx context.Context, account string, now time.Time) (MuteState, error)
	// Record adds the audit row and makes the mute change, if there is one, in one transaction:
	// either both happen or neither does.
	Record(ctx context.Context, e Entry, change *MuteChange) error
}

// DeskConfig is a Desk's settings.
type DeskConfig struct {
	// Accounts gives an account's fresh role (platform.Accounts, with its 30 s cache). Nil: nobody's
	// role can be checked, so every action by an account is refused as unavailable.
	Accounts platform.AccountSource
	// Store keeps mutes and the audit. Required.
	Store Store
	// World is the world's id in the worlds table (0 for a dev world without a database).
	World int
	// DevRoles lets a dev player's ticket role count (dev worlds only: cmd/world's -dev-commands,
	// never with join tickets). Off, every dev player is a normal player.
	DevRoles bool
	// Now is the clock for mutes and audit rows (tests set it). Nil means time.Now.
	Now func() time.Time
	// Timeout bounds each decision: the platform lookups and the database. 0 means 5 s.
	Timeout time.Duration
	// Queue is how many requests may wait for the worker. 0 means 256.
	Queue int
	Log   *slog.Logger
}

// Desk decides staff actions.
type Desk struct {
	cfg   DeskConfig
	queue chan Request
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
		cfg.Queue = 256
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	return &Desk{cfg: cfg, queue: make(chan Request, cfg.Queue)}
}

// Submit queues a request for Run without blocking. False means the queue is full: the region
// answers unavailable.
func (d *Desk) Submit(req Request) bool {
	select {
	case d.queue <- req:
		return true
	default:
		d.cfg.Log.Warn("staff action dropped: the queue is full", "action", req.Action.String(), "actor", req.Actor.Name)
		return false
	}
}

// Run decides queued requests, one at a time, until ctx ends.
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

// Mute is the account's mute now, for a player joining. A dev player has none saved.
func (d *Desk) Mute(ctx context.Context, account string) (MuteState, error) {
	if account == "" {
		return MuteState{}, nil
	}
	return d.cfg.Store.Mute(ctx, account, d.cfg.Now())
}

// Decide decides one request, in this order: the actor must be staff (their fresh role); the target
// must be a player in their region; a dead actor can't teleport; the target must rank below the
// actor (their fresh role too); then a mute or unmute is saved. Every attempt is audited, whatever
// the outcome; one that can't be audited is refused as unavailable.
func (d *Desk) Decide(ctx context.Context, req Request) Decision {
	ctx, cancel := context.WithTimeout(ctx, d.cfg.Timeout)
	defer cancel()
	now := d.cfg.Now()
	dec := Decision{Request: req}
	e := Entry{At: now, World: d.cfg.World, ActorAccount: req.Actor.Account, ActorName: req.Actor.Name,
		Action: req.Action}
	if req.Found {
		e.TargetAccount, e.TargetName = req.Target.Account, req.Target.Name
	}
	var change *MuteChange
	if req.Action == Mute {
		l, ok := lengths[req.Length]
		if !ok { // the region sends unmute as Unmute; anything else is a bug
			dec.Outcome = proto.StaffOutcomeUnavailable
			return dec
		}
		e.MuteLength = l.name
		dec.MuteFor, dec.MutePermanent = l.d, l.d == 0
	}

	actor, err := d.role(ctx, req.Actor)
	switch {
	case err != nil:
		dec.Outcome = proto.StaffOutcomeUnavailable
	case !actor.IsStaff():
		e.ActorRole = actor
		dec.Outcome = proto.StaffOutcomeNotStaff
	case !req.Found:
		e.ActorRole = actor
		dec.Outcome = proto.StaffOutcomeGone
	case req.Action == Teleport && req.ActorDead:
		e.ActorRole = actor
		dec.Outcome = proto.StaffOutcomeDead
	default:
		e.ActorRole = actor
		target, err := d.role(ctx, req.Target)
		switch {
		case err != nil:
			dec.Outcome = proto.StaffOutcomeUnavailable
		case target.Rank() >= actor.Rank(): // strict rank: never an equal or higher one (or yourself)
			e.TargetRole = target
			dec.Outcome = proto.StaffOutcomeRank
		default:
			e.TargetRole = target
			dec.Outcome = proto.StaffOutcomeDone
			change = muteChange(req, dec, now)
		}
	}
	e.Result = outcomeName(dec.Outcome)
	if err := d.cfg.Store.Record(ctx, e, change); err != nil {
		d.cfg.Log.Error("staff action couldn't be audited: refused", "action", req.Action.String(),
			"actor", req.Actor.Name, "target", req.Target.Name, "err", err)
		if dec.Done() {
			// Refuse it, and try to audit the refusal (with no mute change).
			dec.Outcome = proto.StaffOutcomeUnavailable
			e.Result = outcomeName(dec.Outcome)
			_ = d.cfg.Store.Record(ctx, e, nil)
		}
		dec.Outcome = proto.StaffOutcomeUnavailable
		return dec
	}
	d.cfg.Log.Info("staff action", "action", req.Action.String(), "length", e.MuteLength, "result", e.Result,
		"actor", req.Actor.Name, "actor_account", req.Actor.Account, "actor_role", string(e.ActorRole),
		"target", e.TargetName, "target_account", e.TargetAccount, "target_role", string(e.TargetRole))
	return dec
}

// muteChange is what a done mute or unmute saves: nothing for other actions, or for a dev player,
// who has no account to keep it on (their mute lasts as long as their connection).
func muteChange(req Request, dec Decision, now time.Time) *MuteChange {
	if req.Target.Account == "" {
		return nil
	}
	switch req.Action {
	case Unmute:
		return &MuteChange{Account: req.Target.Account, Lift: true, By: req.Actor.Account, At: now}
	case Mute:
		c := &MuteChange{Account: req.Target.Account, By: req.Actor.Account, At: now}
		if !dec.MutePermanent {
			ends := now.Add(dec.MuteFor)
			c.Ends = &ends
		}
		return c
	}
	return nil
}

// role is a player's role now: from the service API for an account (a banned account counts as
// normal, and a deleted one too), or a dev player's ticket role if DevRoles is on (normal if not).
func (d *Desk) role(ctx context.Context, p Person) (platform.Role, error) {
	if p.Account == "" {
		if d.cfg.DevRoles && p.Role.Valid() {
			return p.Role, nil
		}
		return platform.RoleNormal, nil
	}
	if d.cfg.Accounts == nil {
		return "", platform.ErrUnavailable
	}
	a, err := d.cfg.Accounts.Account(ctx, p.Account)
	switch {
	case errors.Is(err, platform.ErrNoAccount):
		return platform.RoleNormal, nil
	case err != nil:
		d.cfg.Log.Warn("staff action: couldn't check a role", "account", p.Account, "err", err)
		return "", err
	case a.Banned || !a.Role.Valid():
		return platform.RoleNormal, nil
	}
	return a.Role, nil
}

var outcomeNames = map[proto.StaffOutcome]string{
	proto.StaffOutcomeDone:        "done",
	proto.StaffOutcomeNotStaff:    "not_staff",
	proto.StaffOutcomeRank:        "rank",
	proto.StaffOutcomeGone:        "gone",
	proto.StaffOutcomeUnavailable: "unavailable",
	proto.StaffOutcomeDead:        "dead",
}

func outcomeName(o proto.StaffOutcome) string { return outcomeNames[o] }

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

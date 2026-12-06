package world

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/persist"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/region"
)

// How a session ends.
type endMode uint8

const (
	// endQuiet: the peer went away (or the read failed). Close without ceremony.
	endQuiet endMode = iota
	// endKick: send kick(reason) as the last frame, then close.
	endKick
	// endProtocol: the client broke the protocol (a text or undecodable frame). Close with s.code.
	endProtocol
	// endAbrupt: the client can't keep up. Drop the connection without a close handshake.
	endAbrupt
)

const kickShutdown = proto.KickReasonShutdown

// kickWriteTimeout bounds the last frame and close handshake of a kicked connection.
const kickWriteTimeout = 2 * time.Second

// session is one connection. Its reader runs in the HTTP handler's goroutine (run); its writer in
// writeLoop. The region talks to it only through Deliver and Disconnect, which never block.
type session struct {
	srv  *Server
	id   region.SessionID
	conn *websocket.Conn
	out  chan []byte

	done       chan struct{} // closed by end: the session is over
	once       sync.Once
	mode       endMode
	kick       proto.KickReason
	code       websocket.StatusCode
	writerDone chan struct{}

	name                   string
	upload, pings, invalid rate
	// region is the region the player is in (the spawn region until the handshake says otherwise).
	region *region.Region
	// character and lease: the saved character this session plays, and its online lease (empty for
	// dev players).
	character, lease string

	// heard is when we last heard from the client (unix nanoseconds): a message or a keepalive pong.
	heard atomic.Int64
}

func newSession(srv *Server, id region.SessionID, conn *websocket.Conn) *session {
	c := srv.cfg
	return &session{
		srv: srv, id: id, conn: conn, region: srv.spawn,
		out:        make(chan []byte, c.QueueFrames),
		done:       make(chan struct{}),
		writerDone: make(chan struct{}),
		upload:     rate{perSec: float64(c.BytesPerSecond), burst: float64(c.BytesBurst)},
		pings:      rate{perSec: float64(c.PingPerSecond), burst: float64(c.PingBurst)},
		invalid:    rate{perSec: float64(c.InvalidPerMinute) / 60, burst: float64(c.InvalidPerMinute)},
	}
}

// Deliver queues a frame for the writer. False means the queue is full: the client is too slow.
func (s *session) Deliver(frame []byte) bool {
	select {
	case <-s.done:
		return true // closing anyway; the frame is dropped
	default:
	}
	select {
	case s.out <- frame:
		return true
	default:
		return false
	}
}

// Disconnect is the region dropping this player.
func (s *session) Disconnect(why region.DisconnectReason) {
	switch why {
	case region.DisconnectMisbehaving:
		s.end(endKick, proto.KickReasonMisbehaving)
	case region.DisconnectIdle:
		s.end(endKick, proto.KickReasonIdle)
	case region.DisconnectKicked:
		s.end(endKick, proto.KickReasonKicked)
	default:
		s.end(endAbrupt, 0)
	}
}

// end ends the session; the first call wins. The writer then sends any kick and closes.
func (s *session) end(mode endMode, kick proto.KickReason) {
	s.endWith(mode, kick, 0)
}

func (s *session) endWith(mode endMode, kick proto.KickReason, code websocket.StatusCode) {
	s.once.Do(func() {
		s.mode, s.kick, s.code = mode, kick, code
		close(s.done)
	})
}

// run is the session's reader: the handshake, then intents until the connection ends.
func (s *session) run() {
	go s.writeLoop()
	defer func() { <-s.writerDone }()
	defer s.end(endQuiet, 0)
	s.conn.SetReadLimit(proto.MaxClientMessageSize)
	if !s.handshake() {
		return
	}
	if s.character != "" {
		defer s.srv.untrack(s.character, s)
	}
	// Leaving the region saves the player and releases their lease.
	defer s.toRegion(region.Input{Kind: region.InputLeave, Session: s.id})
	// Cancelling readCtx ends the read loop: that's how a silent connection is dropped.
	readCtx, cancelRead := context.WithCancel(context.Background())
	defer cancelRead()
	s.touch()
	go s.keepalive(readCtx, cancelRead)
	s.readLoop(readCtx)
	s.srv.log.Info("player left", "session", s.id, "name", s.name)
}

// handshake reads hello, loads the character and takes its online lease (for a real ticket), and joins
// the player to their region (which then sends welcome).
func (s *session) handshake() bool {
	ctx, cancel := context.WithTimeout(context.Background(), s.srv.cfg.HelloTimeout)
	typ, data, err := s.conn.Read(ctx)
	cancel()
	if err != nil {
		return false
	}
	if typ != websocket.MessageBinary {
		s.endWith(endProtocol, 0, websocket.StatusUnsupportedData)
		return false
	}
	hello, err := proto.CheckHello(data)
	switch {
	case errors.Is(err, proto.ErrProtocolMismatch):
		s.end(endKick, proto.KickReasonRefresh)
		return false
	case err != nil:
		s.endWith(endProtocol, 0, websocket.StatusProtocolError)
		return false
	case hello.ContentHash != s.srv.cfg.ContentHash:
		s.end(endKick, proto.KickReasonRefresh)
		return false
	}
	who, ok := s.srv.checkTicket(hello.Ticket)
	if !ok {
		s.end(endKick, proto.KickReasonBadTicket)
		return false
	}
	s.name = who.name
	join := region.Input{Kind: region.InputJoin, Session: s.id, Client: s, Name: who.name, Role: who.role, Look: who.look,
		HP: persist.HPFull, Premium: who.premium, Account: who.accountID}
	if who.characterID != "" {
		if !s.claim(who, &join) {
			return false
		}
	} else if cat := s.srv.cfg.Items; cat != nil {
		join.Items = devKit(cat)
	}
	if !s.toRegion(join) {
		if s.character != "" { // the regions have stopped: give the lease back
			s.srv.cfg.Saver.Enqueue(persist.Save{CharacterID: s.character, Lease: s.lease, Release: true, LeaseOnly: true})
			s.srv.untrack(s.character, s)
		}
		s.end(endKick, kickShutdown)
		return false
	}
	s.srv.log.Info("player joined", "session", s.id, "name", who.name, "account", who.accountID,
		"character", who.characterID, "region", s.region.ID(), "client_version", hello.ClientVersion)
	return true
}

// claim takes the character's online lease and loads it into join: where it was saved, if that's a
// region this world has, its HP and its XP. A refusal kicks the player.
func (s *session) claim(who joiner, join *region.Input) bool {
	ctx, cancel := context.WithTimeout(context.Background(), s.srv.cfg.ClaimTimeout)
	c, lease, err := s.srv.cfg.Saver.Claim(ctx, who.accountID, who.characterID)
	cancel()
	switch {
	case errors.Is(err, persist.ErrOnline):
		s.srv.log.Info("join refused: already online", "account", who.accountID, "character", who.characterID)
		s.end(endKick, proto.KickReasonAlreadyOnline)
		return false
	case errors.Is(err, persist.ErrNotFound):
		s.srv.log.Warn("join refused: no such character on the account", "account", who.accountID, "character", who.characterID)
		s.end(endKick, proto.KickReasonBadTicket)
		return false
	case err != nil:
		s.srv.log.Error("loading a character failed", "account", who.accountID, "character", who.characterID, "err", err)
		s.end(endKick, proto.KickReasonUnavailable)
		return false
	}
	if cat := s.srv.cfg.Items; cat != nil {
		h := cat.Start()
		if c.Items != nil {
			if h, err = cat.Load(c.Items); err != nil {
				// Refusing the join keeps the items safe until the data or the save is fixed.
				s.srv.log.Error("loading a character's items failed", "character", who.characterID, "err", err)
				s.srv.cfg.Saver.Enqueue(persist.Save{CharacterID: who.characterID, Lease: lease, Release: true, LeaseOnly: true})
				s.end(endKick, proto.KickReasonUnavailable)
				return false
			}
			// Starting-kit items added since the character was made, if there's room.
			for _, st := range cat.TopUp(&h, nil) {
				join.KitAdded = append(join.KitAdded, st.Def.ID)
			}
		}
		join.Items = &h
		bank := cat.NewBank()
		if c.Bank != nil {
			if bank, err = cat.LoadBank(c.Bank); err != nil {
				// The same: never lose what's in the bank.
				s.srv.log.Error("loading a character's bank failed", "character", who.characterID, "err", err)
				s.srv.cfg.Saver.Enqueue(persist.Save{CharacterID: who.characterID, Lease: lease, Release: true, LeaseOnly: true})
				s.end(endKick, proto.KickReasonUnavailable)
				return false
			}
		}
		join.Bank = bank
	}
	if desk := s.srv.cfg.Staff; desk != nil {
		// The account's mute holds in every world and across logins (staff tools).
		ctx, cancel := context.WithTimeout(context.Background(), s.srv.cfg.ClaimTimeout)
		m, err := desk.Mute(ctx, who.accountID)
		cancel()
		if err != nil {
			// Refused rather than let a muted player in unmuted.
			s.srv.log.Error("loading an account's mute failed", "account", who.accountID, "err", err)
			s.srv.cfg.Saver.Enqueue(persist.Save{CharacterID: who.characterID, Lease: lease, Release: true, LeaseOnly: true})
			s.end(endKick, proto.KickReasonUnavailable)
			return false
		}
		now := s.srv.cfg.Now()
		if m.Active(now) {
			join.MutePermanent, join.MuteFor = m.Permanent, m.Left(now)
		}
	}
	s.character, s.lease = who.characterID, lease
	join.Character, join.Lease, join.HP, join.XP = who.characterID, lease, c.HP, c.XP
	join.Stance = region.ParseStance(c.Stance)
	join.AutoRetaliate = c.AutoRetaliate == nil || *c.AutoRetaliate
	join.Hunting = c.Hunting
	join.Quests, join.QuestPoints = c.Quests, c.QuestPoints
	if r, ok := s.srv.regions[c.Region]; ok && c.Pos != nil {
		s.region, join.Start = r, c.Pos
	}
	s.srv.track(who.characterID, s)
	return true
}

func (s *session) readLoop(ctx context.Context) {
	for {
		// Read also answers the client's control frames and delivers pongs to keepalive.
		typ, data, err := s.conn.Read(ctx)
		if err != nil {
			return
		}
		s.touch()
		if typ != websocket.MessageBinary {
			s.endWith(endProtocol, 0, websocket.StatusUnsupportedData)
			return
		}
		now := time.Now()
		if !s.upload.take(now, float64(len(data))) {
			s.end(endKick, proto.KickReasonMisbehaving)
			return
		}
		msgs, err := proto.Decode(data, proto.FromClient)
		if err != nil {
			s.endWith(endProtocol, 0, websocket.StatusProtocolError)
			return
		}
		for _, m := range msgs {
			switch m := m.(type) {
			case *proto.Ping:
				if !s.pings.take(now, 1) {
					if !s.invalid.take(now, 1) {
						s.end(endKick, proto.KickReasonMisbehaving)
						return
					}
					continue
				}
				tick, phase := s.region.Clock().Now()
				frame, _ := proto.Append(nil, &proto.Pong{ClientTime: m.ClientTime, ServerTick: tick, TickPhase: phase})
				if !s.Deliver(frame) {
					s.end(endAbrupt, 0)
					return
				}
			case *proto.Hello: // only ever the first message
				s.endWith(endProtocol, 0, websocket.StatusProtocolError)
				return
			default:
				if !s.toRegion(region.Input{Kind: region.InputIntent, Session: s.id, Msg: m}) {
					return
				}
			}
		}
	}
}

// touch records that we've just heard from the client.
func (s *session) touch() { s.heard.Store(time.Now().UnixNano()) }

// keepalive pings the client every KeepaliveInterval and drops the connection (by cancelling the
// read) once nothing has been heard for SilenceTimeout. Browsers answer WebSocket pings without the
// page's help, so a background tab whose game loop is paused stays connected; the client's own
// pings (clock sync) resume when the tab does.
func (s *session) keepalive(ctx context.Context, cancelRead context.CancelFunc) {
	cfg := s.srv.cfg
	t := time.NewTicker(cfg.KeepaliveInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.done:
			return
		case <-t.C:
		}
		if time.Since(time.Unix(0, s.heard.Load())) > cfg.SilenceTimeout {
			s.srv.log.Info("connection silent", "session", s.id, "name", s.name)
			cancelRead()
			return
		}
		pctx, cancel := context.WithTimeout(ctx, cfg.KeepaliveInterval)
		err := s.conn.Ping(pctx)
		cancel()
		if err == nil {
			s.touch()
			s.srv.keepalivesAnswered.Add(1)
		}
	}
}

// toRegion sends to the player's region's inbox, unless the regions have stopped.
func (s *session) toRegion(in region.Input) bool {
	select {
	case s.region.Inbox() <- in:
		return true
	case <-s.srv.regionDone:
		return false
	}
}

func (s *session) writeLoop() {
	defer close(s.writerDone)
	for {
		select {
		case f := <-s.out:
			ctx, cancel := context.WithTimeout(context.Background(), s.srv.cfg.WriteTimeout)
			err := s.conn.Write(ctx, websocket.MessageBinary, f)
			cancel()
			if err != nil {
				s.end(endAbrupt, 0)
				s.finish()
				return
			}
		case <-s.done:
			s.finish()
			return
		}
	}
}

// finish closes the connection the way end asked for.
func (s *session) finish() {
	switch s.mode {
	case endKick:
		frame, _ := proto.Append(nil, &proto.Kick{Reason: s.kick})
		ctx, cancel := context.WithTimeout(context.Background(), kickWriteTimeout)
		_ = s.conn.Write(ctx, websocket.MessageBinary, frame)
		cancel()
		code, why := websocket.StatusPolicyViolation, kickText[s.kick]
		switch s.kick {
		case proto.KickReasonShutdown:
			code = websocket.StatusGoingAway
		case proto.KickReasonIdle:
			code = websocket.StatusNormalClosure
		case proto.KickReasonUnavailable:
			code = websocket.StatusTryAgainLater
		}
		_ = s.conn.Close(code, why)
	case endProtocol:
		_ = s.conn.Close(s.code, "protocol error")
	default:
		_ = s.conn.CloseNow()
	}
	if s.mode != endQuiet {
		s.srv.log.Info("connection closed by server", "session", s.id, "why", closeText(s))
	}
}

var kickText = map[proto.KickReason]string{
	proto.KickReasonRefresh:       "client out of date: refresh",
	proto.KickReasonBadTicket:     "ticket refused",
	proto.KickReasonShutdown:      "world shutting down",
	proto.KickReasonMisbehaving:   "too many invalid messages",
	proto.KickReasonIdle:          "idle for too long",
	proto.KickReasonAlreadyOnline: "already online",
	proto.KickReasonUnavailable:   "couldn't load the character",
	proto.KickReasonKicked:        "kicked by staff",
}

func closeText(s *session) string {
	switch s.mode {
	case endKick:
		return kickText[s.kick]
	case endProtocol:
		return "protocol error"
	case endAbrupt:
		return "too slow"
	}
	return "closed"
}

// rate is a real-time token bucket for limits the session checks itself.
type rate struct {
	tokens, perSec, burst float64
	last                  time.Time
}

func (r *rate) take(now time.Time, n float64) bool {
	if r.last.IsZero() {
		r.tokens = r.burst
	} else {
		r.tokens = min(r.burst, r.tokens+now.Sub(r.last).Seconds()*r.perSec)
	}
	r.last = now
	if r.tokens < n {
		return false
	}
	r.tokens -= n
	return true
}

// devShells is how many shells a dev player starts with, to try stacking and moving items. Dev
// players are never saved, so nothing they carry lasts.
const devShells = 500

// devKit is a dev player's items: the starting kit, plus some shells and one of every gathering
// tool they don't already have (each tier, to try gathering).
func devKit(cat *item.Catalog) *item.Holder {
	h := cat.Start()
	if shells := cat.Get("shells"); shells != nil {
		_ = h.Add(shells, devShells, item.ReasonDev, nil) // the starting kit leaves room
	}
	for _, d := range cat.All() {
		if d.Tool != nil && h.Count(d) == 0 {
			_ = h.Add(d, 1, item.ReasonDev, nil) // no room: they go without
		}
	}
	return &h
}

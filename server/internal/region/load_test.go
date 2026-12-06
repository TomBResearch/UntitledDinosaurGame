package region

import (
	"encoding/binary"
	"fmt"
	"math/rand/v2"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/navmesh"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/persist"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// The M7 load test (tools/slow-tests.sh, nightly): 300 bots play the whole greybox region, with its
// resource nodes, creatures and NPCs, through the real intents. Each benchmark iteration is one tick;
// run it with -benchtime 6000x for five minutes of play. It fails if the p99 tick is over a fifth of the
// tick (10 ms at 20 Hz), or if any player's download goes over the bandwidth budget
// (docs/architecture/networking.md): 15 KB/s on average, 60 KB/s in any one second. The bytes counted
// are what each session's WebSocket would really carry: every frame the region delivers plus its
// WebSocket header (the server sends unmasked, uncompressed binary frames), and a pong every 5 s for
// the client's pings. It prints a report (Markdown), or writes it to the file UDG_LOAD_REPORT names.
const (
	loadBots         = 300
	loadJoinEvery    = 1                     // ticks between joins: 300 players arrive over 15 s
	loadP99Budget    = 10 * time.Millisecond // a fifth of the 50 ms tick
	loadAvgBudget    = 15_000                // bytes per second, each player's average
	loadPeakBudget   = 60_000                // bytes in any one second, for any player
	loadPingEveryS   = 5                     // the client pings every 5 s (client/net/net_client.gd)
	loadMinChecked   = 60                    // seconds of play before the budgets are enforced
	loadChatEveryMin = 20                    // seconds between a bot's chat lines, at least...
	loadChatEveryMax = 90                    // ...and at most
)

// botActivity is what a load bot is doing.
type botActivity uint8

const (
	botIdle botActivity = iota
	botWalk
	botFight
	botGather
	botBank
)

var botActivityNames = [...]string{"idle", "walk", "fight", "gather", "bank"}

// botStyle is how a bot fights: the three weapon kinds in the starting kit.
type botStyle uint8

const (
	botMelee botStyle = iota // the bone club
	botSling                 // the Fern slingshot and stone shot
	botStaff                 // the Fern staff and bone charm stones
)

// meterClient keeps what one session is sent in the current tick, so the bench can count it after
// the tick (outside the timed part), and adds up the bytes on the wire.
type meterClient struct {
	frames  [][]byte
	dropped DisconnectReason
}

func (c *meterClient) Deliver(b []byte) bool           { c.frames = append(c.frames, b); return true }
func (c *meterClient) Disconnect(why DisconnectReason) { c.dropped = why }

// wsHeader is the size of a server-to-client WebSocket frame header for a payload of n bytes
// (RFC 6455 5.2: unmasked, so 2 bytes plus the extended length).
func wsHeader(n int) int {
	switch {
	case n < 126:
		return 2
	case n < 1<<16:
		return 4
	}
	return 10
}

type loadBot struct {
	s      SessionID
	c      *meterClient
	style  botStyle
	joined uint32 // the tick it joined (0: not yet)

	act      botActivity
	since    uint32   // when the activity began
	decideAt uint32   // idle until this tick
	target   EntityID // the creature or node
	chatAt   uint32
	skillAt  uint32 // the next ability press while fighting
	deposits []uint8

	// Bytes on the wire: in total, in each of the last 20 ticks (a one-second window), and the most
	// in any one second.
	bytes, window, peak int
	steady              int   // the most in any one second from a second after joining
	ring                []int // by tick mod the tick rate
	joinFrame           int   // the size of the join frame (everything in view)
}

// BenchmarkLoad300 is the M7 300-bot load test (see the constants above).
func BenchmarkLoad300(b *testing.B) {
	c, rf := testData(b)
	h := harnessFor(b, c, rf) // the whole greybox: nodes, creatures (the quest areas' too) and NPCs
	hz := uint32(h.hz)
	rng := rand.New(rand.NewPCG(7, 300))

	pongFrame, err := proto.Append(nil, &proto.Pong{ClientTime: 1 << 40, ServerTick: 1 << 20, TickPhase: 255})
	if err != nil {
		b.Fatal(err)
	}
	pongBytes := len(pongFrame) + wsHeader(len(pongFrame))

	// Random places to walk to: polygon centres.
	polys := h.mesh.PolygonCount()
	centre := func(p int) navmesh.Vec3 {
		v := h.mesh.Polygon(p)
		return v[0].Add(v[1]).Add(v[2]).Scale(1.0 / 3)
	}

	bots := make([]*loadBot, loadBots)
	for i := range bots {
		bots[i] = &loadBot{s: SessionID(i + 1), c: &meterClient{}, style: botStyle(i % 3), ring: make([]int, hz)}
	}
	// join builds a varied character: every skill at a random level from 5 to 60 (so bots can gather
	// different nodes and fight the creatures their Hunting allows), with the starting kit, plenty of
	// ammo for a long fight, and a pack part full of logs, so some fill up and go to the bank.
	join := func(bt *loadBot) {
		xp := map[string]int64{}
		for _, s := range c.Skills {
			xp[s.ID] = c.XP.XPForLevel(5 + rng.IntN(56))
		}
		items := c.Items.Start()
		for _, extra := range []string{"stone_shot", "bone_charm_stone"} {
			if err := items.Add(c.Items.Get(extra), 5000, item.ReasonTest, nil); err != nil {
				b.Fatal(err)
			}
		}
		for range rng.IntN(item.InventorySize - 9) { // a pack part full from earlier play
			if err := items.Add(c.Items.Get("logs"), 1, item.ReasonTest, nil); err != nil {
				b.Fatal(err)
			}
		}
		h.send(Input{Kind: InputJoin, Session: bt.s, Client: bt.c, Name: fmt.Sprintf("Bot%d", bt.s),
			Character: fmt.Sprintf("bot-%d", bt.s), Lease: "lease", HP: persist.HPFull, XP: xp, Items: &items,
			AutoRetaliate: true, Premium: true})
		bt.joined = h.r.tick + 1
		bt.decideAt = bt.joined + 2 + uint32(rng.IntN(40))
		bt.chatAt = bt.joined + hz*uint32(5+rng.IntN(loadChatEveryMax))
	}
	// equip wields the bot's weapon from the starting kit (step 0) and wears its ammo (step 1).
	gear := [...][2]string{botMelee: {"bone_club"}, botSling: {"fern_slingshot", "stone_shot"}, botStaff: {"fern_staff", "bone_charm_stone"}}
	equip := func(bt *loadBot, e *entity, step int) {
		id := gear[bt.style][step]
		for s := range item.InventorySize {
			if st := e.items.Inventory(s); id != "" && !st.Empty() && st.Def.ID == id {
				h.send(Input{Kind: InputIntent, Session: bt.s, Msg: &proto.ItemAction{Container: proto.ItemContainerInventory,
					Slot: uint8(s), ItemID: id, Option: proto.ItemOptionEquip}})
				return
			}
		}
	}
	var banked int
	keep := map[string]bool{} // the starting kit's tools, weapons and ammo: everything else is banked
	start := c.Items.Start()
	for i := range item.InventorySize {
		if st := start.Inventory(i); !st.Empty() {
			keep[st.Def.ID] = true
		}
	}

	lines := []string{"hi", "anyone want to hunt raptors?", "selling flint", "lol", "where is the bank",
		"gz!", "brb", "this rock is taken", "follow me", "how do i get to the plateau", "nice drop",
		"what level is the matriarch", "ty", "afk a sec", "need a hand with the herd?"}

	idle := func(bt *loadBot, minS, maxS int) {
		bt.act, bt.target = botIdle, 0
		bt.decideAt = h.r.tick + uint32(minS)*hz + uint32(rng.IntN((maxS-minS)*int(hz)+1))
	}
	near := func(e *entity, d float64, ok func(*entity) bool) EntityID {
		var picks []EntityID
		for i := range h.r.ents {
			o := &h.r.ents[i]
			if o.id != 0 && ok(o) && o.pos.Dist(e.pos) < d {
				picks = append(picks, o.id)
			}
		}
		if len(picks) == 0 {
			return 0
		}
		return picks[rng.IntN(len(picks))]
	}
	walk := func(bt *loadBot, e *entity) {
		var to navmesh.Vec3
		for range 10 {
			if to = centre(rng.IntN(polys)); to.Dist(e.pos) < 60 {
				break
			}
		}
		if to.Dist(e.pos) >= h.r.cfg.MaxClickDistance {
			return
		}
		h.send(Input{Kind: InputIntent, Session: bt.s, Msg: &proto.MoveTo{Position: quantise(to)}})
		bt.act, bt.since = botWalk, h.r.tick
	}
	fight := func(bt *loadBot, e *entity) bool {
		t := near(e, 100, func(o *entity) bool { return o.creature != nil && !o.dead })
		if t == 0 {
			return false
		}
		h.send(Input{Kind: InputIntent, Session: bt.s, Msg: &proto.Attack{Entity: uint32(t)}})
		bt.act, bt.since, bt.target = botFight, h.r.tick, t
		bt.skillAt = h.r.tick + hz*uint32(3+rng.IntN(8))
		return true
	}
	gatherFrom := func(bt *loadBot, e *entity) bool {
		t := near(e, 100, func(o *entity) bool {
			return o.node != nil && o.node.left > 0 && e.skills.Level(o.node.def.Skill) >= o.node.def.Level
		})
		if t == 0 {
			return false
		}
		h.send(Input{Kind: InputIntent, Session: bt.s, Msg: &proto.Gather{Entity: uint32(t)}})
		bt.act, bt.since, bt.target = botGather, h.r.tick, t
		return true
	}
	full := func(e *entity) bool {
		for i := range item.InventorySize {
			if e.items.Inventory(i).Empty() {
				return false
			}
		}
		return true
	}
	bank := func(bt *loadBot) {
		h.send(Input{Kind: InputIntent, Session: bt.s, Msg: &proto.BankOpen{Bank: 0}})
		bt.act, bt.since, bt.deposits = botBank, h.r.tick, bt.deposits[:0]
		banked++
	}

	// drive sends this tick's intents for each bot: what a player at the keyboard would click.
	drive := func() {
		tick := h.r.tick + 1 // the tick the intents arrive in
		for i, bt := range bots {
			switch {
			case bt.joined == 0:
				if tick >= uint32(1+i*loadJoinEvery) {
					join(bt)
				}
				continue
			}
			id, ok := h.r.sessions[bt.s]
			if !ok {
				continue // dropped: reported at the end
			}
			e := h.r.get(id)
			if tick == bt.joined+1 || tick == bt.joined+2 {
				equip(bt, e, int(tick-bt.joined-1))
				continue
			}
			if tick >= bt.chatAt {
				h.send(Input{Kind: InputIntent, Session: bt.s, Msg: &proto.ChatSay{Text: lines[rng.IntN(len(lines))]}})
				bt.chatAt = tick + hz*uint32(loadChatEveryMin+rng.IntN(loadChatEveryMax-loadChatEveryMin))
			}
			if e.dead {
				bt.act, bt.decideAt = botIdle, tick+hz*uint32(2+rng.IntN(4))
				continue
			}
			busy := tick - bt.since
			switch bt.act {
			case botIdle:
				if tick < bt.decideAt {
					continue
				}
				switch roll := rng.IntN(100); {
				case full(e):
					bank(bt)
				case roll < 35:
					walk(bt, e)
				case roll < 70:
					if !fight(bt, e) {
						walk(bt, e)
					}
				default:
					if !gatherFrom(bt, e) {
						walk(bt, e)
					}
				}
			case botWalk:
				switch {
				case !e.moving:
					idle(bt, 0, 4)
				case rng.IntN(60*int(hz)) < int(hz): // about once a minute of walking: a change of mind
					walk(bt, e)
				}
			case botFight:
				t := h.r.get(bt.target)
				switch {
				case t == nil || t.dead || e.target != bt.target && busy > hz || busy > 45*hz:
					idle(bt, 1, 6)
				case tick >= bt.skillAt:
					key := uint8(2)
					if rng.IntN(2) == 0 {
						key = 4
					}
					h.send(Input{Kind: InputIntent, Session: bt.s, Msg: &proto.UseAbility{Key: key}})
					bt.skillAt = tick + hz*uint32(5+rng.IntN(10))
				}
			case botGather:
				switch {
				case full(e):
					bank(bt)
				case busy > hz && !e.gathering && !e.moving && e.goal.kind == goalNone, busy > 90*hz:
					idle(bt, 1, 6)
				}
			case botBank:
				switch {
				case e.bankOpen:
					deposited := false
					for s := range item.InventorySize {
						st := e.items.Inventory(s)
						if st.Empty() || keep[st.Def.ID] || slices.Contains(bt.deposits, uint8(s)) {
							continue
						}
						h.send(Input{Kind: InputIntent, Session: bt.s, Msg: &proto.BankDeposit{Slot: uint8(s), ItemID: st.Def.ID, Qty: uint32(st.Qty)}})
						bt.deposits = append(bt.deposits, uint8(s))
						deposited = true
						break // one click a tick
					}
					if !deposited {
						idle(bt, 1, 4) // walking off later closes the bank
					}
				case busy > 40*hz || busy > hz && !e.moving && e.goal.kind == goalNone:
					idle(bt, 1, 4)
				}
			}
		}
	}

	// count adds up what each bot was sent this tick, outside the timed part.
	type msgStat struct{ count, bytes int }
	byType := map[proto.MsgID]*msgStat{}
	count := func() {
		tick := h.r.tick
		for i, bt := range bots {
			if bt.joined == 0 || tick < bt.joined {
				continue
			}
			n := 0
			for _, f := range bt.c.frames {
				n += len(f) + wsHeader(len(f))
				for m := f; len(m) > 0; {
					l, k := binary.Uvarint(m[1:])
					size := 1 + k + int(l)
					st := byType[proto.MsgID(m[0])]
					if st == nil {
						st = &msgStat{}
						byType[proto.MsgID(m[0])] = st
					}
					st.count++
					st.bytes += size
					m = m[size:]
				}
			}
			if tick == bt.joined {
				bt.joinFrame = n
			}
			bt.c.frames = bt.c.frames[:0]
			if (tick+uint32(i))%(loadPingEveryS*hz) == 0 {
				n += pongBytes
			}
			bt.bytes += n
			slot := int(tick % hz)
			bt.window += n - bt.ring[slot]
			bt.ring[slot] = n
			bt.peak = max(bt.peak, bt.window)
			if tick >= bt.joined+hz {
				bt.steady = max(bt.steady, bt.window)
			}
		}
	}

	times := make([]time.Duration, 0, b.N)
	acts := [len(botActivityNames)]int{}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		b.StopTimer()
		drive()
		b.StartTimer()
		began := time.Now()
		h.r.Step()
		took := time.Since(began)
		b.StopTimer()
		times = append(times, took)
		count()
		for _, bt := range bots {
			acts[bt.act]++
		}
		b.StartTimer()
	}
	b.StopTimer()

	// The report.
	slices.Sort(times)
	pct := func(p float64) time.Duration { return times[min(len(times)-1, int(float64(len(times))*p))] }
	end := h.r.tick
	var avgs []float64
	var peakBot, avgBot *loadBot
	var worstAvg float64
	var joinMax, dropped, steady int
	for _, bt := range bots {
		if bt.joined == 0 {
			continue
		}
		if bt.c.dropped != 0 {
			dropped++
		}
		secs := float64(end-bt.joined+1) / float64(hz)
		avg := float64(bt.bytes) / secs
		avgs = append(avgs, avg)
		if avg > worstAvg {
			worstAvg, avgBot = avg, bt
		}
		if peakBot == nil || bt.peak > peakBot.peak {
			peakBot = bt
		}
		joinMax = max(joinMax, bt.joinFrame)
		steady = max(steady, bt.steady)
	}
	slices.Sort(avgs)
	var sumAvg float64
	for _, a := range avgs {
		sumAvg += a
	}
	seconds := float64(b.N) / float64(hz)

	var rep strings.Builder
	fmt.Fprintf(&rep, "### 300-bot load test\n\n%d bots on test_greybox for %d ticks (%.0f s of play); %d players in the region at the end, %d dropped.\n\n",
		loadBots, b.N, seconds, h.r.Players(), dropped)
	fmt.Fprintf(&rep, "| Tick time | |\n|---|---|\n| p50 | %.3f ms |\n| p99 | %.3f ms (budget %v) |\n| max | %.3f ms |\n\n",
		ms(pct(0.50)), ms(pct(0.99)), loadP99Budget, ms(times[len(times)-1]))
	if len(avgs) > 0 {
		fmt.Fprintf(&rep, "| Download per player | |\n|---|---|\n| average, mean of all players | %.2f KB/s |\n| average, median player | %.2f KB/s |\n| average, busiest player | %.2f KB/s (budget %d KB/s) |\n| peak, busiest second of any player | %.2f KB/s (budget %d KB/s) |\n| peak, leaving out each player's first second | %.2f KB/s |\n| largest join frame (everything in view) | %.2f KB |\n\n",
			sumAvg/float64(len(avgs))/1000, avgs[len(avgs)/2]/1000, worstAvg/1000, loadAvgBudget/1000,
			float64(peakBot.peak)/1000, loadPeakBudget/1000, float64(steady)/1000, float64(joinMax)/1000)
	}
	type row struct {
		id proto.MsgID
		st *msgStat
	}
	var rows []row
	var total int
	for id, st := range byType {
		rows = append(rows, row{id, st})
		total += st.bytes
	}
	slices.SortFunc(rows, func(a, b row) int { return b.st.bytes - a.st.bytes })
	fmt.Fprintf(&rep, "| Busiest message types (all players) | Messages | Bytes | Share | Avg size |\n|---|---|---|---|---|\n")
	for _, r := range rows[:min(10, len(rows))] {
		fmt.Fprintf(&rep, "| %v | %d | %d | %.1f%% | %.1f B |\n", r.id, r.st.count, r.st.bytes,
			100*float64(r.st.bytes)/float64(max(total, 1)), float64(r.st.bytes)/float64(r.st.count))
	}
	var actTotal int
	for _, n := range acts {
		actTotal += n
	}
	fmt.Fprintf(&rep, "\nTime spent by the bots:")
	for i, n := range acts {
		fmt.Fprintf(&rep, " %s %.0f%%", botActivityNames[i], 100*float64(n)/float64(max(actTotal, 1)))
	}
	st := h.r.Stats
	fmt.Fprintf(&rep, ".\n\nWhat happened: %d attacks, %d swings, %d creatures killed, %d player deaths, %d abilities used, %d gather attempts, %d chat lines, %d bank visits.\n",
		st.Attacks, st.Swings, st.CreaturesKilled, st.PlayerDeaths, st.AbilitiesUsed, st.GatherAttempts, st.ChatSent, banked)

	b.ReportMetric(float64(pct(0.50).Nanoseconds()), "p50-ns/tick")
	b.ReportMetric(float64(pct(0.99).Nanoseconds()), "p99-ns/tick")
	b.ReportMetric(float64(times[len(times)-1].Nanoseconds()), "max-ns/tick")
	b.ReportMetric(worstAvg, "max-avg-B/s/player")
	if peakBot != nil {
		b.ReportMetric(float64(peakBot.peak), "max-peak-B/s/player")
	}

	if seconds < loadMinChecked {
		return // the probe run with b.N = 1, or a short local run: nothing to judge yet
	}
	if path := os.Getenv("UDG_LOAD_REPORT"); path != "" {
		if err := os.WriteFile(path, []byte(rep.String()), 0o644); err != nil {
			b.Error(err)
		}
	} else {
		fmt.Print(rep.String()) // not b.Log, which go test cuts short for benchmarks
	}
	if dropped > 0 || h.r.Players() != loadBots {
		b.Errorf("%d bots were dropped; %d of %d are in the region", dropped, h.r.Players(), loadBots)
	}
	if p99 := pct(0.99); p99 > loadP99Budget {
		b.Errorf("p99 tick %.3f ms is over the %v budget", ms(p99), loadP99Budget)
	}
	if worstAvg > loadAvgBudget {
		b.Errorf("bot %d averaged %.2f KB/s, over the %d KB/s budget", avgBot.s, worstAvg/1000, loadAvgBudget/1000)
	}
	if peakBot.peak > loadPeakBudget {
		b.Errorf("bot %d was sent %.2f KB in one second, over the %d KB/s peak budget", peakBot.s, float64(peakBot.peak)/1000, loadPeakBudget/1000)
	}
}

func ms(d time.Duration) float64 { return float64(d.Nanoseconds()) / 1e6 }

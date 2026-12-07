// Package region is the simulation of one region of a world (docs/architecture/world-server.md).
//
// A Region owns its entities, navmesh pathfinder and spatial grid. Nothing else touches them: sessions
// talk to it only through its inbox, and it talks back only through each player's Client. Step runs
// one tick. Tests call Step directly, so a whole walk runs in microseconds with no real time involved
// (CLAUDE.md rule 5); Run is the real-time loop used by cmd/world.
package region

import (
	crand "crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/ability"
	"math"
	"math/rand/v2"
	"time"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/chat"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/combat"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/content"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/dialogue"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/drops"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/gather"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/hunting"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/navmesh"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/persist"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/quest"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/recipe"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/report"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/skills"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/staff"
)

// Client is how a region sends to one connected player. The region calls both methods from its tick
// goroutine, so neither may block.
type Client interface {
	// Deliver hands over one encoded frame (all of a tick's events for this player), which the client
	// now owns. It returns false if the client's outbound queue is full: the region then drops the
	// player and calls Disconnect(DisconnectTooSlow).
	Deliver(frame []byte) bool
	// Disconnect tells the connection to close. The player has already been removed from the region.
	Disconnect(reason DisconnectReason)
}

// DisconnectReason says why the region dropped a player.
type DisconnectReason uint8

const (
	// DisconnectMisbehaving: more than the allowed number of invalid intents in a minute.
	DisconnectMisbehaving DisconnectReason = iota + 1
	// DisconnectTooSlow: the client's outbound queue overflowed.
	DisconnectTooSlow
	// DisconnectIdle: no input for Config.IdleTicks (the idle logout).
	DisconnectIdle
	// DisconnectKicked: a staff member kicked them (staff.go).
	DisconnectKicked
)

func (d DisconnectReason) String() string {
	switch d {
	case DisconnectMisbehaving:
		return "misbehaving"
	case DisconnectTooSlow:
		return "too slow"
	case DisconnectIdle:
		return "idle"
	case DisconnectKicked:
		return "kicked"
	}
	return fmt.Sprintf("DisconnectReason(%d)", uint8(d))
}

// SessionID identifies one connection. The world assigns them; the region maps them to entities.
type SessionID uint64

// InputKind says what an inbox Input is.
type InputKind uint8

const (
	// InputJoin adds a player: Session, Client, Name and Role are set.
	InputJoin InputKind = iota + 1
	// InputLeave removes the session's player (it disconnected). Unknown sessions are ignored.
	InputLeave
	// InputIntent is a decoded client message (move_to, chat_say) from the session's player.
	InputIntent
	// InputNotice sends Msg, a *proto.SystemMessage, to every player in the region (the shutdown
	// warning). Session is unused.
	InputNotice
	// InputStaff is the staff Desk's decision on a staff action a player here asked for (Staff).
	InputStaff
	// InputReport is the report Desk's answer to a report a player here sent (Report).
	InputReport
)

// Input is one item in a region's inbox.
type Input struct {
	Kind    InputKind
	Session SessionID
	Client  Client        // InputJoin
	Name    string        // InputJoin: the display name, already validated
	Role    proto.Role    // InputJoin: the account's role, shown as a chat badge
	Look    *proto.Look   // InputJoin: the character's appearance, or nil (dev players: the default)
	Msg     proto.Message // InputIntent, InputNotice

	// InputJoin, for a saved character (empty for dev players, who are never saved): its id and the
	// online lease the world holds for it.
	Character, Lease string
	// InputJoin: where the player starts, as saved, or nil for a spawn point. A position that isn't
	// on this region's navmesh (within the snap radius) is ignored.
	Start *proto.Pos
	// InputJoin: the saved HP (persist.HPFull for full).
	HP int32
	// InputJoin: the saved XP by skill id (nil for none: a new character or a dev player).
	XP map[string]int64
	// InputJoin: the player's inventory and equipment, as loaded (or a new character's starting kit),
	// which the region copies. Nil: nothing, and a saved character's items are then left as they are
	// in the database rather than saved.
	Items *item.Holder
	// InputJoin: the player's bank, as loaded (empty for a new character or a dev player), which the
	// region now owns. Nil: an empty bank that's never saved, leaving the database's as it is.
	Bank *item.Bank
	// InputJoin: the saved combat stance (attack for a new character or a dev player).
	Stance proto.Stance
	// InputJoin: whether auto-retaliate is on (true for a new character or a dev player).
	AutoRetaliate bool
	// InputJoin: the saved Hunting task, points and streak (nil for none: a new character or a dev
	// player).
	Hunting *persist.Hunting
	// InputJoin: whether the account has Premium (staff count as Premium), for premium quests.
	Premium bool
	// InputJoin: the saved quests and quest points (none for a new character or a dev player).
	Quests      []persist.Quest
	QuestPoints int
	// InputJoin: the item ids a starting-kit top-up just added to Items (item.Catalog.TopUp), which
	// the player is told about.
	KitAdded []string
	// InputJoin: the platform account id ("" for dev players), which staff actions name them by.
	Account string
	// InputJoin: the account's mute, as saved when they joined: for good, or for MuteFor more (0: not
	// muted).
	MutePermanent bool
	MuteFor       time.Duration
	// InputStaff: the decision.
	Staff *staff.Decision
	// InputReport: the decision.
	Report *report.Decision
}

// hpFullSaved is how full HP is saved.
const hpFullSaved = persist.HPFull

// Saver takes character saves off the tick (persist.Saver). Enqueue must never block or wait for the
// database.
type Saver interface {
	Enqueue(persist.Save)
}

// Config is a region's settings. Game numbers (tick rate, walk speed) come from data/; the rest are
// engine settings with defaults from DefaultConfig.
type Config struct {
	// TickHz is ticks per second (data/progression.json server.tick_hz).
	TickHz int
	// WalkSpeed is the player walk speed in metres per second (data/progression.json
	// movement.walk_speed_m_s). It's sent in cm/s, rounded.
	WalkSpeed float64
	// CellSize is the interest grid's cell size in metres.
	CellSize float64
	// ViewRadius (metres): a player sees every cell whose centre is within this distance of the centre
	// of their own cell.
	ViewRadius float64
	// MaxClickDistance (metres): a move_to further than this from the player is invalid.
	MaxClickDistance float64
	// InboxSize is the inbox channel's buffer.
	InboxSize int
	// Paths limits path finding.
	Paths navmesh.Limits
	// ChatRadius (metres, data/progression.json chat.radius_m): a chat line reaches every player within
	// this 3D distance of the speaker. It must fit inside the view (see New).
	ChatRadius float64
	// ChatMaxChars (data/progression.json chat.max_chars) is the longest chat line in code points,
	// after cleaning. Longer lines are invalid.
	ChatMaxChars int
	// ChatFilter masks words in chat (data/chat_filter.json). Nil masks nothing.
	ChatFilter *chat.Filter
	// Rate limits per player, per message type (docs/architecture/networking.md), and the invalid
	// intent limit that disconnects a player (docs/architecture/security.md). ItemLimit is shared by
	// item_action and item_move.
	MoveLimit, ChatLimit, ItemLimit, InvalidLimit Limit
	// StaffLimit is the staff intents' rate limit. Over it is invalid, and isn't audited.
	StaffLimit Limit
	// ReportLimit is report_player's rate limit, which keeps a flood off the platform. Over it is
	// invalid. The hourly limit on reports sent (reports.per_hour) is the report Desk's.
	ReportLimit Limit

	// Saver gets each saved character's saves: every SaveEvery ticks if it changed, and when it leaves
	// the region for any reason (releasing its lease). Nil saves nothing.
	Saver Saver
	// SaveEvery is how often (in ticks) a player whose position or HP changed is saved. 0: only when
	// they leave.
	SaveEvery uint32
	// IdleTicks: a player who sends no intent for this many ticks is logged out (the idle logout,
	// data/progression.json session.idle_logout_s). 0 turns it off. IdleWarnTicks before that, they get
	// system_message(idle_warning).
	IdleTicks, IdleWarnTicks uint32

	// Reach (metres, data/progression.json interact.reach_m): how close a player must be to use a bank
	// or pick up an item. Players walk up to it first (interact.go).
	Reach float64
	// GroundTicks (data/progression.json ground_items.visible_s): how long an item lies on the ground,
	// seen only by its owner, before it disappears.
	GroundTicks uint32

	// Items is the item catalog (data/items.json). Only the "::item" dev command uses it; items
	// themselves come with the players who carry them.
	Items *item.Catalog
	// Skills is the skill list and XP curve (data/skills.json, data/progression.json). Required.
	Skills *skills.Catalog
	// Nodes is the resource node types (data/nodes/). Required if the region file has resource nodes.
	Nodes *gather.Catalog
	// StandM (data/progression.json gathering.stand_m): clicking a node walks the player to this far
	// from it, on their side. They gather once within Reach of it, like any other walk-up.
	StandM float64
	// Recipes is the stations and recipes (data/stations.json, data/recipes/). Required if the region
	// file has stations.
	Recipes *recipe.Catalog
	// EatTicks (data/progression.json eating.delay_ms): after eating, a player can't eat again, or
	// attack, for this many ticks.
	EatTicks uint32
	// Seed seeds the region's random numbers (gathering rolls, node yields). 0 picks one at random;
	// tests set it so they're repeatable.
	Seed uint64
	// Ledger, if set, is told about every item the region creates or destroys (the invariant test).
	Ledger item.Ledger
	// Combat is the combat rules (data/combat.json). Required.
	Combat *combat.Rules
	// Creatures is the creature types (data/creatures/). Required if the region file has creature
	// spawns.
	Creatures *combat.CreatureCatalog
	// Abilities is the ability keys 1-4 and the ground shapes' minimum warning (data/abilities.json).
	// Required.
	Abilities *ability.Catalog

	// Hunting is the Hunting tasks and Hunt points rules (data/hunting.json). Nil: no tasks, and no
	// creature needs a Hunting level.
	Hunting *hunting.Catalog
	// Dialogue is the NPC types and their dialogue (data/npcs/, data/dialogue/). Required if the region
	// file has NPCs.
	Dialogue *dialogue.Catalog
	// Hooks are dialogue's ways into the quest engine and other engines (dialogue.go). The region
	// keeps a copy, which engines in this package add to in New.
	Hooks DialogueHooks
	// Quests is the quests (data/quests/). Nil: no quests (every hook refuses).
	Quests *quest.Catalog

	// RareDrops gets an audit row for each rare drop a saved character gets (persist.Saver). Nil
	// audits nothing.
	RareDrops RareDropLog

	// Staff decides staff actions (staff.go): the world's staff.Desk. Nil refuses them all as
	// unavailable.
	Staff StaffDesk

	// Reports sends players' reports to the platform (report.go): the world's report.Desk. Nil: every
	// report fails.
	Reports ReportDesk
	// ReportChatLines (data/progression.json reports.chat_lines) is how many of the last chat lines
	// each player was sent are kept, in memory only, to go with a report they send. 0 keeps none.
	ReportChatLines int
	// ReportDetailsMaxChars (data/progression.json reports.details_max_chars) is the longest a
	// report's details may be, in code points after cleaning. Longer is invalid.
	ReportDetailsMaxChars int

	// DevCommands lets dev players (dev tickets, never saved) use the "::" chat commands in
	// devcommands.go, such as "::xp lumberjacking 500". Off by default, and never for saved
	// characters whatever it's set to.
	DevCommands bool
}

// Limit is a token bucket: PerMinute tokens a minute, holding at most Burst.
type Limit struct{ PerMinute, Burst int }

// DefaultConfig gives the spec's engine settings for the given tick rate and walk speed.
func DefaultConfig(tickHz int, walkSpeed float64) Config {
	return Config{
		TickHz:           tickHz,
		WalkSpeed:        walkSpeed,
		CellSize:         16,
		ViewRadius:       64,
		MaxClickDistance: 150,
		InboxSize:        4096,
		Paths:            navmesh.DefaultLimits,
		MoveLimit:        Limit{PerMinute: 600, Burst: 10}, // 10/s
		ChatLimit:        Limit{PerMinute: 60, Burst: 3},   // 1/s, burst 3
		ItemLimit:        Limit{PerMinute: 600, Burst: 10}, // 10/s
		StaffLimit:       Limit{PerMinute: 30, Burst: 5},   // one every 2 s, burst 5
		ReportLimit:      Limit{PerMinute: 6, Burst: 3},    // one every 10 s, burst 3
		InvalidLimit:     Limit{PerMinute: 50, Burst: 50},  // more than 50 a minute disconnects
		SaveEvery:        uint32(60 * tickHz),              // world-server.md: every 60 s if changed
	}
}

// ConfigFor is DefaultConfig with the game numbers from data/.
func ConfigFor(c *content.Content) Config {
	cfg := DefaultConfig(c.Progression.Server.TickHz, c.Progression.Movement.WalkSpeed)
	cfg.ChatRadius = c.Progression.Chat.RadiusM
	cfg.ChatMaxChars = c.Progression.Chat.MaxChars
	cfg.ChatFilter = c.ChatFilter
	cfg.ReportChatLines = c.Progression.Reports.ChatLines
	cfg.ReportDetailsMaxChars = c.Progression.Reports.DetailsMaxChars
	hz := c.Progression.Server.TickHz
	cfg.IdleTicks = uint32(c.Progression.Session.IdleLogoutS * hz)
	cfg.IdleWarnTicks = uint32(c.Progression.Session.IdleWarningS * hz)
	cfg.Skills = c.SkillSet
	cfg.Reach = c.Progression.Interact.ReachM
	cfg.GroundTicks = uint32(c.Progression.GroundItems.VisibleS * hz)
	cfg.Nodes = c.Nodes
	cfg.StandM = c.Progression.Gathering.StandM
	cfg.Recipes = c.Recipes
	cfg.EatTicks = uint32(c.Progression.Eating.DelayMs * hz / 1000)
	cfg.Combat = c.Combat
	cfg.Creatures = c.Creatures
	cfg.Abilities = c.Abilities
	cfg.Hunting = c.Hunting
	cfg.Dialogue = c.Dialogue
	cfg.Quests = c.Quests
	cfg.Items = c.Items
	return cfg
}

// Stats counts what a region has dropped. Read it only from the tick goroutine (or after Run returns).
type Stats struct {
	// Invalid intents, by reason. Each one is dropped without a reply.
	MoveRateLimited, MoveTooFar, UnknownIntent uint64
	ChatRateLimited, ChatTooLong               uint64
	// Chat lines that were dropped without counting as invalid: empty once cleaned, or from a muted
	// player.
	ChatEmpty, ChatMuted uint64
	// Chat lines sent, and how many of them had a word masked. Never the text itself.
	ChatSent, ChatFiltered uint64
	// Item intents (item_action, item_move, the bank's and ground_take): over the rate limit or
	// invalid (both counted as invalid intents), refused (fair, but against the rules just then: the
	// player is told), and done.
	ItemRateLimited, ItemInvalid, ItemRefused, ItemDone uint64
	// Banks opened, and deposits and withdrawals done.
	BankOpens, BankMoves uint64
	// Ground items: dropped by players, spawned as loot, picked up, and expired.
	ItemsDropped, ItemsLooted, ItemsTaken, ItemsExpired uint64
	// Players dropped by the region.
	Misbehaving, TooSlow, Idle uint64
	// Saves handed to the Saver.
	Saves uint64
	// XP grants that added XP, and the level-ups they caused (one per grant that raised a level).
	XPGrants, LevelUps uint64
	// Gathering: gather intents naming something that isn't a node in range (invalid), players who
	// started, attempts made, successes, and nodes used up.
	GatherInvalid, GatherStarted, GatherAttempts, GatherSuccesses, NodesDepleted uint64
	// Making: make menus sent, players who started making, actions that made the recipe, and actions
	// that failed (burnt food).
	MakeMenus, MakeStarted, Made, MakeFailed uint64
	// Eating: food eaten, and eats ignored because the player ate too recently.
	Eaten, EatTooSoon uint64
	// Drinking: potions drunk, and drinks refused because the player already had bigger boosts.
	Drunk, DrinkRefused uint64
	// Combat: attack intents naming something that isn't a creature in range (invalid), attacks
	// started, swings made, creatures that gave up a chase at their leash, deaths, and creatures
	// (re)spawned.
	AttackInvalid, Attacks, Swings, Leashed, CreaturesKilled, PlayerDeaths, CreaturesSpawned uint64
	// Rare drops (1 in 100 kills or rarer) rolled.
	RareDrops uint64
	// Auto-retaliations started, and HP regenerations given.
	Retaliations, Regens uint64
	// Abilities: use_ability intents that weren't fair (a key that doesn't exist, a dash too far), keys
	// that did nothing (ability_message), abilities used, bleed hits, and hits that did nothing because
	// the player was dashing.
	AbilityInvalid, AbilityRefused, AbilitiesUsed, BleedHits, Dodged uint64
	// Ground shapes cast, landed, and players they hit.
	ShapesCast, ShapesLanded, ShapeHits uint64
	// Bosses (boss.go): ground attacks cast, calls for help, creatures that came and went, and
	// fights an aggressive creature started.
	BossAttacks, BossCalls, Summoned, SummonsGone, Aggro uint64
	// Ranged and Voodoo: shots fired and charm stones cast, shots left on the ground to pick up (a new
	// pile or added to one), and attacks refused for having no ammo, ammo too good for the weapon, or
	// ammo for the other kind of weapon.
	ShotsFired, ShotsRecovered, NoAmmo, AmmoTooStrong, WrongAmmo uint64
	// Key 2: creatures knocked back (that moved) and bound. Key 4: creatures splashed by a blast.
	KnockedBack, Bound, BlastSplashes uint64
	// Hunting: tasks given, finished and skipped, kills that counted for a task, and attacks refused
	// for the player's Hunting level.
	HuntTasksGiven, HuntTasksDone, HuntTasksSkipped, HuntKills, HuntGated uint64
	// Dialogue: talk_to intents naming something that isn't an NPC in range (invalid), conversations
	// started and ended, lines sent, options picked, replies that weren't fair (invalid: continuing a
	// line with options, an option that wasn't offered), options refused (a condition stopped holding,
	// or an effect couldn't happen), and replies that came too late (to an older line, or after the
	// conversation ended).
	TalkInvalid, Talks, TalksEnded, DialogueLines, DialogueChoices, DialogueInvalid, DialogueRefused, DialogueStale uint64
	// Quests: started, stages entered (including the first), completed, kills that counted, and items
	// used on something for one.
	QuestsStarted, QuestStages, QuestsCompleted, QuestKills, QuestUses uint64
	// Staff actions: over the rate limit (invalid), handed to the desk, decisions that were done and
	// refused, players kicked, and teleports.
	StaffRateLimited, StaffAsked, StaffDone, StaffRefused, Kicked, Teleports uint64
	// Reports: over the rate limit (invalid), refused here (yourself, or nobody to report), handed to
	// the desk, and sent.
	ReportRateLimited, ReportRefused, ReportAsked, ReportSent uint64
}

// Region is one region's simulation. Everything except Inbox, ID and Clock belongs to the goroutine
// that calls Step (or Run).
type Region struct {
	id    string
	cfg   Config
	mesh  *navmesh.Mesh
	pf    *navmesh.Pathfinder
	inbox chan Input
	clock Clock

	tick           uint32
	speed          uint32 // walk speed, cm/s
	ticksPerMinute int64
	spawns         []navmesh.Vec3
	nextSpawn      int
	banks          []navmesh.Vec3                // where players stand to use each bank, on the centimetre grid
	stations       [][]navmesh.Vec3              // by StationKind: where each station of that kind is, on the centimetre grid
	respawns       []navmesh.Vec3                // where dead players reappear, on the centimetre grid
	sites          []site                        // creature spawns (creature.go)
	dueCreatures   []due                         // creatures waiting to (re)appear
	dueSummons     []summonDue                   // creatures a boss called, waiting to appear (boss.go)
	areas          map[string]*navmesh.QuestArea // the region's QuestTrigger areas, by id (quests.go)

	rng *rand.Rand

	ents     []entity   // by index
	nodes    []EntityID // the resource nodes, which never leave
	free     []uint32   // free indices, reused last-in first-out
	sessions map[SessionID]EntityID
	grid     grid

	pending     []EntityID     // players with a move_to to start this tick, in arrival order
	overflow    []EntityID     // players whose Deliver failed in this tick's flush
	idle        []EntityID     // players to log out for being idle this tick
	expired     []EntityID     // ground items that disappear this tick
	revived     []EntityID     // dead players who respawn this tick, and creature bodies that go
	landing     []landing      // ground items to place this tick (ground.go)
	shapes      []groundAttack // ground shapes waiting to land (shapes.go)
	hooks       DialogueHooks  // dialogue's ways into other engines (dialogue.go)
	devNPCs     int            // NPCs the "::npc" dev command added
	takeBuf     []item.Stack   // a dialogue option's takes and gives, reused
	giveBuf     []item.Stack
	nextShapeID uint32
	pathBuf     []navmesh.Vec3
	scratch     []byte // one encoded message, appended to every player who should get it

	// Reused message structs, so encoding doesn't allocate.
	mWelcome proto.Welcome
	mStarted proto.PathStarted
	mStopped proto.PathStopped
	mEnter   proto.EntityEnter
	mLeave   proto.EntityLeave
	mChat    proto.Chat
	mSystem  proto.SystemMessage
	mInv     proto.InventoryChanged
	mEquip   proto.EquipmentChanged
	mRefused proto.ItemRefused
	mWorn    proto.WornChanged
	mSkills  proto.Skills
	mXP      proto.XPGained
	mLevel   proto.LevelUp
	mGround  proto.GroundItem

	mBankOpened  proto.BankOpened
	mBankChanged proto.BankChanged
	mBankSlots   []proto.BankSlot
	bankDirty    []int

	mNode          proto.NodeState
	mGatherStarted proto.GatherStarted
	mGatherStopped proto.GatherStopped
	mGatherMsg     proto.GatherMessage

	mMenu         proto.MakeMenu
	mMakeStarted  proto.MakeStarted
	mMakeStopped  proto.MakeStopped
	mMakeMsg      proto.MakeMessage
	mAte          proto.Ate
	mDrank        proto.Drank
	mBoosts       proto.Boosts
	mBoostMsg     proto.BoostMessage
	mHit          proto.Hit
	mHPChanged    proto.HPChanged
	mOwnHP        proto.OwnHP
	mTarget       proto.CombatTarget
	mDied         proto.Died
	mRespawned    proto.Respawned
	mStance       proto.StanceChanged
	mLevelChanged proto.CombatLevel
	mCombatMsg    proto.CombatMessage
	mHunt         proto.HuntState
	mHuntMsg      proto.HuntMessage
	// huntScratch is reused for the tasks a player qualifies for (hunting.go).
	huntScratch  []*hunting.Option
	mProjectile  proto.Projectile
	mRangedMsg   proto.RangedMessage
	mRooted      proto.Rooted
	mBlast       proto.Blast
	mKit         proto.KitAdded
	mRareDrop    proto.RareDrop
	mRetaliate   proto.AutoRetaliateChanged
	mAbilities   proto.Abilities
	mAbilityUsed proto.AbilityUsed
	mAbilityMsg  proto.AbilityMessage
	mShape       proto.GroundShape
	mCall        proto.CreatureCall

	mDialogue       proto.Dialogue
	mDialogueClosed proto.DialogueClosed
	mDialogueMsg    proto.DialogueMessage
	mFacing         proto.NPCFacing
	mQuests         proto.Quests
	mQuestChanged   proto.QuestChanged
	mQuestComplete  proto.QuestComplete
	mQuestMsg       proto.QuestMessage

	mOwnRole     proto.OwnRole
	mStaffPanel  proto.StaffPanel
	mStaffItems  proto.StaffItems
	mStaffResult proto.StaffResult
	mReport      proto.ReportResult
	mMute        proto.MuteState

	drops    []drops.Drop // a dying creature's drops, reused
	blastBuf []EntityID   // the creatures a blast splashes, reused

	chatRunes []rune // the chat line being cleaned
	chatBytes []byte // the filter's scratch buffer

	Stats Stats
}

// New makes a region from a loaded region file. Players join at its player spawns, in turn.
func New(rf *navmesh.Region, cfg Config) (*Region, error) {
	switch {
	case cfg.TickHz < 1 || cfg.TickHz > 255:
		return nil, fmt.Errorf("region %s: tick rate %d out of range", rf.ID, cfg.TickHz)
	case !(cfg.WalkSpeed > 0) || cfg.WalkSpeed > 100:
		return nil, fmt.Errorf("region %s: walk speed %v out of range", rf.ID, cfg.WalkSpeed)
	case !(cfg.CellSize > 0) || !(cfg.ViewRadius >= 0):
		return nil, fmt.Errorf("region %s: bad interest grid settings", rf.ID)
	case cfg.ChatMaxChars < 1:
		return nil, fmt.Errorf("region %s: chat max chars %d out of range", rf.ID, cfg.ChatMaxChars)
	// A chat line goes to the speaker's watchers who are in range, so the view must reach every point
	// within the chat radius: a listener can be up to a cell's diagonal further from the speaker's cell
	// centre than from the speaker.
	case !(cfg.ChatRadius > 0) || cfg.ChatRadius+cfg.CellSize*math.Sqrt2 > cfg.ViewRadius:
		return nil, fmt.Errorf("region %s: chat radius %v m must be above 0 and at most the view radius less a cell diagonal (%.1f m)",
			rf.ID, cfg.ChatRadius, cfg.ViewRadius-cfg.CellSize*math.Sqrt2)
	case cfg.Skills == nil:
		return nil, fmt.Errorf("region %s: no skills", rf.ID)
	case cfg.Combat == nil:
		return nil, fmt.Errorf("region %s: no combat rules", rf.ID)
	case cfg.Abilities == nil:
		return nil, fmt.Errorf("region %s: no abilities", rf.ID)
	case !(cfg.Reach > 0) || cfg.GroundTicks == 0:
		return nil, fmt.Errorf("region %s: reach and ground item time must be above 0", rf.ID)
	case len(rf.ResourceNodes) > 0 && !(cfg.StandM > 0 && cfg.StandM < cfg.Reach):
		return nil, fmt.Errorf("region %s: gathering needs 0 < stand < reach", rf.ID)
	case len(rf.Stations) > 0 && cfg.Recipes == nil:
		return nil, fmt.Errorf("region %s: stations but no recipes", rf.ID)
	case len(rf.Stations) > 0 && !(cfg.StandM > 0 && cfg.StandM < cfg.Reach):
		return nil, fmt.Errorf("region %s: stations need 0 < stand < reach", rf.ID)
	case (len(rf.NPCs) > 0 || cfg.Dialogue != nil) && !(cfg.StandM > 0 && cfg.StandM < cfg.Reach):
		return nil, fmt.Errorf("region %s: NPCs need 0 < stand < reach", rf.ID)
	case len(rf.PlayerSpawns) == 0:
		return nil, fmt.Errorf("region %s: no player spawns", rf.ID)
	case cfg.IdleTicks > 0 && (cfg.IdleWarnTicks == 0 || cfg.IdleWarnTicks >= cfg.IdleTicks || cfg.IdleWarnTicks/uint32(cfg.TickHz) > math.MaxUint16):
		return nil, fmt.Errorf("region %s: the idle warning must come after the player goes idle and before the logout", rf.ID)
	}
	r := &Region{
		id:             rf.ID,
		cfg:            cfg,
		mesh:           rf.Mesh,
		pf:             navmesh.NewPathfinder(rf.Mesh, cfg.Paths),
		inbox:          make(chan Input, cfg.InboxSize),
		speed:          uint32(math.Round(cfg.WalkSpeed * 100)),
		ticksPerMinute: int64(cfg.TickHz) * 60,
		sessions:       map[SessionID]EntityID{},
		hooks:          cfg.Hooks,
	}
	seed := cfg.Seed
	if seed == 0 {
		var b [8]byte
		_, _ = crand.Read(b[:]) // never fails (crypto/rand)
		seed = binary.LittleEndian.Uint64(b[:])
	}
	r.rng = rand.New(rand.NewPCG(seed, seed^0x9e3779b97f4a7c15))
	for _, s := range rf.PlayerSpawns {
		loc, ok := rf.Mesh.ClosestPoint(s, cfg.Paths.SnapRadius)
		if !ok {
			return nil, fmt.Errorf("region %s: spawn %v is off the navmesh", rf.ID, s)
		}
		r.spawns = append(r.spawns, dequantise(quantise(loc.Pos)))
	}
	for _, b := range rf.Banks {
		loc, ok := rf.Mesh.ClosestPoint(b, cfg.Paths.SnapRadius)
		if !ok {
			return nil, fmt.Errorf("region %s: bank %v is off the navmesh", rf.ID, b)
		}
		r.banks = append(r.banks, dequantise(quantise(loc.Pos)))
	}
	if cfg.Recipes != nil {
		r.stations = make([][]navmesh.Vec3, len(cfg.Recipes.Stations()))
	}
	for _, st := range rf.Stations {
		kind := cfg.Recipes.Station(st.Station)
		if kind == nil {
			return nil, fmt.Errorf("region %s: unknown station %q (data/stations.json)", rf.ID, st.Station)
		}
		r.stations[kind.Index] = append(r.stations[kind.Index], dequantise(quantise(st.Pos)))
	}
	for _, p := range rf.RespawnPoints {
		loc, ok := rf.Mesh.ClosestPoint(p, cfg.Paths.SnapRadius)
		if !ok {
			return nil, fmt.Errorf("region %s: respawn point %v is off the navmesh", rf.ID, p)
		}
		r.respawns = append(r.respawns, dequantise(quantise(loc.Pos)))
	}
	r.areas = make(map[string]*navmesh.QuestArea, len(rf.QuestAreas))
	for i := range rf.QuestAreas {
		a := rf.QuestAreas[i]
		r.areas[a.ID] = &a
	}
	r.grid = newGrid(rf.Mesh, cfg.CellSize, cfg.ViewRadius)
	if err := r.spawnNodes(rf); err != nil {
		return nil, err
	}
	if err := r.spawnSites(rf); err != nil {
		return nil, err
	}
	r.spawnCreatures()
	if err := r.spawnNPCs(rf); err != nil {
		return nil, err
	}
	r.registerQuestHooks()
	r.registerHuntingHooks()
	// Engines that register dialogue hooks do it above this line.
	if err := r.checkDialogueHooks(); err != nil {
		return nil, err
	}
	r.clock.interval.Store(int64(1e9 / cfg.TickHz))
	return r, nil
}

// ID is the region id.
func (r *Region) ID() string { return r.id }

// Inbox is where sessions send joins, leaves and intents. Safe to use from any goroutine.
func (r *Region) Inbox() chan<- Input { return r.inbox }

// Clock is the region's tick clock as Run last set it. Safe to read from any goroutine.
func (r *Region) Clock() *Clock { return &r.clock }

// Tick is the last tick Step ran.
func (r *Region) Tick() uint32 { return r.tick }

// Players is how many players are in the region.
func (r *Region) Players() int { return len(r.sessions) }

// Step runs one tick: drain the inbox, start paths, advance movement, fight (creature AI and
// attacks), gather, make things, place new ground items and creatures, run timers, update interest,
// and send each
// player at most one frame holding all of this tick's events for them.
func (r *Region) Step() {
	r.tick++
	r.drainInbox()
	r.startPaths()
	r.advance()
	r.fight()
	r.gather()
	r.makeTick()
	r.placeGround()
	r.spawnCreatures()
	r.timers()
	r.updateInterest()
	r.flush()
}

func (r *Region) drainInbox() {
	for {
		select {
		case in := <-r.inbox:
			r.handle(in)
		default:
			return
		}
	}
}

func (r *Region) handle(in Input) {
	switch in.Kind {
	case InputJoin:
		r.join(in)
	case InputLeave:
		if id, ok := r.sessions[in.Session]; ok {
			r.remove(id)
		}
	case InputIntent:
		id, ok := r.sessions[in.Session]
		if !ok {
			return // the player already left (or was dropped); late intents are ignored
		}
		r.intent(r.get(id), in.Msg)
	case InputStaff:
		if in.Staff != nil {
			r.staffDecided(in.Staff)
		}
	case InputReport:
		if in.Report != nil {
			r.reportDecided(in.Report)
		}
	case InputNotice:
		m, ok := in.Msg.(*proto.SystemMessage)
		if !ok {
			return
		}
		r.scratch = mustAppend(r.scratch[:0], m)
		for i := range r.ents {
			if e := &r.ents[i]; e.id != 0 && e.kind == proto.EntityKindPlayer {
				e.out = append(e.out, r.scratch...)
			}
		}
	}
}

func (r *Region) join(in Input) {
	if _, dup := r.sessions[in.Session]; dup || in.Client == nil {
		return
	}
	e := r.alloc()
	e.kind = proto.EntityKindPlayer
	e.name = in.Name
	e.role = in.Role
	e.look = in.Look
	e.session = in.Session
	e.client = in.Client
	e.character, e.lease = in.Character, in.Lease
	e.account = in.Account
	e.key = ownerKey(in)
	e.bank, e.hasBank = in.Bank, in.Bank != nil
	if e.bank == nil {
		e.bank = &item.Bank{}
	}
	e.savedBank = e.bank.Version()
	e.skills = skills.NewSet(r.cfg.Skills)
	if in.Character != "" {
		e.skills.Load(in.XP)
	}
	// savedPos and savedHP (joinCombat) are what the database has, so a save is only needed once
	// something changes. A player put at a spawn point is saved at the first chance.
	if loc, ok := r.startOf(in.Start); ok {
		e.pos = loc
		e.savedPos = quantise(loc)
	} else {
		e.pos = r.spawns[r.nextSpawn%len(r.spawns)]
		r.nextSpawn++
		e.savedPos = proto.Pos{Y: math.MinInt32}
	}
	e.lastInput = r.tick
	e.nextSave = r.tick + r.cfg.SaveEvery
	e.moveTokens.fill(r.cfg.MoveLimit, r.tick, r.ticksPerMinute)
	e.chatTokens.fill(r.cfg.ChatLimit, r.tick, r.ticksPerMinute)
	e.itemTokens.fill(r.cfg.ItemLimit, r.tick, r.ticksPerMinute)
	e.invalidTokens.fill(r.cfg.InvalidLimit, r.tick, r.ticksPerMinute)
	e.staffTokens.fill(r.cfg.StaffLimit, r.tick, r.ticksPerMinute)
	e.reportTokens.fill(r.cfg.ReportLimit, r.tick, r.ticksPerMinute)
	if r.cfg.ReportChatLines > 0 {
		e.heard = newHeard(r.cfg.ReportChatLines)
	}
	r.sessions[in.Session] = e.id

	// welcome first, then your skills, then everything in view (which includes the player itself).
	r.mWelcome = proto.Welcome{Entity: uint32(e.id), Region: r.id, ServerTick: r.tick, TickHz: uint8(r.cfg.TickHz)}
	e.out = mustAppend(e.out, &r.mWelcome)
	r.joinCombat(e, in) // first: it may raise Hitpoints, which skills then carries
	r.mSkills.XP = e.skills.AppendXP(r.mSkills.XP[:0])
	e.out = mustAppend(e.out, &r.mSkills)
	r.joinItems(e, in.Items)
	r.sendOwnHP(e)
	r.mStance = proto.StanceChanged{Stance: e.stance}
	e.out = mustAppend(e.out, &r.mStance)
	r.mRetaliate = proto.AutoRetaliateChanged{On: e.retaliate}
	e.out = mustAppend(e.out, &r.mRetaliate)
	r.sendAbilities(e)
	r.joinQuests(e, in)
	r.joinHunt(e, in)
	r.sendHunt(e)
	r.mOwnRole = proto.OwnRole{Role: e.role}
	e.out = mustAppend(e.out, &r.mOwnRole)
	if in.MutePermanent || in.MuteFor > 0 {
		r.setMute(e, in.MutePermanent, in.MuteFor)
		r.sendMute(e, proto.MuteNoteStillMuted)
	}
	if len(in.KitAdded) > 0 {
		r.mKit = proto.KitAdded{Items: in.KitAdded}
		e.out = mustAppend(e.out, &r.mKit)
		r.mKit.Items = nil
	}
	r.grid.insert(r, e)
}

// startOf is where a saved position puts a joining player: the nearest point on the navmesh within
// the snap radius, on the centimetre grid. False for no saved position, or one off this region's mesh.
func (r *Region) startOf(p *proto.Pos) (navmesh.Vec3, bool) {
	if p == nil {
		return navmesh.Vec3{}, false
	}
	loc, ok := r.mesh.ClosestPoint(dequantise(*p), r.cfg.Paths.SnapRadius)
	if !ok {
		return navmesh.Vec3{}, false
	}
	return dequantise(quantise(loc.Pos)), true
}

// remove takes an entity out of the region: everyone who could see it gets entity_leave. A player
// is saved where they stand, and their lease released.
func (r *Region) remove(id EntityID) {
	e := r.get(id)
	if e == nil {
		return
	}
	r.grid.remove(r, e)
	if e.kind == proto.EntityKindPlayer {
		r.save(e, true)
		delete(r.sessions, e.session)
	}
	r.release(e)
}

// save hands a player's state to the Saver: always when release is set (they're leaving), otherwise
// only if it changed since the last save. Dev players (no character) are never saved.
func (r *Region) save(e *entity, release bool) {
	if e.character == "" || r.cfg.Saver == nil {
		return
	}
	pos, hp := quantise(e.pos), e.savedHPValue()
	if e.dead {
		// Death is safe: saved dead (leaving before respawning), they come back as if respawned.
		pos, hp = quantise(r.nearestRespawn(e.pos)), hpFullSaved
	}
	bankChanged := e.hasBank && e.bank.Version() != e.savedBank
	quests, questsChanged := e.questSave()
	if !release && pos == e.savedPos && hp == e.savedHP && !e.xpChanged && e.items.Version() == e.savedItems && !bankChanged &&
		e.stance == e.savedStance && e.retaliate == e.savedRetaliate && e.hunt == e.savedHunt &&
		!questsChanged {
		return
	}
	sv := persist.Save{CharacterID: e.character, Lease: e.lease, Region: r.id, Pos: pos, HP: hp, Stance: stanceID(e.stance),
		AutoRetaliate: e.retaliate, Release: release}
	if e.xpChanged {
		sv.XP = e.skills.Saved()
	}
	if e.hasItems {
		sv.Items = e.items.Marshal()
	}
	if bankChanged {
		sv.Bank = e.bank.Marshal()
	}
	if e.hunt != e.savedHunt {
		sv.Hunting = huntSave(e.hunt)
	}
	if questsChanged {
		sv.Quests, sv.QuestPoints = quests, e.quests.Points()
		if sv.Quests == nil {
			sv.Quests = []persist.Quest{}
		}
	}
	e.savedPos, e.savedHP, e.xpChanged, e.savedItems, e.savedBank = pos, hp, false, e.items.Version(), e.bank.Version()
	e.savedStance, e.savedRetaliate, e.savedQuests, e.savedHunt = e.stance, e.retaliate, e.quests.Version(), e.hunt
	r.Stats.Saves++
	r.cfg.Saver.Enqueue(sv)
}

// timers runs the per-player timers: HP regeneration, the idle warning and logout, and periodic
// saves.
func (r *Region) timers() {
	for i := range r.ents {
		e := &r.ents[i]
		if e.id != 0 && e.kind == proto.EntityKindGroundItem && r.tick >= e.expires {
			r.expired = append(r.expired, e.id)
		}
		if e.id != 0 && e.dead && r.tick >= e.deadUntil {
			r.revived = append(r.revived, e.id)
		}
		if e.id == 0 || e.kind != proto.EntityKindPlayer {
			continue
		}
		r.regen(e)
		r.expireBoosts(e)
		if e.talk.npc != 0 {
			r.checkTalk(e)
		}
		r.watchQuests(e)
		if r.cfg.IdleTicks > 0 {
			idle := r.tick - e.lastInput
			if idle >= r.cfg.IdleTicks {
				r.idle = append(r.idle, e.id)
				continue
			}
			if !e.idleWarned && idle >= r.cfg.IdleTicks-r.cfg.IdleWarnTicks {
				e.idleWarned = true
				r.mSystem = proto.SystemMessage{Key: proto.SystemKeyIdleWarning,
					Seconds: uint16((r.cfg.IdleTicks - idle + uint32(r.cfg.TickHz) - 1) / uint32(r.cfg.TickHz))}
				e.out = mustAppend(e.out, &r.mSystem)
			}
		}
		if r.cfg.SaveEvery > 0 && r.tick >= e.nextSave {
			e.nextSave = r.tick + r.cfg.SaveEvery
			r.save(e, false)
		}
	}
	for _, id := range r.idle {
		if e := r.get(id); e != nil {
			r.drop(e, DisconnectIdle)
		}
	}
	r.idle = r.idle[:0]
	for _, id := range r.expired {
		if g := r.get(id); g != nil {
			r.expireGround(g)
		}
	}
	r.expired = r.expired[:0]
	for _, id := range r.revived {
		switch e := r.get(id); {
		case e == nil:
		case e.creature != nil:
			r.removeCorpse(e)
		default:
			r.respawn(e)
		}
	}
	r.revived = r.revived[:0]
}

// Stop ends the region's simulation: it handles whatever is left in the inbox (players who just
// left), then removes every player still in it, so each is saved and their lease released. Run calls
// it when its context ends; the world stops the regions only after every connection has closed.
func (r *Region) Stop() {
	r.drainInbox()
	for i := range r.ents {
		if e := &r.ents[i]; e.id != 0 && e.kind == proto.EntityKindPlayer {
			r.remove(e.id)
		}
	}
}

// drop removes a player and tells its connection to close.
func (r *Region) drop(e *entity, why DisconnectReason) {
	c := e.client
	switch why {
	case DisconnectMisbehaving:
		r.Stats.Misbehaving++
	case DisconnectTooSlow:
		r.Stats.TooSlow++
	case DisconnectIdle:
		r.Stats.Idle++
	}
	r.remove(e.id)
	c.Disconnect(why)
}

func (r *Region) intent(e *entity, msg proto.Message) {
	// Any intent is input: it resets the idle logout (a click, chat, and later attacks, abilities and
	// items). The client's pings and the browser's keepalive pongs aren't intents, so they don't.
	e.lastInput, e.idleWarned = r.tick, false
	if e.talk.npc != 0 && !keepsTalk(msg) {
		r.endTalk(e, true) // doing something else ends a conversation
	}
	if e.dead {
		// The dead can talk and change stance, and nothing else until they respawn. Staff actions go
		// to the desk, which refuses a dead player's teleport.
		switch msg.(type) {
		case *proto.ChatSay, *proto.SetStance, *proto.SetAutoRetaliate, *proto.ReportPlayer,
			*proto.StaffOpen, *proto.StaffMute, *proto.StaffKick, *proto.StaffTeleport, *proto.StaffViewItems:
		default:
			return
		}
	}
	switch m := msg.(type) {
	case *proto.MoveTo:
		if !e.moveTokens.take(r.cfg.MoveLimit, r.tick, r.ticksPerMinute) {
			r.Stats.MoveRateLimited++
			r.invalid(e)
			return
		}
		target := dequantise(m.Position)
		if target.Dist(e.pos) > r.cfg.MaxClickDistance {
			r.Stats.MoveTooFar++
			r.invalid(e)
			return
		}
		r.interrupt(e) // walking away stops gathering, making, and attacking
		r.setTarget(e, 0)
		// Clicks are coalesced: only the last one in a tick is walked.
		if !e.pendingMove {
			e.pendingMove = true
			r.pending = append(r.pending, e.id)
		}
		e.moveTarget = target
		e.goal = goal{} // walking somewhere else cancels walking up to something
	case *proto.ChatSay:
		r.chat(e, m)
	case *proto.ItemAction:
		// Using an item stops gathering and making (rearranging the inventory doesn't). It doesn't
		// stop a fight: eating mid-fight only delays the next swing.
		r.interrupt(e)
		r.itemIntent(e, m)
	case *proto.ItemMove:
		r.itemIntent(e, m)
	case *proto.Gather:
		r.stopMaking(e)
		e.menu = stationRef{}
		r.setTarget(e, 0)
		r.gatherIntent(e, m)
	case *proto.BankOpen, *proto.BankWithdraw, *proto.BankDeposit, *proto.BankDepositAll:
		r.interrupt(e)
		r.setTarget(e, 0)
		r.bankIntent(e, m)
	case *proto.GroundTake:
		r.interrupt(e)
		r.setTarget(e, 0)
		r.groundIntent(e, m)
	case *proto.StationUse:
		r.setTarget(e, 0)
		r.stationIntent(e, m)
	case *proto.Make:
		r.makeIntent(e, m)
	case *proto.Attack:
		r.attackIntent(e, m)
	case *proto.SetStance:
		r.stanceIntent(e, m)
	case *proto.SetAutoRetaliate:
		r.retaliateIntent(e, m)
	case *proto.UseAbility:
		r.abilityIntent(e, m)
	case *proto.TalkTo:
		r.talkIntent(e, m)
	case *proto.DialogueReply:
		r.replyIntent(e, m)
	case *proto.ItemUseOn:
		r.interrupt(e)
		r.setTarget(e, 0)
		r.useOnIntent(e, m)
	case *proto.StaffOpen, *proto.StaffMute, *proto.StaffKick, *proto.StaffTeleport, *proto.StaffViewItems:
		r.staffIntent(e, m)
	case *proto.ReportPlayer:
		r.reportIntent(e, m)
	default:
		r.Stats.UnknownIntent++
		r.invalid(e)
	}
}

// chat handles chat_say (docs/architecture/world-server.md, "Local chat"): rate limit, clean, length,
// mute, filter, then a chat message to every player within ChatRadius, the speaker included, in this
// tick's frame. Each of them keeps the line, in memory only, to go with a report (report.go). Chat
// text is never logged.
func (r *Region) chat(e *entity, m *proto.ChatSay) {
	if !e.chatTokens.take(r.cfg.ChatLimit, r.tick, r.ticksPerMinute) {
		r.Stats.ChatRateLimited++
		r.invalid(e)
		return
	}
	text := chat.Clean(r.chatRunes[:0], m.Text)
	r.chatRunes = text
	if r.devCommand(e, text) {
		return
	}
	switch {
	case len(text) == 0:
		r.Stats.ChatEmpty++
		return
	case len(text) > r.cfg.ChatMaxChars:
		// A real client stops at the limit, so this one isn't playing fair.
		r.Stats.ChatTooLong++
		r.invalid(e)
		return
	case r.muted(e):
		r.Stats.ChatMuted++
		r.sendMute(e, proto.MuteNoteStillMuted)
		return
	}
	if r.cfg.ChatFilter != nil {
		var n int
		n, r.chatBytes = r.cfg.ChatFilter.Mask(text, r.chatBytes)
		if n > 0 {
			r.Stats.ChatFiltered++
		}
	}
	r.Stats.ChatSent++
	said := string(text) // shared by every listener's heard lines: strings never change
	r.mChat = proto.Chat{Entity: uint32(e.id), Name: e.name, Role: e.role, Text: said}
	r.scratch = mustAppend(r.scratch[:0], &r.mChat)
	r.mChat.Text = ""
	line := heardLine{tick: r.tick, speaker: e.session, name: e.name, account: e.account, text: said}
	r2 := r.cfg.ChatRadius * r.cfg.ChatRadius
	r.grid.forWatchers(r, e, func(w *entity) {
		if w.pos.DistSq(e.pos) <= r2 {
			w.out = append(w.out, r.scratch...)
			w.heard.add(line)
		}
	})
}

// invalid counts an invalid intent against the player, and drops them past the limit.
func (r *Region) invalid(e *entity) {
	if !e.invalidTokens.take(r.cfg.InvalidLimit, r.tick, r.ticksPerMinute) {
		r.drop(e, DisconnectMisbehaving)
	}
}

// flush hands each player this tick's frame, if anything happened for them. Players whose queue is
// full are dropped afterwards; the entity_leave that causes goes out with the next tick.
func (r *Region) flush() {
	for i := range r.ents {
		e := &r.ents[i]
		if e.id == 0 || e.kind != proto.EntityKindPlayer || len(e.out) == 0 {
			continue
		}
		frame := append([]byte(nil), e.out...)
		e.out = e.out[:0]
		if !e.client.Deliver(frame) {
			r.overflow = append(r.overflow, e.id)
		}
	}
	for _, id := range r.overflow {
		if e := r.get(id); e != nil {
			r.drop(e, DisconnectTooSlow)
		}
	}
	r.overflow = r.overflow[:0]
}

// broadcast sends msg to every player who can see e (including e itself, if it's a player).
func (r *Region) broadcast(e *entity, msg proto.Message) {
	r.scratch = mustAppend(r.scratch[:0], msg)
	r.grid.forWatchers(r, e, func(w *entity) { w.out = append(w.out, r.scratch...) })
}

// sendEnter tells player to about entity e, with its full current state.
func (r *Region) sendEnter(to, e *entity) {
	if e.kind == proto.EntityKindGroundItem {
		r.mGround = proto.GroundItem{Entity: uint32(e.id), ItemID: e.ground.Def.ID, Qty: uint32(e.ground.Qty), Position: quantise(e.pos)}
		to.out = mustAppend(to.out, &r.mGround)
		return
	}
	r.mEnter = proto.EntityEnter{
		Entity:      uint32(e.id),
		Kind:        e.kind,
		TypeID:      e.typeID,
		Name:        e.name,
		Position:    quantise(e.pos),
		HP:          hpFraction(e),
		Look:        e.look,
		Worn:        e.worn,
		CombatLevel: uint16(e.combatLevel),
		Dead:        e.dead,
	}
	if e.moving {
		r.mEnter.Path = &e.path
	}
	to.out = mustAppend(to.out, &r.mEnter)
	r.mEnter.Path = nil
	r.mEnter.Look = nil
	switch {
	case e.node != nil:
		r.sendNodeEnter(to, e)
	case e.npc != nil:
		r.mFacing = proto.NPCFacing{Entity: uint32(e.id), Yaw: e.npc.yaw}
		to.out = mustAppend(to.out, &r.mFacing)
	case e.gathering:
		r.mGatherStarted = proto.GatherStarted{Entity: uint32(e.id), Node: uint32(e.gatherNode), ToolID: e.gatherTool}
		to.out = mustAppend(to.out, &r.mGatherStarted)
	case e.making != nil:
		r.mMakeStarted = proto.MakeStarted{Entity: uint32(e.id), Station: e.menu.kind, Index: uint8(e.menu.index), Recipe: e.making.ID}
		to.out = mustAppend(to.out, &r.mMakeStarted)
	case e.target != 0:
		r.mTarget = proto.CombatTarget{Entity: uint32(e.id), Target: uint32(e.target)}
		to.out = mustAppend(to.out, &r.mTarget)
	}
}

// stanceID is how a stance is saved.
func stanceID(s proto.Stance) string {
	if s == proto.StanceDefend {
		return "defend"
	}
	return "attack"
}

// ParseStance reads a saved stance ("" or anything unknown is attack).
func ParseStance(id string) proto.Stance {
	if id == "defend" {
		return proto.StanceDefend
	}
	return proto.StanceAttack
}

func (r *Region) sendLeave(to, e *entity) {
	r.mLeave = proto.EntityLeave{Entity: uint32(e.id)}
	to.out = mustAppend(to.out, &r.mLeave)
}

// mustAppend encodes a message the region built itself. Every field is in range by construction, so
// an error is a bug.
func mustAppend(b []byte, m proto.Message) []byte {
	b, err := proto.Append(b, m)
	if err != nil {
		panic(errors.Join(errors.New("region: encoding a server message"), err))
	}
	return b
}

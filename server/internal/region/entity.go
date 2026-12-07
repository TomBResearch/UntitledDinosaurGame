package region

import (
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/ability"
	"math"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/hunting"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/navmesh"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/quest"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/recipe"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/skills"
)

// EntityID is an entity's id within its region: the slot index in the low 20 bits and a generation in
// the high 12, so a recycled slot gets a new id. 0 is never a valid id.
type EntityID uint32

const (
	indexBits = 20
	indexMask = 1<<indexBits - 1
	genMask   = 1<<(32-indexBits) - 1
	// MaxEntities is how many entities a region can hold at once.
	MaxEntities = 1 << indexBits
)

func (id EntityID) index() uint32 { return uint32(id) & indexMask }

// entity is one thing in the region. Only players exist in M0; creatures, nodes, ground items and NPCs
// add their own optional fields (docs/architecture/world-server.md, "Entities").
type entity struct {
	id   EntityID // 0 while the slot is free
	gen  uint32   // the slot's generation, kept while it's free
	kind proto.EntityKind
	name string
	// typeID is the content id of a node, creature, item or NPC type (empty for players).
	typeID string
	// node is set for resource nodes.
	node *nodeState

	// pos is where the entity is at the current tick, in metres. A standing entity is always exactly on
	// the centimetre grid, so what clients are told is exactly what the server has.
	pos navmesh.Vec3
	// cell and cellSlot place the entity in the interest grid (cell -1: not in it).
	cell, cellSlot int32

	// Movement. path is the quantised path as broadcast: it's the authoritative one, so the server and
	// every client compute the same positions from it (see positionAt).
	moving bool
	path   proto.Path
	cum    []float64 // cum[i]: distance in cm along the path from waypoint 0 to waypoint i
	seg    int       // the segment the entity was last on, so the search for the next one is short

	// Players only.
	session                               SessionID
	client                                Client
	out                                   []byte // this tick's encoded events
	pendingMove                           bool
	moveTarget                            navmesh.Vec3
	moveTokens, chatTokens, invalidTokens bucket
	itemTokens, staffTokens, reportTokens bucket
	// heard is the last chat lines the player was sent, in memory only, to go with a report they
	// send (report.go). Nil when none are kept.
	heard *heard
	// items are the player's inventory and equipment: only the item module changes them. worn is
	// the ids of what they're wearing, in slot order, as entity_enter and worn_changed send it.
	items item.Holder
	worn  []string
	// hasItems: the items were loaded at join, so saves write them.
	hasItems bool
	// bank is the player's bank (never nil for a player; empty if none was loaded), and hasBank says
	// it was loaded at join, so saves write it. bankOpen: it's open, at r.banks[bankAt].
	bank     *item.Bank
	hasBank  bool
	bankOpen bool
	bankAt   int
	// key is who the player is for owning ground items (ownerKey). goal is what they're walking to,
	// to use when they get there (interact.go).
	key  string
	goal goal
	// role is the account role shown as a chat badge, from the join ticket (normal for dev tickets).
	role proto.Role
	// look is the character's appearance from the join ticket, shared read-only; nil for dev players.
	look *proto.Look
	// devLucky: the next creature whose loot is theirs rolls its rarest drop (the "::lucky" dev
	// command; only dev players can set it).
	devLucky bool
	// Quests (quests.go): the player's quest log (and its version when last saved), whether they have
	// Premium (for premium quests), what their quests need checked every tick, and the inventory
	// version when a have stage was last checked.
	quests      quest.Log
	savedQuests uint64
	premium     bool
	questWatch  questWatch
	questItems  uint64
	// A muted player's chat is dropped, and only they are told (staff.go): muted for good, or until
	// muteEnds (a tick). account is their platform account ("" for dev players), for staff actions.
	mutePermanent bool
	muteEnds      uint32
	account       string

	// Saving (empty character: a dev player, never saved). savedPos and savedHP are what the
	// database has, so an unchanged player isn't saved again.
	character, lease string
	hp, savedHP      int32
	savedPos         proto.Pos
	savedItems       uint64 // items.Version() when last saved
	savedBank        uint64 // bank.Version() when last saved
	nextSave         uint32
	// skills is the player's XP and levels (grant with Region.grantXP). xpChanged: since the last save.
	skills    skills.Set
	xpChanged bool
	// Gathering: the node the player is gathering from (0: none; walking to one is a goal), whether
	// they are, the tick of their next attempt, and the tool they gather with ("" by hand; shown in
	// their hand, gather_started.tool_id).
	gatherNode  EntityID
	gathering   bool
	nextAttempt uint32
	gatherTool  string
	// Making (make.go): the station whose make menu is open, the recipe being made (nil: none), how
	// many more to make, and the tick of the next action.
	menu     stationRef
	making   *recipe.Recipe
	makeLeft uint32
	nextMake uint32
	// Eating (food.go): the player can't eat again (or attack) before eatUntil.
	eatUntil uint32
	// boosts are the player's boosted skills (boost.go), at most one each, in the order they began.
	boosts []boost
	// The idle logout: the tick of the player's last intent, and whether they've been warned since.
	lastInput  uint32
	idleWarned bool

	// Combat (players and creatures). hp and maxHP are the entity's HP; combatLevel is shown next to
	// its name. target is who it's attacking (0: nobody), and nextSwing the first tick it may attack
	// again. A dead entity stays dead until deadUntil: then a player respawns and a creature's body
	// goes. speed is how fast its paths go (cm/s). lastRepath and repathAt are when and where its
	// target was when it last pathed to it.
	maxHP       int32
	combatLevel int
	target      EntityID
	nextSwing   uint32
	dead        bool
	deadUntil   uint32
	speed       uint32
	lastRepath  uint32
	repathAt    navmesh.Vec3
	// Players: their stance (and as last saved), and the Hitpoints XP not yet granted (a fraction).
	stance, savedStance proto.Stance
	hpXPRemainder       int64
	// Players: whether they fight back on their own when attacked while idle (and as last saved).
	retaliate, savedRetaliate bool
	// Players: their Hunting task, Hunt points and streak (hunting.go), and as last saved.
	hunt, savedHunt hunting.Task
	// Players: the tick of their next HP regeneration (combat.go, regen). Attacking or being
	// attacked pushes it back.
	regenAt uint32
	// Players: abilities (ability.go). abilityReady is the tick each key (1-4, at 0-3) is ready
	// again. They can't be hit before invulnUntil (a dash), and take bracePct% of damage before
	// braceUntil. A dash or leap is in the air until lungeUntil: pursuit leaves it alone. specialArmed:
	// key 4 strikes their target as soon as it can.
	abilityReady            [ability.Keys]uint32
	invulnUntil, braceUntil uint32
	bracePct                int
	lungeUntil              uint32
	specialArmed            bool
	// Bleeding (anything that can be hit): hits left, the tick of the next one, how often, how much
	// each, and who caused it.
	bleedHits             int
	bleedNext, bleedEvery uint32
	bleedDamage           int
	bleedBy               EntityID
	// Creatures: bound (key 2 with a voodoo weapon, ability.go) until rootUntil: it can't walk, but
	// still attacks whoever is in reach.
	rootUntil uint32
	// Creatures only.
	creature *creatureState
	// NPCs only.
	npc *npcState
	// Players: their conversation with an NPC (dialogue.go), and the step of the last line they were
	// sent, which counts up for as long as they're in the region.
	talk     talkState
	talkStep uint32

	// Ground items only: the stack lying there, its owner's key, and the tick it disappears.
	ground  item.Stack
	owner   string
	expires uint32
}

// alloc takes a free slot (or a new one) and gives it a fresh id.
func (r *Region) alloc() *entity {
	var idx uint32
	if n := len(r.free); n > 0 {
		idx = r.free[n-1]
		r.free = r.free[:n-1]
	} else {
		if len(r.ents) >= MaxEntities {
			panic("region: out of entity slots")
		}
		idx = uint32(len(r.ents))
		r.ents = append(r.ents, entity{})
	}
	e := &r.ents[idx]
	e.gen = (e.gen + 1) & genMask
	if e.gen == 0 {
		e.gen = 1
	}
	e.id = EntityID(e.gen<<indexBits | idx)
	e.cell = -1
	return e
}

// release frees an entity's slot. Its buffers are kept for the next entity in the slot.
func (r *Region) release(e *entity) {
	idx := e.id.index()
	*e = entity{
		gen:    e.gen,
		cell:   -1,
		out:    e.out[:0],
		cum:    e.cum[:0],
		path:   proto.Path{Waypoints: e.path.Waypoints[:0]},
		worn:   e.worn[:0],
		boosts: e.boosts[:0],
	}
	r.free = append(r.free, idx)
}

// get returns the live entity with this id, or nil.
func (r *Region) get(id EntityID) *entity {
	idx := id.index()
	if id == 0 || int(idx) >= len(r.ents) || r.ents[idx].id != id {
		return nil
	}
	return &r.ents[idx]
}

// quantise turns metres into the protocol's whole centimetres.
func quantise(p navmesh.Vec3) proto.Pos {
	return proto.Pos{X: cm(p.X), Y: cm(p.Y), Z: cm(p.Z)}
}

func cm(v float64) int32 {
	return int32(max(math.MinInt32, min(math.MaxInt32, math.Round(v*100))))
}

func dequantise(p proto.Pos) navmesh.Vec3 {
	return navmesh.Vec3{X: float64(p.X) / 100, Y: float64(p.Y) / 100, Z: float64(p.Z) / 100}
}

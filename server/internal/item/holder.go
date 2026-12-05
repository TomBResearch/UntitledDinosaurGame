package item

import (
	"errors"
	"fmt"
	"math"
)

// InventorySize is how many slots the inventory has: a 5 × 6 grid (docs/design/items-and-bank.md).
const InventorySize = 30

// MaxStack is the most of one item a stack holds: the largest quantity the database and the
// protocol can both carry.
const MaxStack int32 = math.MaxInt32

// Stack is what one slot holds: Qty of Def, or nothing (Def nil).
type Stack struct {
	Def *Def
	Qty int32
}

// Empty reports whether the slot holds nothing.
func (s Stack) Empty() bool { return s.Def == nil }

// Reason says why items were created or destroyed (world-server.md, "Item safety").
type Reason uint8

const (
	// ReasonStart: a new character's starting kit.
	ReasonStart Reason = iota + 1
	// ReasonDev: the dev-tickets kit (dev players only, never saved).
	ReasonDev
	// ReasonTest: tests only.
	ReasonTest
	// ReasonLoot: a creature's drop, spawned on the ground (M3).
	ReasonLoot
	// ReasonExpired: a ground item disappeared, unclaimed.
	ReasonExpired
	// ReasonGather: gathering from a resource node (a tree, rock, dig site or fishing spot).
	ReasonGather
	// ReasonMake: a recipe's inputs used up and its outputs made (cooking; crafting later).
	ReasonMake
	// ReasonEat: food eaten.
	ReasonEat
	// ReasonDrink: a potion drunk.
	ReasonDrink
	// ReasonFired: ammo fired and not recovered (docs/design/combat.md, "Ranged").
	ReasonFired
	// ReasonQuest: a quest's reward items, or items a quest took (brought to an NPC, or used up on
	// something).
	ReasonQuest
	// ReasonDialogue: given or taken by an NPC in a conversation (data/dialogue/).
	ReasonDialogue
)

func (r Reason) String() string {
	switch r {
	case ReasonStart:
		return "start"
	case ReasonDev:
		return "dev"
	case ReasonTest:
		return "test"
	case ReasonLoot:
		return "loot"
	case ReasonExpired:
		return "expired"
	case ReasonGather:
		return "gather"
	case ReasonMake:
		return "make"
	case ReasonEat:
		return "eat"
	case ReasonDrink:
		return "drink"
	case ReasonFired:
		return "fired"
	case ReasonQuest:
		return "quest"
	case ReasonDialogue:
		return "dialogue"
	}
	return fmt.Sprintf("Reason(%d)", uint8(r))
}

// Ledger is told about every item created (delta > 0) or destroyed (delta < 0) and why. It's where
// audit rows for rare items will be written; the invariant test checks the totals against it.
type Ledger interface {
	Record(r Reason, d *Def, delta int64)
}

// Levels are a player's skill levels, for equipment requirements.
type Levels interface {
	Level(skill string) int
}

// FixedLevels has every skill at the same level.
type FixedLevels int

// Level is l for every skill.
func (l FixedLevels) Level(string) int { return int(l) }

// Errors. An invalid operation is one a fair client never asks for (the slot is empty, out of range,
// or holds something that can't do that); the region counts it as an invalid intent. A refused one is
// fair but against the rules right now (no room, level too low): the player is told why.
var (
	ErrInvalid = errors.New("item: invalid operation")
	ErrNoRoom  = errors.New("item: not enough inventory space")
	// ErrMissing refuses a Make: the inventory doesn't hold every input.
	ErrMissing = errors.New("item: missing an input")
)

// LevelError refuses an equip: the player needs Level in Skill.
type LevelError struct{ Requirement }

func (e *LevelError) Error() string {
	return fmt.Sprintf("item: needs level %d %s", e.Level, e.Skill)
}

// Refused reports whether err is a refusal (as opposed to an invalid operation).
func Refused(err error) bool {
	var le *LevelError
	return errors.Is(err, ErrNoRoom) || errors.Is(err, ErrBankFull) || errors.Is(err, ErrMissing) || errors.As(err, &le)
}

func invalid(format string, args ...any) error {
	return fmt.Errorf("%w: "+format, append([]any{ErrInvalid}, args...)...)
}

type containers struct {
	inv   [InventorySize]Stack
	equip [NumSlots]Stack
}

// Holder is one player's inventory and equipment (their bank is a Bank, which deposits and
// withdrawals change together with it). The zero Holder is empty. It's a plain value with no
// pointers except to the shared, read-only Defs, so copying one copies the items.
type Holder struct {
	containers
	// Slots changed since TakeDirty: bit i of dirtyInv is inventory slot i, bit s of dirtyEquip is
	// equipment slot s.
	dirtyInv   uint32
	dirtyEquip uint16
	// version counts committed changes, so the region knows when to save.
	version uint64
	// kit is the version of the starting-kit top-ups this holder has had (Catalog.TopUp). Saved with
	// the items.
	kit int
	// ids is the rename version (data/items.json renames) its item ids are at. Saved with the items,
	// so the next load knows which renames it still needs (ADR 0021).
	ids int
}

// Kit is the version of the starting-kit top-ups the holder has had.
func (h *Holder) Kit() int { return h.kit }

// Bonuses adds up the combat bonuses of everything worn.
func (h *Holder) Bonuses() Bonuses {
	var b Bonuses
	for _, st := range h.equip {
		if !st.Empty() {
			b.Add(&st.Def.Equip.Bonuses)
		}
	}
	return b
}

// Modifier is the sum of every worn item's modifiers of one stat of one ability, in percent.
func (h *Holder) Modifier(ability, stat string) int {
	n := 0
	for _, st := range h.equip {
		if st.Empty() {
			continue
		}
		for _, m := range st.Def.Equip.Modifiers {
			if m.Ability == ability && m.Stat == stat {
				n += m.Value
			}
		}
	}
	return n
}

// Weapon is the weapon in the main hand, or nil (bare hands, or a main-hand item that isn't one).
func (h *Holder) Weapon() *Weapon {
	if st := h.equip[MainHand]; !st.Empty() {
		return st.Def.Equip.Weapon
	}
	return nil
}

// Inventory is what inventory slot i holds (empty if i is out of range).
func (h *Holder) Inventory(i int) Stack {
	if i < 0 || i >= InventorySize {
		return Stack{}
	}
	return h.inv[i]
}

// Equipped is what's worn in slot s (empty if s is out of range).
func (h *Holder) Equipped(s Slot) Stack {
	if s >= NumSlots {
		return Stack{}
	}
	return h.equip[s]
}

// Version changes whenever the items do.
func (h *Holder) Version() uint64 { return h.version }

// TakeDirty returns which slots changed since the last call, and clears them.
func (h *Holder) TakeDirty() (inv uint32, equip uint16) {
	inv, equip = h.dirtyInv, h.dirtyEquip
	h.dirtyInv, h.dirtyEquip = 0, 0
	return inv, equip
}

// Count is how many of an item the holder has, in both containers.
func (h *Holder) Count(d *Def) int64 {
	var n int64
	for _, s := range h.inv {
		if s.Def == d {
			n += int64(s.Qty)
		}
	}
	for _, s := range h.equip {
		if s.Def == d {
			n += int64(s.Qty)
		}
	}
	return n
}

// commit makes n the holder's containers, marking every slot that changed.
func (h *Holder) commit(n *containers) {
	changed := false
	for i := range n.inv {
		if n.inv[i] != h.inv[i] {
			h.dirtyInv |= 1 << i
			changed = true
		}
	}
	for s := range n.equip {
		if n.equip[s] != h.equip[s] {
			h.dirtyEquip |= 1 << s
			changed = true
		}
	}
	if changed {
		h.containers = *n
		h.version++
	}
}

// place puts a stack in n's inventory: a stackable item joins the stack of it already there (if the
// total fits), and anything else goes in slot prefer if that's empty, or the first empty slot.
func (n *containers) place(s Stack, prefer int) bool {
	if s.Def.Stackable {
		for i := range n.inv {
			if n.inv[i].Def == s.Def {
				if int64(n.inv[i].Qty)+int64(s.Qty) > int64(MaxStack) {
					return false
				}
				n.inv[i].Qty += s.Qty
				return true
			}
		}
	}
	if prefer >= 0 && n.inv[prefer].Empty() {
		n.inv[prefer] = s
		return true
	}
	for i := range n.inv {
		if n.inv[i].Empty() {
			n.inv[i] = s
			return true
		}
	}
	return false
}

// Move swaps two inventory slots (either may be empty, but not from).
func (h *Holder) Move(from, to int) error {
	if from < 0 || from >= InventorySize || to < 0 || to >= InventorySize {
		return invalid("move %d to %d: no such slot", from, to)
	}
	if h.inv[from].Empty() {
		return invalid("move from empty slot %d", from)
	}
	n := h.containers
	n.inv[from], n.inv[to] = n.inv[to], n.inv[from]
	h.commit(&n)
	return nil
}

// Equip wears the item in inventory slot i. Whatever has to come off (the item in that slot; both
// hands for a two-handed weapon; a two-handed weapon for an off-hand item) goes into the
// inventory, the first of it into slot i. Worn ammo of the same kind is added to.
func (h *Holder) Equip(i int, lv Levels) error {
	if i < 0 || i >= InventorySize {
		return invalid("equip from slot %d: no such slot", i)
	}
	src := h.inv[i]
	if src.Empty() || src.Def.Equip == nil {
		return invalid("equip from slot %d: nothing wearable there", i)
	}
	e := src.Def.Equip
	for _, r := range e.Requirements {
		if lv.Level(r.Skill) < r.Level {
			return &LevelError{r}
		}
	}
	n := h.containers
	n.inv[i] = Stack{}
	var off [2]Stack
	takeOff := func(s Slot) {
		if !n.equip[s].Empty() {
			off[0], off[1] = n.equip[s], off[0]
			n.equip[s] = Stack{}
		}
	}
	switch {
	case src.Def.Stackable && n.equip[e.Slot].Def == src.Def:
		if int64(n.equip[e.Slot].Qty)+int64(src.Qty) > int64(MaxStack) {
			return ErrNoRoom
		}
		src.Qty += n.equip[e.Slot].Qty
	case e.TwoHanded:
		takeOff(OffHand)
		takeOff(MainHand)
	default:
		if main := n.equip[MainHand]; e.Slot == OffHand && !main.Empty() && main.Def.Equip.TwoHanded {
			takeOff(MainHand)
		}
		takeOff(e.Slot)
	}
	n.equip[e.Slot] = src
	for _, s := range off {
		if !s.Empty() && !n.place(s, i) {
			return ErrNoRoom
		}
	}
	h.commit(&n)
	return nil
}

// Unequip takes off what's worn in slot s, into the inventory.
func (h *Holder) Unequip(s Slot) error {
	if s >= NumSlots || h.equip[s].Empty() {
		return invalid("unequip %v: nothing worn there", s)
	}
	n := h.containers
	w := n.equip[s]
	n.equip[s] = Stack{}
	if !n.place(w, -1) {
		return ErrNoRoom
	}
	h.commit(&n)
	return nil
}

// Add creates qty of an item in the inventory (a source): one stack for a stackable item, otherwise
// one slot each. It adds all of them or none.
func (h *Holder) Add(d *Def, qty int32, r Reason, l Ledger) error {
	if d == nil || qty < 1 || !d.Stackable && qty > InventorySize {
		return invalid("add %d of %v", qty, d)
	}
	n := h.containers
	if d.Stackable {
		if !n.place(Stack{Def: d, Qty: qty}, -1) {
			return ErrNoRoom
		}
	} else {
		for range qty {
			if !n.place(Stack{Def: d, Qty: 1}, -1) {
				return ErrNoRoom
			}
		}
	}
	h.commit(&n)
	if l != nil {
		l.Record(r, d, int64(qty))
	}
	return nil
}

// Fits reports whether Add(d, qty) would have room, without changing anything.
func (h *Holder) Fits(d *Def, qty int32) bool {
	if d == nil || qty < 1 || !d.Stackable && qty > InventorySize {
		return false
	}
	n := h.containers
	if d.Stackable {
		return n.place(Stack{Def: d, Qty: qty}, -1)
	}
	for range qty {
		if !n.place(Stack{Def: d, Qty: 1}, -1) {
			return false
		}
	}
	return true
}

// Remove destroys qty of the item in inventory slot i (a sink).
func (h *Holder) Remove(i int, qty int32, r Reason, l Ledger) error {
	if i < 0 || i >= InventorySize || h.inv[i].Empty() || qty < 1 || qty > h.inv[i].Qty {
		return invalid("remove %d from slot %d", qty, i)
	}
	d := h.inv[i].Def
	n := h.containers
	if n.inv[i].Qty -= qty; n.inv[i].Qty == 0 {
		n.inv[i] = Stack{}
	}
	h.commit(&n)
	if l != nil {
		l.Record(r, d, -int64(qty))
	}
	return nil
}

// Make uses up the inputs from the inventory and puts the outputs there (a sink and a source
// together: cooking, and crafting later). Inputs are taken from the first slots holding them; the
// first output goes in the first slot an input emptied, if one did, so a cooked fish takes the raw
// one's place. All of it happens or none: ErrMissing if the inventory doesn't hold every input,
// ErrNoRoom if the outputs don't fit once the inputs are gone.
func (h *Holder) Make(inputs, outputs []Stack, r Reason, l Ledger) error {
	for _, list := range [2][]Stack{inputs, outputs} {
		for _, s := range list {
			if s.Def == nil || s.Qty < 1 || !s.Def.Stackable && s.Qty > InventorySize {
				return invalid("make with %d of %v", s.Qty, s.Def)
			}
		}
	}
	n := h.containers
	prefer := -1
	for _, in := range inputs {
		need := in.Qty
		for i := range n.inv {
			if need == 0 {
				break
			}
			if n.inv[i].Def != in.Def {
				continue
			}
			take := min(need, n.inv[i].Qty)
			need -= take
			if n.inv[i].Qty -= take; n.inv[i].Qty == 0 {
				n.inv[i] = Stack{}
				if prefer < 0 {
					prefer = i
				}
			}
		}
		if need > 0 {
			return ErrMissing
		}
	}
	for _, out := range outputs {
		count, each := out.Qty, int32(1)
		if out.Def.Stackable {
			count, each = 1, out.Qty
		}
		for range count {
			if !n.place(Stack{Def: out.Def, Qty: each}, prefer) {
				return ErrNoRoom
			}
			prefer = -1
		}
	}
	h.commit(&n)
	if l != nil {
		for _, in := range inputs {
			l.Record(r, in.Def, -int64(in.Qty))
		}
		for _, out := range outputs {
			l.Record(r, out.Def, int64(out.Qty))
		}
	}
	return nil
}

// HasAll reports whether the inventory holds at least these stacks (the equipment doesn't count).
func (h *Holder) HasAll(stacks []Stack) bool {
	for _, s := range stacks {
		var n int64
		for _, slot := range h.inv {
			if slot.Def == s.Def {
				n += int64(slot.Qty)
			}
		}
		if n < int64(s.Qty) {
			return false
		}
	}
	return true
}

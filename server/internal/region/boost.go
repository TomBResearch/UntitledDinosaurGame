package region

import (
	"errors"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// Boosts (docs/design/herbology.md): drinking a potion (data/items.json potion block) raises skills
// for a while. A player has at most one boost per skill: a fixed number of levels, worked out from
// their real level when they drank, that ends on a tick. Combat reads levels through effectiveLevel,
// so a boost counts for accuracy, max hit and defence, and for nothing else (wielding, recipes,
// nodes and combat level use the real level). Boosts can take a level above the cap. They live only
// on the entity: they end when the player leaves the region (logging out, switching worlds) and when
// they die, and are never saved.

// boost is one boosted skill.
type boost struct {
	skill  int // index in data/skills.json
	amount int
	until  uint32 // the tick it ends on
}

// errStronger: every boost the potion would give is smaller than one the player already has. The
// dose is kept and they're told (boost_message already_stronger).
var errStronger = errors.New("region: already boosted more than that")

// effectiveLevel is the player's level in a skill plus any boost to it. Creatures have no skills: use
// it only for players.
func (r *Region) effectiveLevel(e *entity, skill int) int {
	level := e.skills.Level(skill)
	for _, b := range e.boosts {
		if b.skill == skill {
			return level + b.amount
		}
	}
	return level
}

// drink uses up one dose of a potion and gives its boosts. Each boost replaces the player's boost to
// that skill if it's at least as big (with the full duration again), and is skipped if it's smaller.
// If every one would be skipped, nothing happens: they keep the dose.
func (r *Region) drink(e *entity, slot int, d *item.Def) error {
	p := d.Potion
	cat := e.skills.Catalog()
	var give [item.MaxBoosts]boost
	n, takes := 0, false
	until := r.tick + msTicks(p.DurationMs, r.cfg.TickHz)
	for _, pb := range p.Boosts {
		skill, ok := cat.Index(pb.Skill)
		if !ok {
			continue // the catalog checked it against the same skills
		}
		b := boost{skill: skill, amount: pb.Amount(e.skills.Level(skill)), until: until}
		give[n] = b
		n++
		if i := e.boostIndex(skill); i < 0 || b.amount >= e.boosts[i].amount {
			takes = true
		}
	}
	if !takes {
		r.Stats.DrinkRefused++
		r.mBoostMsg = proto.BoostMessage{Note: proto.BoostNoteAlreadyStronger, ItemID: d.ID}
		e.out = mustAppend(e.out, &r.mBoostMsg)
		return errStronger
	}
	if err := e.items.Remove(slot, 1, item.ReasonDrink, r.cfg.Ledger); err != nil {
		return err
	}
	for _, b := range give[:n] {
		switch i := e.boostIndex(b.skill); {
		case i < 0:
			e.boosts = append(e.boosts, b)
		case b.amount >= e.boosts[i].amount:
			e.boosts[i] = b
		}
	}
	r.Stats.Drunk++
	r.mDrank = proto.Drank{ItemID: d.ID}
	e.out = mustAppend(e.out, &r.mDrank)
	r.sendBoosts(e)
	return nil
}

// boostIndex is where the player's boost to a skill is in e.boosts, or -1.
func (e *entity) boostIndex(skill int) int {
	for i, b := range e.boosts {
		if b.skill == skill {
			return i
		}
	}
	return -1
}

// expireBoosts ends the player's boosts whose time is up, telling them each one wore off. It runs
// every tick (timers), so it does nothing for a player without boosts.
func (r *Region) expireBoosts(e *entity) {
	if len(e.boosts) == 0 {
		return
	}
	kept := e.boosts[:0]
	for _, b := range e.boosts {
		if r.tick < b.until {
			kept = append(kept, b)
			continue
		}
		r.mBoostMsg = proto.BoostMessage{Note: proto.BoostNoteWornOff, Skill: uint8(b.skill)}
		e.out = mustAppend(e.out, &r.mBoostMsg)
	}
	if len(kept) == len(e.boosts) {
		return
	}
	e.boosts = kept
	r.sendBoosts(e)
}

// endBoosts ends all the player's boosts at once (they died).
func (r *Region) endBoosts(e *entity) {
	if len(e.boosts) == 0 {
		return
	}
	e.boosts = e.boosts[:0]
	r.sendBoosts(e)
}

// sendBoosts sends the player every boost they have now.
func (r *Region) sendBoosts(e *entity) {
	r.mBoosts.Boosts = r.mBoosts.Boosts[:0]
	for _, b := range e.boosts {
		r.mBoosts.Boosts = append(r.mBoosts.Boosts, proto.Boost{Skill: uint8(b.skill), Amount: uint8(min(b.amount, 255)), EndsTick: b.until})
	}
	e.out = mustAppend(e.out, &r.mBoosts)
}

// msTicks is how many ticks ms milliseconds is, rounded to the nearest tick and at least one.
func msTicks(ms, tickHz int) uint32 {
	return uint32(max(1, (ms*tickHz+500)/1000))
}

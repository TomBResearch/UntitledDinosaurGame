package region

import (
	"errors"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// Eating (docs/design/combat.md, "Healing"): item_action with the eat option uses up one food item
// and heals the player by its heal (data/items.json). Afterwards they can't eat again for EatTicks,
// and their next attack waits as long. Eating at full HP is allowed: the food is used up and heals
// nothing (the owner's call to change; docs/design/combat.md).

// errTooSoon: the player ate less than EatTicks ago. The eat is ignored: it isn't invalid (a fair
// client can double-click) and isn't worth a message.
var errTooSoon = errors.New("region: ate too recently")

func (r *Region) eat(e *entity, slot int, d *item.Def) error {
	if r.tick < e.eatUntil {
		return errTooSoon
	}
	if err := e.items.Remove(slot, 1, item.ReasonEat, r.cfg.Ledger); err != nil {
		return err
	}
	healed := r.heal(e, d.Food.Heal)
	e.eatUntil = r.tick + r.cfg.EatTicks
	r.delayAttack(e, e.eatUntil)
	r.Stats.Eaten++
	r.mAte = proto.Ate{ItemID: d.ID, Healed: uint32(max(0, healed))}
	e.out = mustAppend(e.out, &r.mAte)
	return nil
}

// noHP is the region's heal until the combat task (M3: melee, creatures, HP and death) lands players'
// HP: everyone is always at full HP, so food heals nothing. Whichever of the two PRs merges second
// sets Region.heal to combat's heal(e, amount) in New, which clamps to the player's maximum HP,
// tells everyone in view, and returns how much it healed.
func noHP(*entity, int) int { return 0 }

// delayAttack makes the player's next attack wait until tick `until` at the earliest. The combat
// task's attack timer must honour attackNotBefore (or whichever PR merges second folds it into that
// timer).
func (r *Region) delayAttack(e *entity, until uint32) {
	e.attackNotBefore = max(e.attackNotBefore, until)
}

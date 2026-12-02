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
	healed := r.heal(e, int32(d.Food.Heal))
	e.eatUntil = r.tick + r.cfg.EatTicks
	// The combat task's attack timer waits for the eat delay too. Whichever of the two PRs merges
	// second adds, here: e.nextSwing = max(e.nextSwing, e.eatUntil)
	r.Stats.Eaten++
	r.mAte = proto.Ate{ItemID: d.ID, Healed: uint32(max(0, healed))}
	e.out = mustAppend(e.out, &r.mAte)
	return nil
}

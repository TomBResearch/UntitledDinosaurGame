package region

import (
	"math"

	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/item"
	"github.com/TomBResearch/UntitledDinosaurGame/server/internal/proto"
)

// The bank (docs/design/items-and-bank.md, "Bank"). A player opens it by walking up to a Stash Cave
// (bank_open, then interact.go); it stays open until they walk anywhere. While it's open they can
// deposit and withdraw, and each one saves the character straight away.

// bankIntent handles bank_open, bank_withdraw, bank_deposit and bank_deposit_all. They share the
// item intents' rate limit.
func (r *Region) bankIntent(e *entity, msg proto.Message) {
	if !e.itemTokens.take(r.cfg.ItemLimit, r.tick, r.ticksPerMinute) {
		r.Stats.ItemRateLimited++
		r.invalid(e)
		return
	}
	if m, ok := msg.(*proto.BankOpen); ok {
		if int(m.Bank) >= len(r.banks) {
			r.Stats.ItemInvalid++
			r.invalid(e)
			return
		}
		r.approach(e, goal{kind: goalBank, bank: int(m.Bank)}, r.banks[m.Bank])
		return
	}
	if !e.bankOpen {
		// A fair client only sends these with the bank open (and the server closed it first if they
		// walked away).
		r.Stats.ItemInvalid++
		r.invalid(e)
		return
	}
	if !r.inReach(e, r.banks[e.bankAt]) {
		r.closeBank(e) // can't happen: walking closes it
		r.refuseItem(e, proto.ItemRefused{Reason: proto.ItemRefusalCantReach})
		return
	}
	var short bool
	var err error
	refusal := proto.ItemRefusalNoRoom
	switch m := msg.(type) {
	case *proto.BankWithdraw:
		st := e.bank.Slot(int(m.Slot))
		if st.Empty() || st.Def.ID != m.ItemID {
			err = item.ErrInvalid
			break
		}
		short, err = e.items.Withdraw(e.bank, int(m.Slot), qty32(m.Qty))
	case *proto.BankDeposit:
		refusal = proto.ItemRefusalBankFull
		st := e.items.Inventory(int(m.Slot))
		if st.Empty() || st.Def.ID != m.ItemID {
			err = item.ErrInvalid
			break
		}
		short, err = e.items.Deposit(e.bank, int(m.Slot), qty32(m.Qty))
	case *proto.BankDepositAll:
		refusal = proto.ItemRefusalBankFull
		switch m.Container {
		case proto.ItemContainerInventory:
			short, err = e.items.DepositInventory(e.bank)
		case proto.ItemContainerEquipment:
			short, err = e.items.DepositEquipment(e.bank)
		default:
			err = item.ErrInvalid
		}
	}
	switch {
	case err == nil:
		r.Stats.ItemDone++
		r.Stats.BankMoves++
	case item.Refused(err):
		short = true
	default:
		r.Stats.ItemInvalid++
		r.invalid(e)
		return
	}
	r.itemsChanged(e)
	r.sendBank(e, false)
	if short {
		r.refuseItem(e, proto.ItemRefused{Reason: refusal})
	}
	// A deposit or withdrawal is saved straight away (only if something moved).
	r.save(e, false)
}

// qty32 is a protocol quantity as the item module takes it: "all" (or anything over) is MaxStack.
func qty32(q uint32) int32 {
	return int32(min(q, math.MaxInt32))
}

// openBank opens bank i for the player and sends them everything in it.
func (r *Region) openBank(e *entity, i int) {
	e.bankOpen, e.bankAt = true, i
	r.Stats.BankOpens++
	r.sendBank(e, true)
}

// closeBank closes the player's bank, if it's open, and tells them.
func (r *Region) closeBank(e *entity) {
	if !e.bankOpen {
		return
	}
	e.bankOpen = false
	e.out = mustAppend(e.out, &proto.BankClosed{})
}

// sendBank sends bank_opened with every filled slot (all), or bank_changed with the slots that
// changed since the last time.
func (r *Region) sendBank(e *entity, all bool) {
	r.bankDirty = e.bank.TakeDirty(r.bankDirty[:0])
	slots := r.mBankSlots[:0]
	add := func(i int) {
		s := proto.BankSlot{Slot: uint16(i)}
		if st := e.bank.Slot(i); !st.Empty() {
			s.ItemID, s.Qty = st.Def.ID, uint32(st.Qty)
		}
		slots = append(slots, s)
	}
	if all {
		for i := range e.bank.Len() {
			add(i)
		}
		r.mBankOpened.Slots = slots
		e.out = mustAppend(e.out, &r.mBankOpened)
		r.mBankOpened.Slots = nil
	} else if len(r.bankDirty) > 0 {
		for _, i := range r.bankDirty {
			add(i)
		}
		r.mBankChanged.Slots = slots
		e.out = mustAppend(e.out, &r.mBankChanged)
		r.mBankChanged.Slots = nil
	}
	r.mBankSlots = slots[:0]
}

package turn

import (
	"slices"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/planner"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/slots"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/store"
	proctext "github.com/Will413028/hawkr/backend/internal/modules/procurement/internal/text"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
)

type RewindInput struct {
	BuyerID            ids.BuyerID
	RequestID          ids.ProcurementRequestID
	Slot               model.SlotKey
	ExpectedRevisionID ids.RequestRevisionID
	ClientRequestID    uuid.UUID
	Locale             uitext.Locale
}

func rewindSlot(k model.SlotKey) (model.SlotKey, error) {
	if k == slots.Unit {
		k = slots.Quantity
	}
	if !slices.Contains(answerable, k) {
		return "", apperr.DeveloperOnly(apperr.KindInvalidInput, "this slot cannot be rewound").On(fieldSlotKey)
	}
	return k, nil
}

func errNothingToRewind(l uitext.Locale) error {
	return apperr.ForUser(apperr.KindFailedPrecondition, proctext.ErrorNothingToRewind(l))
}

func rewindTarget(l uitext.Locale, revs []store.ProcurementRequestRevision, active store.ProcurementRequestRevision, slot model.SlotKey) (*store.ProcurementRequestRevision, error) {
	if !slotHasValue(slot, setFromRevision(active)) {
		return nil, errNothingToRewind(l)
	}
	byID := make(map[ids.RequestRevisionID]*store.ProcurementRequestRevision, len(revs))
	for i := range revs {
		byID[revs[i].ID] = &revs[i]
	}
	cur := &active
	for cur != nil {
		var parent *store.ProcurementRequestRevision
		var before slots.Set
		if cur.ParentRevisionID != nil {
			parent = byID[*cur.ParentRevisionID]
		}
		if parent != nil {
			before = setFromRevision(*parent)
		}
		if !sameSlot(slot, before, setFromRevision(*cur)) {
			if parent == nil {
				return nil, errNothingToRewind(l)
			}
			return parent, nil
		}
		cur = parent
	}
	return nil, errNothingToRewind(l)
}

func slotHasValue(k model.SlotKey, s slots.Set) bool {
	switch k {
	case slots.Item:
		return s.Item != nil
	case slots.Quantity:
		return s.Quantity != nil || s.Unit != nil
	case slots.Spec:
		return s.Spec != nil || len(s.Images) > 0
	case slots.BudgetPerUnit:
		return s.BudgetPerUnit != nil
	case slots.DeliveryAddress:
		return s.Destination != nil
	case slots.DeliveryDate:
		return s.DeliveryDate != nil
	}
	return false
}

func sameSlot(k model.SlotKey, a, b slots.Set) bool {
	switch k {
	case slots.Item:
		return samePtr(a.Item, b.Item)
	case slots.Quantity:
		return samePtr(a.Quantity, b.Quantity) && samePtr(a.Unit, b.Unit)
	case slots.Spec:
		return samePtr(a.Spec, b.Spec) && slices.Equal(a.Images, b.Images)
	case slots.BudgetPerUnit:
		return samePtr(a.BudgetPerUnit, b.BudgetPerUnit)
	case slots.DeliveryAddress:
		return samePtr(a.Destination, b.Destination)
	case slots.DeliveryDate:
		return samePtr(day(a.DeliveryDate), day(b.DeliveryDate))
	}
	return true
}

func samePtr[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func rewindDecision(l uitext.Locale, prior priorState, next slots.Set, slot model.SlotKey) decision {
	d := render(l, prior, slots.Patch{}, next, nil, nil, planner.BuildFor(slot, next), false)
	d.plan.OptionalStreak = 0
	d.plan.Skipped = slices.DeleteFunc(slices.Clone(d.plan.Skipped), func(k model.SlotKey) bool { return k == slot })
	return d
}

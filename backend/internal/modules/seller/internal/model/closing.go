package model

import (
	"cmp"
	"slices"
	"time"
	"uuid"
)

type ClosingReason struct {
	Kind                  ClosedBy
	SourceID              uuid.UUID
	CancelUnshippedOrders bool
}

func OwnerClosing() ClosingReason { return ClosingReason{Kind: ClosedByOwner} }

func DeletionClosing() ClosingReason { return ClosingReason{Kind: ClosedByDeletion} }

func TerminationClosing(measureID uuid.UUID) ClosingReason {
	return ClosingReason{Kind: ClosedByTermination, SourceID: measureID}
}

type Closure struct {
	ClosedAt              time.Time
	Reasons               []ClosedBy
	TerminationMeasureIDs []uuid.UUID
}

func (c Closure) Closer() ClosedBy {
	for _, k := range []ClosedBy{ClosedByTermination, ClosedByDeletion, ClosedByOwner} {
		if slices.Contains(c.Reasons, k) {
			return k
		}
	}
	return ""
}

func (c Closure) MeasureID() *uuid.UUID {
	if len(c.TerminationMeasureIDs) == 0 {
		return nil
	}
	id := c.TerminationMeasureIDs[0]
	return &id
}

func (c Closure) UndoneByRevoking(revoked []uuid.UUID) bool {
	for _, k := range c.Reasons {
		if k != ClosedByTermination {
			return false
		}
	}
	if len(c.TerminationMeasureIDs) == 0 {
		return false
	}
	for _, id := range c.TerminationMeasureIDs {
		if !slices.Contains(revoked, id) {
			return false
		}
	}
	return true
}

func SortForLocking(stores []StoreAccount) {
	slices.SortFunc(stores, func(a, b StoreAccount) int {
		return cmp.Or(cmp.Compare(a.AccountID, b.AccountID), cmp.Compare(a.StoreID, b.StoreID))
	})
}

package model

import (
	"cmp"
	"slices"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type ClosingReason struct {
	Kind                  ClosedBy
	SourceID              ids.MeasureID
	CancelUnshippedOrders bool
}

func OwnerClosing() ClosingReason { return ClosingReason{Kind: ClosedByOwner} }

func DeletionClosing() ClosingReason { return ClosingReason{Kind: ClosedByDeletion} }

func TerminationClosing(measureID ids.MeasureID) ClosingReason {
	return ClosingReason{Kind: ClosedByTermination, SourceID: measureID}
}

type Closure struct {
	ClosedAt              time.Time
	Reasons               []ClosedBy
	TerminationMeasureIDs []ids.MeasureID
}

func (c Closure) ReasonList() []ClosingReason {
	var out []ClosingReason
	for _, k := range c.Reasons {
		if k != ClosedByTermination {
			out = append(out, ClosingReason{Kind: k})
			continue
		}
		for _, id := range c.TerminationMeasureIDs {
			out = append(out, TerminationClosing(id))
		}
	}
	return out
}

func WithdrawableByOwner(status Status, reasons []ClosingReason) bool {
	return status == Closing && len(reasons) == 1 && reasons[0].Kind == ClosedByOwner
}

func (c Closure) UndoneByRevoking(revoked []ids.MeasureID) bool {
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
		return cmp.Or(a.AccountID.Compare(b.AccountID), a.StoreID.Compare(b.StoreID))
	})
}

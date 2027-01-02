package charge

import (
	"context"
	"time"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

type disputeShare struct {
	paymentOrderID ids.PaymentOrderID
	weight         int64
	assignedBy     *ids.AdminID
}

func (s *Service) allocateDispute(ctx context.Context, q *store.Queries, pay store.PaymentPayment, d store.PaymentDispute) error {
	if d.Allocation == nil {
		return decideAllocation(ctx, q, pay, d, s.d.Now().UTC())
	}
	rows, err := q.DisputeOrderRows(ctx, d.ID)
	if err != nil {
		return err
	}
	shares := make([]disputeShare, len(rows))
	for i, r := range rows {
		shares[i] = disputeShare{paymentOrderID: r.PaymentOrderID, weight: r.Weight, assignedBy: r.AssignedBy}
	}
	return putDisputeShares(ctx, q, d, shares)
}

func decideAllocation(ctx context.Context, q *store.Queries, pay store.PaymentPayment, d store.PaymentDispute, now time.Time) error {
	if d.DebitUnreadableSince != nil || d.SettlementDebited == nil || *d.SettlementDebited <= 0 {
		return nil
	}
	shares, err := automaticShares(ctx, q, pay, d)
	if err != nil {
		return err
	}
	allocation := model.DisputeAllocationAuto
	if shares == nil {
		allocation = model.DisputeAllocationManual
	}
	if err := q.SetDisputeAllocation(ctx, store.SetDisputeAllocationParams{ID: d.ID, Allocation: string(allocation), DecidedAt: now}); err != nil {
		return err
	}
	return putDisputeShares(ctx, q, d, shares)
}

func automaticShares(ctx context.Context, q *store.Queries, pay store.PaymentPayment, d store.PaymentDispute) ([]disputeShare, error) {
	orders, err := q.PaymentOrdersOfPayment(ctx, pay.ID)
	if err != nil {
		return nil, err
	}
	if len(orders) == 1 {
		return []disputeShare{{paymentOrderID: orders[0].ID, weight: orders[0].Amount}}, nil
	}
	if d.Amount == nil || d.Currency == nil || *d.Currency != pay.Currency {
		return nil, nil
	}
	refunded, err := q.ReturnedRefundTotalsOfPayment(ctx, pay.ID)
	if err != nil {
		return nil, err
	}
	returned := make(map[ids.PaymentOrderID]int64, len(refunded))
	for _, r := range refunded {
		returned[r.PaymentOrderID] = r.Amount
	}
	out := make([]disputeShare, len(orders))
	var remaining, total int64
	for i, o := range orders {
		out[i] = disputeShare{paymentOrderID: o.ID, weight: max(o.Amount-returned[o.ID], 0)}
		remaining += out[i].weight
		total += o.Amount
	}
	if remaining == 0 {
		remaining = total
		for i, o := range orders {
			out[i].weight = o.Amount
		}
	}
	if *d.Amount < remaining {
		return nil, nil
	}
	return out, nil
}

func putDisputeShares(ctx context.Context, q *store.Queries, d store.PaymentDispute, shares []disputeShare) error {
	if len(shares) == 0 {
		return nil
	}
	weights := make([]int64, len(shares))
	for i, sh := range shares {
		weights[i] = sh.weight
	}
	var debits []int64
	if d.SettlementDebited != nil {
		var err error
		if debits, err = allocateSettlement(*d.SettlementDebited, weights); err != nil {
			return err
		}
	}
	for i, sh := range shares {
		params := store.PutDisputeOrderParams{DisputeID: d.ID, PaymentOrderID: sh.paymentOrderID, Weight: sh.weight, AssignedBy: sh.assignedBy}
		if debits != nil {
			params.SettlementAmount = &debits[i]
		}
		if err := q.PutDisputeOrder(ctx, params); err != nil {
			return err
		}
	}
	return nil
}

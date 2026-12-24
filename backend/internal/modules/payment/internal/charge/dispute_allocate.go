package charge

import (
	"context"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/store"
)

type disputeShare struct {
	orderID    uuid.UUID
	weight     int64
	assignedBy *int64
}

func (s *Service) allocateDispute(ctx context.Context, q *store.Queries, pay store.PaymentPayment, d store.PaymentDispute) error {
	rows, err := q.DisputeOrderRows(ctx, d.ID)
	if err != nil {
		return err
	}
	shares := make([]disputeShare, len(rows))
	for i, r := range rows {
		weight := int64(1)
		if r.Amount != nil {
			weight = *r.Amount
		}
		shares[i] = disputeShare{orderID: r.PaymentOrderID, weight: weight, assignedBy: r.AssignedBy}
	}
	if len(shares) == 0 {
		if shares, err = automaticShares(ctx, q, pay, d); err != nil {
			return err
		}
	}
	return putDisputeShares(ctx, q, d, shares)
}

func automaticShares(ctx context.Context, q *store.Queries, pay store.PaymentPayment, d store.PaymentDispute) ([]disputeShare, error) {
	orders, err := q.PaymentOrdersOfPayment(ctx, pay.ID)
	if err != nil {
		return nil, err
	}
	if len(orders) == 1 {
		return []disputeShare{{orderID: orders[0].ID, weight: 1}}, nil
	}
	if d.Amount == nil || d.Currency == nil || *d.Currency != pay.Currency {
		return nil, nil
	}
	refunded, err := q.SucceededRefundTotalsOfPayment(ctx, pay.ID)
	if err != nil {
		return nil, err
	}
	returned := make(map[uuid.UUID]int64, len(refunded))
	for _, r := range refunded {
		returned[r.PaymentOrderID] = r.Amount
	}
	out := make([]disputeShare, len(orders))
	var remaining, total int64
	for i, o := range orders {
		out[i] = disputeShare{orderID: o.ID, weight: max(o.Amount-returned[o.ID], 0)}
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
	var sum int64
	for i, sh := range shares {
		weights[i] = sh.weight
		sum += sh.weight
	}
	if sum == 0 {
		for i := range weights {
			weights[i] = 1
		}
	}
	split := func(total *int64) ([]*int64, error) {
		out := make([]*int64, len(shares))
		if total == nil {
			return out, nil
		}
		parts, err := allocateSettlement(*total, weights)
		if err != nil {
			return nil, err
		}
		for i := range parts {
			out[i] = &parts[i]
		}
		return out, nil
	}
	amounts, err := split(d.Amount)
	if err != nil {
		return err
	}
	debits, err := split(d.SettlementDebited)
	if err != nil {
		return err
	}
	for i, sh := range shares {
		if err := q.PutDisputeOrder(ctx, store.PutDisputeOrderParams{DisputeID: d.ID, PaymentOrderID: sh.orderID, Amount: amounts[i], SettlementAmount: debits[i], AssignedBy: sh.assignedBy}); err != nil {
			return err
		}
	}
	return nil
}

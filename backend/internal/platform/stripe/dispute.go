package stripe

import (
	"context"
	"errors"
	"time"

	sdk "github.com/stripe/stripe-go/v87"
)

type Dispute struct {
	ID              string
	PaymentIntentID string
	Status          string
	Created         time.Time
	Amount          int64
	Currency        string
	Balance         []BalanceTransaction
}

func disputeOf(d *sdk.Dispute) (Dispute, error) {
	if d == nil || d.ID == "" {
		return Dispute{}, errors.New("stripe：爭議的回應沒有 id")
	}
	if d.Status == "" || d.Created <= 0 {
		return Dispute{}, errors.New("stripe：爭議的回應沒有 status 或 created")
	}
	out := Dispute{ID: d.ID, Status: string(d.Status), Created: time.Unix(d.Created, 0).UTC(), Amount: d.Amount, Currency: string(d.Currency)}
	for _, bt := range d.BalanceTransactions {
		if bt == nil {
			out.Balance = append(out.Balance, BalanceTransaction{})
			continue
		}
		out.Balance = append(out.Balance, BalanceTransaction{ID: bt.ID, Currency: string(bt.Currency), Amount: bt.Amount, Fee: bt.Fee})
	}
	if d.PaymentIntent != nil {
		out.PaymentIntentID = d.PaymentIntent.ID
	}
	return out, nil
}

func (c *Client) GetDispute(ctx context.Context, id string) (Dispute, error) {
	var out *sdk.Dispute
	if err := c.call(ctx, func(ctx context.Context) (err error) {
		out, err = c.sdk.V1Disputes.Retrieve(ctx, id, &sdk.DisputeRetrieveParams{})
		return err
	}); err != nil {
		return Dispute{}, err
	}
	return disputeOf(out)
}

func (c *Client) ListDisputes(ctx context.Context, createdAfter time.Time) ([]Dispute, error) {
	created, err := createdFilter(createdAfter)
	if err != nil {
		return nil, err
	}
	var out []Dispute
	var convErr error
	err = listPages(ctx, c, func(ctx context.Context, after string) *sdk.V1List[*sdk.Dispute] {
		params := &sdk.DisputeListParams{CreatedRange: created}
		params.Limit = sdk.Int64(listPageLimit)
		params.Single = true
		if after != "" {
			params.StartingAfter = sdk.String(after)
		}
		return c.sdk.V1Disputes.List(ctx, params)
	}, func(d *sdk.Dispute) string { return d.ID }, func(d *sdk.Dispute) bool {
		v, err := disputeOf(d)
		if err != nil {
			convErr = err
			return true
		}
		out = append(out, v)
		return false
	})
	if err != nil {
		return nil, err
	}
	if convErr != nil {
		return nil, convErr
	}
	return out, nil
}

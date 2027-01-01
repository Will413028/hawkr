package stripe

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"time"

	sdk "github.com/stripe/stripe-go/v87"
)

const MetaAttemptID = "attempt_id"

const listPageLimit = 100

var errNoLowerBound = errors.New("stripe：查回需要 created 下限")

func createdFilter(after time.Time) (*sdk.RangeQueryParams, error) {
	if after.IsZero() {
		return nil, errNoLowerBound
	}
	return &sdk.RangeQueryParams{GreaterThanOrEqual: after.Unix()}, nil
}

type PaymentIntentInput struct {
	Amount         int64
	Currency       string
	Description    string
	TransferGroup  string
	IdempotencyKey string

	Metadata map[string]string
}

type BalanceTransaction struct {
	ID           string
	Currency     string
	Amount       int64
	Fee          int64
	ExchangeRate string
}

func balanceTransactionOf(bt *sdk.BalanceTransaction, rate json.Number) *BalanceTransaction {
	if bt == nil || bt.Currency == "" {
		return nil
	}
	out := &BalanceTransaction{ID: bt.ID, Currency: string(bt.Currency), Amount: bt.Amount, Fee: bt.Fee}
	out.ExchangeRate = rate.String()
	return out
}

func rawRate(resp *sdk.APIResponse, path ...string) json.Number {
	if resp == nil || len(resp.RawJSON) == 0 {
		return ""
	}
	var cur map[string]json.RawMessage
	if err := json.Unmarshal(resp.RawJSON, &cur); err != nil {
		return ""
	}
	for _, key := range path {
		next, ok := cur[key]
		if !ok {
			return ""
		}
		var obj map[string]json.RawMessage
		if err := json.Unmarshal(next, &obj); err != nil {
			return ""
		}
		cur = obj
	}
	lit, ok := cur["exchange_rate"]
	if !ok || string(lit) == "null" {
		return ""
	}
	return json.Number(lit)
}

type PaymentIntent struct {
	ID             string
	Status         string
	Amount         int64
	Currency       string
	ClientSecret   string
	LatestChargeID string
	PaidAt         time.Time
	Balance        *BalanceTransaction

	LastErrorCode string
	Metadata      map[string]string
}

const (
	expandChargeBalance = "latest_charge.balance_transaction"
	expandRefundBalance = "balance_transaction"
)

func paymentIntentOf(pi *sdk.PaymentIntent) (PaymentIntent, error) {
	if pi == nil || pi.ID == "" {
		return PaymentIntent{}, errors.New("stripe：PaymentIntent 的回應沒有 id")
	}
	out := PaymentIntent{
		ID: pi.ID, Status: string(pi.Status), Amount: pi.Amount, Currency: string(pi.Currency),
		ClientSecret: pi.ClientSecret, Metadata: pi.Metadata,
	}
	if ch := pi.LatestCharge; ch != nil {
		out.LatestChargeID = ch.ID
		if ch.Created != 0 {
			out.PaidAt = time.Unix(ch.Created, 0).UTC()
		}
		out.Balance = balanceTransactionOf(ch.BalanceTransaction, rawRate(pi.LastResponse, "latest_charge", "balance_transaction"))
	}
	if e := pi.LastPaymentError; e != nil {
		out.LastErrorCode = string(e.Code)
		if out.LastErrorCode == "" {
			out.LastErrorCode = string(e.DeclineCode)
		}
	}
	return out, nil
}

func (c *Client) CreatePaymentIntent(ctx context.Context, in PaymentIntentInput) (PaymentIntent, error) {
	params := &sdk.PaymentIntentCreateParams{
		Amount:                  sdk.Int64(in.Amount),
		Currency:                sdk.String(in.Currency),
		TransferGroup:           sdk.String(in.TransferGroup),
		AutomaticPaymentMethods: &sdk.PaymentIntentCreateAutomaticPaymentMethodsParams{Enabled: sdk.Bool(true)},
		Metadata:                withAttempt(in.Metadata, in.IdempotencyKey),
	}
	if in.Description != "" {
		params.Description = sdk.String(in.Description)
	}
	params.SetIdempotencyKey(in.IdempotencyKey)
	var out *sdk.PaymentIntent
	if err := c.call(ctx, func(ctx context.Context) (err error) {
		out, err = c.sdk.V1PaymentIntents.Create(ctx, params)
		return err
	}); err != nil {
		return PaymentIntent{}, err
	}
	return paymentIntentOf(out)
}

func (c *Client) GetPaymentIntent(ctx context.Context, id string) (PaymentIntent, error) {
	params := &sdk.PaymentIntentRetrieveParams{}
	params.AddExpand(expandChargeBalance)
	var out *sdk.PaymentIntent
	if err := c.call(ctx, func(ctx context.Context) (err error) {
		out, err = c.sdk.V1PaymentIntents.Retrieve(ctx, id, params)
		return err
	}); err != nil {
		return PaymentIntent{}, err
	}
	return paymentIntentOf(out)
}

func (c *Client) CancelPaymentIntent(ctx context.Context, id string) (PaymentIntent, error) {
	params := &sdk.PaymentIntentCancelParams{}
	params.AddExpand(expandChargeBalance)
	var out *sdk.PaymentIntent
	if err := c.call(ctx, func(ctx context.Context) (err error) {
		out, err = c.sdk.V1PaymentIntents.Cancel(ctx, id, params)
		return err
	}); err != nil {
		return PaymentIntent{}, err
	}
	return paymentIntentOf(out)
}

func (c *Client) FindPaymentIntentByAttempt(ctx context.Context, attemptID string, createdAfter time.Time) (PaymentIntent, bool, error) {
	created, err := createdFilter(createdAfter)
	if err != nil {
		return PaymentIntent{}, false, err
	}
	var found *sdk.PaymentIntent
	err = listPages(ctx, c, func(ctx context.Context, after string) *sdk.V1List[*sdk.PaymentIntent] {
		params := &sdk.PaymentIntentListParams{CreatedRange: created}
		params.Limit = sdk.Int64(listPageLimit)
		params.Single = true
		params.AddExpand("data." + expandChargeBalance)
		if after != "" {
			params.StartingAfter = sdk.String(after)
		}
		return c.sdk.V1PaymentIntents.List(ctx, params)
	}, func(pi *sdk.PaymentIntent) string { return pi.ID }, func(pi *sdk.PaymentIntent) bool {
		if pi.Metadata[MetaAttemptID] == attemptID {
			found = pi
			return true
		}
		return false
	})
	if err != nil || found == nil {
		return PaymentIntent{}, false, err
	}
	pi, err := paymentIntentOf(found)
	return pi, err == nil, err
}

type Refund struct {
	ID            string
	Status        string
	Amount        int64
	Currency      string
	FailureReason string
	Balance       *BalanceTransaction
	Metadata      map[string]string
}

func refundOf(r *sdk.Refund) (Refund, error) {
	if r == nil || r.ID == "" {
		return Refund{}, errors.New("stripe：退款的回應沒有 id")
	}
	return Refund{ID: r.ID, Status: string(r.Status), Amount: r.Amount, Currency: string(r.Currency), FailureReason: string(r.FailureReason), Balance: balanceTransactionOf(r.BalanceTransaction, rawRate(r.LastResponse, "balance_transaction")), Metadata: r.Metadata}, nil
}

func (c *Client) CreateRefund(ctx context.Context, paymentIntentID string, amount int64, idempotencyKey string) (Refund, error) {
	params := &sdk.RefundCreateParams{
		PaymentIntent: sdk.String(paymentIntentID),
		Amount:        sdk.Int64(amount),
		Metadata:      withAttempt(nil, idempotencyKey),
	}
	params.AddExpand(expandRefundBalance)
	params.SetIdempotencyKey(idempotencyKey)
	var out *sdk.Refund
	if err := c.call(ctx, func(ctx context.Context) (err error) {
		out, err = c.sdk.V1Refunds.Create(ctx, params)
		return err
	}); err != nil {
		return Refund{}, err
	}
	return refundOf(out)
}

func (c *Client) GetRefund(ctx context.Context, id string) (Refund, error) {
	params := &sdk.RefundRetrieveParams{}
	params.AddExpand(expandRefundBalance)
	var out *sdk.Refund
	if err := c.call(ctx, func(ctx context.Context) (err error) {
		out, err = c.sdk.V1Refunds.Retrieve(ctx, id, params)
		return err
	}); err != nil {
		return Refund{}, err
	}
	return refundOf(out)
}

func (c *Client) FindRefundByAttempt(ctx context.Context, paymentIntentID, attemptID string, createdAfter time.Time) (Refund, bool, error) {
	created, err := createdFilter(createdAfter)
	if err != nil {
		return Refund{}, false, err
	}
	var found *sdk.Refund
	err = listPages(ctx, c, func(ctx context.Context, after string) *sdk.V1List[*sdk.Refund] {
		params := &sdk.RefundListParams{PaymentIntent: sdk.String(paymentIntentID), CreatedRange: created}
		params.Limit = sdk.Int64(listPageLimit)
		params.Single = true
		if after != "" {
			params.StartingAfter = sdk.String(after)
		}
		return c.sdk.V1Refunds.List(ctx, params)
	}, func(r *sdk.Refund) string { return r.ID }, func(r *sdk.Refund) bool {
		if r.Metadata[MetaAttemptID] == attemptID {
			found = r
			return true
		}
		return false
	})
	if err != nil || found == nil {
		return Refund{}, false, err
	}
	r, err := refundOf(found)
	return r, err == nil, err
}

type TransferInput struct {
	Amount            int64
	Currency          string
	SourceTransaction string
	Destination       string
	TransferGroup     string
	IdempotencyKey    string
}

type Transfer struct {
	ID             string
	Amount         int64
	Currency       string
	AmountReversed int64
	Metadata       map[string]string
}

func transferOf(t *sdk.Transfer) (Transfer, error) {
	if t == nil || t.ID == "" {
		return Transfer{}, errors.New("stripe：轉帳的回應沒有 id")
	}
	return Transfer{ID: t.ID, Amount: t.Amount, Currency: string(t.Currency), AmountReversed: t.AmountReversed, Metadata: t.Metadata}, nil
}

func (c *Client) CreateTransfer(ctx context.Context, in TransferInput) (Transfer, error) {
	params := &sdk.TransferCreateParams{
		Amount:            sdk.Int64(in.Amount),
		Currency:          sdk.String(in.Currency),
		Destination:       sdk.String(in.Destination),
		SourceTransaction: sdk.String(in.SourceTransaction),
		TransferGroup:     sdk.String(in.TransferGroup),
		Metadata:          withAttempt(nil, in.IdempotencyKey),
	}
	params.SetIdempotencyKey(in.IdempotencyKey)
	var out *sdk.Transfer
	if err := c.call(ctx, func(ctx context.Context) (err error) {
		out, err = c.sdk.V1Transfers.Create(ctx, params)
		return err
	}); err != nil {
		return Transfer{}, err
	}
	return transferOf(out)
}

func (c *Client) FindTransferByAttempt(ctx context.Context, transferGroup, attemptID string, createdAfter time.Time) (Transfer, bool, error) {
	if transferGroup == "" {
		return Transfer{}, false, errors.New("stripe：查回轉帳需要 transfer_group")
	}
	created, err := createdFilter(createdAfter)
	if err != nil {
		return Transfer{}, false, err
	}
	var found *sdk.Transfer
	err = listPages(ctx, c, func(ctx context.Context, after string) *sdk.V1List[*sdk.Transfer] {
		params := &sdk.TransferListParams{TransferGroup: sdk.String(transferGroup), CreatedRange: created}
		params.Limit = sdk.Int64(listPageLimit)
		params.Single = true
		if after != "" {
			params.StartingAfter = sdk.String(after)
		}
		return c.sdk.V1Transfers.List(ctx, params)
	}, func(t *sdk.Transfer) string { return t.ID }, func(t *sdk.Transfer) bool {
		if t.Metadata[MetaAttemptID] == attemptID {
			found = t
			return true
		}
		return false
	})
	if err != nil || found == nil {
		return Transfer{}, false, err
	}
	t, err := transferOf(found)
	return t, err == nil, err
}

type Reversal struct {
	ID       string
	Amount   int64
	Currency string
	Metadata map[string]string
}

func reversalOf(r *sdk.TransferReversal) (Reversal, error) {
	if r == nil || r.ID == "" {
		return Reversal{}, errors.New("stripe：轉帳撤回的回應沒有 id")
	}
	return Reversal{ID: r.ID, Amount: r.Amount, Currency: string(r.Currency), Metadata: r.Metadata}, nil
}

func (c *Client) CreateTransferReversal(ctx context.Context, transferID string, amount int64, idempotencyKey string) (Reversal, error) {
	params := &sdk.TransferReversalCreateParams{
		ID:       sdk.String(transferID),
		Amount:   sdk.Int64(amount),
		Metadata: withAttempt(nil, idempotencyKey),
	}
	params.SetIdempotencyKey(idempotencyKey)
	var out *sdk.TransferReversal
	if err := c.call(ctx, func(ctx context.Context) (err error) {
		out, err = c.sdk.V1TransferReversals.Create(ctx, params)
		return err
	}); err != nil {
		return Reversal{}, err
	}
	return reversalOf(out)
}

func (c *Client) FindReversalByAttempt(ctx context.Context, transferID, attemptID string) (Reversal, bool, error) {
	var found *sdk.TransferReversal
	err := listPages(ctx, c, func(ctx context.Context, after string) *sdk.V1List[*sdk.TransferReversal] {
		params := &sdk.TransferReversalListParams{ID: sdk.String(transferID)}
		params.Limit = sdk.Int64(listPageLimit)
		params.Single = true
		if after != "" {
			params.StartingAfter = sdk.String(after)
		}
		return c.sdk.V1TransferReversals.List(ctx, params)
	}, func(r *sdk.TransferReversal) string { return r.ID }, func(r *sdk.TransferReversal) bool {
		if r.Metadata[MetaAttemptID] == attemptID {
			found = r
			return true
		}
		return false
	})
	if err != nil || found == nil {
		return Reversal{}, false, err
	}
	r, err := reversalOf(found)
	return r, err == nil, err
}

func (c *Client) ListTransferReversals(ctx context.Context, transferID string) ([]Reversal, error) {
	var out []Reversal
	var convErr error
	err := listPages(ctx, c, func(ctx context.Context, after string) *sdk.V1List[*sdk.TransferReversal] {
		params := &sdk.TransferReversalListParams{ID: sdk.String(transferID)}
		params.Limit = sdk.Int64(listPageLimit)
		params.Single = true
		if after != "" {
			params.StartingAfter = sdk.String(after)
		}
		return c.sdk.V1TransferReversals.List(ctx, params)
	}, func(r *sdk.TransferReversal) string { return r.ID }, func(r *sdk.TransferReversal) bool {
		v, err := reversalOf(r)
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

func withAttempt(extra map[string]string, attemptID string) map[string]string {
	m := make(map[string]string, len(extra)+1)
	for k, v := range extra {
		m[k] = v
	}
	m[MetaAttemptID] = attemptID
	return m
}

func listPages[T any](ctx context.Context, c *Client, fetch func(ctx context.Context, after string) *sdk.V1List[T], id func(T) string, match func(T) bool) error {
	after := ""
	for {
		var data []T
		var hasMore bool
		if err := c.call(ctx, func(ctx context.Context) error {
			list := fetch(ctx, after)
			if err := list.Err(); err != nil {
				return err
			}
			data, hasMore = list.Data(), list.Meta().HasMore
			return nil
		}); err != nil {
			return err
		}
		for _, item := range data {
			if match(item) {
				return nil
			}
		}
		if !hasMore {
			return nil
		}
		if len(data) == 0 {
			return errors.New("stripe：列表 has_more 為真但沒有可接續的項目")
		}
		after = id(data[len(data)-1])
		if after == "" {
			return errors.New("stripe：列表的最後一項沒有 id")
		}
	}
}

func (PaymentIntent) LogValue() slog.Value { return slog.StringValue("***") }

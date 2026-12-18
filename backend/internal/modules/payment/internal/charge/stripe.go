package charge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/stripe"
)

const StripeName = "stripe_payments"

const StripeCurrency = "usd"

const metadataValueMax = 500

const stripeBalanceInsufficient = "balance_insufficient"

type Stripe struct {
	client *stripe.Client
}

func NewStripe(client *stripe.Client) (*Stripe, error) {
	if client == nil {
		return nil, errors.New("charge：Stripe client 必填")
	}
	return &Stripe{client: client}, nil
}

var _ Provider = (*Stripe)(nil)

func (s *Stripe) Name() string { return StripeName }

func classifyMoney(err error) error {
	var api *stripe.APIError
	if !errors.As(err, &api) {
		return err
	}
	switch {
	case api.Status == http.StatusTooManyRequests, api.Code == stripeBalanceInsufficient && api.Status >= 400 && api.Status < 500:
		return fmt.Errorf("%w：%w", ErrRetryableRefusal, err)
	case api.Permanent():
		return fmt.Errorf("%w：%w", ErrPermanent, err)
	case api.Status == http.StatusUnauthorized || api.Status == http.StatusForbidden:
		return &AuthRejectedError{Status: api.Status, Code: api.Code, Err: err}
	}
	return err
}

func classifyMovement(kind string, err error) error {
	var api *stripe.APIError
	if !errors.As(err, &api) {
		return err
	}
	switch {
	case api.Status == http.StatusTooManyRequests:
		return &RefusalError{Code: api.Code, Err: fmt.Errorf("%w：%w", ErrThrottled, err)}
	case kind == "transfer" && api.Code == stripeBalanceInsufficient && api.Status >= 400 && api.Status < 500:
		return &RefusalError{Code: api.Code, Err: fmt.Errorf("%w：%w", ErrPlatformBalance, err)}
	case api.Permanent():
		return &RefusalError{Code: api.Code, Err: fmt.Errorf("%w：%w", ErrPermanent, err)}
	case api.Status == http.StatusUnauthorized || api.Status == http.StatusForbidden:
		return &AuthRejectedError{Status: api.Status, Code: api.Code, Err: err}
	}
	return err
}

func classifyRead(err error) error {
	var api *stripe.APIError
	if errors.As(err, &api) && api.Status != http.StatusTooManyRequests && api.Permanent() {
		return fmt.Errorf("%w：%w", ErrPermanent, err)
	}
	return err
}

func intentState(status string) State {
	switch status {
	case "requires_payment_method", "requires_confirmation", "requires_action":
		return StateAwaitingPayment
	case "processing":
		return StateProcessing
	case "succeeded":
		return StateSucceeded
	case "canceled":
		return StateCanceled
	}
	return StateUnknown
}

func snapshotOf(pi stripe.PaymentIntent) Snapshot {
	snap := Snapshot{ExternalID: pi.ID, State: intentState(pi.Status), Amount: pi.Amount, LastError: pi.LastErrorCode, ClientSecret: pi.ClientSecret}
	if snap.State == StateSucceeded {
		snap.ChargeID, snap.PaidAt = pi.LatestChargeID, pi.PaidAt
	}
	return snap
}

func (s *Stripe) CreatePayment(ctx context.Context, in CreateInput) (Snapshot, error) {
	if in.IdempotencyKey == "" || in.TransferGroup == "" {
		return Snapshot{}, fmt.Errorf("%w：缺少冪等鍵或 transfer_group", ErrPermanent)
	}
	meta := map[string]string{"payment_id": in.PaymentID.String(), "order_count": strconv.Itoa(len(in.OrderNos))}
	if joined := strings.Join(in.OrderNos, ","); len(joined) <= metadataValueMax {
		meta["order_nos"] = joined
	}
	pi, err := s.client.CreatePaymentIntent(ctx, stripe.PaymentIntentInput{
		Amount: in.Amount, Currency: StripeCurrency, Description: in.Description, TransferGroup: in.TransferGroup, IdempotencyKey: in.IdempotencyKey,
		Metadata: meta,
	})
	if err != nil {
		return Snapshot{}, classifyMoney(err)
	}
	return snapshotOf(pi), nil
}

func (s *Stripe) FindPayment(ctx context.Context, attemptID string, createdAfter time.Time) (Snapshot, bool, error) {
	pi, found, err := s.client.FindPaymentIntentByAttempt(ctx, attemptID, createdAfter)
	if err != nil || !found {
		return Snapshot{}, false, err
	}
	return snapshotOf(pi), true, nil
}

func (s *Stripe) GetPayment(ctx context.Context, externalID string) (Snapshot, error) {
	pi, err := s.client.GetPaymentIntent(ctx, externalID)
	if err != nil {
		return Snapshot{}, classifyRead(err)
	}
	return snapshotOf(pi), nil
}

func (s *Stripe) CancelPayment(ctx context.Context, externalID string) (Snapshot, error) {
	pi, err := s.client.CancelPaymentIntent(ctx, externalID)
	if err == nil {
		return snapshotOf(pi), nil
	}
	var api *stripe.APIError
	if !errors.As(err, &api) || !api.Permanent() {
		return Snapshot{}, classifyRead(err)
	}
	snap, gerr := s.GetPayment(ctx, externalID)
	if gerr != nil || (snap.State != StateCanceled && snap.State != StateSucceeded) {
		return Snapshot{}, classifyRead(err)
	}
	return snap, nil
}

func refundStateOf(status string) RefundState {
	switch status {
	case "pending":
		return RefundPending
	case "succeeded":
		return RefundSucceeded
	case "failed", "canceled":
		return RefundFailed
	}
	return RefundUnknown
}

func refundSnapshotOf(r stripe.Refund) RefundSnapshot {
	snap := RefundSnapshot{ExternalID: r.ID, State: refundStateOf(r.Status), Amount: r.Amount}
	if snap.State == RefundFailed {
		snap.FailureReason = r.FailureReason
		if snap.FailureReason == "" {
			snap.FailureReason = r.Status
		}
	}
	return snap
}

func (s *Stripe) CreateRefund(ctx context.Context, in RefundInput) (RefundSnapshot, error) {
	r, err := s.client.CreateRefund(ctx, in.ExternalPaymentID, in.Amount, in.IdempotencyKey)
	if err != nil {
		return RefundSnapshot{}, classifyMoney(err)
	}
	return refundSnapshotOf(r), nil
}

func (s *Stripe) FindRefund(ctx context.Context, externalPaymentID, attemptID string, createdAfter time.Time) (RefundSnapshot, bool, error) {
	r, found, err := s.client.FindRefundByAttempt(ctx, externalPaymentID, attemptID, createdAfter)
	if err != nil || !found {
		return RefundSnapshot{}, false, err
	}
	return refundSnapshotOf(r), true, nil
}

func (s *Stripe) GetRefund(ctx context.Context, externalID string) (RefundSnapshot, error) {
	r, err := s.client.GetRefund(ctx, externalID)
	if err != nil {
		return RefundSnapshot{}, classifyRead(err)
	}
	return refundSnapshotOf(r), nil
}

func (s *Stripe) CreateTransfer(ctx context.Context, in TransferInput) (TransferSnapshot, error) {
	t, err := s.client.CreateTransfer(ctx, stripe.TransferInput{
		Amount: in.Amount, Currency: StripeCurrency, SourceTransaction: in.SourceChargeID, Destination: in.DestinationAccountID,
		TransferGroup: in.TransferGroup, IdempotencyKey: in.IdempotencyKey,
	})
	if err != nil {
		return TransferSnapshot{}, classifyMovement("transfer", err)
	}
	return TransferSnapshot{ExternalID: t.ID, Amount: t.Amount, ReversedAmount: t.AmountReversed}, nil
}

func (s *Stripe) FindTransfer(ctx context.Context, transferGroup, attemptID string, createdAfter time.Time) (TransferSnapshot, bool, error) {
	t, found, err := s.client.FindTransferByAttempt(ctx, transferGroup, attemptID, createdAfter)
	if err != nil || !found {
		return TransferSnapshot{}, false, err
	}
	return TransferSnapshot{ExternalID: t.ID, Amount: t.Amount, ReversedAmount: t.AmountReversed}, true, nil
}

func (s *Stripe) ReverseTransfer(ctx context.Context, in ReversalInput) (ReversalSnapshot, error) {
	r, err := s.client.CreateTransferReversal(ctx, in.ExternalTransferID, in.Amount, in.IdempotencyKey)
	if err != nil {
		return ReversalSnapshot{}, classifyMovement("reversal", err)
	}
	return ReversalSnapshot{ExternalID: r.ID, Amount: r.Amount}, nil
}

func (s *Stripe) FindReversal(ctx context.Context, externalTransferID, attemptID string) (ReversalSnapshot, bool, error) {
	r, found, err := s.client.FindReversalByAttempt(ctx, externalTransferID, attemptID)
	if err != nil || !found {
		return ReversalSnapshot{}, false, err
	}
	return ReversalSnapshot{ExternalID: r.ID, Amount: r.Amount}, true, nil
}

func (s *Stripe) ListReversals(ctx context.Context, externalTransferID string) ([]ReversalSnapshot, error) {
	list, err := s.client.ListTransferReversals(ctx, externalTransferID)
	if err != nil {
		return nil, classifyRead(err)
	}
	out := make([]ReversalSnapshot, len(list))
	for i, r := range list {
		out[i] = ReversalSnapshot{ExternalID: r.ID, Amount: r.Amount}
	}
	return out, nil
}

func (s *Stripe) ParseEvent(header http.Header, body []byte) (Event, error) {
	ev, err := s.client.ParsePaymentEvent(header, body)
	switch {
	case errors.Is(err, stripe.ErrNotHandled):
		return Event{}, errors.Join(ErrIgnoredEvent, err)
	case errors.Is(err, stripe.ErrSignature), errors.Is(err, stripe.ErrMalformed):
		return Event{}, errors.Join(ErrInvalidEvent, err)
	case err != nil:
		return Event{}, err
	}
	kind := EventPayment
	if ev.ObjectType == stripe.PaymentObjectRefund {
		kind = EventRefund
	}
	return Event{ID: ev.ID, Kind: kind, ObjectID: ev.ObjectID}, nil
}

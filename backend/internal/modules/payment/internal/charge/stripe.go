package charge

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/Will413028/hawkr/backend/internal/platform/stripe"
)

const StripeName = "stripe_payments"

const metadataValueMax = 500

const (
	stripeBalanceInsufficient = "balance_insufficient"
	stripeAmountTooSmall      = "amount_too_small"
)

func platformCurrency(stripeCode string) string { return strings.ToUpper(stripeCode) }

func stripeCode(currency string) string { return strings.ToLower(currency) }

type Stripe struct {
	client *stripe.Client
}

func NewStripe(client *stripe.Client) (*Stripe, error) {
	if client == nil {
		return nil, errors.New("charge：Stripe client 必填")
	}
	if err := checkExponents(); err != nil {
		return nil, err
	}
	return &Stripe{client: client}, nil
}

var _ Provider = (*Stripe)(nil)

func (s *Stripe) Name() string { return StripeName }

func isThrottled(api *stripe.APIError) bool { return api.Status == http.StatusTooManyRequests }

func throttledRefusal(api *stripe.APIError, err error) error {
	return &RefusalError{Code: api.Code, Err: fmt.Errorf("%w：%w", ErrThrottled, err)}
}

func classifyMoney(err error) error {
	var api *stripe.APIError
	if !errors.As(err, &api) {
		return err
	}
	switch {
	case api.Code == stripeAmountTooSmall && api.Status >= 400 && api.Status < 500:
		return fmt.Errorf("%w：%w", ErrAmountTooSmall, err)
	case isThrottled(api):
		return throttledRefusal(api, err)
	case api.Code == stripeBalanceInsufficient && api.Status >= 400 && api.Status < 500:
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
	case isThrottled(api):
		return throttledRefusal(api, err)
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

const maxRateShift = 40

var jsonNumber = regexp.MustCompile(`^-?(0|[1-9][0-9]*)(\.[0-9]+)?([eE][+-]?[0-9]+)?$`)

func snapshotOf(pi stripe.PaymentIntent) (Snapshot, error) {
	currency := platformCurrency(pi.Currency)
	amount, err := fromStripeEcho(currency, pi.Amount)
	if err != nil {
		return Snapshot{}, err
	}
	snap := Snapshot{ExternalID: pi.ID, State: intentState(pi.Status), Amount: amount, Currency: currency, LastError: pi.LastErrorCode, ClientSecret: pi.ClientSecret}
	if snap.State == StateSucceeded {
		snap.ChargeID, snap.PaidAt = pi.LatestChargeID, pi.PaidAt
		if bt := pi.Balance; bt != nil {
			if settlement, err := settlementOf(bt); err != nil {
				snap.SettlementErr = err
			} else {
				snap.Settlement = &settlement
			}
		}
	}
	return snap, nil
}

func plainDecimal(literal string) (string, error) {
	mantissa, exponent, hasExponent := strings.Cut(strings.ToLower(literal), "e")
	if !hasExponent {
		return literal, nil
	}
	shift, err := strconv.Atoi(exponent)
	if err != nil || shift > maxRateShift || shift < -maxRateShift {
		return "", fmt.Errorf("charge：匯率 %q 的指數超出範圍", literal)
	}
	whole, fraction, _ := strings.Cut(mantissa, ".")
	digits := whole + fraction
	point := len(whole) + shift
	switch {
	case point <= 0:
		return "0." + strings.Repeat("0", -point) + digits, nil
	case point >= len(digits):
		return digits + strings.Repeat("0", point-len(digits)), nil
	}
	return digits[:point] + "." + digits[point:], nil
}

func checkedRate(bt *stripe.BalanceTransaction) (string, error) {
	if bt.ExchangeRate == "" {
		return "", nil
	}
	if !jsonNumber.MatchString(bt.ExchangeRate) {
		return "", fmt.Errorf("charge：balance transaction %s 的匯率 %q 不是 JSON 數字", bt.ID, bt.ExchangeRate)
	}
	plain, err := plainDecimal(bt.ExchangeRate)
	if err != nil {
		return "", err
	}
	n, err := numericOf(plain)
	if err != nil {
		return "", err
	}
	if !n.Valid || n.NaN || n.InfinityModifier != 0 || n.Int == nil || n.Int.Sign() <= 0 {
		return "", fmt.Errorf("charge：balance transaction %s 的匯率 %q 不是正數", bt.ID, bt.ExchangeRate)
	}
	return plain, nil
}

func settlementOf(bt *stripe.BalanceTransaction) (Settlement, error) {
	rate, err := checkedRate(bt)
	if err != nil {
		return Settlement{}, err
	}
	currency := platformCurrency(bt.Currency)
	amount, err := settlementMinor(currency, bt.Amount)
	if err != nil {
		return Settlement{}, err
	}
	fee, err := settlementMinor(currency, bt.Fee)
	if err != nil {
		return Settlement{}, err
	}
	return Settlement{Currency: currency, Amount: amount, Fee: fee, ExchangeRate: rate}, nil
}

func refundSettlementOf(bt *stripe.BalanceTransaction) (RefundSettlement, error) {
	rate, err := checkedRate(bt)
	if err != nil {
		return RefundSettlement{}, err
	}
	currency := platformCurrency(bt.Currency)
	if bt.Amount > 0 {
		return RefundSettlement{}, fmt.Errorf("charge：退款的 balance transaction %s 金額為正 %d", bt.ID, bt.Amount)
	}
	amount, err := settlementMinor(currency, -bt.Amount)
	if err != nil {
		return RefundSettlement{}, err
	}
	return RefundSettlement{Currency: currency, Amount: amount, ExchangeRate: rate}, nil
}

func (s *Stripe) CreatePayment(ctx context.Context, in CreateInput) (Snapshot, error) {
	if in.IdempotencyKey == "" || in.TransferGroup == "" {
		return Snapshot{}, fmt.Errorf("%w：缺少冪等鍵或 transfer_group", ErrPermanent)
	}
	meta := map[string]string{"payment_id": in.PaymentID.String(), "order_count": strconv.Itoa(len(in.OrderNos))}
	if joined := strings.Join(in.OrderNos, ","); len(joined) <= metadataValueMax {
		meta["order_nos"] = joined
	}
	amount, err := toStripeMinor(in.Currency, in.Amount)
	if err != nil {
		return Snapshot{}, err
	}
	pi, err := s.client.CreatePaymentIntent(ctx, stripe.PaymentIntentInput{
		Amount: amount, Currency: stripeCode(in.Currency), Description: in.Description, TransferGroup: in.TransferGroup, IdempotencyKey: in.IdempotencyKey,
		Metadata: meta,
	})
	if err != nil {
		return Snapshot{}, classifyMoney(err)
	}
	return snapshotOf(pi)
}

func (s *Stripe) FindPayment(ctx context.Context, attemptID string, createdAfter time.Time) (Snapshot, bool, error) {
	pi, found, err := s.client.FindPaymentIntentByAttempt(ctx, attemptID, createdAfter)
	if err != nil || !found {
		return Snapshot{}, false, err
	}
	snap, err := snapshotOf(pi)
	return snap, err == nil, err
}

func (s *Stripe) GetPayment(ctx context.Context, externalID string) (Snapshot, error) {
	pi, err := s.client.GetPaymentIntent(ctx, externalID)
	if err != nil {
		return Snapshot{}, classifyRead(err)
	}
	return snapshotOf(pi)
}

func (s *Stripe) CancelPayment(ctx context.Context, externalID string) (Snapshot, error) {
	pi, err := s.client.CancelPaymentIntent(ctx, externalID)
	if err == nil {
		return snapshotOf(pi)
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

func refundSnapshotOf(r stripe.Refund) (RefundSnapshot, error) {
	currency := platformCurrency(r.Currency)
	amount, err := fromStripeEcho(currency, r.Amount)
	if err != nil {
		return RefundSnapshot{}, err
	}
	snap := RefundSnapshot{ExternalID: r.ID, AttemptID: r.Metadata[stripe.MetaAttemptID], State: refundStateOf(r.Status), Amount: amount, Currency: currency}
	if snap.State == RefundFailed {
		snap.FailureReason = r.FailureReason
		if snap.FailureReason == "" {
			snap.FailureReason = r.Status
		}
	}
	if r.Balance != nil {
		if settlement, err := refundSettlementOf(r.Balance); err != nil {
			snap.SettlementErr = err
		} else {
			snap.Settlement = &settlement
		}
	}
	return snap, nil
}

func (s *Stripe) CreateRefund(ctx context.Context, in RefundInput) (RefundSnapshot, error) {
	amount, err := toStripeMinor(in.Currency, in.Amount)
	if err != nil {
		return RefundSnapshot{}, err
	}
	r, err := s.client.CreateRefund(ctx, in.ExternalPaymentID, amount, in.IdempotencyKey)
	if err != nil {
		return RefundSnapshot{}, classifyMoney(err)
	}
	return refundSnapshotOf(r)
}

func (s *Stripe) FindRefund(ctx context.Context, externalPaymentID, attemptID string, createdAfter time.Time) (RefundSnapshot, bool, error) {
	r, found, err := s.client.FindRefundByAttempt(ctx, externalPaymentID, attemptID, createdAfter)
	if err != nil || !found {
		return RefundSnapshot{}, false, err
	}
	full, err := s.client.GetRefund(ctx, r.ID)
	if err != nil {
		return RefundSnapshot{}, false, classifyRead(err)
	}
	snap, err := refundSnapshotOf(full)
	return snap, err == nil, err
}

func (s *Stripe) GetRefund(ctx context.Context, externalID string) (RefundSnapshot, error) {
	r, err := s.client.GetRefund(ctx, externalID)
	if err != nil {
		return RefundSnapshot{}, classifyRead(err)
	}
	return refundSnapshotOf(r)
}

func transferSnapshotOf(t stripe.Transfer) (TransferSnapshot, error) {
	currency := platformCurrency(t.Currency)
	amount, err := fromStripeEcho(currency, t.Amount)
	if err != nil {
		return TransferSnapshot{}, err
	}
	reversed, err := fromStripeEcho(currency, t.AmountReversed)
	if err != nil {
		return TransferSnapshot{}, err
	}
	return TransferSnapshot{ExternalID: t.ID, Amount: amount, Currency: currency, ReversedAmount: reversed}, nil
}

func reversalSnapshotOf(r stripe.Reversal) (ReversalSnapshot, error) {
	currency := platformCurrency(r.Currency)
	amount, err := fromStripeEcho(currency, r.Amount)
	if err != nil {
		return ReversalSnapshot{}, err
	}
	return ReversalSnapshot{ExternalID: r.ID, Amount: amount, Currency: currency}, nil
}

func (s *Stripe) CreateTransfer(ctx context.Context, in TransferInput) (TransferSnapshot, error) {
	amount, err := toStripeMinor(in.Currency, in.Amount)
	if err != nil {
		return TransferSnapshot{}, err
	}
	t, err := s.client.CreateTransfer(ctx, stripe.TransferInput{
		Amount: amount, Currency: stripeCode(in.Currency), SourceTransaction: in.SourceChargeID, Destination: in.DestinationAccountID,
		TransferGroup: in.TransferGroup, IdempotencyKey: in.IdempotencyKey,
	})
	if err != nil {
		return TransferSnapshot{}, classifyMovement("transfer", err)
	}
	return transferSnapshotOf(t)
}

func (s *Stripe) FindTransfer(ctx context.Context, transferGroup, attemptID string, createdAfter time.Time) (TransferSnapshot, bool, error) {
	t, found, err := s.client.FindTransferByAttempt(ctx, transferGroup, attemptID, createdAfter)
	if err != nil || !found {
		return TransferSnapshot{}, false, err
	}
	snap, err := transferSnapshotOf(t)
	return snap, err == nil, err
}

func (s *Stripe) ReverseTransfer(ctx context.Context, in ReversalInput) (ReversalSnapshot, error) {
	amount, err := toStripeMinor(in.Currency, in.Amount)
	if err != nil {
		return ReversalSnapshot{}, err
	}
	r, err := s.client.CreateTransferReversal(ctx, in.ExternalTransferID, amount, in.IdempotencyKey)
	if err != nil {
		return ReversalSnapshot{}, classifyMovement("reversal", err)
	}
	return reversalSnapshotOf(r)
}

func (s *Stripe) FindReversal(ctx context.Context, externalTransferID, attemptID string) (ReversalSnapshot, bool, error) {
	r, found, err := s.client.FindReversalByAttempt(ctx, externalTransferID, attemptID)
	if err != nil || !found {
		return ReversalSnapshot{}, false, err
	}
	snap, err := reversalSnapshotOf(r)
	return snap, err == nil, err
}

func (s *Stripe) ListReversals(ctx context.Context, externalTransferID string) ([]ReversalSnapshot, error) {
	list, err := s.client.ListTransferReversals(ctx, externalTransferID)
	if err != nil {
		return nil, classifyRead(err)
	}
	out := make([]ReversalSnapshot, len(list))
	for i, r := range list {
		snap, err := reversalSnapshotOf(r)
		if err != nil {
			return nil, err
		}
		out[i] = snap
	}
	return out, nil
}

func disputeSnapshotOf(d stripe.Dispute) DisputeSnapshot {
	snap := DisputeSnapshot{ExternalID: d.ID, ExternalPaymentID: d.PaymentIntentID, Status: DisputeStatus(d.Status), OpenedAt: d.Created}
	currency := platformCurrency(d.Currency)
	if amount, err := fromStripeEcho(currency, d.Amount); err == nil && amount > 0 {
		snap.Amount, snap.Currency = amount, currency
	}
	snap.Debit, snap.DebitErr = disputeDebitOf(d.Balance)
	return snap
}

func disputeDebitOf(list []stripe.BalanceTransaction) (*DisputeDebit, error) {
	if len(list) == 0 {
		return nil, nil
	}
	currency := platformCurrency(list[0].Currency)
	var sum int64
	for _, bt := range list {
		if platformCurrency(bt.Currency) != currency {
			return nil, fmt.Errorf("charge：爭議的 balance transaction %s 幣別 %q 與 %q 不一致", bt.ID, bt.Currency, currency)
		}
		amount, err := settlementMinor(currency, bt.Amount)
		if err != nil {
			return nil, err
		}
		sum += amount
	}
	return &DisputeDebit{Amount: max(-sum, 0), Currency: currency}, nil
}

func (s *Stripe) GetDispute(ctx context.Context, externalID string) (DisputeSnapshot, error) {
	d, err := s.client.GetDispute(ctx, externalID)
	if err != nil {
		return DisputeSnapshot{}, classifyRead(err)
	}
	return disputeSnapshotOf(d), nil
}

func (s *Stripe) ListDisputes(ctx context.Context, createdAfter time.Time) ([]DisputeSnapshot, error) {
	list, err := s.client.ListDisputes(ctx, createdAfter)
	if err != nil {
		return nil, classifyRead(err)
	}
	out := make([]DisputeSnapshot, len(list))
	for i, d := range list {
		out[i] = disputeSnapshotOf(d)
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
	switch ev.ObjectType {
	case stripe.PaymentObjectRefund:
		kind = EventRefund
	case stripe.PaymentObjectDispute:
		kind = EventDispute
	case stripe.PaymentObjectPaymentIntent, stripe.PaymentObjectCharge:
	}
	return Event{ID: ev.ID, Kind: kind, ObjectID: ev.ObjectID}, nil
}

package charge

import (
	"context"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
)

const FakeName = "fake_charge"

const FakeEventHeader = "X-Fake-Charge-Event-Id"

const FakeIgnoredEventHeader = "X-Fake-Charge-Event-Ignored"

type fakeIntent struct {
	snap     Snapshot
	orderNos []string
	group    string
	created  time.Time

	settlement *Settlement
	settleHeld bool
	settleErr  error
}

type fakeRefund struct {
	in      RefundInput
	snap    RefundSnapshot
	created time.Time
	held    bool
	hidden  *RefundSettlement
}

type fakeTransfer struct {
	in      TransferInput
	snap    TransferSnapshot
	created time.Time
}

type Fake struct {
	OnCreate func()

	Clock func() time.Time

	mu              sync.Mutex
	next            int
	intents         map[string]*fakeIntent
	byKey           map[string]string
	createErrs      []error
	lostErrs        []error
	getErrs         []error
	cancelErrs      []error
	creates         int
	createKeys      []string
	createDescs     []string
	gets            int
	cancels         int
	refunds         map[string]*fakeRefund
	refundByKey     map[string]string
	refundErrs      []error
	refundLost      []error
	refundSeen      []string
	refundCalls     int
	refundNext      RefundState
	transfers       map[string]*fakeTransfer
	transferKeys    map[string]string
	transferErrs    []error
	reversals       map[string]ReversalSnapshot
	reversalKeys    map[string]string
	reversalOf      map[string]string
	reversalErrs    []error
	transferSeen    []string
	transferSums    []int64
	reversalSeen    []string
	transferLost    []error
	reversalLost    []error
	transferCalls   int
	reversalCalls   int
	lookupErrs      []error
	lookups         int
	lookupBounds    []time.Time
	afterFindRefund func()
	violations      []string

	disputes        map[string]*DisputeSnapshot
	disputeErrs     []error
	disputeListErrs []error
	disputeGets     int
	afterGetDispute func()

	settleCurrency string
	rate           string
	refundRate     string
	fee            int64
	holdSettlement bool
	holdRefund     bool
	refundCurrency string
	omitRate       bool
	minSettlement  int64
}

func NewFake() *Fake {
	return &Fake{
		intents: map[string]*fakeIntent{}, byKey: map[string]string{}, refunds: map[string]*fakeRefund{}, refundByKey: map[string]string{}, refundNext: RefundSucceeded,
		transfers: map[string]*fakeTransfer{}, transferKeys: map[string]string{}, reversals: map[string]ReversalSnapshot{}, reversalKeys: map[string]string{}, reversalOf: map[string]string{},
		disputes: map[string]*DisputeSnapshot{}, rate: "1",
	}
}

func (f *Fake) SetSettlement(currency, rate string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.settleCurrency, f.rate, f.refundRate = currency, rate, ""
}

func (f *Fake) SetRefundRate(rate string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refundRate = rate
}

func (f *Fake) SetMinimumSettlement(amount int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.minSettlement = amount
}

func (f *Fake) SetFee(fee int64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fee = fee
}

func (f *Fake) HoldSettlement(hold bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.holdSettlement = hold
}

func (f *Fake) OmitSettlementRate(omit bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.omitRate = omit
}

func (f *Fake) SetRefundSettlementCurrency(currency string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refundCurrency = currency
}

func (f *Fake) HoldRefundSettlement(hold bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.holdRefund = hold
}

func (f *Fake) CorruptSettlement(externalID string, err error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	in, ok := f.intents[externalID]
	if !ok {
		return fmt.Errorf("fake：沒有 PaymentIntent %s", externalID)
	}
	in.settleErr = err
	in.refreshSettlement()
	return nil
}

func (f *Fake) ReleaseSettlement(externalID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	in, ok := f.intents[externalID]
	if !ok {
		return fmt.Errorf("fake：沒有 PaymentIntent %s", externalID)
	}
	in.settleHeld = false
	in.refreshSettlement()
	return nil
}

func (f *Fake) ReleaseRefundSettlement(externalID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.refunds[externalID]
	if !ok {
		return fmt.Errorf("fake：沒有退款 %s", externalID)
	}
	r.held = false
	return nil
}

func (in *fakeIntent) refreshSettlement() {
	in.snap.SettlementErr = nil
	switch {
	case in.snap.State == StateSucceeded && in.settleErr != nil:
		in.snap.Settlement, in.snap.SettlementErr = nil, in.settleErr
	case in.snap.State == StateSucceeded && !in.settleHeld:
		in.snap.Settlement = in.settlement
	default:
		in.snap.Settlement = nil
	}
}

func (f *Fake) paymentRate() string {
	if f.omitRate {
		return ""
	}
	return f.rate
}

func fakeConvert(amount int64, rate string) int64 {
	r, ok := new(big.Rat).SetString(rate)
	if !ok {
		panic("fake：匯率不是十進位數字 " + rate)
	}
	v := new(big.Rat).Mul(big.NewRat(amount, 1), r)
	num, den := v.Num(), v.Denom()
	twice := new(big.Int).Mul(num, big.NewInt(2))
	twice.Add(twice, den)
	return new(big.Int).Div(twice, new(big.Int).Mul(den, big.NewInt(2))).Int64()
}

func (f *Fake) chargeSource(chargeID string) (in *fakeIntent, used int64) {
	for _, cand := range f.intents {
		if cand.snap.ChargeID == chargeID {
			in = cand
		}
	}
	if in == nil || in.snap.Settlement == nil {
		return in, 0
	}
	for _, r := range f.refunds {
		if r.in.ExternalPaymentID == in.snap.ExternalID && r.snap.State != RefundFailed && r.hidden != nil {
			used += r.hidden.Amount
		}
	}
	for _, tr := range f.transfers {
		if tr.in.SourceChargeID == chargeID {
			used += tr.snap.Amount - tr.snap.ReversedAmount
		}
	}
	return in, used
}

func push(dst *[]error, errs []error) { *dst = append(*dst, errs...) }

func (f *Fake) FailCreate(errs ...error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	push(&f.createErrs, errs)
}

func (f *Fake) FailCreateAfterCreate(errs ...error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	push(&f.lostErrs, errs)
}

func (f *Fake) FailGet(errs ...error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	push(&f.getErrs, errs)
}

func (f *Fake) FailCancel(errs ...error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	push(&f.cancelErrs, errs)
}

func (f *Fake) FailRefund(errs ...error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	push(&f.refundErrs, errs)
}

func (f *Fake) FailRefundAfterCreate(errs ...error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	push(&f.refundLost, errs)
}

func (f *Fake) NextRefundState(state RefundState) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.refundNext = state
}

func (f *Fake) SetRefundState(externalID string, state RefundState, failureReason string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.refunds[externalID]
	if !ok {
		return fmt.Errorf("fake：沒有退款 %s", externalID)
	}
	r.snap.State, r.snap.FailureReason = state, failureReason
	return nil
}

func (f *Fake) SetRefundAmount(externalID string, amount int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.refunds[externalID]
	if !ok {
		return fmt.Errorf("fake：沒有退款 %s", externalID)
	}
	r.snap.Amount = amount
	if r.hidden != nil {
		r.hidden = &RefundSettlement{Currency: r.hidden.Currency, Amount: fakeConvert(amount, r.hidden.ExchangeRate), ExchangeRate: r.hidden.ExchangeRate}
		if r.snap.Settlement != nil {
			r.snap.Settlement = r.hidden
		}
	}
	return nil
}

func (f *Fake) RefundCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.refundCalls
}

func (f *Fake) RefundKeys() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.refundSeen...)
}

func (f *Fake) RefundIDs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return sortedKeys(f.refunds)
}

func (f *Fake) Refunds() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.refunds)
}

func (f *Fake) FailTransfer(errs ...error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	push(&f.transferErrs, errs)
}

func (f *Fake) FailReversal(errs ...error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	push(&f.reversalErrs, errs)
}

func (f *Fake) FailTransferAfterCreate(errs ...error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	push(&f.transferLost, errs)
}

func (f *Fake) FailReversalAfterCreate(errs ...error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	push(&f.reversalLost, errs)
}

func (f *Fake) FailLookup(errs ...error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	push(&f.lookupErrs, errs)
}

func (f *Fake) LookupCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lookups
}

func (f *Fake) SetTransferAmount(externalID string, amount int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	tr, ok := f.transfers[externalID]
	if !ok {
		return fmt.Errorf("fake：沒有轉帳 %s", externalID)
	}
	tr.snap.Amount = amount
	return nil
}

func (f *Fake) SetTransferReversedAmount(externalID string, amount int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	tr, ok := f.transfers[externalID]
	if !ok {
		return fmt.Errorf("fake：沒有轉帳 %s", externalID)
	}
	tr.snap.ReversedAmount = amount
	return nil
}

func (f *Fake) SetReversalAmount(externalID string, amount int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	r, ok := f.reversals[externalID]
	if !ok {
		return fmt.Errorf("fake：沒有撤回 %s", externalID)
	}
	r.Amount = amount
	f.reversals[externalID] = r
	return nil
}

func (f *Fake) TransferCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.transferCalls
}

func (f *Fake) ReversalCalls() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.reversalCalls
}

func (f *Fake) TransferKeys() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.transferSeen...)
}

func (f *Fake) TransferAmounts() []int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]int64(nil), f.transferSums...)
}

func (f *Fake) ReversalKeys() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.reversalSeen...)
}

func (f *Fake) TransferIDs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return sortedKeys(f.transfers)
}

func (f *Fake) ReversalIDs() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return sortedKeys(f.reversals)
}

func sortedKeys[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	slices.Sort(out)
	return out
}

func (f *Fake) Transfers() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.transfers)
}

func (f *Fake) Settle(externalID string, state State, at time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	in, ok := f.intents[externalID]
	if !ok {
		return fmt.Errorf("fake：沒有 PaymentIntent %s", externalID)
	}
	in.snap.State = state
	if state == StateSucceeded {
		in.snap.ChargeID = "fake_ch_" + strings.TrimPrefix(externalID, "fake_pi_")
		in.snap.PaidAt = at
	}
	in.refreshSettlement()
	return nil
}

func (f *Fake) FailAttempt(externalID, code string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	in, ok := f.intents[externalID]
	if !ok {
		return fmt.Errorf("fake：沒有 PaymentIntent %s", externalID)
	}
	in.snap.State, in.snap.LastError = StateAwaitingPayment, code
	return nil
}

func (f *Fake) SetAmount(externalID string, amount int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	in, ok := f.intents[externalID]
	if !ok {
		return fmt.Errorf("fake：沒有 PaymentIntent %s", externalID)
	}
	in.snap.Amount = amount
	return nil
}

func (f *Fake) SetState(externalID string, state State) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	in, ok := f.intents[externalID]
	if !ok {
		return fmt.Errorf("fake：沒有 PaymentIntent %s", externalID)
	}
	in.snap.State = state
	in.refreshSettlement()
	return nil
}

func (f *Fake) Intents() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.intents)
}

func (f *Fake) IntentFor(key string) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []string
	for id, in := range f.intents {
		if in.group == key || slices.Contains(in.orderNos, key) {
			out = append(out, id)
		}
	}
	return out
}

func (f *Fake) Calls() (creates, gets, cancels int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.creates, f.gets, f.cancels
}

func (f *Fake) CreateKeys() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.createKeys...)
}

func (f *Fake) CreateDescriptions() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.createDescs...)
}

func (f *Fake) Violations() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.violations...)
}

func (f *Fake) check(ctx context.Context, op string) {
	if _, ok := db.TxFrom(ctx); ok {
		f.violations = append(f.violations, op+" 在 DB transaction 內被呼叫")
	}
	if _, ok := ctx.Deadline(); !ok {
		f.violations = append(f.violations, op+" 沒有 deadline")
	}
}

func pop(errs *[]error) error {
	if len(*errs) == 0 {
		return nil
	}
	err := (*errs)[0]
	*errs = (*errs)[1:]
	return err
}

func (f *Fake) Name() string { return FakeName }

func (f *Fake) CreatePayment(ctx context.Context, in CreateInput) (Snapshot, error) {
	f.mu.Lock()
	hook := f.OnCreate
	f.OnCreate = nil
	f.mu.Unlock()
	if hook != nil {
		hook()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.check(ctx, "CreatePayment")
	f.creates++
	f.createKeys = append(f.createKeys, in.IdempotencyKey)
	f.createDescs = append(f.createDescs, in.Description)
	if err := pop(&f.createErrs); err != nil {
		return Snapshot{}, err
	}
	if in.Amount <= 0 || in.TransferGroup == "" || in.IdempotencyKey == "" || in.Description == "" {
		return Snapshot{}, fmt.Errorf("%w：金額、說明、transfer_group 與冪等鍵必填", ErrPermanent)
	}
	if id, ok := f.byKey[in.IdempotencyKey]; ok {
		cur := f.intents[id]
		if cur.snap.Amount != in.Amount || cur.group != in.TransferGroup {
			return Snapshot{}, fmt.Errorf("%w：冪等鍵對應的請求內容不同（金流商回 idempotency_error）", ErrPermanent)
		}
		return cur.snap, pop(&f.lostErrs)
	}
	if in.Currency == "" {
		return Snapshot{}, fmt.Errorf("%w：幣別必填", ErrPermanent)
	}
	settleCurrency := f.settleCurrency
	if settleCurrency == "" {
		settleCurrency = in.Currency
	}
	if f.minSettlement > 0 && fakeConvert(in.Amount, f.rate) < f.minSettlement {
		return Snapshot{}, ErrAmountTooSmall
	}
	f.next++
	id := fmt.Sprintf("fake_pi_%d", f.next)
	f.byKey[in.IdempotencyKey] = id
	f.intents[id] = &fakeIntent{
		snap:     Snapshot{ExternalID: id, State: StateAwaitingPayment, Amount: in.Amount, Currency: in.Currency, ClientSecret: id + "_secret_" + uuid.NewV4().String()},
		orderNos: in.OrderNos, group: in.TransferGroup, created: f.stamp(),
		settlement: &Settlement{Currency: settleCurrency, Amount: fakeConvert(in.Amount, f.rate), Fee: f.fee, ExchangeRate: f.paymentRate()}, settleHeld: f.holdSettlement,
	}
	if err := pop(&f.lostErrs); err != nil {
		return Snapshot{}, err
	}
	return f.intents[id].snap, nil
}

func (f *Fake) lookup(ctx context.Context, op string) error {
	f.check(ctx, op)
	f.lookups++
	return pop(&f.lookupErrs)
}

func (f *Fake) stamp() time.Time {
	if f.Clock == nil {
		return time.Time{}
	}
	return f.Clock().UTC()
}

func (f *Fake) CreatedAfterSeen() []time.Time {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.lookupBounds)
}

func (f *Fake) visible(created, createdAfter time.Time) bool {
	return f.Clock == nil || createdAfter.IsZero() || !created.Before(createdAfter)
}

func (f *Fake) FindPayment(ctx context.Context, attemptID string, createdAfter time.Time) (Snapshot, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lookupBounds = append(f.lookupBounds, createdAfter)
	if err := f.lookup(ctx, "FindPayment"); err != nil {
		return Snapshot{}, false, err
	}
	id, ok := f.byKey[attemptID]
	if !ok || !f.visible(f.intents[id].created, createdAfter) {
		return Snapshot{}, false, nil
	}
	return f.intents[id].snap, true, nil
}

func (f *Fake) AfterNextFindRefund(fn func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.afterFindRefund = fn
}

func (f *Fake) FindRefund(ctx context.Context, externalPaymentID, attemptID string, createdAfter time.Time) (RefundSnapshot, bool, error) {
	snap, found, hook, err := f.findRefund(ctx, externalPaymentID, attemptID, createdAfter)
	if hook != nil {
		hook()
	}
	return snap, found, err
}

func (f *Fake) findRefund(ctx context.Context, externalPaymentID, attemptID string, createdAfter time.Time) (RefundSnapshot, bool, func(), error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lookupBounds = append(f.lookupBounds, createdAfter)
	if err := f.lookup(ctx, "FindRefund"); err != nil {
		return RefundSnapshot{}, false, nil, err
	}
	hook := f.afterFindRefund
	f.afterFindRefund = nil
	id, ok := f.refundByKey[attemptID]
	if !ok || f.refunds[id].in.ExternalPaymentID != externalPaymentID || !f.visible(f.refunds[id].created, createdAfter) {
		return RefundSnapshot{}, false, hook, nil
	}
	return f.refunds[id].snap, true, hook, nil
}

func (f *Fake) FindTransfer(ctx context.Context, transferGroup, attemptID string, createdAfter time.Time) (TransferSnapshot, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lookupBounds = append(f.lookupBounds, createdAfter)
	if err := f.lookup(ctx, "FindTransfer"); err != nil {
		return TransferSnapshot{}, false, err
	}
	id, ok := f.transferKeys[attemptID]
	if !ok || f.transfers[id].in.TransferGroup != transferGroup || !f.visible(f.transfers[id].created, createdAfter) {
		return TransferSnapshot{}, false, nil
	}
	return f.transfers[id].snap, true, nil
}

func (f *Fake) FindReversal(ctx context.Context, externalTransferID, attemptID string) (ReversalSnapshot, bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.lookup(ctx, "FindReversal"); err != nil {
		return ReversalSnapshot{}, false, err
	}
	id, ok := f.reversalKeys[attemptID]
	if !ok || f.reversalOf[id] != externalTransferID {
		return ReversalSnapshot{}, false, nil
	}
	return f.reversals[id], true, nil
}

func (f *Fake) GetPayment(ctx context.Context, externalID string) (Snapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.check(ctx, "GetPayment")
	f.gets++
	if err := pop(&f.getErrs); err != nil {
		return Snapshot{}, err
	}
	in, ok := f.intents[externalID]
	if !ok {
		return Snapshot{}, fmt.Errorf("%w：沒有 PaymentIntent %s", ErrPermanent, externalID)
	}
	return in.snap, nil
}

func (f *Fake) CancelPayment(ctx context.Context, externalID string) (Snapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.check(ctx, "CancelPayment")
	f.cancels++
	if err := pop(&f.cancelErrs); err != nil {
		return Snapshot{}, err
	}
	in, ok := f.intents[externalID]
	if !ok {
		return Snapshot{}, fmt.Errorf("%w：沒有 PaymentIntent %s", ErrPermanent, externalID)
	}
	if in.snap.State != StateSucceeded {
		in.snap.State = StateCanceled
	}
	return in.snap, nil
}

func (f *Fake) CreateRefund(ctx context.Context, in RefundInput) (RefundSnapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.check(ctx, "CreateRefund")
	f.refundCalls++
	f.refundSeen = append(f.refundSeen, in.IdempotencyKey)
	if err := pop(&f.refundErrs); err != nil {
		return RefundSnapshot{}, err
	}
	if id, ok := f.refundByKey[in.IdempotencyKey]; ok {
		return f.refunds[id].snap, pop(&f.refundLost)
	}
	pi, ok := f.intents[in.ExternalPaymentID]
	if !ok || pi.snap.State != StateSucceeded || in.Amount <= 0 {
		return RefundSnapshot{}, fmt.Errorf("%w：不能退款 %s", ErrPermanent, in.ExternalPaymentID)
	}
	var taken int64
	for _, r := range f.refunds {
		if r.in.ExternalPaymentID == in.ExternalPaymentID && r.snap.State != RefundFailed {
			taken += r.snap.Amount
		}
	}
	if in.Amount > pi.snap.Amount-taken {
		return RefundSnapshot{}, fmt.Errorf("%w：退款累計超過付款金額 %s", ErrPermanent, in.ExternalPaymentID)
	}
	f.next++
	id := fmt.Sprintf("fake_re_%d", f.next)
	if in.Currency != pi.snap.Currency {
		return RefundSnapshot{}, fmt.Errorf("%w：退款幣別 %q 與付款的 %q 不同", ErrPermanent, in.Currency, pi.snap.Currency)
	}
	rate := f.refundRate
	if rate == "" {
		rate = f.rate
	}
	settlement := &RefundSettlement{Currency: pi.settlement.Currency, Amount: fakeConvert(in.Amount, rate), ExchangeRate: rate}
	if f.refundCurrency != "" {
		settlement.Currency = f.refundCurrency
	}
	snap := RefundSnapshot{ExternalID: id, AttemptID: in.IdempotencyKey, State: f.refundNext, Amount: in.Amount, Currency: in.Currency}
	if !f.holdRefund {
		snap.Settlement = settlement
	}
	f.refunds[id], f.refundByKey[in.IdempotencyKey] = &fakeRefund{in: in, snap: snap, created: f.stamp(), held: f.holdRefund, hidden: settlement}, id
	if err := pop(&f.refundLost); err != nil {
		return RefundSnapshot{}, err
	}
	return snap, nil
}

func (f *Fake) GetRefund(ctx context.Context, externalID string) (RefundSnapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.check(ctx, "GetRefund")
	r, ok := f.refunds[externalID]
	if !ok {
		return RefundSnapshot{}, fmt.Errorf("%w：沒有退款 %s", ErrPermanent, externalID)
	}
	snap := r.snap
	if !r.held && snap.Settlement == nil {
		snap.Settlement = r.hidden
		r.snap.Settlement = r.hidden
	}
	return snap, nil
}

func (f *Fake) CreateTransfer(ctx context.Context, in TransferInput) (TransferSnapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.check(ctx, "CreateTransfer")
	f.transferCalls++
	f.transferSeen = append(f.transferSeen, in.IdempotencyKey)
	f.transferSums = append(f.transferSums, in.Amount)
	if err := pop(&f.transferErrs); err != nil {
		return TransferSnapshot{}, err
	}
	if id, ok := f.transferKeys[in.IdempotencyKey]; ok {
		if f.transfers[id].in.Amount != in.Amount {
			return TransferSnapshot{}, fmt.Errorf("%w：同一把冪等鍵送了不同的金額", ErrPermanent)
		}
		return f.transfers[id].snap, pop(&f.transferLost)
	}
	if in.Amount <= 0 || in.SourceChargeID == "" || in.DestinationAccountID == "" || in.Currency == "" {
		return TransferSnapshot{}, fmt.Errorf("%w：轉帳的金額、幣別、來源與去向必填", ErrPermanent)
	}
	if src, used := f.chargeSource(in.SourceChargeID); src != nil {
		if src.snap.Settlement == nil {
			return TransferSnapshot{}, fmt.Errorf("%w：來源 %s 沒有入帳事實", ErrPermanent, in.SourceChargeID)
		}
		if src.settlement.Currency != in.Currency {
			return TransferSnapshot{}, fmt.Errorf("%w：轉帳幣別 %q 必須等於來源的入帳幣別 %q", ErrPermanent, in.Currency, src.settlement.Currency)
		}
		if in.Amount > src.settlement.Amount-used {
			return TransferSnapshot{}, fmt.Errorf("%w：轉帳超過來源額度 %d", ErrPermanent, src.settlement.Amount-used)
		}
	}
	f.next++
	id := fmt.Sprintf("fake_tr_%d", f.next)
	snap := TransferSnapshot{ExternalID: id, Amount: in.Amount, Currency: in.Currency}
	f.transfers[id], f.transferKeys[in.IdempotencyKey] = &fakeTransfer{in: in, snap: snap, created: f.stamp()}, id
	if err := pop(&f.transferLost); err != nil {
		return TransferSnapshot{}, err
	}
	return snap, nil
}

func (f *Fake) ReverseTransfer(ctx context.Context, in ReversalInput) (ReversalSnapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.check(ctx, "ReverseTransfer")
	f.reversalCalls++
	f.reversalSeen = append(f.reversalSeen, in.IdempotencyKey)
	if err := pop(&f.reversalErrs); err != nil {
		return ReversalSnapshot{}, err
	}
	if id, ok := f.reversalKeys[in.IdempotencyKey]; ok {
		return f.reversals[id], pop(&f.reversalLost)
	}
	tr, ok := f.transfers[in.ExternalTransferID]
	if !ok || in.Amount <= 0 || in.Currency != tr.snap.Currency || in.Amount > tr.snap.Amount-tr.snap.ReversedAmount {
		return ReversalSnapshot{}, fmt.Errorf("%w：不能撤回轉帳 %s", ErrPermanent, in.ExternalTransferID)
	}
	f.next++
	id := fmt.Sprintf("fake_trr_%d", f.next)
	tr.snap.ReversedAmount += in.Amount
	snap := ReversalSnapshot{ExternalID: id, Amount: in.Amount, Currency: in.Currency}
	f.reversals[id], f.reversalKeys[in.IdempotencyKey], f.reversalOf[id] = snap, id, in.ExternalTransferID
	if err := pop(&f.reversalLost); err != nil {
		return ReversalSnapshot{}, err
	}
	return snap, nil
}

func (f *Fake) ListReversals(ctx context.Context, externalTransferID string) ([]ReversalSnapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if err := f.lookup(ctx, "ListReversals"); err != nil {
		return nil, err
	}
	var out []ReversalSnapshot
	for _, id := range sortedKeys(f.reversals) {
		if f.reversalOf[id] == externalTransferID {
			out = append(out, f.reversals[id])
		}
	}
	return out, nil
}

func (f *Fake) ReverseOutOfBand(externalTransferID string, amount int64) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	tr, ok := f.transfers[externalTransferID]
	if !ok || amount <= 0 || amount > tr.snap.Amount-tr.snap.ReversedAmount {
		return "", fmt.Errorf("%w：不能撤回轉帳 %s", ErrPermanent, externalTransferID)
	}
	f.next++
	id := fmt.Sprintf("fake_trr_%d", f.next)
	tr.snap.ReversedAmount += amount
	f.reversals[id], f.reversalOf[id] = ReversalSnapshot{ExternalID: id, Amount: amount, Currency: tr.snap.Currency}, externalTransferID
	return id, nil
}

func (f *Fake) OpenDispute(externalPaymentID string, status DisputeStatus) string {
	f.mu.Lock()
	f.next++
	id := fmt.Sprintf("fake_du_%d", f.next)
	f.mu.Unlock()
	f.OpenDisputeAs(id, externalPaymentID, status)
	return id
}

func (f *Fake) OpenDisputeAs(externalID, externalPaymentID string, status DisputeStatus) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.disputes[externalID] = &DisputeSnapshot{ExternalID: externalID, ExternalPaymentID: externalPaymentID, Status: status, OpenedAt: f.stamp()}
}

func (f *Fake) hasDispute(externalID string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.disputes[externalID]
	return ok
}

func (f *Fake) SetDisputeStatus(externalID string, status DisputeStatus) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	d, ok := f.disputes[externalID]
	if !ok {
		return fmt.Errorf("fake：沒有爭議 %s", externalID)
	}
	d.Status = status
	return nil
}

func (f *Fake) SetDisputeFunds(externalID string, amount int64, currency string, debit *DisputeDebit) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	d, ok := f.disputes[externalID]
	if !ok {
		return fmt.Errorf("fake：沒有爭議 %s", externalID)
	}
	d.Amount, d.Currency, d.Debit = amount, currency, debit
	return nil
}

func (f *Fake) SetDisputeDebitError(externalID string, err error) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	d, ok := f.disputes[externalID]
	if !ok {
		return fmt.Errorf("fake：沒有爭議 %s", externalID)
	}
	d.DebitErr = err
	return nil
}

func (f *Fake) FailDisputeGet(errs ...error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	push(&f.disputeErrs, errs)
}

func (f *Fake) FailDisputeList(errs ...error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	push(&f.disputeListErrs, errs)
}

func (f *Fake) AfterNextGetDispute(fn func()) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.afterGetDispute = fn
}

func (f *Fake) DisputeGets() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.disputeGets
}

func (f *Fake) GetDispute(ctx context.Context, externalID string) (DisputeSnapshot, error) {
	snap, after, err := f.getDispute(ctx, externalID)
	if after != nil {
		after()
	}
	return snap, err
}

func (f *Fake) getDispute(ctx context.Context, externalID string) (DisputeSnapshot, func(), error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.check(ctx, "get_dispute")
	f.disputeGets++
	if err := pop(&f.disputeErrs); err != nil {
		return DisputeSnapshot{}, nil, err
	}
	d, ok := f.disputes[externalID]
	if !ok {
		return DisputeSnapshot{}, nil, fmt.Errorf("%w：fake 沒有爭議 %s", ErrPermanent, externalID)
	}
	after := f.afterGetDispute
	f.afterGetDispute = nil
	return *d, after, nil
}

func (f *Fake) ListDisputes(ctx context.Context, createdAfter time.Time) ([]DisputeSnapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.check(ctx, "list_disputes")
	if err := pop(&f.disputeListErrs); err != nil {
		return nil, err
	}
	var out []DisputeSnapshot
	for _, id := range sortedKeys(f.disputes) {
		if d := f.disputes[id]; !d.OpenedAt.Before(createdAfter) {
			out = append(out, *d)
		}
	}
	return out, nil
}

func (f *Fake) ParseEvent(header http.Header, body []byte) (Event, error) {
	if header.Get(FakeIgnoredEventHeader) != "" {
		return Event{}, ErrIgnoredEvent
	}
	object, _, _ := strings.Cut(strings.TrimSpace(string(body)), "|")
	id := strings.TrimSpace(header.Get(FakeEventHeader))
	if id == "" || object == "" {
		return Event{}, errors.Join(ErrInvalidEvent, errors.New("缺少事件 ID 或 PaymentIntent"))
	}
	if strings.HasPrefix(object, "fake_re_") {
		return Event{ID: id, Kind: EventRefund, ObjectID: object}, nil
	}
	if f.hasDispute(object) {
		return Event{ID: id, Kind: EventDispute, ObjectID: object}, nil
	}
	return Event{ID: id, Kind: EventPayment, ObjectID: object}, nil
}

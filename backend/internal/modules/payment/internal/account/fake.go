package account

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"

	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/model"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
)

const FakeName = "fake"

const FakeEventHeader = "X-Fake-Event-Id"

const FakeIgnoredEventHeader = "X-Fake-Event-Ignored"

type Fake struct {
	AutoActive bool

	OnFetch func()

	OnAcquire func()

	mu           sync.Mutex
	caps         Capabilities
	next         int
	byKey        map[string]string
	accounts     map[string]Snapshot
	ensureErrs   []error
	lostErrs     []error
	configErrs   []error
	byStore      map[ids.StoreID][]string
	fetchErrs    []error
	closeErrs    []error
	closed       []string
	closedIDs    map[string]bool
	ensures      int
	ensureKeys   []string
	configures   int
	ensureEmails []string
	fetches      int
	sessions     int
	violations   []string
}

func NewFake() *Fake {
	return &Fake{
		caps:      Capabilities{RequirementCollection: model.CollectionProvider},
		byKey:     map[string]string{},
		byStore:   map[ids.StoreID][]string{},
		accounts:  map[string]Snapshot{},
		closedIDs: map[string]bool{},
	}
}

func (f *Fake) WithCapabilities(c Capabilities) *Fake {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.caps = c
	return f
}

func (f *Fake) Set(externalID string, s Snapshot) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.accounts[externalID] = s
}

func (f *Fake) FailAcquire(errs ...error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ensureErrs = append(f.ensureErrs, errs...)
}

func (f *Fake) FailAcquireAfterCreate(errs ...error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.lostErrs = append(f.lostErrs, errs...)
}

func (f *Fake) FailConfigure(errs ...error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.configErrs = append(f.configErrs, errs...)
}

func (f *Fake) FailFetch(errs ...error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fetchErrs = append(f.fetchErrs, errs...)
}

func (f *Fake) FailClose(errs ...error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closeErrs = append(f.closeErrs, errs...)
}

func (f *Fake) Closes() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.closed...)
}

func (f *Fake) Calls() (ensures, fetches, sessions int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.ensures, f.fetches, f.sessions
}

func (f *Fake) ConfigureEmails() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.ensureEmails...)
}

func (f *Fake) AcquireKeys() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.ensureKeys...)
}

func (f *Fake) Violations() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.violations...)
}

func (f *Fake) Accounts() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, ids := range f.byStore {
		n += len(ids)
	}
	return n
}

func (f *Fake) StoreAccounts(storeID ids.StoreID) []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.byStore[storeID]...)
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

func (f *Fake) Capabilities() Capabilities {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.caps
}

func (f *Fake) accountFor(key string, storeID ids.StoreID) string {
	if id, ok := f.byKey[key]; ok {
		return id
	}
	f.next++
	id := fmt.Sprintf("fake_acct_%d", f.next)
	f.byKey[key] = id
	f.byStore[storeID] = append(f.byStore[storeID], id)
	f.accounts[id] = Snapshot{
		Transfers:    CapabilityRestricted,
		Details:      []StatusDetail{{Resolution: ResolutionSellerAction, Reason: "routine_onboarding"}},
		Requirements: json.RawMessage(`{}`),
	}
	return id
}

func (f *Fake) AcquireAccount(ctx context.Context, in AcquireInput) (string, error) {
	f.mu.Lock()
	hook := f.OnAcquire
	f.OnAcquire = nil
	f.mu.Unlock()
	if hook != nil {
		hook()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.check(ctx, "AcquireAccount")
	f.ensures++
	f.ensureKeys = append(f.ensureKeys, in.IdempotencyKey)
	if err := pop(&f.ensureErrs); err != nil {
		return "", err
	}
	if id, ok := f.byKey[in.IdempotencyKey]; ok && f.closedIDs[id] {
		return "", fmt.Errorf("%w：冪等鍵對應的帳戶已關閉（金流商回 409 idempotency_error）", ErrPermanent)
	}
	id := f.accountFor(in.IdempotencyKey, in.StoreID)
	if err := pop(&f.lostErrs); err != nil {
		return "", err
	}
	return id, nil
}

func (f *Fake) ConfigureAccount(ctx context.Context, in ConfigureInput) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.check(ctx, "ConfigureAccount")
	f.configures++
	f.ensureEmails = append(f.ensureEmails, in.ContactEmail)
	if err := pop(&f.configErrs); err != nil {
		return err
	}
	if _, ok := f.accounts[in.ExternalID]; !ok && !f.AutoActive {
		return fmt.Errorf("%w：沒有外部帳戶 %s", ErrPermanent, in.ExternalID)
	}
	return nil
}

func (f *Fake) CreateOnboardingSession(ctx context.Context, in SessionInput) (model.OnboardingSession, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.check(ctx, "CreateOnboardingSession")
	f.sessions++
	if in.ExternalAccountID == "" || in.Kind != SessionHosted {
		return nil, ErrPermanent
	}
	return model.HostedSession{URL: "https://onboarding.example.invalid/" + in.ExternalAccountID}, nil
}

func (f *Fake) CreatePayoutViewSession(ctx context.Context, _ string, _ model.RequirementCollection) (model.StripeEmbeddedSession, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.check(ctx, "CreatePayoutViewSession")
	f.sessions++
	return model.StripeEmbeddedSession{}, ErrPermanent
}

func (f *Fake) FetchAccount(ctx context.Context, externalID string) (Snapshot, error) {
	f.mu.Lock()
	hook := f.OnFetch
	f.OnFetch = nil
	f.mu.Unlock()
	if hook != nil {
		hook()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.check(ctx, "FetchAccount")
	f.fetches++
	if err := pop(&f.fetchErrs); err != nil {
		return Snapshot{}, err
	}
	if f.closedIDs[externalID] {
		return Snapshot{Closed: true, Requirements: json.RawMessage(`{}`)}, nil
	}
	if f.AutoActive {
		return Snapshot{Transfers: CapabilityActive, PayoutsActive: true, Requirements: json.RawMessage(`{}`)}, nil
	}
	s, ok := f.accounts[externalID]
	if !ok {
		return Snapshot{}, fmt.Errorf("%w：沒有外部帳戶 %s", ErrPermanent, externalID)
	}
	return s, nil
}

func (f *Fake) CloseAccount(ctx context.Context, externalID string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.check(ctx, "CloseAccount")
	f.closed = append(f.closed, externalID)
	if err := pop(&f.closeErrs); err != nil {
		return err
	}
	if _, ok := f.accounts[externalID]; !ok && !f.AutoActive {
		return fmt.Errorf("%w：沒有外部帳戶 %s", ErrPermanent, externalID)
	}
	f.closedIDs[externalID] = true
	return nil
}

func (f *Fake) ParseEvent(header http.Header, body []byte) (Event, error) {
	if header.Get(FakeIgnoredEventHeader) != "" {
		return Event{}, ErrIgnoredEvent
	}
	id, account := strings.TrimSpace(header.Get(FakeEventHeader)), strings.TrimSpace(string(body))
	if id == "" || account == "" {
		return Event{}, errors.Join(ErrInvalidEvent, errors.New("缺少事件 ID 或外部帳戶"))
	}
	return Event{ID: id, ExternalAccountID: account}, nil
}

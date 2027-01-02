//go:build integration

package payment_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	. "github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/internal/account"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/paymenttest"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/inbox"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/stripe"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

const createIdleForTest = 11 * time.Minute

const (
	kindEnsure   = "payment.account_ensure"
	kindSync     = "payment.account_sync"
	kindPurge    = "payment.account_purge"
	kindResolve  = "payment.account_resolve"
	kindDispatch = "inbox.dispatch"
)

var (
	enabledSnapshot     = Snapshot{Transfers: CapabilityActive, PayoutsActive: true}
	needsSellerSnapshot = Snapshot{Transfers: CapabilityRestricted, Details: []StatusDetail{{Resolution: ResolutionSellerAction, Reason: "routine_onboarding"}}}
	rejectedSnapshot    = Snapshot{Transfers: CapabilityRejected, Details: []StatusDetail{{Resolution: ResolutionPlatformAction, Reason: "rejected.fraud"}}}
)

type queue struct {
	mu       sync.Mutex
	args     []river.JobArgs
	opts     []river.InsertOpts
	out      []bool
	failKind string
	fail     error
	before   func(args river.JobArgs)
	onTx     func(ctx context.Context)
}

func (q *queue) Enqueue(ctx context.Context, args river.JobArgs, opts *river.InsertOpts) error {
	q.mu.Lock()
	hook, onTx := q.before, q.onTx
	q.mu.Unlock()
	if hook != nil {
		hook(args)
	}
	if onTx != nil {
		onTx(ctx)
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.fail != nil && args.Kind() == q.failKind {
		err := q.fail
		q.fail = nil
		return err
	}
	_, inTx := db.TxFrom(ctx)
	q.args = append(q.args, args)
	var o river.InsertOpts
	if opts != nil {
		o = *opts
	}
	q.opts = append(q.opts, o)
	q.out = append(q.out, !inTx)
	return nil
}

func (q *queue) storeIDs(t *testing.T, kind string) []ids.StoreID {
	t.Helper()
	q.mu.Lock()
	defer q.mu.Unlock()
	var out []ids.StoreID
	for _, a := range q.args {
		if a.Kind() != kind {
			continue
		}
		raw, err := json.Marshal(a)
		must(t, err)
		var v struct {
			StoreID ids.StoreID `json:"store_id"`
		}
		must(t, json.Unmarshal(raw, &v))
		out = append(out, v.StoreID)
	}
	return out
}

func (q *queue) scheduledAt(kind string) []time.Time {
	q.mu.Lock()
	defer q.mu.Unlock()
	var out []time.Time
	for i, a := range q.args {
		if a.Kind() == kind {
			out = append(out, q.opts[i].ScheduledAt)
		}
	}
	return out
}

func (q *queue) count(kind string) int {
	q.mu.Lock()
	defer q.mu.Unlock()
	n := 0
	for _, a := range q.args {
		if a.Kind() == kind {
			n++
		}
	}
	return n
}

func (q *queue) outsideTx() bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	return slices.Contains(q.out, true)
}

type owners struct {
	mu     sync.Mutex
	emails map[ids.StoreID]string
}

func (o *owners) setEmail(storeID ids.StoreID, email string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if email == "" {
		delete(o.emails, storeID)
		return
	}
	o.emails[storeID] = email
}

func (o *owners) ContactEmail(_ context.Context, accountID ids.AccountID) (identity.ContactEmail, bool, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	email, ok := o.emails[idfixture.Store(idfixture.Number(accountID.UUID())-ownerAccountOffset)]
	return identity.ContactEmail{Address: email}, ok, nil
}

const ownerAccountOffset = 7000000

func ownerAccountOf(storeID ids.StoreID) ids.AccountID {
	return idfixture.Account(idfixture.Number(idfixture.OffsetStore(storeID, int64(ownerAccountOffset)).UUID()))
}

type fixture struct {
	db      *db.DB
	bus     *events.Bus
	jobs    *queue
	inbox   *inbox.Inbox
	audit   *adminaudit.Log
	fake    *paymenttest.Fake
	owners  *owners
	module  *Module
	now     time.Time
	onNow   func()
	changes []PayoutAccountChanged
	inTx    []bool
	logs    bytes.Buffer
}

func (f *fixture) markClosed(t *testing.T, storeID ids.StoreID) {
	t.Helper()
	must(t, f.db.InTx(context.Background(), func(ctx context.Context) error { return f.module.StoreClosed(ctx, storeID, f.now) }))
}

func setup(t *testing.T, steps ...testdb.Step) *fixture {
	t.Helper()
	steps = append(steps, testdb.Migrations(migrate.Module{Name: inbox.Schema, Dir: inbox.Migrations()}, migrate.Module{Name: adminaudit.Schema, Dir: adminaudit.Migrations()}, migrate.Module{Name: "payment", Dir: Migrations()}, migrate.Module{Name: "preservation", Dir: preservation.Migrations()}))
	f := &fixture{db: pg.NewDB(t, steps...), bus: events.NewBus(), jobs: &queue{}, fake: paymenttest.NewFake(), owners: &owners{emails: map[ids.StoreID]string{}}, now: time.Date(2026, 11, 6, 4, 0, 0, 0, time.UTC)}
	f.build(t, f.jobs)
	events.Subscribe(f.bus, func(ctx context.Context, e PayoutAccountChanged) error {
		_, ok := db.TxFrom(ctx)
		f.changes = append(f.changes, e)
		f.inTx = append(f.inTx, ok)
		return nil
	})
	return f
}

func (f *fixture) build(t *testing.T, jc jobs.Enqueuer) {
	t.Helper()
	log := slog.New(slog.NewTextHandler(&f.logs, nil))
	clock := func() time.Time {
		if f.onNow != nil {
			f.onNow()
		}
		return f.now
	}
	f.inbox = inbox.New(inbox.Deps{DB: f.db, Jobs: jc, Now: clock, Logger: log})
	f.audit = adminaudit.New(f.db, clock)
	f.module = NewForTest(Ports{Preservation: preservation.New(preservation.Deps{DB: f.db, Now: clock}), DB: f.db, Events: f.bus, Jobs: jc, Inbox: f.inbox, Audit: f.audit, Provider: f.fake, Identity: f.owners, Now: clock, Logger: log})
}

const (
	actionRetryCreate   = "/hawkr.admin.payment.v1.PaymentAdminService/RetryPaymentAccountCreate"
	actionRetryPurge    = "/hawkr.admin.payment.v1.PaymentAdminService/RetryPaymentAccountPurge"
	actionDeleteMapping = "/hawkr.admin.payment.v1.PaymentAdminService/DeletePaymentAccountMapping"
)

func admin(action string) AdminActor { return AdminActor{AdminID: idfixture.Admin(7), Action: action} }

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) count(t *testing.T, sql string, args ...any) int64 {
	t.Helper()
	ctx := context.Background()
	var n int64
	must(t, f.db.Conn(ctx).QueryRow(ctx, sql, args...).Scan(&n))
	return n
}

var nextStore atomic.Int64

func (f *fixture) request(t *testing.T, storeID ids.StoreID, email string) {
	t.Helper()
	f.owners.setEmail(storeID, email)
	must(t, f.db.InTx(context.Background(), func(ctx context.Context) error {
		return f.module.RequestAccount(ctx, storeID, ownerAccountOf(storeID), f.now)
	}))
}

func (f *fixture) newStore(t *testing.T) ids.StoreID {
	t.Helper()
	id := idfixture.Store(nextStore.Add(1) + 100)
	f.request(t, id, "seller@example.com")
	return id
}

func (f *fixture) key(t *testing.T, storeID ids.StoreID) string {
	t.Helper()
	ctx := context.Background()
	var k string
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT create_idempotency_key::text FROM payment.accounts WHERE store_id = $1", storeID).Scan(&k))
	return k
}

func (f *fixture) account(t *testing.T, storeID ids.StoreID) Account {
	t.Helper()
	a, err := f.module.Account(context.Background(), storeID)
	must(t, err)
	return a
}

func (f *fixture) ensure(t *testing.T, storeID ids.StoreID) string {
	t.Helper()
	must(t, f.module.EnsureAccount(context.Background(), storeID, false))
	a := f.account(t, storeID)
	if a.ExternalAccountID == nil {
		t.Fatalf("建立之後仍沒有外部帳戶：%+v", a)
	}
	return *a.ExternalAccountID
}

func (f *fixture) set(t *testing.T, storeID ids.StoreID, s Snapshot) {
	t.Helper()
	external := ""
	if a := f.account(t, storeID); a.Status != StatusNotCreated {
		external = *a.ExternalAccountID
	} else {
		external = f.ensure(t, storeID)
	}
	f.fake.Set(external, s)
	again, err := f.module.SyncAccount(context.Background(), storeID)
	must(t, err)
	if again {
		t.Fatal("沒有事件卻要求再跑一輪")
	}
}

func event(id, external string) (http.Header, []byte) {
	h := http.Header{}
	h.Set(FakeEventHeader, id)
	return h, []byte(external)
}

func (f *fixture) receive(t *testing.T, id, external string) {
	t.Helper()
	ctx := context.Background()
	h, body := event(id, external)
	must(t, f.module.ReceiveEvent(ctx, h, body))
	must(t, f.inbox.Dispatch(ctx, FakeName, id))
}

func (f *fixture) processed(t *testing.T, eventID string) bool {
	t.Helper()
	return f.count(t, "SELECT count(*) FROM inbox.events WHERE event_id = $1 AND processed_at IS NOT NULL", eventID) == 1
}

func TestRequestQueuesOneAccountCreationAndAReplayedCreateKeepsOneExternalAccount(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s := f.newStore(t)
	if got := f.jobs.storeIDs(t, kindEnsure); !slices.Equal(got, []ids.StoreID{s}) {
		t.Fatalf("排入的建立 job=%v", got)
	}
	if ensures, _, _ := f.fake.Calls(); ensures != 0 {
		t.Fatalf("RequestAccount 呼叫了 provider：%d 次", ensures)
	}
	a := f.account(t, s)
	if a.Status != StatusNotCreated || a.ExternalAccountID != nil || a.Provider != FakeName || a.TransfersActive || a.RequirementCollection != CollectionProvider {
		t.Fatalf("建立中的列=%+v", a)
	}
	first := f.ensure(t, s)
	if got := f.account(t, s); got.Status != StatusActionRequired {
		t.Fatalf("建立後的狀態=%s", got.Status)
	}
	if got := f.jobs.storeIDs(t, kindSync); !slices.Equal(got, []ids.StoreID{s}) {
		t.Fatalf("建立後排入的同步 job=%v", got)
	}
	must(t, f.module.EnsureAccount(ctx, s, false))
	_, err := f.db.Conn(ctx).Exec(ctx, "UPDATE payment.accounts SET external_account_id = NULL, create_completed_at = NULL, status = 'NOT_CREATED', requirements_deadline = NULL, first_activated_at = NULL WHERE store_id = $1", s)
	must(t, err)
	second := f.ensure(t, s)
	var stored string
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT create_idempotency_key::text FROM payment.accounts WHERE store_id = $1", s).Scan(&stored))
	if keys := f.fake.AcquireKeys(); len(keys) != 2 || keys[0] != stored || keys[1] != stored || len(stored) != 36 || stored[14] != '4' {
		t.Fatalf("兩次建立送出的冪等鍵=%v，列上保存的 v4 UUID=%q", keys, stored)
	}
	if second != first || f.fake.Accounts() != 1 {
		t.Fatalf("重送建出另一個帳戶：%s 與 %s（外部帳戶 %d 個）", first, second, f.fake.Accounts())
	}
	if v := f.fake.Violations(); len(v) != 0 {
		t.Fatalf("違反呼叫規則：%v", v)
	}
	if f.jobs.outsideTx() {
		t.Fatal("有 job 在 transaction 外排入")
	}
}

func TestRequestKeepsAnExistingRow(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	f.request(t, idfixture.Store(7), "first@example.com")
	_, err := f.db.Conn(ctx).Exec(ctx, "UPDATE payment.accounts SET provider = 'other', created_at = created_at - interval '1 day' WHERE store_id = '00000000-0000-7000-800c-000000000007'")
	must(t, err)
	f.request(t, idfixture.Store(7), "second@example.com")
	if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = '00000000-0000-7000-800c-000000000007' AND provider = 'other'") != 1 {
		t.Fatal("既有列被 RequestAccount 改寫")
	}
	_, err = f.db.Conn(ctx).Exec(ctx, "UPDATE payment.accounts SET provider = 'fake' WHERE store_id = '00000000-0000-7000-800c-000000000007'")
	must(t, err)
	if got := f.jobs.storeIDs(t, kindEnsure); !slices.Equal(got, []ids.StoreID{idfixture.Store(7), idfixture.Store(7)}) {
		t.Fatalf("還沒有外部帳戶時的建立 job=%v", got)
	}
	f.ensure(t, idfixture.Store(7))
	f.request(t, idfixture.Store(7), "third@example.com")
	if got := f.jobs.storeIDs(t, kindEnsure); len(got) != 2 {
		t.Fatalf("已建立的帳戶又排了建立 job：%v", got)
	}
	if got := f.fake.ConfigureEmails(); !slices.Equal(got, []string{"second@example.com"}) {
		t.Fatalf("provider 收到的信箱=%v，預期建立當下擁有者的信箱", got)
	}
}

func TestEnsureReadsTheOwnersContactEmailAtCreationTime(t *testing.T) {
	t.Parallel()
	f := setup(t)
	s := f.newStore(t)
	f.owners.setEmail(s, "new@example.com")
	f.ensure(t, s)
	if got := f.fake.ConfigureEmails(); !slices.Equal(got, []string{"new@example.com"}) {
		t.Fatalf("provider 收到的信箱=%v", got)
	}
	if f.count(t, "SELECT count(*) FROM information_schema.columns WHERE table_schema = 'payment' AND table_name = 'accounts' AND column_name = 'contact_email'") != 0 {
		t.Fatal("帳戶表還有 contact_email 欄")
	}
}

func TestEnsureWithoutAContactEmailRecordsACreateFailureAndNeverCallsTheProvider(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s := f.newStore(t)
	f.owners.setEmail(s, "")
	must(t, f.module.EnsureAccount(ctx, s, false))
	if ensures, _, _ := f.fake.Calls(); ensures != 0 {
		t.Fatalf("沒有信箱仍呼叫了 provider：%d 次", ensures)
	}
	if a := f.account(t, s); a.ExternalAccountID != nil || a.CreateFailedAt == nil {
		t.Fatalf("帳戶=%+v，預期沒有外部帳戶且記下建立失敗", a)
	}
	f.owners.setEmail(s, "late@example.com")
	_, err := f.module.RetryAccountCreate(ctx, admin(actionRetryCreate), s, false)
	must(t, err)
	f.ensure(t, s)
	if got := f.fake.ConfigureEmails(); !slices.Equal(got, []string{"late@example.com"}) {
		t.Fatalf("重試時 provider 收到的信箱=%v", got)
	}
}

func TestUnconfiguredProviderWritesNothing(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	m := NewForTest(Ports{Preservation: preservation.New(preservation.Deps{DB: f.db, Now: time.Now}), DB: f.db, Audit: f.audit, Events: f.bus, Jobs: f.jobs, Inbox: inbox.New(inbox.Deps{DB: f.db, Jobs: f.jobs, Now: time.Now, Logger: slog.Default()}), Identity: f.owners, Now: time.Now, Logger: slog.Default()})
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		return m.RequestAccount(ctx, idfixture.Store(1), ownerAccountOf(idfixture.Store(1)), f.now)
	}))
	if m.Configured() || f.count(t, "SELECT count(*) FROM payment.accounts") != 0 || len(f.jobs.args) != 0 {
		t.Fatal("沒有 provider 仍寫了列或排了 job")
	}
	h, body := event("evt", "acct")
	if err := m.ReceiveEvent(ctx, h, body); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("webhook err=%v", err)
	}
	if _, err := m.RefreshAccount(ctx, idfixture.Store(1)); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("refresh err=%v", err)
	}
}

func TestJobsAreUniquePerOwnerInRiver(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t, testdb.Jobs())
	jc, err := jobs.NewInsertOnly(f.db, slog.New(slog.DiscardHandler))
	must(t, err)
	f.fake = paymenttest.NewFake()
	f.build(t, jc)
	open := []string{"available", "scheduled", "running", "retryable", "pending"}
	jobCount := func(kind string, storeID ids.StoreID) int64 {
		return f.count(t, "SELECT count(*) FROM river.river_job WHERE kind=$1 AND args->>'store_id'=$2 AND state = ANY($3)", kind, fmt.Sprint(storeID), open)
	}
	f.request(t, idfixture.Store(1), "a@example.com")
	f.request(t, idfixture.Store(1), "a@example.com")
	if n := jobCount(kindEnsure, idfixture.Store(1)); n != 1 {
		t.Fatalf("建立 job=%d", n)
	}
	external := f.ensure(t, idfixture.Store(1))
	for i := range 3 {
		h, body := event(fmt.Sprintf("evt_%d", i), external)
		must(t, f.module.ReceiveEvent(ctx, h, body))
		must(t, f.module.ReceiveEvent(ctx, h, body))
		must(t, f.inbox.Dispatch(ctx, FakeName, fmt.Sprintf("evt_%d", i)))
	}
	if n := jobCount(kindSync, idfixture.Store(1)); n != 1 {
		t.Fatalf("同一擁有者的同步 job=%d，應該合併成一個", n)
	}
	if n := f.count(t, "SELECT count(*) FROM river.river_job WHERE kind=$1 AND state = ANY($2)", kindDispatch, open); n != 3 {
		t.Fatalf("三個事件（各收兩次）的派送 job=%d", n)
	}
	f.request(t, idfixture.Store(2), "b@example.com")
	f.ensure(t, idfixture.Store(2))
	if n := f.count(t, "SELECT count(*) FROM river.river_job WHERE kind=$1 AND state = ANY($2)", kindSync, open); n != 2 {
		t.Fatalf("兩個擁有者的同步 job=%d", n)
	}
	for range 2 {
		must(t, f.db.InTx(ctx, func(ctx context.Context) error { return f.module.ForgetOwners(ctx, []ids.StoreID{idfixture.Store(2)}) }))
	}
	if n := jobCount(kindPurge, idfixture.Store(2)); n != 1 {
		t.Fatalf("同一擁有者的清理 job=%d，應該合併成一個", n)
	}
	tag, err := f.db.Conn(ctx).Exec(ctx, "UPDATE river.river_job SET state='running', attempted_at=now() WHERE kind=$1 AND args->>'store_id'=$2", kindSync, idfixture.Store(1).String())
	must(t, err)
	if tag.RowsAffected() != 1 {
		t.Fatalf("要剛好改到店家 1 的一個同步 job：%d", tag.RowsAffected())
	}
	h, body := event("evt_while_running", external)
	must(t, f.module.ReceiveEvent(ctx, h, body))
	must(t, f.inbox.Dispatch(ctx, FakeName, "evt_while_running"))
	if n := jobCount(kindSync, idfixture.Store(1)); n != 1 {
		t.Fatalf("執行中又排了新的同步 job：%d", n)
	}
}

func TestSyncPublishesPayoutAccountChangedInsideTheWrite(t *testing.T) {
	t.Parallel()
	f := setup(t)
	s := f.newStore(t)
	snap := enabledSnapshot
	snap.BankFingerprints = []string{"fp_secret_1"}
	f.set(t, s, needsSellerSnapshot)
	f.set(t, s, snap)
	if len(f.changes) != 2 || !slices.Equal(f.inTx, []bool{true, true}) {
		t.Fatalf("事件=%+v（transaction 內：%v）", f.changes, f.inTx)
	}
	first, second := f.changes[0], f.changes[1]
	if first.StoreID != s || first.Provider != FakeName || first.TransfersActive || len(first.BankFingerprints) != 0 {
		t.Fatalf("第一筆=%+v", first)
	}
	if second.StoreID != s || !second.TransfersActive || !slices.Equal(second.BankFingerprints, []string{"fp_secret_1"}) || !second.OccurredAt.Equal(f.now) {
		t.Fatalf("第二筆=%+v", second)
	}
	if a := f.account(t, s); a.Status != StatusEnabled || !a.TransfersActive || !a.PayoutsActive {
		t.Fatalf("帳戶=%+v", a)
	}
	if bytes.Contains(f.logs.Bytes(), []byte("fp_secret_1")) {
		t.Fatal("fingerprint 寫進了 log")
	}
}

func TestSyncRollsBackWhenTheSubscriberFails(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s := f.newStore(t)
	external := f.ensure(t, s)
	f.receive(t, "evt_1", external)
	boom := errors.New("訂閱者失敗")
	events.Subscribe(f.bus, func(context.Context, PayoutAccountChanged) error { return boom })
	f.fake.Set(external, enabledSnapshot)
	if _, err := f.module.SyncAccount(ctx, s); !errors.Is(err, boom) {
		t.Fatalf("err=%v", err)
	}
	if a := f.account(t, s); a.Status != StatusActionRequired || a.FetchedAt != nil {
		t.Fatalf("rollback 後的帳戶=%+v", a)
	}
	if f.processed(t, "evt_1") {
		t.Fatal("rollback 的同步標記了事件")
	}
}

func TestDuplicateProviderEventIsRecordedOnceAndDispatchedOnce(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s := f.newStore(t)
	external := f.ensure(t, s)
	syncs := len(f.jobs.storeIDs(t, kindSync))
	h, body := event("evt_1", external)
	must(t, f.module.ReceiveEvent(ctx, h, body))
	must(t, f.module.ReceiveEvent(ctx, h, body))
	if n := f.count(t, "SELECT count(*) FROM inbox.events WHERE provider = 'fake' AND event_id = 'evt_1'"); n != 1 {
		t.Fatalf("inbox 列=%d", n)
	}
	if n := f.jobs.count(kindDispatch); n != 1 {
		t.Fatalf("派送 job=%d", n)
	}
	var payload []byte
	var retain int64
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT payload, EXTRACT(EPOCH FROM purge_after - received_at)::bigint FROM inbox.events WHERE event_id = 'evt_1'").Scan(&payload, &retain))
	if string(payload) != external || retain != int64(EventRetention.Seconds()) {
		t.Fatalf("payload=%q 保存期=%v", payload, retain)
	}
	must(t, f.inbox.Dispatch(ctx, FakeName, "evt_1"))
	if got := f.jobs.storeIDs(t, kindSync)[syncs:]; !slices.Equal(got, []ids.StoreID{s}) {
		t.Fatalf("派送排入的同步=%v", got)
	}
	if f.processed(t, "evt_1") {
		t.Fatal("handler 一收到就標記了已處理（應由涵蓋它的同步標記）")
	}
	f.receive(t, "evt_unknown", "fake_acct_unknown")
	if got := f.jobs.storeIDs(t, kindSync)[syncs:]; len(got) != 1 {
		t.Fatalf("對不到帳戶的事件排了同步：%v", got)
	}
	if !f.processed(t, "evt_unknown") {
		t.Fatal("對不到帳戶的事件沒有標記已處理")
	}
	if err := f.module.ReceiveEvent(ctx, http.Header{}, []byte(external)); apperr.KindOf(err) != apperr.KindInvalidInput {
		t.Fatalf("簽章不合的事件 err=%v", err)
	}
	if bytes.Contains(f.logs.Bytes(), []byte(external)) {
		t.Fatal("payload 寫進了 log")
	}
}

func TestIgnoredProviderEventWritesNoInboxRow(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	h, body := event("evt_ignored", "acct")
	h.Set(FakeIgnoredEventHeader, "1")
	must(t, f.module.ReceiveEvent(ctx, h, body))
	if n := f.count(t, "SELECT count(*) FROM inbox.events"); n != 0 || f.jobs.count(kindDispatch) != 0 {
		t.Fatalf("不處理的事件寫了 inbox：%d", n)
	}
}

func TestAnEventArrivingWhileTheAccountIsBeingReadIsNotLostWhenItsSyncIsCoalesced(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s := f.newStore(t)
	external := f.ensure(t, s)
	f.fake.Set(external, enabledSnapshot)
	f.receive(t, "evt_early", external)
	f.fake.OnFetch = func() {
		f.now = f.now.Add(time.Second)
		f.receive(t, "evt_late", external)
	}
	again, err := f.module.SyncAccount(ctx, s)
	must(t, err)
	if !again {
		t.Fatal("讀取期間到的事件沒有讓同步再跑一輪")
	}
	if !f.processed(t, "evt_early") || f.processed(t, "evt_late") {
		t.Fatalf("early=%v late=%v，只有讀取之前到的事件已處理", f.processed(t, "evt_early"), f.processed(t, "evt_late"))
	}
	f.now = f.now.Add(time.Second)
	again, err = f.module.SyncAccount(ctx, s)
	must(t, err)
	if again || !f.processed(t, "evt_late") {
		t.Fatalf("第二輪 again=%v late=%v", again, f.processed(t, "evt_late"))
	}
	var by string
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT processed_by FROM inbox.events WHERE event_id = 'evt_late'").Scan(&by))
	if by != "payment.account_sync" {
		t.Fatalf("處理者=%q", by)
	}
}

func TestAFailedDispatchIsRetriedAndSweptAgain(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s := f.newStore(t)
	external := f.ensure(t, s)
	h, body := event("evt_1", external)
	must(t, f.module.ReceiveEvent(ctx, h, body))
	boom := errors.New("排入同步失敗")
	f.jobs.mu.Lock()
	f.jobs.failKind, f.jobs.fail = kindSync, boom
	f.jobs.mu.Unlock()
	if err := f.inbox.Dispatch(ctx, FakeName, "evt_1"); !errors.Is(err, boom) {
		t.Fatalf("handler 失敗時派送 err=%v", err)
	}
	if n := f.count(t, "SELECT count(*) FROM inbox.events WHERE event_id = 'evt_1' AND dispatched_at IS NULL"); n != 1 {
		t.Fatal("失敗的派送記成了派送成功")
	}
	dispatches := f.jobs.count(kindDispatch)
	f.now = f.now.Add(10 * time.Minute)
	n, err := f.inbox.Sweep(ctx)
	must(t, err)
	if n != 1 || f.jobs.count(kindDispatch) != dispatches+1 {
		t.Fatalf("補掃重派=%d", n)
	}
	syncs := len(f.jobs.storeIDs(t, kindSync))
	must(t, f.inbox.Dispatch(ctx, FakeName, "evt_1"))
	if got := f.jobs.storeIDs(t, kindSync)[syncs:]; !slices.Equal(got, []ids.StoreID{s}) {
		t.Fatalf("重試成功後排入的同步=%v", got)
	}
	if n, err := f.inbox.Sweep(ctx); err != nil || n != 0 {
		t.Fatalf("派送成功的事件又被補掃：%d %v", n, err)
	}
}

func TestSweepQueuesSyncForOpenAndLiftableStatusesOnly(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	insert := func(storeID ids.StoreID, status, external, reason any) {
		_, err := f.db.Conn(ctx).Exec(ctx, `INSERT INTO payment.accounts
			(store_id, owner_account_id, provider, external_account_id, requirement_collection, status, transfers_active, first_activated_at, status_reason, create_called_at, create_completed_at, created_at, updated_at)
			VALUES ($1, $6, 'fake', $2, 'PROVIDER', $3, $3 = 'ENABLED', CASE WHEN $3 = 'ENABLED' THEN $5::timestamptz END, $4, CASE WHEN $2::text IS NULL THEN NULL ELSE $5::timestamptz END, CASE WHEN $2::text IS NULL THEN NULL ELSE $5::timestamptz END, $5, $5)`, storeID, external, status, reason, f.now.Add(-time.Hour), ownerAccountOf(storeID))
		must(t, err)
	}
	byStatus := map[AccountStatus]ids.StoreID{}
	for i, st := range AccountStatusValues() {
		id := idfixture.Store(int64(10 + i))
		byStatus[st] = id
		var external any
		if st != StatusNotCreated {
			external = fmt.Sprintf("acct_%s", id)
		}
		insert(id, string(st), external, nil)
	}
	insert(idfixture.Store(20), "DISABLED", "acct_20", "risk_under_review")
	insert(idfixture.Store(21), "DISABLED", "acct_21", "rejected_fraud")
	insert(idfixture.Store(22), "DISABLED", "acct_22", "unsupported_country")
	insert(idfixture.Store(24), "DISABLED", "acct_24", ReasonClosed)
	insert(idfixture.Store(23), "NOT_CREATED", nil, nil)
	f.markClosed(t, idfixture.Store(23))
	synced, ensured, err := f.module.SweepAccounts(ctx)
	must(t, err)
	want := []ids.StoreID{byStatus[StatusUnderReview], byStatus[StatusActionRequired], byStatus[StatusDisabled], idfixture.Store(20)}
	got := f.jobs.storeIDs(t, kindSync)
	slices.SortFunc(want, ids.StoreID.Compare)
	slices.SortFunc(got, ids.StoreID.Compare)
	if !slices.Equal(got, want) || synced != 4 {
		t.Fatalf("輪詢排入的擁有者=%v（回報 %d），應該是 %v", got, synced, want)
	}
	if ensured != 1 || !slices.Equal(f.jobs.storeIDs(t, kindEnsure), []ids.StoreID{byStatus[StatusNotCreated]}) {
		t.Fatalf("補排的建立=%v（回報 %d）", f.jobs.storeIDs(t, kindEnsure), ensured)
	}
}

func TestSweepQueuesSyncForAnOldUnprocessedEventOnAnEnabledAccount(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	old, fresh, done := f.newStore(t), f.newStore(t), f.newStore(t)
	externals := map[ids.StoreID]string{}
	for _, s := range []ids.StoreID{old, fresh, done} {
		externals[s] = f.ensure(t, s)
		f.set(t, s, enabledSnapshot)
	}
	f.receive(t, "evt_done", externals[done])
	_, err := f.module.SyncAccount(ctx, done)
	must(t, err)
	f.receive(t, "evt_old", externals[old])
	f.now = f.now.Add(2 * time.Minute)
	f.receive(t, "evt_fresh", externals[fresh])
	before := len(f.jobs.storeIDs(t, kindSync))
	synced, _, err := f.module.SweepAccounts(ctx)
	must(t, err)
	got := f.jobs.storeIDs(t, kindSync)[before:]
	if !slices.Equal(got, []ids.StoreID{old}) || synced != 1 {
		t.Fatalf("輪詢排入的擁有者=%v（回報 %d），應該只有舊事件的 %s", got, synced, old)
	}
}

func TestEachOwnerGetsItsOwnCreateIdempotencyKey(t *testing.T) {
	t.Parallel()
	f := setup(t)
	a, b := f.newStore(t), f.newStore(t)
	ea, eb := f.ensure(t, a), f.ensure(t, b)
	keys := f.fake.AcquireKeys()
	if len(keys) != 2 || keys[0] == keys[1] || ea == eb {
		t.Fatalf("keys=%v accounts=%s %s", keys, ea, eb)
	}
}

func TestEnsureSkipsAnInactiveOwner(t *testing.T) {
	t.Parallel()
	f := setup(t)
	s := f.newStore(t)
	f.markClosed(t, s)
	must(t, f.module.EnsureAccount(context.Background(), s, true))
	if ensures, _, _ := f.fake.Calls(); ensures != 0 {
		t.Fatalf("關閉的擁有者呼叫了 provider：%d 次", ensures)
	}
	if a := f.account(t, s); a.ExternalAccountID != nil || a.CreateFailedAt != nil {
		t.Fatalf("帳戶=%+v", a)
	}
}

type reviewRow struct {
	kind, itemID string
	storeID      ids.StoreID
	start, due   time.Time
}

func (f *fixture) reviewItems(t *testing.T, at time.Time) []reviewRow {
	t.Helper()
	ctx := context.Background()
	rows, err := f.db.Conn(ctx).Query(ctx, "SELECT kind, item_id, store_id, start_at, due_at FROM payment.pub_review_items($1) ORDER BY item_id", at)
	must(t, err)
	defer rows.Close()
	var out []reviewRow
	for rows.Next() {
		var r reviewRow
		must(t, rows.Scan(&r.kind, &r.itemID, &r.storeID, &r.start, &r.due))
		out = append(out, r)
	}
	must(t, rows.Err())
	return out
}

func TestCreateFailureAfterTheLastAttemptQueuesAReviewItemAndRetryClearsIt(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s := f.newStore(t)
	boom := errors.New("provider 暫時無法使用")
	f.fake.FailAcquire(boom, boom)
	if err := f.module.EnsureAccount(ctx, s, false); !errors.Is(err, boom) {
		t.Fatalf("中途的失敗 err=%v", err)
	}
	if a := f.account(t, s); a.CreateFailedAt != nil || len(f.reviewItems(t, f.now)) != 0 {
		t.Fatal("中途的暫時性失敗就記成建立失敗")
	}
	must(t, f.module.EnsureAccount(ctx, s, true))
	a := f.account(t, s)
	if a.CreateFailedAt == nil || !a.CreateFailedAt.Equal(f.now) || a.ExternalAccountID != nil || a.Status != StatusNotCreated {
		t.Fatalf("最後一次嘗試後=%+v", a)
	}
	rows := f.reviewItems(t, f.now)
	if len(rows) != 1 || rows[0].kind != "PAYMENT_ACCOUNT_CREATE_FAILED" || rows[0].itemID != fmt.Sprint(s) || rows[0].storeID != s ||
		!rows[0].start.Equal(f.now) || !rows[0].due.Equal(f.now.Add(24*time.Hour)) {
		t.Fatalf("待辦=%+v", rows)
	}
	must(t, f.module.EnsureAccount(ctx, s, false))
	if ensures, _, _ := f.fake.Calls(); ensures != 2 {
		t.Fatalf("失敗之後 job 又呼叫了 provider：%d 次", ensures)
	}
	retried, err := f.module.RetryAccountCreate(ctx, admin(actionRetryCreate), s, false)
	must(t, err)
	if retried.CreateFailedAt != nil || len(f.jobs.storeIDs(t, kindEnsure)) != 2 || len(f.reviewItems(t, f.now)) != 0 {
		t.Fatalf("重試後=%+v", retried)
	}
	if _, err := f.module.RetryAccountCreate(ctx, admin(actionRetryCreate), s, false); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("不是建立失敗的狀態重試 err=%v", err)
	}
	if _, err := f.module.RetryAccountCreate(ctx, admin(actionRetryCreate), idfixture.OffsetStore(s, int64(1000)), false); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("沒有帳戶的擁有者重試 err=%v", err)
	}
	f.fake.FailAcquire(ErrPermanent)
	must(t, f.module.EnsureAccount(ctx, s, false))
	if a := f.account(t, s); a.CreateFailedAt == nil {
		t.Fatalf("永久失敗沒有記成建立失敗：%+v", a)
	}
	_, err = f.module.RetryAccountCreate(ctx, admin(actionRetryCreate), s, false)
	must(t, err)
	f.ensure(t, s)
}

func TestOnboardingSessionNeedsAnExternalAccountThatIsNotDisabled(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s := f.newStore(t)
	if _, err := f.module.CreateOnboardingSession(ctx, s, "https://web.example.test/ok", "https://web.example.test/again", nil); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("還沒有外部帳戶 err=%v", err)
	}
	external := f.ensure(t, s)
	session, err := f.module.CreateOnboardingSession(ctx, s, "https://web.example.test/ok", "https://web.example.test/again", nil)
	must(t, err)
	if h, ok := session.(HostedSession); !ok || h.URL == "" {
		t.Fatalf("session=%+v", session)
	}
	f.fake.Set(external, rejectedSnapshot)
	_, err = f.module.SyncAccount(ctx, s)
	must(t, err)
	if a := f.account(t, s); a.Status != StatusDisabled || a.StatusReason == nil || *a.StatusReason != "rejected.fraud" {
		t.Fatalf("帳戶=%+v", a)
	}
	if _, err := f.module.CreateOnboardingSession(ctx, s, "https://web.example.test/ok", "https://web.example.test/again", nil); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("被停用的帳戶 err=%v", err)
	}
	if v := f.fake.Violations(); len(v) != 0 {
		t.Fatalf("違反呼叫規則：%v", v)
	}
}

func TestOnboardingSessionKeepsThePreconditionsWhateverTheCallerDeclares(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	f.fake.WithCapabilities(Capabilities{RequirementCollection: CollectionPlatform})
	open := func(s ids.StoreID) (OnboardingSession, error) {
		return f.module.CreateOnboardingSession(ctx, s, "https://web.example.test/ok", "https://web.example.test/again", []EmbeddedRuntime{RuntimeStripeConnectJS})
	}
	if _, err := open(idfixture.Store(987654)); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("沒有帳戶列 err=%v", err)
	}
	s := f.newStore(t)
	if _, err := open(s); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("還沒有外部帳戶 err=%v", err)
	}
	if _, _, sessions := f.fake.Calls(); sessions != 0 {
		t.Fatalf("前置條件沒過卻向 provider 建立了 %d 個 session", sessions)
	}
	external := f.ensure(t, s)
	session, err := open(s)
	must(t, err)
	if h, ok := session.(HostedSession); !ok || h.URL == "" {
		t.Fatalf("fake provider 一律回託管連結：%+v", session)
	}
	f.fake.Set(external, rejectedSnapshot)
	_, err = f.module.SyncAccount(ctx, s)
	must(t, err)
	if _, err := open(s); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("被停用 err=%v", err)
	}
	closing := f.newStore(t)
	f.ensure(t, closing)
	_, err = f.db.Conn(ctx).Exec(ctx, "UPDATE payment.accounts SET purge_pending_at = now() WHERE store_id = $1", closing)
	must(t, err)
	if _, err := open(closing); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("關閉中 err=%v", err)
	}
	if _, _, sessions := f.fake.Calls(); sessions != 1 {
		t.Fatalf("向 provider 建立了 %d 個 session，預期只有通過前置條件的那一個", sessions)
	}
	if v := f.fake.Violations(); len(v) != 0 {
		t.Fatalf("違反呼叫規則：%v", v)
	}
}

func stripeSessionCalls(t *testing.T) (client *stripe.Client, paths func() []string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "platform", "stripe", "testdata", "account_session_platform.json"))
	must(t, err)
	var fx struct {
		Status int             `json:"status"`
		Body   json.RawMessage `json:"body"`
	}
	must(t, json.Unmarshal(raw, &fx))
	var mu sync.Mutex
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		got = append(got, r.URL.Path)
		mu.Unlock()
		if r.URL.Path == "/v1/account_sessions" {
			w.WriteHeader(fx.Status)
			_, _ = w.Write(fx.Body)
			return
		}
		_, _ = w.Write([]byte(`{"object":"v2.core.account_link","url":"https://connect.stripe.com/x","expires_at":"2026-11-04T01:02:03Z"}`))
	}))
	t.Cleanup(srv.Close)
	c, err := stripe.New(stripe.Config{Logger: slog.New(slog.DiscardHandler), BaseURL: srv.URL, SecretKey: "sk_test_x", WebhookSecret: "whsec_test", AccountNamespace: "env-a"})
	must(t, err)
	return c, func() []string { mu.Lock(); defer mu.Unlock(); return slices.Clone(got) }
}

func TestOnboardingSessionShapeComesFromTheAccountRowNotTheCurrentConfiguration(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	f.fake.WithCapabilities(Capabilities{RequirementCollection: CollectionPlatform})
	platformRow := f.newStore(t)
	f.ensure(t, platformRow)
	f.fake.WithCapabilities(Capabilities{RequirementCollection: CollectionProvider})
	providerRow := f.newStore(t)
	f.ensure(t, providerRow)
	_, err := f.db.Conn(ctx).Exec(ctx, "UPDATE payment.accounts SET provider = 'stripe' WHERE store_id = ANY($1)", []ids.StoreID{platformRow, providerRow})
	must(t, err)

	embedded := []EmbeddedRuntime{RuntimeStripeConnectJS}
	client, paths := stripeSessionCalls(t)
	configured, err := NewStripe(client, CollectionProvider, "pk_test_x")
	must(t, err)
	f.module = NewForTest(Ports{Preservation: preservation.New(preservation.Deps{DB: f.db, Now: func() time.Time { return f.now }}), DB: f.db, Audit: f.audit, Events: f.bus, Jobs: f.jobs, Inbox: inbox.New(inbox.Deps{DB: f.db, Jobs: f.jobs, Now: func() time.Time { return f.now }, Logger: slog.Default()}), Provider: PortsOf(Deps{Logger: slog.New(slog.DiscardHandler), Provider: configured}).Provider, Identity: f.owners, Now: func() time.Time { return f.now }, Logger: slog.New(slog.NewTextHandler(&f.logs, nil))})
	got, err := f.module.CreateOnboardingSession(ctx, platformRow, "https://web.example.test/ok", "https://web.example.test/again", embedded)
	must(t, err)
	if e, ok := got.(StripeEmbeddedSession); !ok || e.ClientSecret == "" || e.PublishableKey != "pk_test_x" {
		t.Fatalf("平台收件的列、設定是金流商收件：%+v", got)
	}
	configured, err = NewStripe(client, CollectionPlatform, "pk_test_x")
	must(t, err)
	f.module = NewForTest(Ports{Preservation: preservation.New(preservation.Deps{DB: f.db, Now: func() time.Time { return f.now }}), DB: f.db, Audit: f.audit, Events: f.bus, Jobs: f.jobs, Inbox: inbox.New(inbox.Deps{DB: f.db, Jobs: f.jobs, Now: func() time.Time { return f.now }, Logger: slog.Default()}), Provider: PortsOf(Deps{Logger: slog.New(slog.DiscardHandler), Provider: configured}).Provider, Identity: f.owners, Now: func() time.Time { return f.now }, Logger: slog.New(slog.NewTextHandler(&f.logs, nil))})
	got, err = f.module.CreateOnboardingSession(ctx, providerRow, "https://web.example.test/ok", "https://web.example.test/again", embedded)
	must(t, err)
	if h, ok := got.(HostedSession); !ok || h.URL == "" {
		t.Fatalf("金流商收件的列、設定是平台收件：%+v", got)
	}
	if fmt.Sprint(paths()) != "[/v1/account_sessions /v2/core/account_links]" {
		t.Fatalf("呼叫的路徑 %v", paths())
	}
}

func TestForgetOwnersClosesTheExternalAccountThenDeletesTheRow(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	gone, kept := f.newStore(t), f.newStore(t)
	goneExternal := f.ensure(t, gone)
	f.ensure(t, kept)
	must(t, f.db.InTx(ctx, func(ctx context.Context) error { return f.module.ForgetOwners(ctx, []ids.StoreID{gone}) }))
	if f.count(t, "SELECT count(*) FROM payment.accounts") != 2 || f.jobs.count(kindPurge) != 1 || len(f.fake.Closes()) != 0 {
		t.Fatal("ForgetOwners 直接刪了列、呼叫了 provider 或沒有排 job")
	}
	if got := f.jobs.storeIDs(t, kindPurge); !slices.Equal(got, []ids.StoreID{gone}) {
		t.Fatalf("清理 job 的擁有者=%v", got)
	}
	must(t, f.module.PurgeAccount(ctx, gone, false))
	if got := f.fake.Closes(); !slices.Equal(got, []string{goneExternal}) {
		t.Fatalf("關閉的外部帳戶=%v，預期只有 %s", got, goneExternal)
	}
	if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1", gone) != 0 || f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1", kept) != 1 {
		t.Fatal("清理刪錯了列")
	}
	if v := f.fake.Violations(); len(v) != 0 {
		t.Fatalf("違反呼叫規則：%v", v)
	}
}

func TestPurgeOfAnAlreadyClosedAccountStillDeletesTheRow(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s := f.newStore(t)
	external := f.ensure(t, s)
	must(t, f.module.PurgeAccount(ctx, s, false))
	f.request(t, s, "again@example.com")
	_, err := f.db.Conn(ctx).Exec(ctx, "UPDATE payment.accounts SET external_account_id = $2, create_called_at = $3, create_completed_at = $3, status = 'ACTION_REQUIRED' WHERE store_id = $1", s, external, f.now)
	must(t, err)
	must(t, f.module.PurgeAccount(ctx, s, false))
	if got := f.fake.Closes(); !slices.Equal(got, []string{external, external}) || f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1", s) != 0 {
		t.Fatalf("關閉=%v，列應該刪掉", got)
	}
}

func TestAFailedCloseKeepsTheRowMarkedExcludedFromPollingAndRetriedByTheSweep(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s := f.newStore(t)
	external := f.ensure(t, s)
	f.fake.Set(external, needsSellerSnapshot)
	boom := errors.New("provider down")
	f.fake.FailClose(boom, boom)
	if err := f.module.PurgeAccount(ctx, s, false); !errors.Is(err, boom) {
		t.Fatalf("暫時性的失敗要回傳給 River 重試：%v", err)
	}
	if a := f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1 AND purge_pending_at IS NOT NULL", s); a != 1 {
		t.Fatal("清理 job 在呼叫 provider 之前就該標記列，暫時性的失敗之後也要在")
	}
	if got := f.jobs.storeIDs(t, kindPurge); slices.Contains(got, s) {
		t.Fatalf("暫時性的失敗由 River 重試，不該由 PurgeAccount 自己排：%v", got)
	}
	must(t, f.module.PurgeAccount(ctx, s, true))
	if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1 AND external_account_id = $2 AND purge_pending_at IS NOT NULL", s, external) != 1 {
		t.Fatal("最後一次失敗後列應該留著並標成等待清理")
	}
	if !bytes.Contains(f.logs.Bytes(), []byte("store_id="+fmt.Sprint(s))) || !bytes.Contains(f.logs.Bytes(), []byte(external)) {
		t.Fatalf("警示 log 沒有 store_id 與外部帳戶 ID：%s", f.logs.String())
	}
	if n := f.count(t, "SELECT count(*) FROM payment.pub_review_items($1) WHERE store_id = $2", f.now, s); n != 0 {
		t.Fatalf("等待清理的列進了後台待辦：%d 項", n)
	}
	before := f.jobs.count(kindSync)
	synced, _, err := f.module.SweepAccounts(ctx)
	must(t, err)
	if synced != 0 || f.jobs.count(kindSync) != before {
		t.Fatalf("等待清理的列被排了同步：synced=%d", synced)
	}
	if got := f.jobs.storeIDs(t, kindPurge); !slices.Equal(got, []ids.StoreID{s}) {
		t.Fatalf("週期掃描沒有重排清理：%v", got)
	}
	if _, fetches, _ := f.fake.Calls(); fetches != 0 {
		t.Fatalf("等待清理的列被讀了 provider：%d 次", fetches)
	}
	if _, err := f.module.RefreshAccount(ctx, s); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("管理員重新整理 err=%v，預期 failed_precondition", err)
	}
	if err := f.module.SyncAccountUnlessFresh(ctx, s); err != nil {
		t.Fatalf("賣家重新整理 err=%v，預期成功且不讀 provider", err)
	}
	if again, err := f.module.SyncAccount(ctx, s); err != nil || again {
		t.Fatalf("同步 job again=%v err=%v", again, err)
	}
	if _, fetches, _ := f.fake.Calls(); fetches != 0 {
		t.Fatalf("重新整理與同步讀了 provider：%d 次", fetches)
	}
	must(t, f.module.PurgeAccount(ctx, s, false))
	if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1", s) != 0 {
		t.Fatal("重排的清理關閉成功後應該刪列")
	}
}

func TestAPermanentCloseRefusalPutsTheRowInTheTerminalStateAndTheSweepStops(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s := f.newStore(t)
	external := f.ensure(t, s)
	f.fake.FailClose(fmt.Errorf("%w：沒有這個帳戶", ErrPermanent))
	must(t, f.module.PurgeAccount(ctx, s, false))
	if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1 AND purge_pending_at IS NOT NULL AND purge_blocked_at = $2 AND purge_blocked_reason LIKE 'provider_refused%'", s, f.now) != 1 {
		t.Fatal("永久拒絕後列應該留著並進終局（時刻是現在、原因以 provider_refused 開頭）")
	}
	a := f.account(t, s)
	if a.PurgeBlockedAt == nil || a.PurgeBlockedReason == nil || a.ExternalAccountID == nil || *a.ExternalAccountID != external {
		t.Fatalf("帳戶 %+v，預期帶終局的時刻與原因、外部 ID 仍在", a)
	}
	if n := f.count(t, "SELECT count(*) FROM payment.pub_review_items($1) WHERE store_id = $2 AND kind = 'PAYMENT_ACCOUNT_PURGE_STUCK' AND start_at = $3", f.now.Add(time.Hour), s, f.now); n != 1 {
		t.Fatalf("終局的列在後台待辦的項目數=%d，預期 1（開始時間是進終局的時刻）", n)
	}
	closes, purges := len(f.fake.Closes()), f.jobs.count(kindPurge)
	synced, _, err := f.module.SweepAccounts(ctx)
	must(t, err)
	if synced != 0 || f.jobs.count(kindPurge) != purges {
		t.Fatalf("週期掃描重排了終局的列：synced=%d 清理 job %d→%d", synced, purges, f.jobs.count(kindPurge))
	}
	f.now = f.now.Add(30 * 24 * time.Hour)
	must(t, f.module.PurgeAccount(ctx, s, true))
	if len(f.fake.Closes()) != closes || f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1", s) != 1 {
		t.Fatalf("終局的列又被清理 job 處理：關閉 %d→%d", closes, len(f.fake.Closes()))
	}
}

func TestAPurgeThatCannotReachTheProviderForSevenDaysEntersTheTerminalState(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	noProvider := NewForTest(Ports{Preservation: preservation.New(preservation.Deps{DB: f.db, Now: func() time.Time { return f.now }}), DB: f.db, Audit: f.audit, Events: f.bus, Jobs: f.jobs, Now: func() time.Time { return f.now }, Logger: slog.Default()})

	called := f.newStore(t)
	f.fake.FailAcquire(errors.New("down"))
	_ = f.module.EnsureAccount(ctx, called, false)
	must(t, noProvider.PurgeAccount(ctx, called, true))
	if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1 AND purge_pending_at IS NOT NULL AND purge_blocked_at IS NULL", called) != 1 {
		t.Fatal("期限內應該留著並標成等待清理、不進終局")
	}
	f.now = f.now.Add(PurgeDeadline).Add(time.Second)
	must(t, noProvider.PurgeAccount(ctx, called, true))
	if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1 AND purge_blocked_at = $2 AND purge_blocked_reason LIKE 'provider_unconfigured%'", called, f.now) != 1 {
		t.Fatal("逾期仍問不到 provider，應該進終局（provider_unconfigured）")
	}

	flaky := f.newStore(t)
	f.ensure(t, flaky)
	boom := errors.New("provider down")
	f.fake.FailClose(boom, boom)
	if err := f.module.PurgeAccount(ctx, flaky, false); !errors.Is(err, boom) {
		t.Fatalf("期限內的暫時性失敗要回傳給 River 重試：%v", err)
	}
	f.now = f.now.Add(PurgeDeadline).Add(time.Second)
	must(t, f.module.PurgeAccount(ctx, flaky, false))
	if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1 AND purge_blocked_at = $2 AND purge_blocked_reason LIKE 'deadline_exceeded%'", flaky, f.now) != 1 {
		t.Fatal("逾期的暫時性失敗應該進終局（deadline_exceeded）")
	}
}

func (f *fixture) calledRow(t *testing.T) (storeID ids.StoreID, providerID string) {
	t.Helper()
	storeID = f.newStore(t)
	f.fake.FailAcquireAfterCreate(errors.New("timeout"))
	if err := f.module.EnsureAccount(context.Background(), storeID, false); err == nil {
		t.Fatal("回應遺失的建立應回錯誤")
	}
	a := f.account(t, storeID)
	if a.ExternalAccountID != nil || f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1 AND create_called_at IS NOT NULL", storeID) != 1 {
		t.Fatalf("呼叫過的列應該有已呼叫時刻、沒有外部 ID：%+v", a)
	}
	ids := f.fake.StoreAccounts(storeID)
	if len(ids) != 1 {
		t.Fatalf("provider 那邊應該已有一個帳戶：ids=%v", ids)
	}
	return storeID, ids[0]
}

func TestPurgeDeletesNeverCalledRowsWithoutAProviderAndKeepsCalledRows(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	noProvider := NewForTest(Ports{Preservation: preservation.New(preservation.Deps{DB: f.db, Now: func() time.Time { return f.now }}), DB: f.db, Audit: f.audit, Events: f.bus, Jobs: f.jobs, Now: func() time.Time { return f.now }, Logger: slog.Default()})

	never := f.newStore(t)
	must(t, noProvider.PurgeAccount(ctx, never, false))
	if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1", never) != 0 {
		t.Fatal("從沒呼叫過的列在沒有 provider 時應該直接刪")
	}
	neverConfigured := f.newStore(t)
	must(t, f.module.PurgeAccount(ctx, neverConfigured, false))
	if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1", neverConfigured) != 0 {
		t.Fatal("從沒呼叫過的列有 provider 時也應該直接刪")
	}
	if ensures, _, _ := f.fake.Calls(); ensures != 0 || len(f.fake.Closes()) != 0 {
		t.Fatalf("直接刪的列不該呼叫 provider：取得 %d 關閉 %v", ensures, f.fake.Closes())
	}

	called, _ := f.calledRow(t)
	must(t, noProvider.PurgeAccount(ctx, called, true))
	if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1 AND purge_pending_at IS NOT NULL", called) != 1 {
		t.Fatal("呼叫過的列在沒有 provider 時不能刪，要留著並標成等待清理")
	}
}

func TestPurgeKeepsRowsOfAnotherProviderAndWithoutAConfiguredProvider(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	other := f.newStore(t)
	f.ensure(t, other)
	_, err := f.db.Conn(ctx).Exec(ctx, "UPDATE payment.accounts SET provider = 'stripe' WHERE store_id = $1", other)
	must(t, err)
	closedBefore := f.fake.Closes()
	must(t, f.module.PurgeAccount(ctx, other, true))
	if got := f.fake.Closes(); !slices.Equal(got, closedBefore) {
		t.Fatalf("別的 provider 的帳戶被關閉：之前=%v 之後=%v", closedBefore, got)
	}
	if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1 AND purge_pending_at IS NOT NULL AND purge_blocked_at IS NULL", other) != 1 {
		t.Fatal("別的 provider 的列應該留著並標成等待清理（期限內不進終局）")
	}
	if !bytes.Contains(f.logs.Bytes(), []byte("level=WARN")) || !bytes.Contains(f.logs.Bytes(), []byte("store_id="+fmt.Sprint(other))) {
		t.Fatalf("沒有警示 log：%s", f.logs.String())
	}
	noProvider := NewForTest(Ports{Preservation: preservation.New(preservation.Deps{DB: f.db, Now: func() time.Time { return f.now }}), DB: f.db, Audit: f.audit, Events: f.bus, Jobs: f.jobs, Now: func() time.Time { return f.now }, Logger: slog.Default()})
	must(t, noProvider.PurgeAccount(ctx, other, true))
	if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1", other) != 1 {
		t.Fatal("沒有設定 provider 時不該刪列")
	}
}

func TestPurgeRetryAfterCloseSucceededButDeleteFailedDoesNotReplayAClosedAccountsKey(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s, providerID := f.calledRow(t)
	_, err := f.db.Conn(ctx).Exec(ctx, `CREATE OR REPLACE FUNCTION payment.test_block_delete() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'delete blocked'; END $$`)
	must(t, err)
	_, err = f.db.Conn(ctx).Exec(ctx, `CREATE TRIGGER test_block_delete BEFORE DELETE ON payment.accounts FOR EACH ROW WHEN (OLD.store_id = '`+s.String()+`') EXECUTE FUNCTION payment.test_block_delete()`)
	must(t, err)
	if err := f.module.PurgeAccount(ctx, s, false); err == nil {
		t.Fatal("刪列被擋，清理應回錯誤")
	}
	if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1 AND external_account_id = $2 AND purge_pending_at IS NOT NULL", s, providerID) != 1 || !slices.Equal(f.fake.Closes(), []string{providerID}) {
		t.Fatalf("關閉之前應該已把外部 ID 存回標記的列：關閉=%v", f.fake.Closes())
	}
	_, err = f.db.Conn(ctx).Exec(ctx, `DROP TRIGGER test_block_delete ON payment.accounts`)
	must(t, err)
	acquires := len(f.fake.AcquireKeys())
	must(t, f.module.PurgeAccount(ctx, s, false))
	if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1", s) != 0 || len(f.fake.AcquireKeys()) != acquires {
		t.Fatalf("重試應該刪列且不再取得帳戶：取得 %d→%d", acquires, len(f.fake.AcquireKeys()))
	}
}

func TestAFailedAcquireKeepsTheMarkedRowWithoutExternalIDAndTheSweepRetriesIt(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s := f.newStore(t)
	f.fake.FailAcquire(errors.New("down"))
	_ = f.module.EnsureAccount(ctx, s, false)
	boom := errors.New("provider down")
	f.fake.FailAcquire(boom, boom)
	if err := f.module.PurgeAccount(ctx, s, false); !errors.Is(err, boom) {
		t.Fatalf("暫時性的失敗要回傳給 River 重試：%v", err)
	}
	must(t, f.module.PurgeAccount(ctx, s, true))
	if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1 AND external_account_id IS NULL AND purge_pending_at IS NOT NULL AND purge_blocked_at IS NULL", s) != 1 {
		t.Fatal("最後一次失敗後沒有外部 ID 的列應該留著並標成等待清理")
	}
	before := f.jobs.count(kindEnsure)
	must(t, f.module.EnsureAccount(ctx, s, false))
	if got := f.fake.Accounts(); got != 0 || f.jobs.count(kindEnsure) != before {
		t.Fatalf("標記的列被建立：帳戶數=%d", got)
	}
	if _, err := f.module.RetryAccountCreate(ctx, admin(actionRetryCreate), s, false); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("標記的列重試建立 err=%v，預期 failed_precondition", err)
	}
	f.now = f.now.Add(24 * time.Hour)
	if _, _, err := f.module.SweepAccounts(ctx); err != nil {
		t.Fatal(err)
	}
	if f.jobs.count(kindEnsure) != before {
		t.Fatal("閒置建立的補排排了標記的列")
	}
	if got := f.jobs.storeIDs(t, kindPurge); !slices.Contains(got, s) {
		t.Fatalf("週期掃描沒有重排沒有外部 ID 的標記列的清理：%v", got)
	}
	must(t, f.module.PurgeAccount(ctx, s, false))
	if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1", s) != 0 {
		t.Fatal("重排的清理成功後應該刪列")
	}
}

func TestARetriedCreateWithAChangedEmailKeepsOneExternalAccount(t *testing.T) {
	t.Parallel()
	f := setup(t)
	s := f.newStore(t)
	f.owners.setEmail(s, "old@example.com")
	f.fake.FailAcquireAfterCreate(errors.New("timeout"))
	_ = f.module.EnsureAccount(context.Background(), s, false)
	f.owners.setEmail(s, "new@example.com")
	f.ensure(t, s)
	if got := f.fake.ConfigureEmails(); !slices.Equal(got, []string{"new@example.com"}) || f.fake.Accounts() != 1 {
		t.Fatalf("信箱=%v 帳戶數=%d", got, f.fake.Accounts())
	}
	if a := f.account(t, s); a.ExternalAccountID == nil || a.Status != StatusActionRequired {
		t.Fatalf("帳戶=%+v", a)
	}
}

func TestPurgeOfARowWhoseAccountWasCreatedButNeverStoredClosesThatAccount(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s, id := f.calledRow(t)
	must(t, f.module.PurgeAccount(ctx, s, false))
	if got := f.fake.Closes(); !slices.Equal(got, []string{id}) || f.fake.Accounts() != 1 || len(f.fake.AcquireKeys()) != 2 {
		t.Fatalf("關閉=%v 帳戶數=%d，預期重送同一把鍵（取得 2 次）並關閉 %s", got, f.fake.Accounts(), id)
	}
	if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1", s) != 0 {
		t.Fatal("列應該已刪除")
	}
}

func TestTheFirstStepIDIsKeptWhenTheSecondStepFailsAndAHalfCreatedRowIsNotOnboardable(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s := f.newStore(t)
	boom := errors.New("configure failed")
	f.fake.FailConfigure(boom)
	if err := f.module.EnsureAccount(ctx, s, false); !errors.Is(err, boom) {
		t.Fatalf("第二步暫時性失敗要回傳給 River 重試：%v", err)
	}
	a := f.account(t, s)
	if a.ExternalAccountID == nil || a.Status != StatusNotCreated || f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1 AND create_called_at IS NOT NULL AND create_completed_at IS NULL", s) != 1 {
		t.Fatalf("第二步失敗後列上應該已有外部 ID、已呼叫時刻、沒有完成時刻：%+v", a)
	}
	external := *a.ExternalAccountID
	if got := f.jobs.storeIDs(t, kindSync); slices.Contains(got, s) {
		t.Fatalf("半建立的列排了同步：%v", got)
	}
	if _, err := f.module.CreateOnboardingSession(ctx, s, "https://r", "https://f", nil); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("半建立的列開通 err=%v，預期 failed_precondition", err)
	}
	if _, err := f.module.RefreshAccount(ctx, s); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("半建立的列重新整理 err=%v，預期 failed_precondition", err)
	}
	if err := f.module.SyncAccountUnlessFresh(ctx, s); err != nil {
		t.Fatalf("賣家重新整理 err=%v，預期成功且不讀 provider", err)
	}
	if again, err := f.module.SyncAccount(ctx, s); err != nil || again {
		t.Fatalf("同步 job again=%v err=%v", again, err)
	}
	f.fake.Set(external, needsSellerSnapshot)
	f.receive(t, "evt_half", external)
	if again, err := f.module.SyncAccount(ctx, s); err != nil || again {
		t.Fatalf("收事件之後同步 job again=%v err=%v", again, err)
	}
	synced, _, err := f.module.SweepAccounts(ctx)
	must(t, err)
	if _, fetches, sessions := f.fake.Calls(); fetches != 0 || sessions != 0 || synced != 0 || f.jobs.count(kindSync) != 0 {
		t.Fatalf("半建立的列被讀或被輪詢：讀取 %d 開通 %d 掃描排入 %d 同步 job %d", fetches, sessions, synced, f.jobs.count(kindSync))
	}
	if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1 AND status = 'NOT_CREATED' AND fetched_at IS NULL", s) != 1 {
		t.Fatal("半建立的列被同步改寫")
	}

	acquires := len(f.fake.AcquireKeys())
	must(t, f.module.EnsureAccount(ctx, s, false))
	done := f.account(t, s)
	if len(f.fake.AcquireKeys()) != acquires || done.ExternalAccountID == nil || *done.ExternalAccountID != external || done.Status != StatusActionRequired || f.fake.Accounts() != 1 {
		t.Fatalf("重試應該沿用已寫入的外部 ID 直接完成第二步：取得 %d→%d %+v", acquires, len(f.fake.AcquireKeys()), done)
	}
	if got := f.jobs.storeIDs(t, kindSync); !slices.Equal(got, []ids.StoreID{s}) {
		t.Fatalf("完成建立後排入的同步 job=%v", got)
	}
}

func TestAFinalSecondStepFailureKeepsTheIDAndRetryResumesAtTheSecondStep(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s := f.newStore(t)
	f.fake.FailConfigure(fmt.Errorf("%w：拒絕", ErrPermanent))
	must(t, f.module.EnsureAccount(ctx, s, false))
	a := f.account(t, s)
	if a.ExternalAccountID == nil || a.CreateFailedAt == nil || a.Status != StatusNotCreated {
		t.Fatalf("帳戶=%+v，預期外部 ID 仍在、記下建立失敗", a)
	}
	if n := f.count(t, "SELECT count(*) FROM payment.pub_review_items($1) WHERE store_id = $2 AND kind = 'PAYMENT_ACCOUNT_CREATE_FAILED'", f.now, s); n != 1 {
		t.Fatalf("建立失敗的待辦項目數=%d", n)
	}
	acquires := len(f.fake.AcquireKeys())
	_, err := f.module.RetryAccountCreate(ctx, admin(actionRetryCreate), s, false)
	must(t, err)
	must(t, f.module.EnsureAccount(ctx, s, false))
	if len(f.fake.AcquireKeys()) != acquires || f.account(t, s).Status != StatusActionRequired || f.fake.Accounts() != 1 {
		t.Fatalf("管理員重試之後應該從第二步接續：取得 %d→%d", acquires, len(f.fake.AcquireKeys()))
	}
}

func TestAdminRetryPurgeAndDeleteMappingActOnlyOnTheTerminalStateAndLeaveARecord(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s := f.newStore(t)
	f.ensure(t, s)
	if _, err := f.module.RetryAccountPurge(ctx, admin(actionRetryPurge), s); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("非終局的重試關閉 err=%v，預期 failed_precondition", err)
	}
	if err := f.module.DeleteAccountMapping(ctx, admin(actionDeleteMapping), s); apperr.KindOf(err) != apperr.KindFailedPrecondition || f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1", s) != 1 {
		t.Fatalf("非終局的刪除對應 err=%v，預期 failed_precondition 且列還在", err)
	}
	f.fake.FailClose(fmt.Errorf("%w：拒絕", ErrPermanent))
	must(t, f.module.PurgeAccount(ctx, s, false))
	if f.account(t, s).PurgeBlockedAt == nil {
		t.Fatal("應該進終局")
	}

	f.now = f.now.Add(3 * 24 * time.Hour)
	purges := f.jobs.count(kindPurge)
	a, err := f.module.RetryAccountPurge(ctx, admin(actionRetryPurge), s)
	must(t, err)
	if a.PurgeBlockedAt != nil || f.jobs.count(kindPurge) != purges+1 || f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1 AND purge_pending_at = $2", s, f.now) != 1 {
		t.Fatalf("重試關閉應清除終局、重設等待清理的時刻、排入清理：%+v", a)
	}
	must(t, f.module.PurgeAccount(ctx, s, false))
	if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1", s) != 0 {
		t.Fatal("重試關閉成功後應該刪列")
	}

	s2 := f.newStore(t)
	external2 := f.ensure(t, s2)
	f.fake.FailClose(fmt.Errorf("%w：拒絕", ErrPermanent))
	must(t, f.module.PurgeAccount(ctx, s2, false))
	closes := len(f.fake.Closes())
	f.now = f.now.Add(time.Hour)
	must(t, f.module.DeleteAccountMapping(ctx, admin(actionDeleteMapping), s2))
	if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1", s2) != 0 || len(f.fake.Closes()) != closes {
		t.Fatalf("刪除對應應該刪列且不呼叫 provider：關閉 %d→%d", closes, len(f.fake.Closes()))
	}
	got, err := f.audit.List(ctx, adminaudit.Filter{Action: actionDeleteMapping})
	must(t, err)
	if len(got) != 1 || got[0].TargetType != "payment_account" || got[0].TargetID != fmt.Sprint(s2) || got[0].AdminID != idfixture.Admin(7) || !got[0].OccurredAt.Equal(f.now) {
		t.Fatalf("紀錄=%+v，預期對象 payment_account/%s、管理員 7、時間 %s", got, s2, f.now)
	}
	var detail map[string]any
	must(t, json.Unmarshal(got[0].Detail, &detail))
	if detail["provider"] != FakeName || detail["external_account_id"] != external2 || detail["blocked_reason"] != "provider_refused" {
		t.Fatalf("detail=%v，預期 provider、外部 ID %s、終局原因代碼（不含金流商的說明）", detail, external2)
	}
	if other, _ := f.audit.List(ctx, adminaudit.Filter{TargetType: "payment_account", TargetID: fmt.Sprint(s), Action: actionDeleteMapping}); len(other) != 0 {
		t.Fatalf("別家店的紀錄不該出現：%+v", other)
	}
	if err := f.module.DeleteAccountMapping(ctx, admin(actionDeleteMapping), s2); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("列已刪的再刪除對應 err=%v，預期 not_found", err)
	}
}

func TestForgottenOwnersEventsArePurgedAfterRetention(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s := f.newStore(t)
	external := f.ensure(t, s)
	f.receive(t, "evt_forgotten", external)
	if f.processed(t, "evt_forgotten") {
		t.Fatal("事件在清理前就已處理")
	}
	must(t, f.module.PurgeAccount(ctx, s, false))
	if !f.processed(t, "evt_forgotten") {
		t.Fatal("清理沒有把事件標為已處理")
	}
	f.now = f.now.Add(EventRetention + time.Hour)
	_, err := f.inbox.Purge(ctx)
	must(t, err)
	if n := f.count(t, "SELECT count(*) FROM inbox.events WHERE event_id = 'evt_forgotten'"); n != 0 {
		t.Fatalf("過了保存期仍留著 %d 列", n)
	}
}

func TestAnOlderReadNeverOverwritesANewerCommittedRead(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s := f.newStore(t)
	external := f.ensure(t, s)
	f.fake.Set(external, needsSellerSnapshot)
	f.receive(t, "evt_before_both_reads", external)
	f.now = f.now.Add(time.Second)
	older, newer := f.now, f.now.Add(time.Minute)
	f.fake.OnFetch = func() {
		f.now = newer
		f.fake.Set(external, enabledSnapshot)
		again, err := f.module.SyncAccount(ctx, s)
		must(t, err)
		if again {
			t.Error("較晚開始的讀取沒有事件卻要求再跑一輪")
		}
		f.fake.Set(external, needsSellerSnapshot)
	}
	again, err := f.module.SyncAccount(ctx, s)
	must(t, err)
	if again {
		t.Fatal("被擋下的讀取要求再跑一輪")
	}
	got := f.account(t, s)
	if got.Status != StatusEnabled || !got.TransfersActive || got.FetchedAt == nil || !got.FetchedAt.Equal(newer) {
		t.Fatalf("較舊的快照覆蓋了較新的：status=%s transfers=%v fetched=%v，要 ENABLED 與 %v", got.Status, got.TransfersActive, got.FetchedAt, newer)
	}
	if len(f.changes) != 1 || !f.changes[0].TransfersActive {
		t.Fatalf("PayoutAccountChanged 共 %d 次：%+v，要只有較晚開始的那一次", len(f.changes), f.changes)
	}
	if !f.processed(t, "evt_before_both_reads") {
		t.Fatal("較晚開始的讀取沒有標記讀取之前收到的事件")
	}
	if older.After(newer) || older.Equal(newer) {
		t.Fatal("測試的兩個讀取開始時間沒有先後")
	}
}

func TestARejectedSyncDoesNotMarkEventsOrPublish(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s := f.newStore(t)
	external := f.ensure(t, s)
	f.set(t, s, enabledSnapshot)
	stored := *f.account(t, s).FetchedAt
	published := len(f.changes)

	f.now = stored.Add(-time.Minute)
	f.receive(t, "evt_older_read", external)
	f.now = stored.Add(-time.Second)
	f.fake.Set(external, needsSellerSnapshot)
	again, err := f.module.SyncAccount(ctx, s)
	must(t, err)
	if !again {
		t.Fatal("被擋下的同步沒有回報還有未處理的事件（唯讀的 RoutePending），較晚才到的事件要等輪詢")
	}
	got := f.account(t, s)
	if got.Status != StatusEnabled || got.FetchedAt == nil || !got.FetchedAt.Equal(stored) {
		t.Fatalf("被擋下的同步改了快取：status=%s fetched=%v", got.Status, got.FetchedAt)
	}
	if len(f.changes) != published {
		t.Fatalf("被擋下的同步發布了 PayoutAccountChanged：%d → %d", published, len(f.changes))
	}
	if f.processed(t, "evt_older_read") {
		t.Fatal("被擋下的同步把事件標為已處理")
	}

	f.now = stored
	_, err = f.module.SyncAccount(ctx, s)
	must(t, err)
	got = f.account(t, s)
	if got.Status != StatusActionRequired || len(f.changes) != published+1 || !f.processed(t, "evt_older_read") {
		t.Fatalf("讀取開始時間等於 fetched_at 時沒有寫入：status=%s changes=%d processed=%v", got.Status, len(f.changes), f.processed(t, "evt_older_read"))
	}
}

func TestSellerTriggeredRereadIsDebouncedAndFailsLoudly(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s := f.newStore(t)
	f.set(t, s, needsSellerSnapshot)
	_, base, _ := f.fake.Calls()
	external := *f.account(t, s).ExternalAccountID
	fetches := func() int { _, n, _ := f.fake.Calls(); return n - base }

	f.now = f.now.Add(account.ReadDebounce - time.Second)
	f.fake.Set(external, enabledSnapshot)
	must(t, f.module.SyncAccountUnlessFresh(ctx, s))
	if n := fetches(); n != 0 {
		t.Fatalf("窗內向 provider 讀了 %d 次，要 0 次", n)
	}
	if got := f.account(t, s); got.Status == StatusEnabled {
		t.Fatal("窗內的重讀改了快取")
	}

	f.now = f.now.Add(time.Second)
	must(t, f.module.SyncAccountUnlessFresh(ctx, s))
	if n := fetches(); n != 1 {
		t.Fatalf("滿窗後向 provider 讀了 %d 次，要 1 次", n)
	}
	if got := f.account(t, s); got.Status != StatusEnabled {
		t.Fatalf("滿窗後的重讀沒有寫入快取：%s", got.Status)
	}
	must(t, f.module.SyncAccountUnlessFresh(ctx, s))
	if n := fetches(); n != 1 {
		t.Fatalf("成功之後立刻重試又讀了 provider，共 %d 次", n)
	}

	f.now = f.now.Add(account.ReadDebounce)
	f.fake.FailFetch(errors.New("provider 逾時"))
	if err := f.module.SyncAccountUnlessFresh(ctx, s); apperr.KindOf(err) != apperr.KindUnavailable {
		t.Fatalf("暫時性失敗是 %v，要 Unavailable", err)
	}
	if n := fetches(); n != 2 {
		t.Fatalf("失敗的重讀共讀了 %d 次，要 2 次", n)
	}
	f.now = f.now.Add(4 * time.Second)
	err := f.module.SyncAccountUnlessFresh(ctx, s)
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind() != apperr.KindResourceExhausted || ae.RetryAfter != account.ReadDebounce-4*time.Second {
		t.Fatalf("失敗後窗內的重試是 %v，要帶剩餘 %v 的 ResourceExhausted", err, account.ReadDebounce-4*time.Second)
	}
	if n := fetches(); n != 2 {
		t.Fatalf("失敗的那次沒有占名額：窗內又讀了，共 %d 次", n)
	}

	f.now = f.now.Add(account.ReadDebounce)
	f.fake.FailFetch(fmt.Errorf("%w：外部帳戶不存在", ErrPermanent))
	if err := f.module.SyncAccountUnlessFresh(ctx, s); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("永久失敗是 %v，要 FailedPrecondition", err)
	}

	must(t, f.module.SyncAccountUnlessFresh(ctx, f.newStore(t)))
}

func TestAdminRefreshRereadsSynchronouslyThroughTheSellerPath(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s := f.newStore(t)
	f.set(t, s, needsSellerSnapshot)
	_, base, _ := f.fake.Calls()
	external := *f.account(t, s).ExternalAccountID
	fetches := func() int { _, n, _ := f.fake.Calls(); return n - base }

	f.now = f.now.Add(account.ReadDebounce)
	f.fake.Set(external, enabledSnapshot)
	got, err := f.module.RefreshAccount(ctx, s)
	must(t, err)
	if n := fetches(); n != 1 {
		t.Fatalf("管理員重新整理向 provider 讀了 %d 次，要 1 次", n)
	}
	if got.Status != StatusEnabled || got.FetchedAt == nil || !got.FetchedAt.Equal(f.now) {
		t.Fatalf("回傳的不是重讀後的帳戶：status=%s fetched=%v", got.Status, got.FetchedAt)
	}
	if cached := f.account(t, s); cached.Status != got.Status {
		t.Fatalf("回傳的帳戶與快取不一致：%s / %s", got.Status, cached.Status)
	}

	must(t, f.module.SyncAccountUnlessFresh(ctx, s))
	if n := fetches(); n != 1 {
		t.Fatalf("管理員剛讀完，窗內賣家重讀又讀了 provider，共 %d 次", n)
	}

	f.now = f.now.Add(account.ReadDebounce)
	must(t, f.module.SyncAccountUnlessFresh(ctx, s))
	if _, err := f.module.RefreshAccount(ctx, s); err != nil {
		t.Fatalf("賣家剛讀完，窗內管理員重新整理 err=%v，預期成功", err)
	}
	if n := fetches(); n != 2 {
		t.Fatalf("賣家剛讀完，窗內管理員重新整理又讀了 provider，共 %d 次", n)
	}

	f.now = f.now.Add(account.ReadDebounce)
	f.fake.FailFetch(errors.New("provider 逾時"))
	if _, err := f.module.RefreshAccount(ctx, s); apperr.KindOf(err) != apperr.KindUnavailable {
		t.Fatalf("暫時性失敗是 %v，要 Unavailable", err)
	}
	f.now = f.now.Add(4 * time.Second)
	_, err = f.module.RefreshAccount(ctx, s)
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind() != apperr.KindResourceExhausted || ae.RetryAfter != account.ReadDebounce-4*time.Second {
		t.Fatalf("失敗後窗內的重試是 %v，要帶剩餘 %v 的 ResourceExhausted", err, account.ReadDebounce-4*time.Second)
	}
	if n := fetches(); n != 3 {
		t.Fatalf("失敗的那次沒有占名額：窗內又讀了，共 %d 次", n)
	}

	if _, err := f.module.RefreshAccount(ctx, f.newStore(t)); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("還沒有外部帳戶：%v，要 FailedPrecondition", err)
	}
	if _, err := f.module.RefreshAccount(ctx, idfixture.OffsetStore(s, int64(100000))); apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatalf("沒有帳戶列：%v，要 NotFound", err)
	}
}

func TestConcurrentSellerRefreshesReadTheProviderOnce(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s := f.newStore(t)
	external := f.ensure(t, s)
	f.fake.Set(external, needsSellerSnapshot)
	_, base, _ := f.fake.Calls()
	var inner error
	f.fake.OnFetch = func() { inner = f.module.SyncAccountUnlessFresh(ctx, s) }
	must(t, f.module.SyncAccountUnlessFresh(ctx, s))
	var ae *apperr.Error
	if !errors.As(inner, &ae) || ae.Kind() != apperr.KindResourceExhausted || ae.RetryAfter != account.ReadDebounce {
		t.Fatalf("進行中的讀取旁的第二個重讀是 %v，要帶 %v 的 ResourceExhausted", inner, account.ReadDebounce)
	}
	if _, n, _ := f.fake.Calls(); n-base != 1 {
		t.Fatalf("並行的兩個賣家重讀共讀了 %d 次，要 1 次", n-base)
	}
	if got := f.account(t, s); got.Status != StatusActionRequired {
		t.Fatalf("搶到名額的那次沒有寫入快取：%s", got.Status)
	}
}

func TestASellerRefreshRejectedByTheGuardQueuesASyncForLaterEvents(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s := f.newStore(t)
	external := f.ensure(t, s)
	f.fake.Set(external, needsSellerSnapshot)
	f.now = f.now.Add(time.Second)
	newer := f.now.Add(time.Minute)
	f.fake.OnFetch = func() {
		f.now = newer
		f.fake.Set(external, enabledSnapshot)
		_, err := f.module.SyncAccount(ctx, s)
		must(t, err)
		f.fake.Set(external, needsSellerSnapshot)
		f.now = newer.Add(time.Second)
		f.receive(t, "evt_after_newer_read", external)
	}
	syncs := len(f.jobs.storeIDs(t, kindSync))
	must(t, f.module.SyncAccountUnlessFresh(ctx, s))
	if got := f.account(t, s); got.Status != StatusEnabled || got.FetchedAt == nil || !got.FetchedAt.Equal(newer) {
		t.Fatalf("被擋下的賣家重讀改了快取：status=%s fetched=%v", got.Status, got.FetchedAt)
	}
	if f.processed(t, "evt_after_newer_read") {
		t.Fatal("被擋下的重讀把較晚到的事件標為已處理")
	}
	if got := len(f.jobs.storeIDs(t, kindSync)) - syncs; got != 2 {
		t.Fatalf("排入 %d 個同步 job，要 2 個（事件 handler 一個、賣家路徑的 again 一個）", got)
	}
	if f.jobs.outsideTx() {
		t.Fatal("有 job 在 transaction 外排入")
	}
}

func TestRequestOnAPurgePendingRowFailsWithoutTouchingIt(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s := f.newStore(t)
	f.request(t, s, "owner@example.com")
	_, err := f.db.Conn(ctx).Exec(ctx, "UPDATE payment.accounts SET purge_pending_at = $2 WHERE store_id = $1", s, f.now)
	must(t, err)
	before := f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1 AND purge_pending_at = $2 AND provider = 'fake'", s, f.now)
	ensures := len(f.jobs.storeIDs(t, kindEnsure))
	err = f.db.InTx(ctx, func(ctx context.Context) error {
		return f.module.RequestAccount(ctx, s, ownerAccountOf(s), f.now.Add(time.Hour))
	})
	if apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("err=%v，預期 FailedPrecondition", err)
	}
	if got := len(f.jobs.storeIDs(t, kindEnsure)); got != ensures {
		t.Fatalf("建立 job 從 %d 變成 %d", ensures, got)
	}
	if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1 AND purge_pending_at = $2 AND provider = 'fake'", s, f.now) != before || before != 1 {
		t.Fatal("既有列被改動")
	}
}

func TestSweepWithoutAProviderRequeuesPurgeAndTheRowReachesTheTerminalStateAfterTheDeadline(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	noProvider := NewForTest(Ports{Preservation: preservation.New(preservation.Deps{DB: f.db, Now: func() time.Time { return f.now }}), DB: f.db, Audit: f.audit, Events: f.bus, Jobs: f.jobs, Identity: f.owners, Now: func() time.Time { return f.now }, Logger: slog.Default()})

	called := f.newStore(t)
	f.fake.FailAcquire(errors.New("down"))
	_ = f.module.EnsureAccount(ctx, called, false)
	must(t, noProvider.PurgeAccount(ctx, called, true))
	healthy := f.newStore(t)
	f.set(t, healthy, needsSellerSnapshot)
	creating := f.newStore(t)

	runQueuedPurges := func() {
		t.Helper()
		queued := f.jobs.storeIDs(t, kindPurge)
		f.jobs.mu.Lock()
		f.jobs.args, f.jobs.opts = nil, nil
		f.jobs.out = nil
		f.jobs.mu.Unlock()
		for _, id := range queued {
			must(t, noProvider.PurgeAccount(ctx, id, true))
		}
	}
	syncsBefore, ensuresBefore := f.jobs.count(kindSync), f.jobs.count(kindEnsure)
	synced, ensured, err := noProvider.SweepAccounts(ctx)
	must(t, err)
	queued := f.jobs.storeIDs(t, kindPurge)
	slices.SortFunc(queued, ids.StoreID.Compare)
	if synced != 0 || ensured != 0 || f.jobs.count(kindSync) != syncsBefore || f.jobs.count(kindEnsure) != ensuresBefore || !slices.Equal(queued, []ids.StoreID{called}) {
		t.Fatalf("沒有 provider 的掃描：同步 %d 建立 %d 清理 job=%v，預期不排同步與建立（%s 與 %s 這兩家有同步或建立可排）、只重排清理 %s", synced, ensured, queued, healthy, creating, called)
	}
	runQueuedPurges()
	if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1 AND purge_pending_at IS NOT NULL AND purge_blocked_at IS NULL", called) != 1 {
		t.Fatal("期限內列應該留著、還沒進終局")
	}

	f.now = f.now.Add(PurgeDeadline).Add(time.Second)
	_, _, err = noProvider.SweepAccounts(ctx)
	must(t, err)
	if got := f.jobs.storeIDs(t, kindPurge); !slices.Contains(got, called) {
		t.Fatalf("逾期後掃描仍要重排清理：%v", got)
	}
	runQueuedPurges()
	if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1 AND purge_blocked_at = $2 AND purge_blocked_reason LIKE 'provider_unconfigured%'", called, f.now) != 1 {
		t.Fatal("逾期後經掃描重排的清理應該把呼叫過的列送進終局（provider_unconfigured）")
	}
	if n := f.count(t, "SELECT count(*) FROM payment.pub_review_items($1) WHERE store_id = $2 AND kind = 'PAYMENT_ACCOUNT_PURGE_STUCK'", f.now.Add(time.Hour), called); n != 1 {
		t.Fatalf("終局的列在後台待辦的項目數=%d，預期 1", n)
	}
}

func TestSyncOfAnAccountClosedAtTheProviderIsDisabledWithTheClosedReasonAndNeverPolledAgain(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s := f.newStore(t)
	f.set(t, s, enabledSnapshot)
	external := *f.account(t, s).ExternalAccountID
	f.fake.Set(external, Snapshot{Closed: true})
	f.changes = nil
	again, err := f.module.SyncAccount(ctx, s)
	must(t, err)
	a := f.account(t, s)
	if again || a.Status != StatusDisabled || a.StatusReason == nil || *a.StatusReason != ReasonClosed || a.TransfersActive || a.PayoutsActive {
		t.Fatalf("again=%v 帳戶=%+v，預期 DISABLED、原因 closed、能力關閉", again, a)
	}
	if len(f.changes) != 1 || f.changes[0].TransfersActive {
		t.Fatalf("發布的變更=%+v，預期一筆 TransfersActive=false", f.changes)
	}
	_, fetches, _ := f.fake.Calls()
	f.jobs.mu.Lock()
	f.jobs.args, f.jobs.out = nil, nil
	f.jobs.mu.Unlock()
	synced, _, err := f.module.SweepAccounts(ctx)
	must(t, err)
	if synced != 0 || f.jobs.count(kindSync) != 0 {
		t.Fatalf("已關閉的帳戶被輪詢排了同步：synced=%d", synced)
	}
	if _, after, _ := f.fake.Calls(); after != fetches {
		t.Fatalf("掃描讀了 provider：%d→%d", fetches, after)
	}
}

func TestAnEventForAHalfCreatedRowEnqueuesNoSyncAndIsMarkedProcessed(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s := f.newStore(t)
	boom := errors.New("configure failed")
	f.fake.FailConfigure(boom)
	if err := f.module.EnsureAccount(ctx, s, false); !errors.Is(err, boom) {
		t.Fatalf("err=%v", err)
	}
	external := *f.account(t, s).ExternalAccountID
	f.receive(t, "evt_half_row", external)
	if !f.processed(t, "evt_half_row") || f.jobs.count(kindSync) != 0 {
		t.Fatalf("processed=%v 同步 job=%d，預期事件已處理且沒有同步", f.processed(t, "evt_half_row"), f.jobs.count(kindSync))
	}
}

type cancelOnClose struct {
	*paymenttest.Fake
	cancel context.CancelFunc
}

func (c *cancelOnClose) CloseAccount(ctx context.Context, externalID string) error {
	c.cancel()
	return ctx.Err()
}

func TestAJobCancelledPastTheDeadlineIsNotRecordedAsDeadlineExceeded(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s := f.newStore(t)
	f.ensure(t, s)
	boom := errors.New("provider down")
	f.fake.FailClose(boom)
	if err := f.module.PurgeAccount(ctx, s, false); !errors.Is(err, boom) {
		t.Fatalf("err=%v", err)
	}
	f.now = f.now.Add(PurgeDeadline).Add(time.Second)
	jobCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	log := slog.New(slog.NewTextHandler(&f.logs, nil))
	clock := func() time.Time { return f.now }
	m := NewForTest(Ports{Preservation: preservation.New(preservation.Deps{DB: f.db, Now: clock}), DB: f.db, Audit: f.audit, Events: f.bus, Jobs: f.jobs, Inbox: inbox.New(inbox.Deps{DB: f.db, Jobs: f.jobs, Now: clock, Logger: log}), Provider: &cancelOnClose{Fake: f.fake, cancel: cancel}, Identity: f.owners, Now: clock, Logger: log})
	if err := m.PurgeAccount(jobCtx, s, false); !errors.Is(err, context.Canceled) {
		t.Fatalf("err=%v，預期回傳取消的錯誤給 River 重試", err)
	}
	if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1 AND purge_blocked_at IS NULL", s) != 1 {
		t.Fatal("job 自己被取消不能進終局")
	}
}

func TestSweepResolvesACalledRowWithoutAnIDForANonOperatingOwnerWithTheSameKey(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s, id := f.calledRow(t)
	key := f.key(t, s)
	f.markClosed(t, s)
	f.now = f.now.Add(createIdleForTest)
	if _, _, err := f.module.SweepAccounts(ctx); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(f.jobs.storeIDs(t, kindResolve), s) {
		t.Fatalf("週期掃描沒有為結果不明的列排了結 job：%v", f.jobs.storeIDs(t, kindResolve))
	}
	must(t, f.module.ResolveUnresolvedAccount(ctx, s, false))
	a := f.account(t, s)
	if a.ExternalAccountID == nil || *a.ExternalAccountID != id || f.fake.Accounts() != 1 || f.key(t, s) != key || a.Status != StatusNotCreated {
		t.Fatalf("了結後=%+v 帳戶數=%d，預期取回 %s、同一把鍵、仍是未建立", a, f.fake.Accounts(), id)
	}
	if keys := f.fake.AcquireKeys(); len(keys) != 2 || keys[0] != keys[1] || keys[0] != key {
		t.Fatalf("重送的冪等鍵=%v", keys)
	}
	before := f.jobs.count(kindResolve)
	if _, _, err := f.module.SweepAccounts(ctx); err != nil {
		t.Fatal(err)
	}
	if f.jobs.count(kindResolve) != before {
		t.Fatal("已取回外部 ID 的列又被排了結")
	}
}

func TestSweepResolvesAFailedCreateRowWithinTheWindowAndATransientFailureLeavesItForTheNextSweep(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s, id := f.calledRow(t)
	boom := errors.New("provider down")
	f.fake.FailAcquire(boom)
	must(t, f.module.EnsureAccount(ctx, s, true))
	if f.account(t, s).CreateFailedAt == nil {
		t.Fatal("最後一次嘗試失敗後應該記建立失敗")
	}
	f.now = f.now.Add(createIdleForTest)
	f.fake.FailAcquire(boom, boom)
	if err := f.module.ResolveUnresolvedAccount(ctx, s, false); !errors.Is(err, boom) {
		t.Fatalf("暫時性失敗要回傳給 River 重試：%v", err)
	}
	must(t, f.module.ResolveUnresolvedAccount(ctx, s, true))
	if a := f.account(t, s); a.ExternalAccountID != nil {
		t.Fatalf("失敗時不該有外部 ID：%+v", a)
	}
	if _, _, err := f.module.SweepAccounts(ctx); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(f.jobs.storeIDs(t, kindResolve), s) {
		t.Fatal("建立失敗但還在期限內的列沒有被排了結")
	}
	must(t, f.module.ResolveUnresolvedAccount(ctx, s, false))
	if a := f.account(t, s); a.ExternalAccountID == nil || *a.ExternalAccountID != id || a.CreateFailedAt == nil {
		t.Fatalf("了結後=%+v，預期取回 %s、仍在建立失敗的待辦", a, id)
	}
}

func TestSweepResolvesAPurgePendingRowThroughThePurgeJob(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s, id := f.calledRow(t)
	boom := errors.New("provider down")
	f.fake.FailAcquire(boom)
	must(t, f.module.PurgeAccount(ctx, s, true))
	if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1 AND purge_pending_at IS NOT NULL AND external_account_id IS NULL", s) != 1 {
		t.Fatal("清理失敗後列應該標成等待清理、沒有外部 ID")
	}
	f.now = f.now.Add(createIdleForTest)
	if _, _, err := f.module.SweepAccounts(ctx); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(f.jobs.storeIDs(t, kindPurge), s) {
		t.Fatal("掃描沒有為等待清理的列重排清理")
	}
	must(t, f.module.PurgeAccount(ctx, s, false))
	if got := f.fake.Closes(); !slices.Equal(got, []string{id}) || f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1", s) != 0 {
		t.Fatalf("關閉=%v，預期取回 %s 後關閉並刪列", got, id)
	}
}

func TestAnUnresolvedCreatePast7DaysReachesTheTerminalStateAndNothingIsEverReplayedPastTheRetention(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	create, _ := f.calledRow(t)
	purge, _ := f.calledRow(t)
	acquires := len(f.fake.AcquireKeys())
	closes := len(f.fake.Closes())
	f.now = f.now.Add(UnresolvedDeadline).Add(time.Hour)
	if _, _, err := f.module.SweepAccounts(ctx); err != nil {
		t.Fatal(err)
	}
	must(t, f.module.ResolveUnresolvedAccount(ctx, create, false))
	must(t, f.module.PurgeAccount(ctx, purge, false))
	a := f.account(t, create)
	if a.CreateFailedAt == nil || !a.CreateFailedAt.Equal(f.now) || a.CreateUnresolved || a.ExternalAccountID != nil {
		t.Fatalf("非清理的列=%+v，預期進建立失敗；還在冪等鍵保存期內，所以 create_unresolved 為假", a)
	}
	var blocked bool
	var reason string
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT purge_blocked_at IS NOT NULL, COALESCE(purge_blocked_reason, '') FROM payment.accounts WHERE store_id = $1", purge).Scan(&blocked, &reason))
	if !blocked || !strings.HasPrefix(reason, "unresolved_creation") {
		t.Fatalf("清理的列 blocked=%v reason=%q", blocked, reason)
	}
	kinds := map[ids.StoreID]string{}
	for _, r := range f.reviewItems(t, f.now) {
		kinds[r.storeID] = r.kind
	}
	if kinds[create] != "PAYMENT_ACCOUNT_CREATE_FAILED" || kinds[purge] != "PAYMENT_ACCOUNT_PURGE_STUCK" {
		t.Fatalf("待辦=%v", kinds)
	}
	for _, advance := range []time.Duration{time.Hour, IdempotencyRetention} {
		f.now = f.now.Add(advance)
		if _, _, err := f.module.SweepAccounts(ctx); err != nil {
			t.Fatal(err)
		}
		must(t, f.module.ResolveUnresolvedAccount(ctx, create, false))
		must(t, f.module.EnsureAccount(ctx, create, false))
		must(t, f.module.PurgeAccount(ctx, purge, false))
	}
	if got := len(f.fake.AcquireKeys()); got != acquires || len(f.fake.Closes()) != closes {
		t.Fatalf("逾期之後 provider 又被呼叫：取得 %d→%d 關閉 %d→%d", acquires, got, closes, len(f.fake.Closes()))
	}
	if a := f.account(t, create); a.ExternalAccountID != nil || !a.CreateUnresolved {
		t.Fatalf("逾期的列=%+v，預期沒有外部 ID，且超過冪等鍵保存期後 create_unresolved 為真", a)
	}
	if _, err := f.module.RetryAccountPurge(ctx, admin(actionRetryPurge), purge); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("結果不明的終局重試關閉 err=%v，預期 failed_precondition", err)
	}
}

func TestBlockingAPurgeDoesNotBlockARowWhoseExternalIDWasStoredAfterItWasRead(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s, id := f.calledRow(t)
	f.now = f.now.Add(UnresolvedDeadline).Add(time.Hour)
	if _, err := f.db.Conn(ctx).Exec(ctx, "UPDATE payment.accounts SET purge_pending_at = $2 WHERE store_id = $1", s, f.now); err != nil {
		t.Fatal(err)
	}
	calls := 0
	f.onNow = func() {
		if calls++; calls != 3 {
			return
		}
		writeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		if _, err := f.db.Pool().Exec(writeCtx, "UPDATE payment.accounts SET external_account_id = $2 WHERE store_id = $1", s, id); err != nil {
			t.Error(err)
		}
	}
	err := f.module.PurgeAccount(ctx, s, false)
	f.onNow = nil
	if err == nil {
		t.Fatal("鎖外判成結果不明、鎖內發現已有外部 ID 的清理沒有回錯誤讓 job 重試")
	}
	var blocked bool
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT purge_blocked_at IS NOT NULL FROM payment.accounts WHERE store_id = $1", s).Scan(&blocked))
	if blocked {
		t.Fatal("剛取回外部 ID 的列被封鎖成 unresolved_creation")
	}
	must(t, f.module.PurgeAccount(ctx, s, false))
	if got := f.fake.Closes(); !slices.Equal(got, []string{id}) || f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1", s) != 0 {
		t.Fatalf("重試後 closes=%v，預期關閉 %s 並刪列", got, id)
	}
}

func TestAPurgeThatWaitedForTheRowLockClosesTheExternalAccountStoredMeanwhile(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s, id := f.calledRow(t)
	f.now = f.now.Add(UnresolvedDeadline).Add(time.Hour)
	if _, err := f.db.Conn(ctx).Exec(ctx, "UPDATE payment.accounts SET purge_pending_at = $2 WHERE store_id = $1", s, f.now); err != nil {
		t.Fatal(err)
	}
	purged := make(chan error, 1)
	must(t, f.db.InTx(ctx, func(txCtx context.Context) error {
		conn := f.db.Conn(txCtx)
		if _, err := conn.Exec(txCtx, "SELECT 1 FROM payment.accounts WHERE store_id = $1 FOR UPDATE", s); err != nil {
			return err
		}
		go func() { purged <- f.module.PurgeAccount(ctx, s, false) }()
		deadline := time.Now().Add(10 * time.Second)
		for {
			var waiting int
			if err := conn.QueryRow(txCtx, "SELECT count(*) FROM pg_locks WHERE NOT granted AND pg_backend_pid() = ANY(pg_blocking_pids(pid))").Scan(&waiting); err != nil {
				return err
			}
			if waiting > 0 {
				break
			}
			if time.Now().After(deadline) {
				t.Error("清理沒有在等列鎖")
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
		_, err := conn.Exec(txCtx, "UPDATE payment.accounts SET external_account_id = $2 WHERE store_id = $1", s, id)
		return err
	}))
	must(t, <-purged)
	if got := f.fake.Closes(); !slices.Equal(got, []string{id}) || f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1", s) != 0 {
		t.Fatalf("closes=%v，預期同一次清理就關閉 %s 並刪列", got, id)
	}
}

func TestRetryCreateWithinTheKeyRetentionReplaysTheSameKeyWithoutAcknowledgement(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s, id := f.calledRow(t)
	key := f.key(t, s)
	var called time.Time
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT create_called_at FROM payment.accounts WHERE store_id = $1", s).Scan(&called))
	f.now = f.now.Add(UnresolvedDeadline).Add(time.Hour)
	must(t, f.module.ResolveUnresolvedAccount(ctx, s, false))
	if a := f.account(t, s); a.CreateFailedAt == nil || a.CreateUnresolved {
		t.Fatalf("7 天後=%+v，預期建立失敗、還在冪等鍵保存期內所以不是 create_unresolved", a)
	}
	resolves, ensures := f.jobs.count(kindResolve), f.jobs.count(kindEnsure)
	retried, err := f.module.RetryAccountCreate(ctx, admin(actionRetryCreate), s, false)
	must(t, err)
	if f.key(t, s) != key || retried.CreateFailedAt == nil || f.jobs.count(kindResolve) != resolves+1 || f.jobs.count(kindEnsure) != ensures {
		t.Fatalf("重試後=%+v 鍵變了=%v：預期同一把鍵、仍是建立失敗、只排了重送 job", retried, f.key(t, s) != key)
	}
	f.now = f.now.Add(createIdleForTest)
	if _, _, err := f.module.SweepAccounts(ctx); err != nil {
		t.Fatal(err)
	}
	if a := f.account(t, s); a.ExternalAccountID != nil || a.CreateFailedAt == nil || f.fake.Accounts() != 1 {
		t.Fatalf("掃描之後=%+v", a)
	}
	must(t, f.module.ReplayUnresolvedAccount(ctx, s, false))
	a := f.account(t, s)
	if a.ExternalAccountID == nil || *a.ExternalAccountID != id || a.CreateFailedAt != nil || f.fake.Accounts() != 1 || f.jobs.count(kindEnsure) != ensures+1 {
		t.Fatalf("重送後=%+v 帳戶數=%d，預期取回 %s、清空失敗、排入建立", a, f.fake.Accounts(), id)
	}
	if keys := f.fake.AcquireKeys(); len(keys) != 2 || keys[0] != key || keys[1] != key || f.key(t, s) != key {
		t.Fatalf("重送的冪等鍵=%v，預期兩次都是 %s", keys, key)
	}
	if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1 AND create_called_at = $2", s, called) != 1 {
		t.Fatal("已呼叫的時刻不得改變")
	}
	recs, err := f.audit.List(ctx, adminaudit.Filter{Action: actionRetryCreate, TargetID: fmt.Sprint(s)})
	must(t, err)
	if len(recs) != 1 || !strings.Contains(string(recs[0].Detail), `"replayed_same_key": true`) || !strings.Contains(string(recs[0].Detail), `"key_rotated": false`) {
		t.Fatalf("紀錄=%+v，預期一筆同一把鍵重送、沒有換鍵", recs)
	}
	must(t, f.module.EnsureAccount(ctx, s, false))
	if a := f.account(t, s); a.Status == StatusNotCreated || f.fake.Accounts() != 1 {
		t.Fatalf("接續建立後=%+v 帳戶數=%d", a, f.fake.Accounts())
	}
}

func TestRetryCreateOfAnUnresolvedTerminalRowNeedsAcknowledgementAndRotatesTheKey(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s, _ := f.calledRow(t)
	key := f.key(t, s)
	f.fake.FailAcquire(ErrPermanent)
	must(t, f.module.EnsureAccount(ctx, s, true))
	if a, err := f.module.RetryAccountCreate(ctx, admin(actionRetryCreate), s, false); err != nil || f.key(t, s) != key || a.CreateUnresolved {
		t.Fatalf("期限內重試 err=%v key 變了=%v", err, f.key(t, s) != key)
	}
	f.now = f.now.Add(IdempotencyRetention).Add(time.Hour)
	must(t, f.module.ResolveUnresolvedAccount(ctx, s, false))
	if !f.account(t, s).CreateUnresolved {
		t.Fatal("超過保存期的建立失敗應該標成結果不明")
	}
	var failedAt time.Time
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT create_failed_at FROM payment.accounts WHERE store_id = $1", s).Scan(&failedAt))
	ensures := f.jobs.count(kindEnsure)
	if _, err := f.module.RetryAccountCreate(ctx, admin(actionRetryCreate), s, false); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("沒有確認 err=%v，預期 failed_precondition", err)
	}
	var again time.Time
	must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT create_failed_at FROM payment.accounts WHERE store_id = $1", s).Scan(&again))
	if f.key(t, s) != key || !again.Equal(failedAt) || f.jobs.count(kindEnsure) != ensures {
		t.Fatal("沒有確認的重試不得改列或排入建立")
	}
	retried, err := f.module.RetryAccountCreate(ctx, admin(actionRetryCreate), s, true)
	must(t, err)
	if f.key(t, s) == key || retried.CreateFailedAt != nil || retried.CreateUnresolved || f.jobs.count(kindEnsure) != ensures+1 {
		t.Fatalf("確認後=%+v 鍵沒換=%v", retried, f.key(t, s) == key)
	}
	if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1 AND create_called_at = $2", s, f.now) != 1 {
		t.Fatal("已呼叫的時刻應該重設成現在")
	}
	recs, err := f.audit.List(ctx, adminaudit.Filter{Action: actionRetryCreate, TargetID: fmt.Sprint(s)})
	must(t, err)
	if len(recs) != 2 || !strings.Contains(string(recs[0].Detail), `"key_rotated": true`) || !strings.Contains(string(recs[0].Detail), `"acknowledged_no_provider_account": true`) {
		t.Fatalf("確認後的重試要留下已確認與已換鍵的紀錄（沒有確認而被拒絕的不留）：%+v", recs)
	}
	must(t, f.module.EnsureAccount(ctx, s, false))
	if a := f.account(t, s); a.ExternalAccountID == nil || f.fake.Accounts() != 2 || a.CreateFailedAt != nil {
		t.Fatalf("確認重試後應建立新的帳戶：%+v 帳戶數=%d", a, f.fake.Accounts())
	}
}

func (f *fixture) auditCount(t *testing.T, action string) int {
	t.Helper()
	got, err := f.audit.List(context.Background(), adminaudit.Filter{Action: action})
	must(t, err)
	return len(got)
}

func TestRetryCreateAndRetryPurgeRecordOneRequestedEntryAndRollBackWithTheDomainChange(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	boom := errors.New("enqueue failed")

	create := f.newStore(t)
	f.fake.FailAcquire(ErrPermanent)
	must(t, f.module.EnsureAccount(ctx, create, false))
	f.jobs.failKind, f.jobs.fail = kindEnsure, boom
	if _, err := f.module.RetryAccountCreate(ctx, admin(actionRetryCreate), create, false); !errors.Is(err, boom) {
		t.Fatalf("err=%v", err)
	}
	if f.auditCount(t, actionRetryCreate) != 0 || f.account(t, create).CreateFailedAt == nil {
		t.Fatal("領域變更失敗時紀錄必須跟著 rollback、列必須不變")
	}
	_, err := f.module.RetryAccountCreate(ctx, admin(actionRetryCreate), create, false)
	must(t, err)
	recs, err := f.audit.List(ctx, adminaudit.Filter{Action: actionRetryCreate})
	must(t, err)
	if len(recs) != 1 || recs[0].AdminID != idfixture.Admin(7) || recs[0].TargetType != "payment_account" || recs[0].TargetID != fmt.Sprint(create) || !strings.Contains(string(recs[0].Detail), `"requested"`) {
		t.Fatalf("重試建立的紀錄=%+v", recs)
	}

	purge := f.newStore(t)
	f.ensure(t, purge)
	f.fake.FailClose(fmt.Errorf("%w：拒絕", ErrPermanent))
	must(t, f.module.PurgeAccount(ctx, purge, false))
	f.jobs.failKind, f.jobs.fail = kindPurge, boom
	if _, err := f.module.RetryAccountPurge(ctx, admin(actionRetryPurge), purge); !errors.Is(err, boom) {
		t.Fatalf("err=%v", err)
	}
	if f.auditCount(t, actionRetryPurge) != 0 || f.account(t, purge).PurgeBlockedAt == nil {
		t.Fatal("領域變更失敗時紀錄必須跟著 rollback、終局必須不變")
	}
	_, err = f.module.RetryAccountPurge(ctx, admin(actionRetryPurge), purge)
	must(t, err)
	if f.auditCount(t, actionRetryPurge) != 1 {
		t.Fatal("重試關閉成功應該恰好一筆紀錄")
	}
}

func TestAnAdminReplayIsNotAbsorbedByAPendingSweepResolveJob(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t, testdb.Jobs())
	jc, err := jobs.NewInsertOnly(f.db, slog.New(slog.DiscardHandler))
	must(t, err)
	f.build(t, jc)
	s, id := f.calledRow(t)
	key := f.key(t, s)
	f.now = f.now.Add(createIdleForTest)
	if _, _, err := f.module.SweepAccounts(ctx); err != nil {
		t.Fatal(err)
	}
	open := []string{"available", "scheduled", "running", "retryable", "pending"}
	resolveJobs := func(extra string) int64 {
		return f.count(t, "SELECT count(*) FROM river.river_job WHERE kind=$1 AND args->>'store_id'=$2 AND state = ANY($3)"+extra, kindResolve, fmt.Sprint(s), open)
	}
	if n := resolveJobs(""); n != 1 {
		t.Fatalf("掃描排入的了結 job=%d，預期 1", n)
	}
	f.now = f.now.Add(UnresolvedDeadline).Add(time.Hour)
	must(t, f.module.ResolveUnresolvedAccount(ctx, s, false))
	if _, err := f.module.RetryAccountCreate(ctx, admin(actionRetryCreate), s, false); err != nil {
		t.Fatal(err)
	}
	if n := resolveJobs(" AND (args->>'replay')='true'"); n != 1 {
		t.Fatalf("管理員的重送被併進掃描 job：replay job=%d，預期 1", n)
	}
	if n := resolveJobs(""); n != 2 {
		t.Fatalf("了結 job=%d，預期掃描一個加重送一個", n)
	}
	must(t, f.module.ReplayUnresolvedAccount(ctx, s, false))
	a := f.account(t, s)
	if keys := f.fake.AcquireKeys(); len(keys) != 2 || keys[1] != key || a.ExternalAccountID == nil || *a.ExternalAccountID != id || a.CreateFailedAt != nil {
		t.Fatalf("重送後=%+v 鍵=%v，預期同一把鍵取回 %s", a, f.fake.AcquireKeys(), id)
	}
}

func TestAReplayThatFindsTheRowMarkedForPurgeKeepsTheIDAndPurgeClosesTheAccount(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	failedRow := func() (ids.StoreID, string) {
		s, id := f.calledRow(t)
		_, err := f.db.Conn(ctx).Exec(ctx, "UPDATE payment.accounts SET create_failed_at = $2 WHERE store_id = $1", s, f.now)
		must(t, err)
		return s, id
	}
	mark := func(s ids.StoreID, blockedReason string) {
		_, err := f.db.Conn(ctx).Exec(ctx, `UPDATE payment.accounts SET purge_pending_at = $2,
			purge_blocked_at = CASE WHEN $3 = '' THEN NULL ELSE $2::timestamptz END, purge_blocked_reason = NULLIF($3, '') WHERE store_id = $1`, s, f.now, blockedReason)
		must(t, err)
	}
	type tc struct {
		name, reason string
		restarts     bool
	}
	for _, c := range []tc{{"pending", "", false}, {"unresolved_terminal", "unresolved_creation：建立結果不明", true}, {"other_terminal", "provider_refused：拒絕", false}} {
		s, id := failedRow()
		f.fake.OnAcquire = func() { mark(s, c.reason) }
		purges := f.jobs.count(kindPurge)
		must(t, f.module.ReplayUnresolvedAccount(ctx, s, false))
		var ext *string
		var blocked bool
		must(t, f.db.Conn(ctx).QueryRow(ctx, "SELECT external_account_id, purge_blocked_at IS NOT NULL FROM payment.accounts WHERE store_id = $1", s).Scan(&ext, &blocked))
		if ext == nil || *ext != id {
			t.Fatalf("%s：取回的 ID 被丟掉：%v，預期 %s", c.name, ext, id)
		}
		wantBlocked := c.reason != "" && !c.restarts
		if blocked != wantBlocked {
			t.Fatalf("%s：blocked=%v，預期 %v", c.name, blocked, wantBlocked)
		}
		wantPurges := purges
		if !wantBlocked {
			wantPurges++
		}
		if f.jobs.count(kindPurge) != wantPurges {
			t.Fatalf("%s：清理 job %d→%d，預期 %d", c.name, purges, f.jobs.count(kindPurge), wantPurges)
		}
		if wantBlocked {
			continue
		}
		must(t, f.module.PurgeAccount(ctx, s, false))
		if !slices.Contains(f.fake.Closes(), id) || f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1", s) != 0 {
			t.Fatalf("%s：清理應關閉 %s 並刪列，關閉=%v", c.name, id, f.fake.Closes())
		}
	}
}

func TestRetryPurgeOfAnUnresolvedTerminalRowReplaysTheSameKeyWithinTheRetentionAndIsRejectedAfter(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	within, id := f.calledRow(t)
	past, _ := f.calledRow(t)
	key := f.key(t, within)
	f.now = f.now.Add(UnresolvedDeadline).Add(time.Hour)
	must(t, f.module.PurgeAccount(ctx, within, false))
	must(t, f.module.PurgeAccount(ctx, past, false))
	blocked := func(s ids.StoreID) bool {
		return f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1 AND purge_blocked_at IS NOT NULL AND purge_blocked_reason LIKE 'unresolved_creation%'", s) == 1
	}
	if !blocked(within) || !blocked(past) || f.account(t, within).CreateUnresolved {
		t.Fatal("7 天後兩列都應該進 unresolved_creation 終局，且還在保存期內 create_unresolved 為假")
	}
	a, err := f.module.RetryAccountPurge(ctx, admin(actionRetryPurge), within)
	must(t, err)
	if !blocked(within) || a.PurgeBlockedAt == nil {
		t.Fatal("取回 ID 之前列保持終局（掃描不會再標成終局）")
	}
	recs, err := f.audit.List(ctx, adminaudit.Filter{Action: actionRetryPurge, TargetID: fmt.Sprint(within)})
	must(t, err)
	if len(recs) != 1 || !strings.Contains(string(recs[0].Detail), `"replayed_same_key": true`) {
		t.Fatalf("紀錄=%+v，預期一筆 replayed_same_key", recs)
	}
	must(t, f.module.ReplayUnresolvedAccount(ctx, within, false))
	if blocked(within) || f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1 AND external_account_id = $2 AND purge_blocked_at IS NULL AND purge_pending_at IS NOT NULL", within, id) != 1 {
		t.Fatal("取回 ID 後應清除終局、寫入 ID、保持等待清理")
	}
	if keys := f.fake.AcquireKeys(); keys[len(keys)-1] != key {
		t.Fatalf("重送的鍵=%v，預期 %s", keys, key)
	}
	must(t, f.module.PurgeAccount(ctx, within, false))
	if !slices.Contains(f.fake.Closes(), id) || f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1", within) != 0 {
		t.Fatalf("清理應關閉 %s 並刪列，關閉=%v", id, f.fake.Closes())
	}
	f.now = f.now.Add(IdempotencyRetention)
	acquires := len(f.fake.AcquireKeys())
	if !f.account(t, past).CreateUnresolved {
		t.Fatal("超過保存期的清理終局 create_unresolved 應為真")
	}
	if _, err := f.module.RetryAccountPurge(ctx, admin(actionRetryPurge), past); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("超過保存期 err=%v，預期 failed_precondition", err)
	}
	must(t, f.module.ReplayUnresolvedAccount(ctx, past, false))
	if len(f.fake.AcquireKeys()) != acquires || f.auditCount(t, actionRetryPurge) != 1 {
		t.Fatal("超過保存期不得重送，被拒絕的重試不留紀錄")
	}
}

func TestEnsureContinuesToTheSecondStepWhenAConcurrentResolveStoredTheSameID(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s, id := f.calledRow(t)
	f.fake.OnAcquire = func() { must(t, f.module.ResolveUnresolvedAccount(ctx, s, false)) }
	must(t, f.module.EnsureAccount(ctx, s, false))
	a := f.account(t, s)
	if a.ExternalAccountID == nil || *a.ExternalAccountID != id || a.Status == StatusNotCreated || f.fake.Accounts() != 1 {
		t.Fatalf("交錯之後=%+v 帳戶數=%d，預期完成建立、同一個帳戶 %s", a, f.fake.Accounts(), id)
	}
}

func TestResolveThatFindsTheRowMarkedForPurgeKeepsTheIDAndPurgeClosesTheAccount(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s, id := f.calledRow(t)
	f.fake.OnAcquire = func() {
		_, err := f.db.Conn(ctx).Exec(ctx, "UPDATE payment.accounts SET purge_pending_at = $2 WHERE store_id = $1", s, f.now)
		must(t, err)
	}
	purges := f.jobs.count(kindPurge)
	must(t, f.module.ResolveUnresolvedAccount(ctx, s, false))
	if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1 AND external_account_id = $2", s, id) != 1 || f.jobs.count(kindPurge) != purges+1 {
		t.Fatalf("取回的 ID 被丟掉或沒有排入清理：清理 job %d→%d", purges, f.jobs.count(kindPurge))
	}
	must(t, f.module.PurgeAccount(ctx, s, false))
	if !slices.Contains(f.fake.Closes(), id) || f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1", s) != 0 {
		t.Fatalf("清理應關閉 %s 並刪列，關閉=%v", id, f.fake.Closes())
	}
}

func TestAPermanentRefusalOfAResolveStopsTheSweepReplaysUntilAnAdminRetries(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s, _ := f.calledRow(t)
	f.now = f.now.Add(createIdleForTest)
	f.fake.FailAcquire(ErrPermanent)
	must(t, f.module.ResolveUnresolvedAccount(ctx, s, false))
	if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1 AND create_failed_at IS NOT NULL AND create_refused_at IS NOT NULL", s) != 1 {
		t.Fatal("永久拒絕應記建立失敗與 create_refused_at")
	}
	acquires, resolves := len(f.fake.AcquireKeys()), f.jobs.count(kindResolve)
	if _, _, err := f.module.SweepAccounts(ctx); err != nil {
		t.Fatal(err)
	}
	must(t, f.module.ResolveUnresolvedAccount(ctx, s, false))
	if f.jobs.count(kindResolve) != resolves || len(f.fake.AcquireKeys()) != acquires {
		t.Fatalf("被拒絕的列又被重送：了結 job %d→%d 取得 %d→%d", resolves, f.jobs.count(kindResolve), acquires, len(f.fake.AcquireKeys()))
	}
	if _, err := f.module.RetryAccountCreate(ctx, admin(actionRetryCreate), s, false); err != nil {
		t.Fatal(err)
	}
	if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1 AND create_failed_at IS NULL AND create_refused_at IS NULL", s) != 1 {
		t.Fatal("管理員重試建立應清除失敗與拒絕標記")
	}
	if _, _, err := f.module.SweepAccounts(ctx); err != nil {
		t.Fatal(err)
	}
	if f.jobs.count(kindResolve) != resolves+1 {
		t.Fatal("重試之後掃描應該又能了結這列")
	}
}

func TestRetryCreateAuditRecordsTheAcknowledgementOnlyWhenItWasRequiredAndActedOn(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s, _ := f.calledRow(t)
	f.fake.FailAcquire(ErrPermanent)
	must(t, f.module.EnsureAccount(ctx, s, true))
	_, err := f.module.RetryAccountCreate(ctx, admin(actionRetryCreate), s, true)
	must(t, err)
	recs, err := f.audit.List(ctx, adminaudit.Filter{Action: actionRetryCreate, TargetID: fmt.Sprint(s)})
	must(t, err)
	if len(recs) != 1 || !strings.Contains(string(recs[0].Detail), `"acknowledged_no_provider_account": false`) || !strings.Contains(string(recs[0].Detail), `"key_rotated": false`) {
		t.Fatalf("紀錄=%+v", recs)
	}
}

func (f *fixture) unresolvedPurgeTerminal(t *testing.T) (ids.StoreID, string) {
	t.Helper()
	s, id := f.calledRow(t)
	f.now = f.now.Add(UnresolvedDeadline).Add(time.Hour)
	must(t, f.module.PurgeAccount(context.Background(), s, false))
	if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1 AND purge_blocked_reason LIKE 'unresolved_creation%'", s) != 1 {
		t.Fatal("應該進 unresolved_creation 終局")
	}
	return s, id
}

func TestDeleteMappingAndRetryPurgeAreRejectedWhileAnAdminReplayIsPendingAndAllowedAfterItEnds(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s, id := f.unresolvedPurgeTerminal(t)
	a, err := f.module.RetryAccountPurge(ctx, admin(actionRetryPurge), s)
	must(t, err)
	if !a.PurgeReplayPending || !f.account(t, s).PurgeReplayPending {
		t.Fatal("重送排入後 purge_replay_pending 應為真")
	}
	reject := func(label string) {
		t.Helper()
		if err := f.module.DeleteAccountMapping(ctx, admin(actionDeleteMapping), s); apperr.KindOf(err) != apperr.KindFailedPrecondition {
			t.Fatalf("%s：刪除對應 err=%v，預期 failed_precondition", label, err)
		}
		if _, err := f.module.RetryAccountPurge(ctx, admin(actionRetryPurge), s); apperr.KindOf(err) != apperr.KindFailedPrecondition {
			t.Fatalf("%s：再次重試關閉 err=%v，預期 failed_precondition", label, err)
		}
		if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1", s) != 1 || f.auditCount(t, actionDeleteMapping) != 0 || f.auditCount(t, actionRetryPurge) != 1 {
			t.Fatalf("%s：被拒絕的請求不得改列、不得留紀錄", label)
		}
	}
	reject("排隊中")
	boom := errors.New("provider down")
	f.fake.FailAcquire(boom)
	if err := f.module.ReplayUnresolvedAccount(ctx, s, false); !errors.Is(err, boom) {
		t.Fatalf("暫時性失敗要回傳給 River 重試：%v", err)
	}
	reject("暫時性失敗、還會重試")
	f.fake.FailAcquire(ErrPermanent)
	must(t, f.module.ReplayUnresolvedAccount(ctx, s, false))
	if f.account(t, s).PurgeReplayPending || f.account(t, s).PurgeBlockedAt == nil {
		t.Fatal("永久失敗後標記應清除、列留在終局")
	}
	if _, err := f.module.RetryAccountPurge(ctx, admin(actionRetryPurge), s); err != nil {
		t.Fatal(err)
	}
	must(t, f.module.ReplayUnresolvedAccount(ctx, s, false))
	if a := f.account(t, s); a.PurgeReplayPending || a.PurgeBlockedAt != nil || a.ExternalAccountID == nil || *a.ExternalAccountID != id {
		t.Fatalf("取回 ID 後應清除終局與標記：%+v", a)
	}
	other, _ := f.unresolvedPurgeTerminal(t)
	_, err = f.module.RetryAccountPurge(ctx, admin(actionRetryPurge), other)
	must(t, err)
	f.fake.FailAcquire(boom)
	must(t, f.module.ReplayUnresolvedAccount(ctx, other, true))
	if err := f.module.DeleteAccountMapping(ctx, admin(actionDeleteMapping), other); err != nil {
		t.Fatalf("重送結束後應可刪除對應：%v", err)
	}
}

func TestAReplayThatFindsTheRowGoneClosesTheObtainedAccountAndLogsAnError(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s, id := f.unresolvedPurgeTerminal(t)
	_, err := f.module.RetryAccountPurge(ctx, admin(actionRetryPurge), s)
	must(t, err)
	f.fake.OnAcquire = func() {
		if _, err := f.db.Conn(ctx).Exec(ctx, "DELETE FROM payment.accounts WHERE store_id = $1", s); err != nil {
			t.Error(err)
		}
	}
	must(t, f.module.ReplayUnresolvedAccount(ctx, s, false))
	if !slices.Contains(f.fake.Closes(), id) {
		t.Fatalf("列已不在時應關閉取回的外部帳戶 %s，關閉=%v", id, f.fake.Closes())
	}
	var found bool
	for _, line := range strings.Split(f.logs.String(), "\n") {
		if strings.Contains(line, "level=ERROR") && strings.Contains(line, fmt.Sprintf("store_id=%s", s)) && strings.Contains(line, "external_account_id="+id) {
			found = true
		}
	}
	if !found {
		t.Fatalf("缺少帶 store_id 與帳戶 ID 的 error log：%s", f.logs.String())
	}
	if f.auditCount(t, actionDeleteMapping) != 0 || f.auditCount(t, actionRetryPurge) != 1 {
		t.Fatal("系統關閉不寫後台紀錄")
	}
}

func TestAPermanentRefusalOfAResolveOnAnAlreadyFailedRowStopsTheSweepAndKeepsTheFailureTime(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s, _ := f.calledRow(t)
	f.fake.FailAcquire(errors.New("provider down"))
	must(t, f.module.EnsureAccount(ctx, s, true))
	failedAt := f.account(t, s).CreateFailedAt
	if failedAt == nil || f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1 AND create_refused_at IS NULL", s) != 1 {
		t.Fatal("暫時性失敗用完重試：應有失敗時刻、沒有拒絕標記")
	}
	f.now = f.now.Add(createIdleForTest)
	f.fake.FailAcquire(ErrPermanent)
	must(t, f.module.ResolveUnresolvedAccount(ctx, s, false))
	if a := f.account(t, s); a.CreateFailedAt == nil || !a.CreateFailedAt.Equal(*failedAt) {
		t.Fatalf("失敗時刻應保留原本的 %v：%+v", failedAt, a)
	}
	if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1 AND create_refused_at IS NOT NULL", s) != 1 {
		t.Fatal("永久拒絕應對已失敗的列記 create_refused_at")
	}
	acquires, resolves := len(f.fake.AcquireKeys()), f.jobs.count(kindResolve)
	if _, _, err := f.module.SweepAccounts(ctx); err != nil {
		t.Fatal(err)
	}
	must(t, f.module.ResolveUnresolvedAccount(ctx, s, false))
	if f.jobs.count(kindResolve) != resolves || len(f.fake.AcquireKeys()) != acquires {
		t.Fatal("被拒絕的已失敗列不應再被掃描重送")
	}
	if _, err := f.module.RetryAccountCreate(ctx, admin(actionRetryCreate), s, false); err != nil {
		t.Fatal(err)
	}
	if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1 AND create_failed_at IS NULL AND create_refused_at IS NULL", s) != 1 {
		t.Fatal("管理員重試建立應清除失敗與拒絕標記")
	}
}

func TestSyncStoresTheDeadlineAndFirstActivationAndPublishesThem(t *testing.T) {
	t.Parallel()
	f := setup(t)
	s := f.newStore(t)
	deadline := f.now.Add(7 * 24 * time.Hour).UTC()

	needs := needsSellerSnapshot
	needs.RequirementsDeadline = &deadline
	f.set(t, s, needs)
	if a := f.account(t, s); a.RequirementsDeadline == nil || !a.RequirementsDeadline.Equal(deadline) || a.FirstActivatedAt != nil {
		t.Fatalf("補件中：%+v", a)
	}

	f.now = f.now.Add(time.Hour)
	activatedAt := f.now
	f.set(t, s, enabledSnapshot)
	if a := f.account(t, s); a.RequirementsDeadline != nil || a.FirstActivatedAt == nil || !a.FirstActivatedAt.Equal(activatedAt) {
		t.Fatalf("第一次啟用：%+v", a)
	}

	f.now = f.now.Add(time.Hour)
	f.set(t, s, needs)
	f.now = f.now.Add(time.Hour)
	f.set(t, s, enabledSnapshot)
	if a := f.account(t, s); a.FirstActivatedAt == nil || !a.FirstActivatedAt.Equal(activatedAt) {
		t.Fatalf("再啟用不得重設第一次啟用的時間：%+v", a)
	}

	if len(f.changes) != 4 {
		t.Fatalf("events=%+v", f.changes)
	}
	type view struct {
		first    bool
		deadline *time.Time
	}
	var got []view
	for _, e := range f.changes {
		got = append(got, view{e.FirstActivation, e.RequirementsDeadline})
	}
	if got[0].first || got[0].deadline == nil || !got[0].deadline.Equal(deadline) ||
		!got[1].first || got[1].deadline != nil ||
		got[2].first || got[2].deadline == nil || !got[2].deadline.Equal(deadline) ||
		got[3].first || got[3].deadline != nil {
		t.Fatalf("事件欄位：%+v", got)
	}
}

func TestSyncRollbackKeepsTheFirstActivationForTheRetry(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s := f.newStore(t)
	external := f.ensure(t, s)
	boom := errors.New("訂閱者失敗")
	failing := true
	events.Subscribe(f.bus, func(context.Context, PayoutAccountChanged) error {
		if failing {
			return boom
		}
		return nil
	})
	f.fake.Set(external, enabledSnapshot)
	if _, err := f.module.SyncAccount(ctx, s); !errors.Is(err, boom) {
		t.Fatalf("err=%v", err)
	}
	if a := f.account(t, s); a.FirstActivatedAt != nil || a.TransfersActive {
		t.Fatalf("rollback 後的帳戶=%+v", a)
	}
	failing = false
	f.changes = nil
	if _, err := f.module.SyncAccount(ctx, s); err != nil {
		t.Fatal(err)
	}
	if len(f.changes) != 1 || !f.changes[0].FirstActivation {
		t.Fatalf("重試要是第一次啟用：%+v", f.changes)
	}
}

func TestScanPayoutDeadlinesPublishesTheTierForAccountsInsideTheWindow(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	type seen struct {
		store    ids.StoreID
		deadline time.Time
		tier     DeadlineTier
		inTx     bool
	}
	var got []seen
	events.Subscribe(f.bus, func(ctx context.Context, e PayoutDeadlineApproaching) error {
		_, ok := db.TxFrom(ctx)
		got = append(got, seen{e.StoreID, e.Deadline, e.Tier, ok})
		return nil
	})
	withDeadline := func(d time.Duration) (ids.StoreID, time.Time) {
		s := f.newStore(t)
		deadline := f.now.Add(d).UTC()
		snap := needsSellerSnapshot
		snap.RequirementsDeadline = &deadline
		f.set(t, s, snap)
		return s, deadline
	}
	week, weekAt := withDeadline(5 * 24 * time.Hour)
	last, lastAt := withDeadline(12 * time.Hour)
	withDeadline(10 * 24 * time.Hour)
	withDeadline(-time.Hour)
	none := f.newStore(t)
	f.set(t, none, needsSellerSnapshot)

	for run := 1; run <= 2; run++ {
		got = nil
		n, err := f.module.ScanPayoutDeadlines(ctx)
		if err != nil || n != 2 {
			t.Fatalf("第 %d 次掃描：published=%d err=%v", run, n, err)
		}
		want := []seen{{week, weekAt, DeadlineSevenDays, true}, {last, lastAt, DeadlineOneDay, true}}
		slices.SortFunc(got, func(a, b seen) int { return a.store.Compare(b.store) })
		slices.SortFunc(want, func(a, b seen) int { return a.store.Compare(b.store) })
		if !slices.Equal(got, want) {
			t.Fatalf("第 %d 次掃描的事件：\n got  %+v\n want %+v", run, got, want)
		}
	}
}

func TestAHeldStoreKeepsItsPayoutAccountUntilTheHoldIsLifted(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	gone := f.newStore(t)
	external := f.ensure(t, gone)
	registry := preservation.New(preservation.Deps{DB: f.db, Now: time.Now})
	holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		return registry.PlaceSubject(ctx, preservation.Store(gone), holder, preservation.Indefinite())
	}))
	must(t, f.db.InTx(ctx, func(ctx context.Context) error { return f.module.ForgetOwners(ctx, []ids.StoreID{gone}) }))

	must(t, f.module.PurgeAccount(ctx, gone, false))
	if len(f.fake.Closes()) != 0 || f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1", gone) != 1 {
		t.Fatal("保留中的店家不能關閉外部帳戶或刪列")
	}
	must(t, f.db.InTx(ctx, func(ctx context.Context) error { return registry.Release(ctx, preservation.OwnerSeller, holder) }))
	must(t, f.module.PurgeAccount(ctx, gone, false))
	if got := f.fake.Closes(); !slices.Equal(got, []string{external}) || f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1", gone) != 0 {
		t.Fatalf("解除後要關閉並刪除：%v", got)
	}
}

func TestAHoldPausesThePurgeClockOfAPayoutAccount(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	gone := f.newStore(t)
	f.ensure(t, gone)
	must(t, f.db.InTx(ctx, func(ctx context.Context) error { return f.module.ForgetOwners(ctx, []ids.StoreID{gone}) }))
	registry := preservation.New(preservation.Deps{DB: f.db, Now: time.Now})
	holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		return registry.PlaceSubject(ctx, preservation.Store(gone), holder, preservation.Indefinite())
	}))
	for range 2 {
		must(t, f.module.PurgeAccount(ctx, gone, false))
		if f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1 AND purge_pending_at IS NULL AND purge_deferred_at IS NOT NULL", gone) != 1 {
			t.Fatal("保留期間不能開始計算清除期限，而且週期掃描要找得到這一列")
		}
		if len(f.fake.Closes()) != 0 {
			t.Fatal("保留期間不能關閉外部帳戶")
		}
	}
}

func TestAnAdminCannotDeleteTheMappingOfAHeldPayoutAccount(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s := f.newStore(t)
	f.ensure(t, s)
	f.fake.FailClose(fmt.Errorf("%w：拒絕", ErrPermanent))
	must(t, f.module.PurgeAccount(ctx, s, false))
	registry := preservation.New(preservation.Deps{DB: f.db, Now: time.Now})
	holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		return registry.PlaceSubject(ctx, preservation.Store(s), holder, preservation.Indefinite())
	}))
	if err := f.module.DeleteAccountMapping(ctx, admin(actionDeleteMapping), s); apperr.KindOf(err) != apperr.KindFailedPrecondition || f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1", s) != 1 {
		t.Fatalf("保留中的刪除對應 err=%v，預期 failed_precondition 且列還在", err)
	}
	must(t, f.db.InTx(ctx, func(ctx context.Context) error { return registry.Release(ctx, preservation.OwnerSeller, holder) }))
	must(t, f.module.DeleteAccountMapping(ctx, admin(actionDeleteMapping), s))
}

func TestAHeldOwnerAccountKeepsThePayoutAccountUntilTheHoldIsLifted(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	gone := f.newStore(t)
	external := f.ensure(t, gone)
	registry := preservation.New(preservation.Deps{DB: f.db, Now: time.Now})
	holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}
	must(t, f.db.InTx(ctx, func(ctx context.Context) error {
		return registry.PlaceSubject(ctx, preservation.Account(ownerAccountOf(gone)), holder, preservation.Indefinite())
	}))
	must(t, f.db.InTx(ctx, func(ctx context.Context) error { return f.module.ForgetOwners(ctx, []ids.StoreID{gone}) }))

	must(t, f.module.PurgeAccount(ctx, gone, false))
	if len(f.fake.Closes()) != 0 || f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1", gone) != 1 {
		t.Fatal("保留中的帳號不能關閉外部帳戶或刪列")
	}
	must(t, f.db.InTx(ctx, func(ctx context.Context) error { return registry.Release(ctx, preservation.OwnerIdentity, holder) }))
	must(t, f.module.PurgeAccount(ctx, gone, false))
	if got := f.fake.Closes(); !slices.Equal(got, []string{external}) || f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1", gone) != 0 {
		t.Fatalf("解除後要關閉並刪除：%v", got)
	}
}

func TestRequestAccountRefusesAnotherOwnerAccount(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := setup(t)
	s := f.newStore(t)
	err := f.db.InTx(ctx, func(ctx context.Context) error {
		return f.module.RequestAccount(ctx, s, idfixture.OffsetAccount(ownerAccountOf(s), 1), f.now)
	})
	if err == nil {
		t.Fatal("帳號與既有列不同沒有回錯")
	}
	if n := f.count(t, "SELECT count(*) FROM payment.accounts WHERE store_id = $1 AND owner_account_id = $2", s, ownerAccountOf(s)); n != 1 {
		t.Fatal("既有列的帳號被改寫")
	}
}

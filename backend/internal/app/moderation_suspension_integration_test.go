//go:build integration

package app

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

type suspensionFixture struct {
	db         *db.DB
	identity   *identity.Module
	buyer      *buyer.Module
	seller     *seller.Module
	deletion   *offboarding.Module
	moderation *moderation.Module

	mu        sync.Mutex
	suspended []identity.AccountSuspended
	created   []moderation.BuyerMeasureCreated
	ended     []moderation.BuyerMeasureEnded
}

func newSuspensionFixture(t *testing.T) *suspensionFixture {
	t.Helper()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(migrations()...))
	bus := events.NewBus()
	sellerfixture.FillStoreSubscribers(bus)
	r := newRealModules(t, d, bus)
	f := &suspensionFixture{
		db: d, identity: r.accounts, buyer: r.buyers, seller: r.sellers,
		deletion:   r.modules.Offboarding,
		moderation: newTestServe(t, r.modules, fakeModel()).Moderation,
	}
	subscribeNotification(bus, r.modules.Notification)
	events.Subscribe(bus, func(ctx context.Context, e identity.AccountSuspended) error {
		if _, ok := db.TxFrom(ctx); !ok {
			return errors.New("事件不在 transaction 內")
		}
		f.mu.Lock()
		defer f.mu.Unlock()
		f.suspended = append(f.suspended, e)
		return nil
	})
	events.Subscribe(bus, func(ctx context.Context, e moderation.BuyerMeasureCreated) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.created = append(f.created, e)
		return nil
	})
	events.Subscribe(bus, func(ctx context.Context, e moderation.BuyerMeasureEnded) error {
		f.mu.Lock()
		defer f.mu.Unlock()
		f.ended = append(f.ended, e)
		return nil
	})
	return f
}

func (f *suspensionFixture) account(t *testing.T) ids.AccountID {
	t.Helper()
	ctx := context.Background()
	var id ids.AccountID
	if err := f.db.Conn(ctx).QueryRow(ctx, "INSERT INTO identity.accounts (id) VALUES ($1) RETURNING id", uuid.NewV7()).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if err := f.buyer.OnAccountCreated(ctx, identity.AccountCreated{AccountID: id, Name: "測試買家"}); err != nil {
		t.Fatal(err)
	}
	return id
}

func (f *suspensionFixture) buyerCase(t *testing.T, accountID ids.AccountID) moderation.Case {
	t.Helper()
	ctx := context.Background()
	target, err := f.buyer.Profile(ctx, accountID)
	if err != nil {
		t.Fatal(err)
	}
	reporter, err := f.buyer.Profile(ctx, f.account(t))
	if err != nil {
		t.Fatal(err)
	}
	res, err := f.moderation.SubmitReport(ctx, moderation.SubmitInput{RequestID: new(uuid.New()),
		ReporterBuyerID: reporter.BuyerID, Target: moderation.Target{Kind: moderation.TargetBuyer, BuyerID: target.BuyerID}, Category: policy.Spam,
	})
	if err != nil {
		t.Fatal(err)
	}
	return res.Case
}

func (f *suspensionFixture) suspend(ctx context.Context, c moderation.Case) error {
	_, err := f.moderation.DecideCase(ctx, moderation.DecideInput{
		CaseID: c.ID, Version: c.Version, Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Decide"},
		Decision: moderation.DecisionViolation, Category: policy.Fraud, Action: moderation.ActionBan, Text: "違反社群規範", Severity: "HIGH", UntilLifted: true,
	})
	return err
}

func (f *suspensionFixture) open(t *testing.T, accountID ids.AccountID) (seller.Store, error) {
	t.Helper()
	return f.seller.Apply(context.Background(), seller.ApplyInput{AcceptedAgreements: seller.CurrentApplyAcceptances(), AccountID: accountID, StoreName: "測試小店"})
}

func (f *suspensionFixture) count(t *testing.T, query string, args ...any) int {
	t.Helper()
	var n int
	if err := f.db.Conn(context.Background()).QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (f *suspensionFixture) suspendedAccount(t *testing.T, id ids.AccountID) bool {
	t.Helper()
	return f.count(t, `SELECT count(*) FROM identity.account_suspensions WHERE account_id = $1 AND released_at IS NULL AND (ends_at IS NULL OR ends_at > $2)`, id, time.Now()) > 0
}

func (f *suspensionFixture) records(t *testing.T, id ids.AccountID) (all, unreleased int) {
	t.Helper()
	return f.count(t, `SELECT count(*) FROM identity.account_suspensions WHERE account_id = $1`, id),
		f.count(t, `SELECT count(*) FROM identity.account_suspensions WHERE account_id = $1 AND released_at IS NULL`, id)
}

func (f *suspensionFixture) events() (int, int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.suspended), len(f.ended)
}

func (f *suspensionFixture) hasStore(t *testing.T, id ids.AccountID) bool {
	t.Helper()
	_, err := f.seller.CurrentStore(context.Background(), id)
	if err != nil && apperr.KindOf(err) != apperr.KindNotFound {
		t.Fatal(err)
	}
	return err == nil
}

func (f *suspensionFixture) suspensionMeasure(t *testing.T, c moderation.Case) ids.MeasureID {
	t.Helper()
	ctx := context.Background()
	var id ids.MeasureID
	if err := f.db.Conn(ctx).QueryRow(ctx, "SELECT measure_id FROM moderation.case_measures WHERE case_id = $1", c.ID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestEachModerationCaseIsItsOwnSuspensionMeasure(t *testing.T) {
	t.Parallel()
	f := newSuspensionFixture(t)
	ctx := context.Background()
	id := f.account(t)
	var measures []ids.MeasureID
	for range 2 {
		c := f.buyerCase(t, id)
		if err := f.suspend(ctx, c); err != nil {
			t.Fatal(err)
		}
		measures = append(measures, f.suspensionMeasure(t, c))
	}
	if all, open := f.records(t, id); all != 2 || open != 2 {
		t.Fatalf("紀錄 %d 筆、未解除 %d 筆，預期 2 與 2", all, open)
	}
	if n, _ := f.events(); n != 1 {
		t.Fatalf("AccountSuspended 事件 %d 個，預期 1", n)
	}
	if n := queuedJobs(t, f.db, "notification.purge_suspended_tokens"); n != 1 {
		t.Fatalf("清除裝置 token 的 job %d 個，預期 1", n)
	}
	if len(f.created) != 2 || f.created[0].OtherActive || !f.created[1].OtherActive {
		t.Fatalf("成立事件 = %+v，預期兩筆，第二筆標明另有生效中的措施", f.created)
	}
	if n := f.count(t, `SELECT count(*) FROM notification.intents WHERE type = 'buyer_measure_issued'`); n != 2 {
		t.Fatalf("成立通知 %d 則，預期 2", n)
	}
	for i, measureID := range measures {
		if _, err := f.moderation.RevokeBuyerMeasure(ctx, moderation.RevokeBuyerMeasureInput{
			Actor: adminaudit.Actor{AdminID: idfixture.Admin(9), Action: "/test/Revoke"}, MeasureID: measureID, ExpectedVersion: 1, Reason: moderation.RevokeAdminCorrection,
		}); err != nil {
			t.Fatalf("撤銷 %s = %v", measureID, err)
		}
		last := i == len(measures)-1
		if f.suspendedAccount(t, id) == last {
			t.Fatalf("撤銷第 %d 筆後停權 = %v", i+1, f.suspendedAccount(t, id))
		}
		if len(f.ended) != i+1 || f.ended[i].OtherActive == last || f.ended[i].Cause != moderation.BuyerMeasureRevokedEnd {
			t.Fatalf("撤銷第 %d 筆後的結束事件 = %+v", i+1, f.ended)
		}
	}
	if n := f.count(t, `SELECT count(*) FROM notification.intents WHERE type = 'buyer_measure_ended'`); n != 2 {
		t.Fatalf("結束通知 %d 則，預期 2", n)
	}
}

func TestSuspendRefusesAnAccountThatHasAStore(t *testing.T) {
	t.Parallel()
	f := newSuspensionFixture(t)
	ctx := context.Background()
	id := f.account(t)
	if _, err := f.open(t, id); err != nil {
		t.Fatal(err)
	}
	err := f.suspend(ctx, f.buyerCase(t, id))
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Kind() != apperr.KindFailedPrecondition || ae.Reason != apperr.ReasonAccountHasStore {
		t.Fatalf("有店的帳號停權 = %v，預期 FailedPrecondition 與 ACCOUNT_HAS_STORE", err)
	}
	if f.suspendedAccount(t, id) {
		t.Fatal("有店的帳號被停權")
	}
	if all, _ := f.records(t, id); all != 0 {
		t.Fatalf("拒絕後留下 %d 筆紀錄", all)
	}
	if n, _ := f.events(); n != 0 {
		t.Fatalf("拒絕後發了 %d 個事件", n)
	}
}

func suspensionWaitForLockWaiter[T any](t *testing.T, f *suspensionFixture, done <-chan T) {
	t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for {
		if f.count(t, `SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'`) > 0 {
			return
		}
		select {
		case <-done:
			t.Fatal("應該等鎖的呼叫已經結束")
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("沒有任何連線在等鎖")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestSuspendWaitsForAnOpeningStoreAndThenSeesIt(t *testing.T) {
	t.Parallel()
	f := newSuspensionFixture(t)
	ctx := context.Background()
	id := f.account(t)
	c := f.buyerCase(t, id)
	opened, release, holdDone := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		holdDone <- f.db.InTx(ctx, func(ctx context.Context) error {
			if _, err := f.seller.Apply(ctx, seller.ApplyInput{AcceptedAgreements: seller.CurrentApplyAcceptances(), AccountID: id, StoreName: "測試小店"}); err != nil {
				return err
			}
			close(opened)
			<-release
			return nil
		})
	}()
	<-opened
	suspendDone := make(chan error, 1)
	go func() { suspendDone <- f.suspend(ctx, c) }()
	suspensionWaitForLockWaiter(t, f, suspendDone)
	close(release)
	if err := <-holdDone; err != nil {
		t.Fatal(err)
	}
	err := <-suspendDone
	var ae *apperr.Error
	if !errors.As(err, &ae) || ae.Reason != apperr.ReasonAccountHasStore {
		t.Fatalf("開店 commit 之後的停權 = %v，預期 ACCOUNT_HAS_STORE", err)
	}
	if f.suspendedAccount(t, id) || !f.hasStore(t, id) {
		t.Fatalf("結果不一致：停權=%v 有店=%v", f.suspendedAccount(t, id), f.hasStore(t, id))
	}
}

func TestOpeningWaitsForASuspensionAndThenIsRefused(t *testing.T) {
	t.Parallel()
	f := newSuspensionFixture(t)
	ctx := context.Background()
	id := f.account(t)
	c := f.buyerCase(t, id)
	suspended, release, holdDone := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		holdDone <- f.db.InTx(ctx, func(ctx context.Context) error {
			if err := f.suspend(ctx, c); err != nil {
				return err
			}
			close(suspended)
			<-release
			return nil
		})
	}()
	select {
	case <-suspended:
	case err := <-holdDone:
		t.Fatalf("停權沒有成功：%v", err)
	}
	openDone := make(chan error, 1)
	go func() { _, err := f.open(t, id); openDone <- err }()
	suspensionWaitForLockWaiter(t, f, openDone)
	close(release)
	if err := <-holdDone; err != nil {
		t.Fatal(err)
	}
	if err := <-openDone; err == nil {
		t.Fatal("帳號已停權，開店應該被拒絕")
	}
	if !f.suspendedAccount(t, id) || f.hasStore(t, id) {
		t.Fatalf("結果不一致：停權=%v 有店=%v", f.suspendedAccount(t, id), f.hasStore(t, id))
	}
}

func TestConcurrentSuspendAndOpenNeverLeaveASuspendedStore(t *testing.T) {
	t.Parallel()
	f := newSuspensionFixture(t)
	ctx := context.Background()
	for range 15 {
		id := f.account(t)
		c := f.buyerCase(t, id)
		start := make(chan struct{})
		var wg sync.WaitGroup
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			_ = f.suspend(ctx, c)
		}()
		go func() { defer wg.Done(); <-start; _, _ = f.open(t, id) }()
		close(start)
		wg.Wait()
		if f.suspendedAccount(t, id) && f.hasStore(t, id) {
			t.Fatalf("帳號 %s 有店且被停權", id)
		}
	}
}

func TestSuspendAndAccountDeletionRunConcurrentlyWithoutDeadlock(t *testing.T) {
	t.Parallel()
	f := newSuspensionFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	for range 15 {
		id := f.account(t)
		c := f.buyerCase(t, id)
		start := make(chan struct{})
		var wg sync.WaitGroup
		var suspendErr, deleteErr error
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			suspendErr = f.suspend(ctx, c)
		}()
		go func() {
			defer wg.Done()
			<-start
			_, deleteErr = f.deletion.Request(ctx, offboarding.RequestInput{AccountID: id, Requester: offboarding.AccountOwner})
		}()
		close(start)
		wg.Wait()
		if ctx.Err() != nil {
			t.Fatal("並行的停權與刪帳逾時：疑似死結")
		}
		if deleteErr != nil {
			t.Fatalf("刪帳失敗：%v", deleteErr)
		}
		if kind := apperr.KindOf(suspendErr); suspendErr != nil && kind != apperr.KindNotFound && kind != apperr.KindFailedPrecondition {
			t.Fatalf("停權失敗（只允許帳號已刪除的拒絕）：%v", suspendErr)
		}
		a, err := f.identity.Account(ctx, id)
		if err != nil || !a.Deleted {
			t.Fatalf("帳號沒有刪除：%+v %v", a, err)
		}
		if _, open := f.records(t, id); open != 0 {
			t.Fatalf("已刪除的帳號有 %d 筆未解除的停權紀錄", open)
		}
	}
}

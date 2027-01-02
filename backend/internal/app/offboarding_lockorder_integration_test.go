//go:build integration

package app

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/orderfixture"
)

type offboardingWiring struct {
	realModules
	deletion *offboarding.Module
}

func newOffboardingWiring(t *testing.T, d *db.DB, bus *events.Bus) offboardingWiring {
	t.Helper()
	r := newRealModules(t, d, bus)
	return offboardingWiring{realModules: r, deletion: r.modules.Offboarding}
}

type offboardingFixture struct {
	offboardingWiring
	db  *db.DB
	bus *events.Bus
}

func newOffboardingFixture(t *testing.T) *offboardingFixture {
	t.Helper()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(migrations()...))
	bus := events.NewBus()
	sellerfixture.FillStoreSubscribers(bus)
	w := newOffboardingWiring(t, d, bus)
	events.Subscribe(bus, w.buyers.OnAccountErasable)
	return &offboardingFixture{offboardingWiring: w, db: d, bus: bus}
}

func (f *offboardingFixture) openOrder(t *testing.T, buyerID ids.BuyerID, storeID ids.StoreID) {
	t.Helper()
	if _, err := orderfixture.Insert(context.Background(), f.db, orderfixture.Order{BuyerID: buyerID, StoreID: storeID, Payable: 100, Status: "PAID", CompletedAt: time.Now()}); err != nil {
		t.Fatal(err)
	}
}

func (f *offboardingFixture) account(t *testing.T) (ids.AccountID, ids.BuyerID) {
	t.Helper()
	ctx := context.Background()
	var id ids.AccountID
	if err := f.db.Conn(ctx).QueryRow(ctx, "INSERT INTO identity.accounts (id) VALUES ($1) RETURNING id", uuid.NewV7()).Scan(&id); err != nil {
		t.Fatal(err)
	}
	if err := f.buyers.OnAccountCreated(ctx, identity.AccountCreated{AccountID: id, Name: "測試買家"}); err != nil {
		t.Fatal(err)
	}
	p, err := f.buyers.Profile(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	return id, p.BuyerID
}

func (f *offboardingFixture) store(t *testing.T, accountID ids.AccountID) seller.Store {
	t.Helper()
	s, err := f.sellers.Apply(context.Background(), seller.ApplyInput{AcceptedAgreements: seller.CurrentApplyAcceptances(), AccountID: accountID, StoreName: "測試小店"})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (f *offboardingFixture) count(t *testing.T, accountID ids.AccountID) int {
	t.Helper()
	var n int
	if err := f.db.Conn(context.Background()).QueryRow(context.Background(), "SELECT count(*) FROM offboarding.deletion_requests WHERE account_id=$1", accountID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func offboardingAdminRequest(accountID ids.AccountID) offboarding.RequestInput {
	adminID := idfixture.Admin(99)
	return offboarding.RequestInput{AccountID: accountID, Requester: offboarding.Admin, OperatorAdminID: &adminID, Reason: "管理員刪除帳號"}
}

func (f *offboardingFixture) lockedNow(t *testing.T, sql string, args ...any) bool {
	t.Helper()
	var n int64
	err := f.db.Conn(context.Background()).QueryRow(context.Background(), sql, args...).Scan(&n)
	var pe *pgconn.PgError
	switch {
	case err == nil:
		return false
	case errors.As(err, &pe) && pe.Code == "55P03":
		return true
	default:
		t.Fatalf("%v\n%s", err, sql)
		return false
	}
}

func TestDeletionLocksBuyerAndSellerBeforeSocialRows(t *testing.T) {
	for name, open := range map[string]bool{"申請進入等待": true, "直接關閉": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			f := newOffboardingFixture(t)
			sm := f.modules.Social
			events.Subscribe(f.bus, sm.OnBuyerDeletionRequested)
			events.Subscribe(f.bus, sm.OnBuyerDeleted)
			id, buyerID := f.account(t)
			s := f.store(t, id)
			postID, commentID := uuid.NewV7(), uuid.NewV7()
			if _, err := f.db.Conn(ctx).Exec(ctx, `INSERT INTO social.posts (id, store_id, body, status, created_at, updated_at) VALUES ($1, $2, 'x', 'DRAFT', now(), now())`, postID, s.StoreID); err != nil {
				t.Fatal(err)
			}
			if _, err := f.db.Conn(ctx).Exec(ctx, `INSERT INTO social.comments (id, post_id, actor_kind, actor_id, body, created_at, updated_at) VALUES ($1, $2, 'BUYER', $3, 'c', now(), now())`, commentID, postID, buyerID); err != nil {
				t.Fatal(err)
			}
			if open {
				f.openOrder(t, buyerID, s.StoreID)
			}

			socialTouched := func() bool {
				return f.lockedNow(t, "SELECT 1 FROM social.comments WHERE id = $1 FOR NO KEY UPDATE NOWAIT", commentID)
			}
			f.requestHeldOnStoreRow(t, id, buyerID, s.StoreID, "social 的留言列", socialTouched)
			var n int64
			if err := f.db.Conn(ctx).QueryRow(ctx, "SELECT count(*) FROM social.inactive_authors WHERE buyer_id = $1", buyerID).Scan(&n); err != nil || n != 1 {
				t.Fatalf("social 的複本 %d %v", n, err)
			}
		})
	}
}

func TestDeletionLocksBuyerAndSellerBeforeReviewRows(t *testing.T) {
	for name, open := range map[string]bool{"申請進入等待": true, "直接關閉": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			f := newOffboardingFixture(t)
			rm := f.modules.Review
			events.Subscribe(f.bus, rm.OnBuyerDeletionRequested)
			events.Subscribe(f.bus, rm.OnBuyerDeleted)
			id, buyerID := f.account(t)
			s := f.store(t, id)
			if _, err := f.db.Conn(ctx).Exec(ctx, `INSERT INTO review.reviews (id, order_no, order_item_id, buyer_id, store_id, product_id, rating, sku_name, price, currency, created_at)
				VALUES ($1, 'N1', gen_random_uuid(), $2, $3, $4, 5, 'sku', 1, 'TWD', now())`, uuid.NewV7(), buyerID, s.StoreID, uuid.NewV7()); err != nil {
				t.Fatal(err)
			}
			if open {
				f.openOrder(t, buyerID, s.StoreID)
			}

			reviewTouched := func() bool {
				var n int64
				err := f.db.Conn(ctx).QueryRow(ctx, `SELECT count(*) FROM pg_locks l JOIN pg_class c ON c.oid = l.relation
					WHERE c.relnamespace = 'review'::regnamespace AND l.mode IN ('RowExclusiveLock', 'RowShareLock') AND l.granted
					AND l.database = (SELECT oid FROM pg_database WHERE datname = current_database())`).Scan(&n)
				if err != nil {
					t.Fatal(err)
				}
				return n > 0
			}
			f.requestHeldOnStoreRow(t, id, buyerID, s.StoreID, "review 的表", reviewTouched)
			if n := queuedJobs(t, f.db, "review.hide_author"); n != 1 || queuedJobs(t, f.db, "review.purge_author") != 0 {
				t.Fatalf("review 的隱藏 job %d 個（每條刪帳路徑只發一個買家事件，排一次），刪帳不排清除", n)
			}
			var n int64
			if err := f.db.Conn(ctx).QueryRow(ctx, "SELECT count(*) FROM review.reviews WHERE buyer_id = $1", buyerID).Scan(&n); err != nil || n != 1 {
				t.Fatalf("訂閱者不刪評價列：%d %v", n, err)
			}
		})
	}
}

func TestDeletionLocksBuyerAndSellerBeforeImRows(t *testing.T) {
	for name, open := range map[string]bool{"申請進入等待": true, "直接關閉": false} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			f := newOffboardingFixture(t)
			m := f.modules.IM
			events.Subscribe(f.bus, m.OnBuyerDeleted)
			id, buyerID := f.account(t)
			s := f.store(t, id)
			convID := uuid.NewV7()
			if _, err := f.db.Conn(ctx).Exec(ctx, `INSERT INTO im.conversations (id, buyer_id, store_id, last_seq, buyer_last_read_seq, last_message_at, created_at)
				VALUES ($1, $2, $3, 1, 1, now(), now())`, convID, buyerID, s.StoreID); err != nil {
				t.Fatal(err)
			}
			if _, err := f.db.Conn(ctx).Exec(ctx, `INSERT INTO im.messages (id, conversation_id, seq, sender_kind, message_type, content, created_at, request_id)
				VALUES ($1, $2, 1, 'BUYER', 'TEXT', 'hi', now(), gen_random_uuid())`, uuid.NewV7(), convID); err != nil {
				t.Fatal(err)
			}
			if open {
				f.openOrder(t, buyerID, s.StoreID)
			}

			imTouched := func() bool {
				var n int64
				err := f.db.Conn(ctx).QueryRow(ctx, `SELECT count(*) FROM pg_locks l JOIN pg_class c ON c.oid = l.relation
					WHERE c.relnamespace = 'im'::regnamespace AND l.mode IN ('RowExclusiveLock', 'RowShareLock') AND l.granted
					AND l.database = (SELECT oid FROM pg_database WHERE datname = current_database())`).Scan(&n)
				if err != nil {
					t.Fatal(err)
				}
				return n > 0
			}
			f.requestHeldOnStoreRow(t, id, buyerID, s.StoreID, "im 的表", imTouched)
			var n int64
			if err := f.db.Conn(ctx).QueryRow(ctx, "SELECT count(*) FROM im.messages WHERE erased_at IS NULL").Scan(&n); err != nil || n != 1 {
				t.Fatalf("訂閱者不抹訊息列：%d %v", n, err)
			}
			if want := map[bool]int{true: 0, false: 1}[open]; queuedJobs(t, f.db, "im.hide_buyer") != want || queuedJobs(t, f.db, "im.erase_party") != 0 {
				t.Fatalf("im 的隱藏 job %d 個，預期 %d（只訂 BuyerDeleted：申請進入等待時不排，關閉時才排），刪帳不排抹除", queuedJobs(t, f.db, "im.hide_buyer"), want)
			}
		})
	}
}

func TestStoreRetiredLocksSellerBeforeImRows(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newOffboardingFixture(t)
	m := f.modules.IM
	events.Subscribe(f.bus, m.OnStoreRetired)
	id, _ := f.account(t)
	s := f.store(t, id)
	err := f.db.InTx(ctx, func(ctx context.Context) error {
		var n uuid.UUID
		if err := f.db.Conn(ctx).QueryRow(ctx, "SELECT store_id FROM seller.stores WHERE store_id = $1 FOR UPDATE", s.StoreID).Scan(&n); err != nil {
			return err
		}
		return events.Publish(ctx, f.bus, seller.StoreRetired{EventID: uuid.NewV7(), OccurredAt: time.Now(), StoreID: s.StoreID, StoreCode: s.StoreCode, AccountID: id})
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := queuedJobs(t, f.db, "im.erase_party"); n != 1 {
		t.Fatalf("im 的抹除 job %d 個", n)
	}
}

func TestStoreRetiredLocksSellerBeforeCrmRows(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newOffboardingFixture(t)
	m := f.modules.CRM
	events.Subscribe(f.bus, m.OnStoreRetired)
	id, _ := f.account(t)
	s := f.store(t, id)
	err := f.db.InTx(ctx, func(ctx context.Context) error {
		var n uuid.UUID
		if err := f.db.Conn(ctx).QueryRow(ctx, "SELECT store_id FROM seller.stores WHERE store_id = $1 FOR UPDATE", s.StoreID).Scan(&n); err != nil {
			return err
		}
		return events.Publish(ctx, f.bus, seller.StoreRetired{EventID: uuid.NewV7(), OccurredAt: time.Now(), StoreID: s.StoreID, StoreCode: s.StoreCode, AccountID: id})
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := queuedJobs(t, f.db, "crm.erase_party"); n != 1 {
		t.Fatalf("crm 的清除 job %d 個", n)
	}
}

func (f *offboardingFixture) requestHeldOnStoreRow(t *testing.T, accountID ids.AccountID, buyerID ids.BuyerID, storeID ids.StoreID, upper string, touched func() bool) {
	t.Helper()
	ctx := context.Background()
	held, release, holdDone := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		holdDone <- f.db.InTx(ctx, func(ctx context.Context) error {
			var n uuid.UUID
			if err := f.db.Conn(ctx).QueryRow(ctx, "SELECT store_id FROM seller.stores WHERE store_id = $1 FOR UPDATE", storeID).Scan(&n); err != nil {
				return err
			}
			close(held)
			<-release
			return nil
		})
	}()
	<-held
	reqDone := make(chan error, 1)
	go func() { _, err := f.deletion.Request(ctx, offboardingAdminRequest(accountID)); reqDone <- err }()
	deadline := time.Now().Add(15 * time.Second)
	for {
		var waiting int64
		if err := f.db.Conn(ctx).QueryRow(ctx, "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'").Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting > 0 {
			break
		}
		select {
		case err := <-reqDone:
			t.Fatalf("帳號刪除沒有停在店家列上就結束了：%v", err)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("帳號刪除沒有卡在鎖上")
		}
		time.Sleep(5 * time.Millisecond)
	}
	upperTouched := touched()
	buyerLocked := f.lockedNow(t, "SELECT 1 FROM buyer.buyers WHERE buyer_id = $1 FOR UPDATE NOWAIT", buyerID)
	close(release)
	if err := <-holdDone; err != nil {
		t.Fatal(err)
	}
	if err := <-reqDone; err != nil {
		t.Fatalf("放開店家列之後帳號刪除要完成：%v", err)
	}
	var problems []string
	if !buyerLocked {
		problems = append(problems, "停在店家列上的時候買家列沒有被鎖（規則 4：buyer 在 seller 之前）")
	}
	if upperTouched {
		problems = append(problems, "停在店家列上的時候 "+upper+"已經被動到（規則 4：上層模組在 seller 之後）")
	}
	if len(problems) > 0 {
		t.Fatal(strings.Join(problems, "；"))
	}
}

func TestClosingABuyerWaitsForAHeldAccountLockBeforeTouchingTheBuyer(t *testing.T) {
	for name, pending := range map[string]bool{"申請刪除": false, "完成等待中的申請": true} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			f := newOffboardingFixture(t)
			id, buyerID := f.account(t)
			run := func(ctx context.Context) error {
				_, err := f.deletion.Request(ctx, offboardingAdminRequest(id))
				return err
			}
			if pending {
				f.openOrder(t, buyerID, idfixture.Store(1))
				if err := run(context.Background()); err != nil {
					t.Fatal(err)
				}
				run = func(ctx context.Context) error {
					_, err := f.deletion.CompletePending(ctx, id)
					return err
				}
			}
			waited, buyerLocked := f.behindHeldAccountLock(t, id, buyerID, run)
			if !waited {
				t.Fatal("帳號列被持有時，關閉買家沒有等它提交")
			}
			if buyerLocked {
				t.Fatal("停在帳號列上的時候買家列已經被鎖（關閉買家要先鎖帳號列）")
			}
		})
	}
}

func (f *offboardingFixture) behindHeldAccountLock(t *testing.T, accountID ids.AccountID, buyerID ids.BuyerID, run func(context.Context) error) (waited, buyerLocked bool) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pids, release, held := make(chan int32, 1), make(chan struct{}), make(chan error, 1)
	go func() {
		held <- f.db.InTx(ctx, func(ctx context.Context) error {
			if _, err := f.modules.Identity.LockAccount(ctx, accountID); err != nil {
				return err
			}
			var pid int32
			if err := f.db.Conn(ctx).QueryRow(ctx, "SELECT pg_backend_pid()").Scan(&pid); err != nil {
				return err
			}
			pids <- pid
			select {
			case <-release:
				return nil
			case <-ctx.Done():
				return ctx.Err()
			}
		})
	}()
	var pid int32
	select {
	case pid = <-pids:
	case err := <-held:
		t.Fatalf("持有帳號鎖的 transaction 失敗：%v", err)
	}
	done := make(chan error, 1)
	go func() { done <- run(ctx) }()
	finished := false
	var runErr error
	for !waited && !finished {
		if err := f.db.Pool().QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_stat_activity WHERE datname = current_database() AND $1::int = ANY(pg_blocking_pids(pid)))", pid).Scan(&waited); err != nil {
			close(release)
			t.Fatalf("查等鎖狀態：%v", err)
		}
		select {
		case runErr = <-done:
			finished = true
		default:
		}
	}
	if waited {
		buyerLocked = f.lockedNow(t, "SELECT 1 FROM buyer.buyers WHERE buyer_id = $1 FOR UPDATE NOWAIT", buyerID)
	}
	close(release)
	if err := <-held; err != nil {
		t.Fatal(err)
	}
	if !finished {
		runErr = <-done
	}
	if runErr != nil {
		t.Fatal(runErr)
	}
	return waited, buyerLocked
}

func TestCompletePendingOnDeletedAccountToleratesConcurrentCompletion(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newOffboardingFixture(t)
	id, buyerID := f.account(t)
	f.openOrder(t, buyerID, idfixture.Store(1))
	if state, err := f.deletion.Request(ctx, offboardingAdminRequest(id)); err != nil || state != offboarding.PendingOrders {
		t.Fatalf("state=%s err=%v", state, err)
	}
	if _, err := f.db.Conn(ctx).Exec(ctx, "UPDATE identity.accounts SET deleted_at = now(), deletion_pending_at = NULL, email = NULL WHERE id = $1", id); err != nil {
		t.Fatal(err)
	}

	held, release, holdDone := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		holdDone <- f.db.InTx(ctx, func(ctx context.Context) error {
			var rid uuid.UUID
			if err := f.db.Conn(ctx).QueryRow(ctx, "SELECT id FROM offboarding.deletion_requests WHERE account_id = $1 AND status = 'PENDING_ORDERS' FOR UPDATE", id).Scan(&rid); err != nil {
				return err
			}
			close(held)
			<-release
			_, err := f.db.Conn(ctx).Exec(ctx, "UPDATE offboarding.deletion_requests SET status = 'COMPLETED', completed_at = now() WHERE id = $1", rid)
			return err
		})
	}()
	<-held
	type result struct {
		state offboarding.State
		err   error
	}
	done := make(chan result, 1)
	go func() { s, err := f.deletion.CompletePending(ctx, id); done <- result{s, err} }()
	deadline := time.Now().Add(15 * time.Second)
	for {
		var waiting int64
		if err := f.db.Conn(ctx).QueryRow(ctx, "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'").Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting > 0 {
			break
		}
		select {
		case r := <-done:
			t.Fatalf("CompletePending 沒有停在申請列上就結束了：%s %v", r.state, r.err)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("CompletePending 沒有卡在鎖上")
		}
		time.Sleep(5 * time.Millisecond)
	}
	close(release)
	if err := <-holdDone; err != nil {
		t.Fatal(err)
	}
	r := <-done
	if r.err != nil || r.state != offboarding.Completed {
		t.Fatalf("對方已完成同一筆申請：state=%s err=%v，預期 Completed 且沒有錯誤", r.state, r.err)
	}
	if f.count(t, id) != 1 {
		t.Fatal("申請列數量不是 1")
	}
}

func TestRequestOnDeletedAccountRecordsAttemptOnTheConcurrentlyCompletedRequest(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newOffboardingFixture(t)
	id, buyerID := f.account(t)
	f.openOrder(t, buyerID, idfixture.Store(1))
	if state, err := f.deletion.Request(ctx, offboardingAdminRequest(id)); err != nil || state != offboarding.PendingOrders {
		t.Fatalf("state=%s err=%v", state, err)
	}
	var pendingID uuid.UUID
	if err := f.db.Conn(ctx).QueryRow(ctx, "SELECT id FROM offboarding.deletion_requests WHERE account_id = $1 AND status = 'PENDING_ORDERS'", id).Scan(&pendingID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Conn(ctx).Exec(ctx, "UPDATE identity.accounts SET deleted_at = now(), deletion_pending_at = NULL, email = NULL WHERE id = $1", id); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Conn(ctx).Exec(ctx, "INSERT INTO offboarding.deletion_requests (id, account_id, status, requested_at, completed_at) VALUES ($1, $2, 'COMPLETED', now() + interval '1 hour', now() + interval '1 hour')", uuid.NewV7(), id); err != nil {
		t.Fatal(err)
	}

	held, release, holdDone := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		holdDone <- f.db.InTx(ctx, func(ctx context.Context) error {
			if _, err := f.db.Conn(ctx).Exec(ctx, "SELECT 1 FROM offboarding.deletion_requests WHERE id = $1 FOR UPDATE", pendingID); err != nil {
				return err
			}
			close(held)
			<-release
			_, err := f.db.Conn(ctx).Exec(ctx, "UPDATE offboarding.deletion_requests SET status = 'COMPLETED', completed_at = now() WHERE id = $1", pendingID)
			return err
		})
	}()
	<-held
	done := make(chan error, 1)
	go func() { _, err := f.deletion.Request(ctx, offboardingAdminRequest(id)); done <- err }()
	deadline := time.Now().Add(15 * time.Second)
	for {
		var waiting int64
		if err := f.db.Conn(ctx).QueryRow(ctx, "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'").Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		if waiting > 0 {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("Request 沒有停在申請列上就結束了：%v", err)
		default:
		}
		if time.Now().After(deadline) {
			t.Fatal("Request 沒有卡在鎖上")
		}
		time.Sleep(5 * time.Millisecond)
	}
	close(release)
	if err := <-holdDone; err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatalf("Request：%v", err)
	}
	var n int64
	if err := f.db.Conn(ctx).QueryRow(ctx, "SELECT count(*) FROM offboarding.request_attempts WHERE request_id = $1", pendingID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("待辦申請上的 attempt = %d，預期 2（第一次與並行完成後的這一次）", n)
	}
}

func TestDeletionCompletesAndPurgesTheDeviceTokensInOneTransaction(t *testing.T) {
	t.Parallel()
	request := func(f *offboardingFixture, ctx context.Context, id ids.AccountID) (offboarding.State, error) {
		return f.deletion.Request(ctx, offboardingAdminRequest(id))
	}
	completePending := func(f *offboardingFixture, ctx context.Context, id ids.AccountID) (offboarding.State, error) {
		return f.deletion.CompletePending(ctx, id)
	}
	for _, c := range []struct {
		name     string
		pending  bool
		complete func(*offboardingFixture, context.Context, ids.AccountID) (offboarding.State, error)
	}{
		{"Request 立即完成", false, request},
		{"Request 完成等待中的申請", true, request},
		{"CompletePending 完成等待中的申請", true, completePending},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			f := newOffboardingFixture(t)
			subscribeNotification(f.bus, f.modules.Notification)
			boom := errors.New("訂閱者失敗")
			failing := false
			events.Subscribe(f.bus, func(context.Context, identity.AccountDeleted) error {
				if failing {
					return boom
				}
				return nil
			})
			id, buyerID := f.account(t)
			if _, err := f.db.Conn(ctx).Exec(ctx, "INSERT INTO notification.device_tokens (token, account_id, app, last_registered_at) VALUES ('tok', $1, 'BUYER', now())", id); err != nil {
				t.Fatal(err)
			}
			if c.pending {
				f.openOrder(t, buyerID, idfixture.Store(1))
				if state, err := f.deletion.Request(ctx, offboardingAdminRequest(id)); err != nil || state != offboarding.PendingOrders {
					t.Fatalf("state=%s err=%v", state, err)
				}
				if _, err := f.db.Conn(ctx).Exec(ctx, "UPDATE ordering.orders SET status = 'COMPLETED', completed_at = now() WHERE buyer_id = $1", buyerID); err != nil {
					t.Fatal(err)
				}
			}
			type outcome struct {
				completed, pending, attempts, tokens int
				deleted                              bool
			}
			read := func() outcome {
				var o outcome
				if err := f.db.Conn(ctx).QueryRow(ctx, `SELECT
					(SELECT count(*) FROM offboarding.deletion_requests WHERE account_id = $1 AND status = 'COMPLETED'),
					(SELECT count(*) FROM offboarding.deletion_requests WHERE account_id = $1 AND status = 'PENDING_ORDERS'),
					(SELECT count(*) FROM offboarding.request_attempts a JOIN offboarding.deletion_requests r ON r.id = a.request_id WHERE r.account_id = $1),
					(SELECT count(*) FROM notification.device_tokens WHERE account_id = $1),
					(SELECT deleted_at IS NOT NULL FROM identity.accounts WHERE id = $1)`, id).Scan(&o.completed, &o.pending, &o.attempts, &o.tokens, &o.deleted); err != nil {
					t.Fatal(err)
				}
				return o
			}
			before := read()

			failing = true
			if _, err := c.complete(f, ctx, id); !errors.Is(err, boom) {
				t.Fatalf("err=%v，預期刪帳號失敗", err)
			}
			if got := read(); got != before {
				t.Fatalf("刪帳號失敗要整筆回滾：before=%+v after=%+v", before, got)
			}

			failing = false
			if state, err := c.complete(f, ctx, id); err != nil || state != offboarding.Completed {
				t.Fatalf("state=%s err=%v", state, err)
			}
			if got := read(); got.completed != 1 || got.pending != 0 || got.tokens != 0 || !got.deleted {
				t.Fatalf("after=%+v", got)
			}
		})
	}
}

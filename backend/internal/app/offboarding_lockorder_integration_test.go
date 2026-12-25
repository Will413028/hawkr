//go:build integration

package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/paymenttest"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/gcis"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/seal/sealtest"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

type offboardingQueue struct {
	mu    sync.Mutex
	kinds map[string]int
}

func (q *offboardingQueue) Enqueue(_ context.Context, args river.JobArgs, _ *river.InsertOpts) error {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.kinds == nil {
		q.kinds = map[string]int{}
	}
	q.kinds[args.Kind()]++
	return nil
}

func (q *offboardingQueue) count(kind string) int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.kinds[kind]
}

func (*offboardingQueue) EnqueueReport(context.Context, river.JobArgs, *river.InsertOpts) (bool, error) {
	return true, nil
}

type offboardingOrders struct{ open bool }

func (o *offboardingOrders) HasUnsettledOrders(context.Context, int64, int64) (bool, error) {
	return o.open, nil
}

func (*offboardingOrders) ListPaidStoreOrderIDs(context.Context, int64, uuid.UUID, int) ([]uuid.UUID, error) {
	return nil, nil
}

func (*offboardingOrders) CancelTerminatedStoreOrder(context.Context, int64, uuid.UUID) error {
	return nil
}

type offboardingWiring struct {
	logger   *slog.Logger
	accounts *identity.Module
	buyers   *buyer.Module
	catalog  *catalog.Module
	sellers  *seller.Module
	deletion *offboarding.Module
}

func newOffboardingWiring(t *testing.T, d *db.DB, bus *events.Bus, queue jobs.ReportingEnqueuer, identityJobs *jobs.Client, med interface {
	mediaPort
	catalog.FingerprintReader
}, orders *offboardingOrders) offboardingWiring {
	t.Helper()
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	accounts := identity.New(identity.Deps{Jobs: identityJobs, DB: d, Events: bus, Now: time.Now, Logger: logger})
	buyers := sellerfixture.BuyerWithFakes(buyer.Deps{DB: d, Events: bus, Now: time.Now, Logger: logger}, sellerfixture.BuyerFakes{Jobs: queue, Media: med})
	contentMatch := contentmatch.New(d, time.Now, uuid.NewV7)
	audit := adminaudit.New(d, time.Now)
	payments := sellerfixture.PaymentWithQueue(payment.Deps{DB: d, Events: bus, Inbox: newInbox(d, queue, logger), Audit: adminaudit.New(d, time.Now), Provider: paymenttest.Provider(paymenttest.NewFake()), Identity: accounts, Now: time.Now, Logger: logger}, queue)
	registry, err := gcis.New(gcis.Config{BaseURL: "https://example.test"})
	if err != nil {
		t.Fatal(err)
	}
	sellers := sellerfixture.SellerWithFakes(seller.Deps{DB: d, Events: bus, Identity: accounts, KYCMAC: sealtest.MAC(t), Payment: payments, ProductStores: sellerProducts{catalog: catalog.NewReader(d, time.Now)}, Now: time.Now, Logger: logger, Calendar: bizcalendar.New(d, audit), ContentMatch: contentMatch, Audit: audit}, sellerfixture.SellerFakes{Jobs: queue, Media: med, Registry: registry})
	catalogModule := newCatalogWithFakes(d, bus, med, buyers, sellers, queue, contentMatch, time.Now)
	deletion := offboarding.New(offboarding.Deps{DB: d, Identity: accounts, Buyer: buyers, Seller: sellers, Orders: orders, Ordering: orders, Events: bus, Jobs: queue, Now: time.Now, NewID: uuid.NewV7, Logger: logger})
	return offboardingWiring{logger: logger, accounts: accounts, buyers: buyers, catalog: catalogModule, sellers: sellers, deletion: deletion}
}

type offboardingFixture struct {
	offboardingWiring
	db     *db.DB
	bus    *events.Bus
	orders *offboardingOrders
	queue  *offboardingQueue
}

func newOffboardingFixture(t *testing.T) *offboardingFixture {
	t.Helper()
	d := pg.NewDB(t, testdb.Migrations(migrations()...))
	bus := events.NewBus()
	queue := &offboardingQueue{}
	orders := &offboardingOrders{}
	w := newOffboardingWiring(t, d, bus, queue, jobs.NewDiscard(), mediatest.NewFake(), orders)
	events.Subscribe(bus, w.buyers.OnAccountErasable)
	return &offboardingFixture{offboardingWiring: w, db: d, bus: bus, orders: orders, queue: queue}
}

func (f *offboardingFixture) account(t *testing.T) (int64, int64) {
	t.Helper()
	ctx := context.Background()
	var id int64
	if err := f.db.Conn(ctx).QueryRow(ctx, "INSERT INTO identity.accounts DEFAULT VALUES RETURNING id").Scan(&id); err != nil {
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

func (f *offboardingFixture) store(t *testing.T, accountID int64) seller.Store {
	t.Helper()
	s, err := f.sellers.Apply(context.Background(), seller.ApplyInput{AcceptedAgreements: seller.CurrentApplyAcceptances(), AccountID: accountID, StoreName: "測試小店"})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func (f *offboardingFixture) count(t *testing.T, accountID int64) int {
	t.Helper()
	var n int
	if err := f.db.Conn(context.Background()).QueryRow(context.Background(), "SELECT count(*) FROM offboarding.deletion_requests WHERE account_id=$1", accountID).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func offboardingAdminRequest(accountID int64) offboarding.RequestInput {
	adminID := int64(99)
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
			fingerprints := mediatest.NewFake()
			sm := newSocial(f.db, f.bus, f.queue, f.buyers, f.sellers, fingerprints, contentmatch.New(f.db, time.Now, uuid.NewV7), socialProducts{catalog: f.catalog}, social.ScheduleAuthorizerFunc(func(context.Context, social.ScheduledPublish) error { return social.ErrScheduleDenied }), f.logger)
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
			f.orders.open = open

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
			rm := reviewWithFakes(f.db, f.bus, f.queue, f.buyers, f.sellers, f.catalog, mediatest.NewFake(), &lifecycleReviewOrders{}, f.logger)
			events.Subscribe(f.bus, rm.OnBuyerDeletionRequested)
			events.Subscribe(f.bus, rm.OnBuyerDeleted)
			id, buyerID := f.account(t)
			s := f.store(t, id)
			if _, err := f.db.Conn(ctx).Exec(ctx, `INSERT INTO review.reviews (id, order_no, order_item_id, buyer_id, store_id, product_id, rating, sku_name, price, currency, created_at)
				VALUES ($1, 'N1', gen_random_uuid(), $2, $3, $4, 5, 'sku', 1, 'TWD', now())`, uuid.NewV7(), buyerID, s.StoreID, uuid.NewV7()); err != nil {
				t.Fatal(err)
			}
			f.orders.open = open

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
			if n := f.queue.count("review.hide_author"); n != 1 || f.queue.count("review.purge_author") != 0 {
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
			m := imWithFakes(f.db, f.bus, f.queue, f.buyers, f.sellers, mediatest.NewFake(), imNoOrders{}, f.logger)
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
			f.orders.open = open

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
			if want := map[bool]int{true: 0, false: 1}[open]; f.queue.count("im.hide_buyer") != want || f.queue.count("im.erase_party") != 0 {
				t.Fatalf("im 的隱藏 job %d 個，預期 %d（只訂 BuyerDeleted：申請進入等待時不排，關閉時才排），刪帳不排抹除", f.queue.count("im.hide_buyer"), want)
			}
		})
	}
}

func TestStoreRetiredLocksSellerBeforeImRows(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newOffboardingFixture(t)
	m := imWithFakes(f.db, f.bus, f.queue, f.buyers, f.sellers, mediatest.NewFake(), imNoOrders{}, f.logger)
	events.Subscribe(f.bus, m.OnStoreRetired)
	id, _ := f.account(t)
	s := f.store(t, id)
	err := f.db.InTx(ctx, func(ctx context.Context) error {
		var n int64
		if err := f.db.Conn(ctx).QueryRow(ctx, "SELECT store_id FROM seller.stores WHERE store_id = $1 FOR UPDATE", s.StoreID).Scan(&n); err != nil {
			return err
		}
		return events.Publish(ctx, f.bus, seller.StoreRetired{EventID: uuid.NewV7(), OccurredAt: time.Now(), StoreID: s.StoreID, StoreCode: s.StoreCode, AccountID: id})
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := f.queue.count("im.erase_party"); n != 1 {
		t.Fatalf("im 的抹除 job %d 個", n)
	}
}

func TestStoreRetiredLocksSellerBeforeCrmRows(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newOffboardingFixture(t)
	m := crmWithFakes(f.db, f.queue, f.buyers, f.sellers, f.logger)
	events.Subscribe(f.bus, m.OnStoreRetired)
	id, _ := f.account(t)
	s := f.store(t, id)
	err := f.db.InTx(ctx, func(ctx context.Context) error {
		var n int64
		if err := f.db.Conn(ctx).QueryRow(ctx, "SELECT store_id FROM seller.stores WHERE store_id = $1 FOR UPDATE", s.StoreID).Scan(&n); err != nil {
			return err
		}
		return events.Publish(ctx, f.bus, seller.StoreRetired{EventID: uuid.NewV7(), OccurredAt: time.Now(), StoreID: s.StoreID, StoreCode: s.StoreCode, AccountID: id})
	})
	if err != nil {
		t.Fatal(err)
	}
	if n := f.queue.count("crm.erase_party"); n != 1 {
		t.Fatalf("crm 的清除 job %d 個", n)
	}
}

func (f *offboardingFixture) requestHeldOnStoreRow(t *testing.T, accountID, buyerID, storeID int64, upper string, touched func() bool) {
	t.Helper()
	ctx := context.Background()
	held, release, holdDone := make(chan struct{}), make(chan struct{}), make(chan error, 1)
	go func() {
		holdDone <- f.db.InTx(ctx, func(ctx context.Context) error {
			var n int64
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

func TestCompletePendingOnDeletedAccountToleratesConcurrentCompletion(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	f := newOffboardingFixture(t)
	id, _ := f.account(t)
	f.orders.open = true
	if state, err := f.deletion.Request(ctx, offboardingAdminRequest(id)); err != nil || state != offboarding.PendingOrders {
		t.Fatalf("state=%s err=%v", state, err)
	}
	if _, err := f.db.Conn(ctx).Exec(ctx, "UPDATE identity.accounts SET deleted_at = now(), deletion_pending_at = NULL, email = NULL, suspended_at = NULL WHERE id = $1", id); err != nil {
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
	id, _ := f.account(t)
	f.orders.open = true
	if state, err := f.deletion.Request(ctx, offboardingAdminRequest(id)); err != nil || state != offboarding.PendingOrders {
		t.Fatalf("state=%s err=%v", state, err)
	}
	var pendingID uuid.UUID
	if err := f.db.Conn(ctx).QueryRow(ctx, "SELECT id FROM offboarding.deletion_requests WHERE account_id = $1 AND status = 'PENDING_ORDERS'", id).Scan(&pendingID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.db.Conn(ctx).Exec(ctx, "UPDATE identity.accounts SET deleted_at = now(), deletion_pending_at = NULL, email = NULL, suspended_at = NULL WHERE id = $1", id); err != nil {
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

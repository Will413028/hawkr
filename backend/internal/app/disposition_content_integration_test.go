//go:build integration

package app

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/assembly"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/paymenttest"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch/pdq"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/preservation"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/shippingfixture"
)

type dispositionFixture struct {
	t    *testing.T
	d    *db.DB
	bus  *events.Bus
	m    *assembly.Modules
	now  time.Time
	seed *visibilityFixture
}

func newDispositionFixture(t *testing.T) *dispositionFixture {
	t.Helper()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(migrations()...))
	f := &dispositionFixture{t: t, d: d, bus: events.NewBus(), now: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)}
	r := clockedResources(t, d, f.bus, func() time.Time { return f.now })
	r.Payment = paymenttest.Provider(paymenttest.NewFake())
	f.m = assembly.New(r)
	subscribeAppEvents(f.m, newTestServe(t, f.m, fakeModel()).Moderation.Retention())
	f.seed = &visibilityFixture{t: t, d: d, bus: f.bus, catalog: f.m.Catalog, seller: f.m.Seller, shipping: f.m.Shipping, media: f.m.Media, queue: f.m.Jobs, now: f.now}
	if _, err := d.Conn(context.Background()).Exec(context.Background(), `INSERT INTO bizcalendar.days (day, holiday, note)
SELECT d::date, EXTRACT(ISODOW FROM d)::int IN (6, 7), ''
FROM generate_series('2026-01-01'::date, '2027-12-31'::date, '1 day'::interval) AS d
ON CONFLICT DO NOTHING`); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *dispositionFixture) store() (accountID, storeID int64) {
	f.t.Helper()
	ctx := context.Background()
	if err := f.d.Conn(ctx).QueryRow(ctx, "INSERT INTO identity.accounts DEFAULT VALUES RETURNING id").Scan(&accountID); err != nil {
		f.t.Fatal(err)
	}
	if err := f.m.Buyer.OnAccountCreated(ctx, identity.AccountCreated{AccountID: accountID, Name: fmt.Sprintf("賣家%d", accountID)}); err != nil {
		f.t.Fatal(err)
	}
	storeID, err := sellerfixture.ExposableStore(ctx, f.d, accountID, f.now, shippingfixture.DefaultProfile(f.d, func() time.Time { return f.now }))
	if err != nil {
		f.t.Fatal(err)
	}
	return accountID, storeID
}

func (f *dispositionFixture) post(accountID, storeID int64) contentkind.ContentRef {
	f.t.Helper()
	ctx := context.Background()
	st, err := f.m.Seller.Store(ctx, storeID)
	if err != nil {
		f.t.Fatal(err)
	}
	p, err := f.m.Social.CreatePost(ctx, st, social.CreatePostInput{Body: "相同貼文", ImageToken: stagedImage(f.t, f.m.Media, accountID), Publish: true}, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	return contentkind.ContentRef{Kind: contentkind.Post, ID: p.ID}
}

func (f *dispositionFixture) product(accountID, storeID int64) contentkind.ContentRef {
	f.t.Helper()
	return contentkind.ContentRef{Kind: contentkind.Product, ID: f.seed.product(storeID, accountID, catalog.StatusDraft, 1).ID}
}

func (f *dispositionFixture) takedown(storeID int64, ref contentkind.ContentRef) seller.Measure {
	f.t.Helper()
	out, err := f.m.Seller.CreateMeasure(context.Background(), seller.CreateMeasureInput{
		AdminID: 7, StoreID: storeID, Kind: seller.MeasureContentTakedown, StatementToSeller: "詐騙訊息", Note: "內部紀錄",
		Violation: &seller.ViolationBasis{Finding: &seller.NewFinding{Category: policy.Fraud, Severity: seller.SeverityLow}},
		Takedown:  &seller.ContentTakedown{Contents: []seller.TakedownContent{{ContentRef: ref}}},
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return out.Measure
}

func (f *dispositionFixture) repost(root seller.Measure, rootKind contentkind.Kind, storeID int64, ref contentkind.ContentRef, distance int16, jaccard float64) seller.AssessRepostResult {
	f.t.Helper()
	ctx := context.Background()
	var hash pdq.Hash
	hash[0] = 0x52
	id, contentID := uuid.NewV7(), uuid.NewV7()
	registration := contentmatch.Registration{
		ID: id, MeasureID: root.ID, RootMeasureID: root.ID, ApplicableKinds: []contentkind.Kind{contentkind.Post},
		ContentKind: rootKind, ContentID: contentID, OwnerAccountID: root.AccountID, Fingerprint: hash, Quality: 91, Title: "相同商品標題", CreatedAt: f.now,
	}
	target, err := f.m.Seller.Store(ctx, storeID)
	if err != nil {
		f.t.Fatal(err)
	}
	var frozen []social.EvidenceSnapshot
	if err := f.d.InTx(ctx, func(ctx context.Context) error {
		var err error
		frozen, err = f.m.Social.FreezeEvidenceSnapshots(ctx, social.EvidenceFreezeInput{
			CaptureID: uuid.NewV7(), Holder: preservation.Holder{Kind: preservation.HolderMeasure, ID: root.ID},
			AccountID: target.AccountID, CapturedAt: f.now, Refs: []social.EvidenceRef{{Kind: contentkind.Kind(ref.Kind), ID: ref.ID}},
		})
		return err
	}); err != nil {
		f.t.Fatal(err)
	}
	if len(frozen) != 1 {
		f.t.Fatalf("貼文要有一份證據：%d", len(frozen))
	}
	var result seller.AssessRepostResult
	if err := f.d.InTx(ctx, func(ctx context.Context) error {
		return f.m.ContentMatch.Register(ctx, f.d.Conn(ctx), registration)
	}); err != nil {
		f.t.Fatal(err)
	}
	if err := f.d.InTx(ctx, func(ctx context.Context) error {
		var err error
		result, err = f.m.Seller.AssessRepostInTx(ctx, seller.AssessRepostInput{
			StoreID: storeID, Content: ref, EvidenceRef: &contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerSocial, SnapshotID: frozen[0].ID}, PDQDistance: distance, TitleJaccard: jaccard,
			Candidate: contentmatch.Candidate{
				ID: id, MeasureID: root.ID, RootMeasureID: root.ID, ContentKind: rootKind, ContentID: contentID,
				OwnerAccountID: root.AccountID, Fingerprint: hash, Quality: 91, Title: "相同商品標題",
			},
		})
		return err
	}); err != nil {
		f.t.Fatal(err)
	}
	return result
}

func (f *dispositionFixture) revoke(root seller.Measure) error {
	current, err := f.m.Seller.Measure(context.Background(), root.ID)
	if err != nil {
		return err
	}
	_, err = f.m.Seller.RevokeMeasure(context.Background(), seller.RevokeMeasureInput{
		MeasureID: root.ID, ExpectedVersion: current.Version, AdminID: 7, Reason: seller.RevokeAdminCorrection, RevokeFindings: true,
	})
	return err
}

func (f *dispositionFixture) count(query string, args ...any) int {
	f.t.Helper()
	var n int
	if err := f.d.Conn(context.Background()).QueryRow(context.Background(), query, args...).Scan(&n); err != nil {
		f.t.Fatalf("%v\n%s", err, query)
	}
	return n
}

func (f *dispositionFixture) waitForLockWaiters(n int) {
	f.t.Helper()
	deadline := time.Now().Add(15 * time.Second)
	for f.count("SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'") < n {
		if time.Now().After(deadline) {
			f.t.Fatalf("等不到 %d 個鎖等待者", n)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestRevokingAProductTakedownReleasesTheDerivedPostTakedownInLockOrder(t *testing.T) {
	t.Parallel()
	f := newDispositionFixture(t)
	accountA, storeA := f.store()
	accountB, storeB := f.store()
	root := f.takedown(storeA, f.product(accountA, storeA))
	copied := f.post(accountB, storeB)
	derived := f.repost(root, contentkind.Product, storeB, copied, 17, 0)
	if derived.Measure == nil {
		t.Fatalf("要自動下架轉貼：%+v", derived)
	}
	if catalogRows, socialRows := f.count("SELECT count(*) FROM catalog.content_takedowns"), f.count("SELECT count(*) FROM social.content_takedowns"); catalogRows != 1 || socialRows != 1 {
		t.Fatalf("撤銷前要各有一筆下架：catalog=%d social=%d", catalogRows, socialRows)
	}
	if err := f.revoke(root); err != nil {
		t.Fatal(err)
	}
	if n := f.count("SELECT count(*) FROM seller.measures WHERE id = ANY($1) AND status = 'REVOKED'", []uuid.UUID{root.ID, derived.Measure.ID}); n != 2 {
		t.Fatalf("兩個措施都要撤銷：%d", n)
	}
	for _, table := range []string{"catalog.content_takedowns", "social.content_takedowns", "catalog.pending_match_reviews", "social.pending_match_reviews"} {
		if n := f.count("SELECT count(*) FROM " + table); n != 0 {
			t.Errorf("%s 有殘留：%d", table, n)
		}
	}
}

func TestRevokingASourceWhileTheReposterStoreRetiresVoidsTheReviewOnce(t *testing.T) {
	t.Parallel()
	f := newDispositionFixture(t)
	ctx := context.Background()
	accountA, storeA := f.store()
	accountB, storeB := f.store()
	root := f.takedown(storeA, f.post(accountA, storeA))
	copied := f.post(accountB, storeB)
	pending := f.repost(root, contentkind.Post, storeB, copied, 18, 0.5)
	if pending.Review == nil || pending.Measure != nil {
		t.Fatalf("要是待審：%+v", pending)
	}
	if n := f.count("SELECT count(*) FROM social.pending_match_reviews WHERE review_id = $1", pending.Review.ID); n != 1 {
		t.Fatalf("貼文要在待審：%d", n)
	}
	if _, err := sellerfixture.Close(ctx, f.d, f.m.Seller, accountB); err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(seller.StoreRetireAfter + time.Second)

	var mu sync.Mutex
	voided := 0
	record := func(closed ...seller.MatchReviewClosed) {
		mu.Lock()
		defer mu.Unlock()
		for _, c := range closed {
			if c.ReviewID == pending.Review.ID && c.Status == seller.MatchReviewVoided {
				voided++
			}
		}
	}
	held, proceed := make(chan struct{}), make(chan struct{})
	var once sync.Once
	events.Subscribe(f.bus, func(_ context.Context, e seller.MatchReviewClosed) error {
		record(e)
		once.Do(func() {
			close(held)
			<-proceed
		})
		return nil
	})
	events.Subscribe(f.bus, func(_ context.Context, e seller.ContentReleased) error {
		record(e.ReviewsClosed...)
		return nil
	})
	retired := make(chan error, 1)
	go func() {
		_, err := f.m.Seller.PurgePII(ctx)
		retired <- err
	}()
	select {
	case <-held:
	case err := <-retired:
		t.Fatalf("退場沒有作廢待審：%v", err)
	}
	revoked := make(chan error, 1)
	go func() { revoked <- f.revoke(root) }()
	f.waitForLockWaiters(1)
	close(proceed)
	for name, done := range map[string]chan error{"退場": retired, "撤銷": revoked} {
		if err := <-done; err != nil {
			t.Fatalf("%s：%v", name, err)
		}
	}
	if voided != 1 {
		t.Errorf("待審只能作廢一次：%d", voided)
	}
	if n := f.count("SELECT count(*) FROM seller.stores WHERE store_id = $1 AND retired_at IS NOT NULL", storeB); n != 1 {
		t.Errorf("重刊者的店要退場：%d", n)
	}
	for _, table := range []string{"catalog.pending_match_reviews", "social.pending_match_reviews"} {
		if n := f.count("SELECT count(*) FROM " + table); n != 0 {
			t.Errorf("%s 有殘留：%d", table, n)
		}
	}
}

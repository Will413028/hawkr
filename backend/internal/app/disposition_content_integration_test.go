//go:build integration

package app

import (
	"context"
	"fmt"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/assembly"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/payment/paymenttest"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/pdq"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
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
	serve := newTestServe(t, f.m, fakeModel())
	subscribeAppEvents(f.m, serve.Moderation.Retention(), serve.Moderation.Sanctions())
	f.seed = &visibilityFixture{t: t, d: d, bus: f.bus, catalog: f.m.Catalog, seller: f.m.Seller, shipping: f.m.Shipping, media: f.m.Media, queue: f.m.Jobs, now: f.now}
	if _, err := d.Conn(context.Background()).Exec(context.Background(), `INSERT INTO bizcalendar.days (day, holiday, note)
SELECT d::date, EXTRACT(ISODOW FROM d)::int IN (6, 7), ''
FROM generate_series('2026-01-01'::date, '2027-12-31'::date, '1 day'::interval) AS d
ON CONFLICT DO NOTHING`); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *dispositionFixture) store() (accountID ids.AccountID, storeID ids.StoreID) {
	f.t.Helper()
	ctx := context.Background()
	if err := f.d.Conn(ctx).QueryRow(ctx, "INSERT INTO identity.accounts (id) VALUES ($1) RETURNING id", uuid.NewV7()).Scan(&accountID); err != nil {
		f.t.Fatal(err)
	}
	if err := f.m.Buyer.OnAccountCreated(ctx, identity.AccountCreated{AccountID: accountID, Name: fmt.Sprintf("賣家%s", accountID)}); err != nil {
		f.t.Fatal(err)
	}
	storeID, err := sellerfixture.ExposableStore(ctx, f.d, accountID, f.now, shippingfixture.DefaultProfile(f.d, func() time.Time { return f.now }))
	if err != nil {
		f.t.Fatal(err)
	}
	return accountID, storeID
}

func (f *dispositionFixture) post(accountID ids.AccountID, storeID ids.StoreID) contentkind.ContentRef {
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

func (f *dispositionFixture) product(accountID ids.AccountID, storeID ids.StoreID) contentkind.ContentRef {
	f.t.Helper()
	return contentkind.ContentRef{Kind: contentkind.Product, ID: f.seed.product(storeID, accountID, catalog.StatusDraft, 1).ID.UUID()}
}

func (f *dispositionFixture) takedown(storeID ids.StoreID, ref contentkind.ContentRef) moderation.Measure {
	f.t.Helper()
	out, err := moderationOf(f.m).CreateMeasure(context.Background(), moderation.CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(7), StoreID: storeID, Kind: moderation.MeasureContentTakedown, Statement: "詐騙訊息", Note: "內部紀錄",
		Violation: &moderation.ViolationBasis{Finding: &moderation.NewFinding{Category: policy.Fraud, Severity: moderation.SeverityLow}},
		Takedown:  &moderation.ContentTakedown{Contents: withImages(moderationOf(f.m), []moderation.TakedownContent{{ContentRef: ref}})},
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return out.Measure
}

func (f *dispositionFixture) repost(root moderation.Measure, rootKind contentkind.Kind, storeID ids.StoreID, ref contentkind.ContentRef, distance int16, jaccard float64) moderation.AssessRepostResult {
	f.t.Helper()
	ctx := context.Background()
	var hash pdq.Hash
	hash[0] = 0x52
	id, contentID := ids.New[ids.BankEntryID](uuid.NewV7), uuid.NewV7()
	registration := contentmatch.Registration{
		SnapshotID: uuid.NewV7(),
		AssetID:    ids.New[ids.AssetID](uuid.NewV7),
		ID:         id, MeasureID: root.ID, RootMeasureID: root.ID, ApplicableKinds: []contentkind.Kind{contentkind.Post},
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
			CaptureID: uuid.NewV7(), Holder: preservation.Holder{Kind: preservation.HolderMeasure, ID: root.ID.UUID()},
			AccountID: target.AccountID, CapturedAt: f.now, Refs: []social.EvidenceRef{{Kind: contentkind.Kind(ref.Kind), ID: ref.ID}},
		})
		return err
	}); err != nil {
		f.t.Fatal(err)
	}
	if len(frozen) != 1 {
		f.t.Fatalf("貼文要有一份證據：%d", len(frozen))
	}
	var result moderation.AssessRepostResult
	if err := f.d.InTx(ctx, func(ctx context.Context) error {
		return f.m.ContentMatch.Register(ctx, registration)
	}); err != nil {
		f.t.Fatal(err)
	}
	if err := f.d.InTx(ctx, func(ctx context.Context) error {
		var err error
		result, err = moderationOf(f.m).AssessRepostInTx(ctx, moderation.AssessRepostInput{
			Identity: "identity",
			StoreID:  storeID, Content: ref, EvidenceRef: &contentkind.EvidenceSnapshotRef{OwnerKind: contentkind.EvidenceOwnerSocial, SnapshotID: frozen[0].ID}, PDQDistance: distance, TitleJaccard: jaccard, ContentAssetID: ids.New[ids.AssetID](uuid.NewV7),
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

func (f *dispositionFixture) revoke(root moderation.Measure) error {
	current, err := moderationOf(f.m).Measure(context.Background(), root.ID)
	if err != nil {
		return err
	}
	_, err = moderationOf(f.m).RevokeMeasure(context.Background(), moderation.RevokeMeasureInput{Action: "test",
		MeasureID: root.ID, ExpectedVersion: current.Version, AdminID: idfixture.Admin(7), Reason: moderation.RevokeAdminCorrection, RevokeFindings: true,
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
	if n := f.count("SELECT count(*) FROM moderation.measures WHERE id = ANY($1) AND status = 'REVOKED'", []ids.MeasureID{root.ID, derived.Measure.ID}); n != 2 {
		t.Fatalf("兩個措施都要撤銷：%d", n)
	}
	for _, table := range []string{"catalog.content_takedowns", "social.content_takedowns", "catalog.match_holds", "social.match_holds"} {
		if n := f.count("SELECT count(*) FROM " + table); n != 0 {
			t.Errorf("%s 有殘留：%d", table, n)
		}
	}
}

func TestRevokingASourceWaitsForTheStoreOfItsOpenReview(t *testing.T) {
	t.Parallel()
	f := newDispositionFixture(t)
	ctx := context.Background()
	accountA, storeA := f.store()
	accountB, storeB := f.store()
	root := f.takedown(storeA, f.post(accountA, storeA))
	pending := f.repost(root, contentkind.Post, storeB, f.post(accountB, storeB), 18, 0.5)
	if pending.Review == nil || pending.Measure != nil {
		t.Fatalf("要是待審：%+v", pending)
	}
	blocker, err := f.d.Pool().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = blocker.Rollback(context.Background()) })
	if _, err := blocker.Exec(ctx, "SELECT 1 FROM seller.stores WHERE store_id = $1 FOR UPDATE", storeB); err != nil {
		t.Fatal(err)
	}
	revoked := make(chan error, 1)
	go func() { revoked <- f.revoke(root) }()
	deadline := time.Now().Add(15 * time.Second)
	for f.count("SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'") == 0 {
		select {
		case err := <-revoked:
			t.Fatalf("撤銷沒有等重刊者的店家鎖就結束：%v", err)
		case <-time.After(10 * time.Millisecond):
		}
		if time.Now().After(deadline) {
			t.Fatal("撤銷沒有在重刊者的店家鎖上等待")
		}
	}
	if err := blocker.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-revoked; err != nil {
		t.Fatal(err)
	}
	if n := f.count("SELECT count(*) FROM moderation.match_reviews WHERE id = $1 AND status = 'VOIDED'", pending.Review.ID); n != 1 {
		t.Errorf("來源撤銷後待審要作廢：%d", n)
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
	if _, err := sellerfixture.Close(ctx, f.d, f.m.Seller, accountB); err != nil {
		t.Fatal(err)
	}
	f.now = f.now.Add(seller.StoreRetireAfter + time.Second)

	for _, stmt := range []string{
		`CREATE TABLE voided_reviews (review_id uuid NOT NULL)`,
		`CREATE FUNCTION record_voided_review() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN INSERT INTO voided_reviews VALUES (NEW.id); RETURN NEW; END $$`,
		`CREATE TRIGGER record_voided_review AFTER UPDATE ON moderation.match_reviews FOR EACH ROW WHEN (NEW.status = 'VOIDED') EXECUTE FUNCTION record_voided_review()`,
	} {
		mustExec(t, f.d, stmt)
	}
	blocker, err := f.d.Pool().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = blocker.Rollback(context.Background()) })
	if _, err := blocker.Exec(ctx, "SELECT 1 FROM moderation.match_reviews WHERE id = $1 FOR UPDATE", pending.Review.ID); err != nil {
		t.Fatal(err)
	}
	retired := make(chan error, 1)
	go func() {
		_, err := f.m.Seller.PurgePII(ctx)
		retired <- err
	}()
	f.waitForLockWaiters(1)
	revoked := make(chan error, 1)
	go func() { revoked <- f.revoke(root) }()
	f.waitForLockWaiters(2)
	if err := blocker.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	for name, done := range map[string]chan error{"退場": retired, "撤銷": revoked} {
		if err := <-done; err != nil {
			t.Fatalf("%s：%v", name, err)
		}
	}
	if voided := f.count("SELECT count(*) FROM voided_reviews WHERE review_id = $1", pending.Review.ID); voided != 1 {
		t.Errorf("待審只能作廢一次：%d", voided)
	}
	if n := f.count("SELECT count(*) FROM seller.stores WHERE store_id = $1 AND retired_at IS NOT NULL", storeB); n != 1 {
		t.Errorf("重刊者的店要退場：%d", n)
	}
	for _, table := range []string{"catalog.match_holds", "social.match_holds"} {
		if n := f.count("SELECT count(*) FROM " + table); n != 0 {
			t.Errorf("%s 有殘留：%d", table, n)
		}
	}
}

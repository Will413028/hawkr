//go:build integration

package app

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"io"
	"log/slog"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/assembly"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/shipping"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/contentaction"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/pdq"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/shippingfixture"
)

type visibilityFixture struct {
	repostJob  *moderation.Repost
	t          *testing.T
	d          *db.DB
	bus        *events.Bus
	catalog    *catalog.Module
	seller     *seller.Module
	moderation *moderation.Module
	shipping   *shipping.Module
	media      *media.Module
	objects    *sellerfixture.MemoryStore
	queue      *jobs.Client
	now        time.Time
	seq        int
}

func newVisibilityFixture(t *testing.T) *visibilityFixture {
	t.Helper()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(migrations()...))
	bus := events.NewBus()
	f := &visibilityFixture{t: t, d: d, bus: bus, now: time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)}
	f.objects = sellerfixture.NewMemoryStore()
	m := assembly.New(f.resources(bus))
	f.queue, f.media, f.seller, f.shipping, f.catalog = m.Jobs, m.Media, m.Seller, m.Shipping, m.Catalog
	f.moderation = moderationOf(m)
	subscribeSanctions(bus, f.moderation.Sanctions())
	subscribeRepostQueue(bus, m.RepostQueue)
	f.repostJob = moderation.NewRepost(moderation.RepostDeps{DB: d, Jobs: m.Jobs, Catalog: m.Catalog, Social: m.Social, ContentMatch: m.ContentMatch, Sanctions: f.moderation.Sanctions(), Logger: slog.New(slog.DiscardHandler)})
	subscribeCatalogShippingProfiles(bus, f.catalog)
	return f
}

func (f *visibilityFixture) resources(bus *events.Bus) assembly.Resources {
	f.t.Helper()
	r := clockedResources(f.t, f.d, bus, func() time.Time { return f.now })
	r.MediaStore = f.objects.ObjectStore()
	return r
}

func (f *visibilityFixture) confirmedImage(accountID ids.AccountID) ids.AssetID {
	f.t.Helper()
	token := stagedImage(f.t, f.media, accountID)
	var asset media.ConfirmedAsset
	if err := f.d.InTx(context.Background(), func(ctx context.Context) error {
		var err error
		asset, err = f.media.Confirm(ctx, media.Uploader{AccountID: accountID}, token, media.VisibilityPublic)
		return err
	}); err != nil {
		f.t.Fatal(err)
	}
	return asset.ID
}

func (f *visibilityFixture) processCopies(want int) {
	f.t.Helper()
	if n, err := f.media.ProcessCopies(context.Background()); err != nil || n != want {
		f.t.Fatalf("完成 SECURE 副本 = %d, %v", n, err)
	}
}

func (f *visibilityFixture) assetState(assetID ids.AssetID) media.AssetState {
	f.t.Helper()
	state, err := media.AssetStateOf(context.Background(), f.d, assetID)
	if err != nil {
		f.t.Fatal(err)
	}
	return state
}

func (f *visibilityFixture) deleted(assetID ids.AssetID) bool {
	f.t.Helper()
	state := f.assetState(assetID)
	return state == media.AssetDeleting || state == media.AssetDeleted
}

func (f *visibilityFixture) authorityOrder(storeID ids.StoreID, accountID ids.AccountID, products []ids.ProductID, kind moderation.AuthorityOrderKind) moderation.AdminAuthorityOrder {
	f.t.Helper()
	list := make([]string, len(products))
	for i, id := range products {
		list[i] = id.String()
	}
	result, err := f.moderation.CreateAuthorityOrder(context.Background(), moderation.CreateAuthorityOrderInput{
		AdminID: idfixture.Admin(7), Action: "/test/CreateAuthorityOrder", Agency: "臺北市政府", DocumentNo: uuid.NewV7().String(), ReceivedAt: f.now, Kind: kind, Summary: "商品資料調取",
		Targets: []moderation.AuthorityTargetInput{{AccountID: accountID, StoreID: &storeID, ProductIDs: list}},
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return result.Order
}

func TestAuthorityOrderTargetsFreezeSnapshotAndCopies(t *testing.T) {
	t.Parallel()
	f := newVisibilityFixture(t)
	storeID, accountID := f.store()
	p := f.product(storeID, accountID, catalog.StatusActive, 5)
	order := f.authorityOrder(storeID, accountID, []ids.ProductID{p.ID}, moderation.AuthorityRestrictProduct)
	var snapshotID uuid.UUID
	var captureID uuid.UUID
	if err := f.d.Pool().QueryRow(context.Background(), "SELECT id, capture_id FROM catalog.evidence_snapshots WHERE capture_id = $1 AND product_id = $2", order.ID, p.ID).Scan(&snapshotID, &captureID); err != nil {
		t.Fatal(err)
	}
	if captureID != order.ID.UUID() {
		t.Fatalf("capture_id=%s, want order %s", captureID, order.ID)
	}
	snapshot, err := f.catalog.GetEvidenceSnapshot(context.Background(), snapshotID)
	if err != nil || snapshot.Content.Title != p.Title || len(snapshot.Content.Gallery) != 1 || snapshot.Content.Gallery[0].SecureAssetID == snapshot.Content.Gallery[0].OriginalAssetID {
		t.Fatalf("snapshot=%+v err=%v", snapshot, err)
	}
	var copyVisibility string
	if err := f.d.Pool().QueryRow(context.Background(), "SELECT visibility FROM media.assets WHERE id = $1", snapshot.Content.Gallery[0].SecureAssetID).Scan(&copyVisibility); err != nil {
		t.Fatal(err)
	}
	if snapshot.Content.Gallery[0].OriginalAssetID != p.Gallery[0].AssetID || copyVisibility != "SECURE" {
		t.Fatalf("copy=%s of %s", copyVisibility, snapshot.Content.Gallery[0].OriginalAssetID)
	}
	var until time.Time
	if err := f.d.Pool().QueryRow(context.Background(), "SELECT until FROM preservation.holds WHERE owner_module = 'catalog' AND subject_id = ($1::uuid)::text AND holder_kind = 'AUTHORITY_ORDER' AND holder_id = $2", snapshotID, order.ID).Scan(&until); err != nil {
		t.Fatal(err)
	}
	if !until.Equal(order.HoldUntil) {
		t.Fatalf("hold until=%v, want %v", until, order.HoldUntil)
	}
	if err := f.d.InTx(context.Background(), func(ctx context.Context) error {
		return events.Publish(ctx, f.bus, seller.StoreRetired{StoreID: storeID, AccountID: accountID, OccurredAt: f.now, EventID: uuid.NewV7()})
	}); err != nil {
		t.Fatal(err)
	}
	var holds int
	if err := f.d.Pool().QueryRow(context.Background(), "SELECT count(*) FROM preservation.holds WHERE subject_id = ($1::uuid)::text AND holder_kind = 'AUTHORITY_ORDER' AND holder_id = $2", snapshotID, order.ID).Scan(&holds); err != nil || holds != 1 {
		t.Fatalf("store retirement holds=%d err=%v", holds, err)
	}
}

func TestDeletingAShippingProfileClearsTheProductsThatUsedItInTheSameTransaction(t *testing.T) {
	t.Parallel()
	f := newVisibilityFixture(t)
	ctx := context.Background()
	storeID, accountID := f.store()
	optionID, err := shippingfixture.StandardOptionID(ctx, f.shipping, storeID)
	if err != nil {
		t.Fatal(err)
	}
	in := shippingfixture.Profile(storeID, optionID)
	in.Name, in.IsDefault = "大件", false
	in.Zones[0].Rates[0].Amount = 300
	extra, err := f.shipping.CreateShippingProfile(ctx, in)
	if err != nil {
		t.Fatal(err)
	}
	cats, err := f.catalog.Categories(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var leaf ids.CategoryID
	for _, c := range cats {
		if c.IsLeaf() {
			leaf = c.ID
			break
		}
	}
	p, err := f.catalog.CreateProduct(ctx, storeID, media.Uploader{AccountID: accountID}, catalog.ProductInput{
		Title: "大件商品", CategoryID: leaf, Gallery: []catalog.Image{{Token: stagedImage(f.t, f.media, accountID)}}, ShippingProfileID: &extra.ID,
		Skus: []catalog.SkuInput{{Currency: "TWD", Price: 120, StockQty: 1}},
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if p.ShippingProfileID == nil || *p.ShippingProfileID != extra.ID {
		t.Fatalf("商品要綁著設定檔：%v", p.ShippingProfileID)
	}
	if err := f.shipping.DeleteShippingProfile(ctx, storeID, extra.ID, extra.Version); err != nil {
		t.Fatal(err)
	}
	after, err := f.catalog.Product(ctx, storeID, p.ID)
	if err != nil {
		t.Fatal(err)
	}
	if after.ShippingProfileID != nil {
		t.Fatalf("刪除設定檔後商品要回到預設：%v", *after.ShippingProfileID)
	}
}

func (f *visibilityFixture) extendOrder(order moderation.AdminAuthorityOrder) moderation.AdminAuthorityOrder {
	f.t.Helper()
	updated, err := f.moderation.ExtendAuthorityOrderHold(context.Background(), moderation.ExtendAuthorityOrderHoldInput{
		ID: order.ID, AdminID: idfixture.Admin(7), Action: "/test/ExtendAuthorityOrderHold", ExpectedVersion: order.Version, HoldUntil: order.HoldUntil.Add(1000 * time.Hour), Reason: "訴訟尚未結束",
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return updated
}

func TestExtendingAnOrderWithoutNamedProductsReportsNothingMissing(t *testing.T) {
	t.Parallel()
	f := newVisibilityFixture(t)
	storeID, accountID := f.store()
	order := f.authorityOrder(storeID, accountID, nil, moderation.AuthorityDataRequest)
	if got := f.extendOrder(order).MissingEvidenceProductIDs; len(got) != 0 {
		t.Fatalf("missing=%v", got)
	}
}

func TestExtendingAnOrderReportsOnlyTheSweptSnapshot(t *testing.T) {
	t.Parallel()
	f := newVisibilityFixture(t)
	ctx := context.Background()
	storeID, accountID := f.store()
	kept, swept := f.productWithoutImages(storeID, accountID), f.productWithoutImages(storeID, accountID)
	order := f.authorityOrder(storeID, accountID, []ids.ProductID{kept.ID, swept.ID}, moderation.AuthorityRestrictProduct)
	if _, err := f.d.Pool().Exec(ctx, "DELETE FROM catalog.evidence_snapshots WHERE capture_id = $1 AND product_id = $2", order.ID, swept.ID); err != nil {
		t.Fatal(err)
	}
	if got := f.extendOrder(order).MissingEvidenceProductIDs; !slices.Equal(got, []string{swept.ID.String()}) {
		t.Fatalf("missing=%v, want %s", got, swept.ID)
	}
}

func TestExtendingAnOrderWaitsForTheSweepHoldingTheSnapshot(t *testing.T) {
	t.Parallel()
	f := newVisibilityFixture(t)
	ctx := context.Background()
	storeID, accountID := f.store()
	p := f.productWithoutImages(storeID, accountID)
	order := f.authorityOrder(storeID, accountID, []ids.ProductID{p.ID}, moderation.AuthorityRestrictProduct)
	sweep, err := f.d.Pool().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = sweep.Rollback(ctx) }()
	if _, err := sweep.Exec(ctx, "DELETE FROM catalog.evidence_snapshots WHERE capture_id = $1", order.ID); err != nil {
		t.Fatal(err)
	}
	type result struct {
		order moderation.AdminAuthorityOrder
		err   error
	}
	done := make(chan result, 1)
	go func() {
		updated, err := f.moderation.ExtendAuthorityOrderHold(ctx, moderation.ExtendAuthorityOrderHoldInput{
			ID: order.ID, AdminID: idfixture.Admin(7), Action: "/test/ExtendAuthorityOrderHold", ExpectedVersion: order.Version, HoldUntil: order.HoldUntil.Add(1000 * time.Hour), Reason: "訴訟尚未結束",
		})
		done <- result{updated, err}
	}()
	deadline := time.After(10 * time.Second)
	for waiting := 0; waiting == 0; {
		select {
		case r := <-done:
			t.Fatalf("延長沒有等清除端：missing=%v err=%v", r.order.MissingEvidenceProductIDs, r.err)
		case <-deadline:
			t.Fatal("等不到延長被擋住")
		case <-time.After(20 * time.Millisecond):
		}
		if err := f.d.Pool().QueryRow(ctx, "SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'").Scan(&waiting); err != nil {
			t.Fatal(err)
		}
	}
	if err := sweep.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	r := <-done
	if r.err != nil || !slices.Equal(r.order.MissingEvidenceProductIDs, []string{p.ID.String()}) {
		t.Fatalf("missing=%v err=%v", r.order.MissingEvidenceProductIDs, r.err)
	}
}

func TestHoldExtendsWithAuthorityHoldUntil(t *testing.T) {
	t.Parallel()
	f := newVisibilityFixture(t)
	storeID, accountID := f.store()
	p := f.productWithoutImages(storeID, accountID)
	order := f.authorityOrder(storeID, accountID, []ids.ProductID{p.ID}, moderation.AuthorityRestrictProduct)
	until := f.now.Add(5000 * time.Hour)
	updated, err := f.moderation.ExtendAuthorityOrderHold(context.Background(), moderation.ExtendAuthorityOrderHoldInput{
		ID: order.ID, AdminID: idfixture.Admin(7), Action: "/test/ExtendAuthorityOrderHold", ExpectedVersion: order.Version, HoldUntil: until, Reason: "訴訟尚未結束",
	})
	if err != nil {
		t.Fatal(err)
	}
	var got time.Time
	if err := f.d.Pool().QueryRow(context.Background(), "SELECT until FROM preservation.holds WHERE owner_module = 'catalog' AND holder_kind = 'AUTHORITY_ORDER' AND holder_id = $1", order.ID).Scan(&got); err != nil || !got.Equal(updated.HoldUntil) {
		t.Fatalf("until=%v err=%v, want %v", got, err, updated.HoldUntil)
	}
}

func TestCompletingProviderOrderExtendsHold(t *testing.T) {
	t.Parallel()
	f := newVisibilityFixture(t)
	storeID, accountID := f.store()
	p := f.productWithoutImages(storeID, accountID)
	order := f.authorityOrder(storeID, accountID, []ids.ProductID{p.ID}, moderation.AuthorityDataRequest)
	f.now = f.now.Add(time.Hour)
	notifiedAt := f.now
	updated, err := f.moderation.CompleteAuthorityOrder(context.Background(), moderation.CompleteAuthorityOrderInput{
		ID: order.ID, AdminID: idfixture.Admin(7), Action: "/test/CompleteAuthorityOrder", ExpectedVersion: order.Version, ResolutionSummary: "已回覆",
		ProvideTime: &f.now, TargetNotices: []moderation.TargetNoticeInput{{Position: 0, Notice: moderation.AuthorityNoticeInput{Kind: moderation.AuthorityNoticeNotified, NotifiedAt: &notifiedAt}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	var got time.Time
	if err := f.d.Pool().QueryRow(context.Background(), "SELECT until FROM preservation.holds WHERE owner_module = 'catalog' AND holder_kind = 'AUTHORITY_ORDER' AND holder_id = $1", order.ID).Scan(&got); err != nil || !got.Equal(updated.HoldUntil) || !got.Equal(f.now.Add(4416*time.Hour)) {
		t.Fatalf("until=%v err=%v, want %v", got, err, f.now.Add(4416*time.Hour))
	}
}

func TestRevokedAuthorityOrderReleasesHold(t *testing.T) {
	t.Parallel()
	f := newVisibilityFixture(t)
	storeID, accountID := f.store()
	p := f.productWithoutImages(storeID, accountID)
	order := f.authorityOrder(storeID, accountID, []ids.ProductID{p.ID}, moderation.AuthorityRestrictProduct)
	if _, err := f.moderation.RevokeAuthorityOrder(context.Background(), moderation.RevokeAuthorityOrderInput{
		ID: order.ID, AdminID: idfixture.Admin(7), Action: "/test/RevokeAuthorityOrder", ExpectedVersion: order.Version, Reason: "登記錯誤",
	}); err != nil {
		t.Fatal(err)
	}
	var holds int
	if err := f.d.Pool().QueryRow(context.Background(), "SELECT count(*) FROM preservation.holds WHERE owner_module = 'catalog' AND holder_kind = 'AUTHORITY_ORDER' AND holder_id = $1", order.ID).Scan(&holds); err != nil || holds != 0 {
		t.Fatalf("holds=%d err=%v", holds, err)
	}
}

func TestUnknownProductInTargetsFailsRegistration(t *testing.T) {
	t.Parallel()
	f := newVisibilityFixture(t)
	storeID, accountID := f.store()
	id := ids.New[ids.ProductID](uuid.NewV7)
	documentNo := uuid.NewV7().String()
	_, err := f.moderation.CreateAuthorityOrder(context.Background(), moderation.CreateAuthorityOrderInput{
		AdminID: idfixture.Admin(7), Action: "/test/CreateAuthorityOrder", Agency: "臺北市政府", DocumentNo: documentNo, ReceivedAt: f.now, Kind: moderation.AuthorityRestrictProduct, Summary: "商品調取",
		Targets: []moderation.AuthorityTargetInput{{AccountID: accountID, StoreID: &storeID, ProductIDs: []string{id.String()}}},
	})
	requireAuthorityTargetProductError(t, err, id)
	var count int
	if err := f.d.Pool().QueryRow(context.Background(), "SELECT count(*) FROM moderation.authority_orders WHERE document_no = $1", documentNo).Scan(&count); err != nil || count != 0 {
		t.Fatalf("orders=%d err=%v", count, err)
	}
}

func TestAccountAuthorityTargetRejectsProductFromDifferentAccount(t *testing.T) {
	t.Parallel()
	f := newVisibilityFixture(t)
	_, targetAccountID := f.store()
	foreignStoreID, foreignAccountID := f.store()
	p := f.productWithoutImages(foreignStoreID, foreignAccountID)
	documentNo := uuid.NewV7().String()
	_, err := f.moderation.CreateAuthorityOrder(context.Background(), moderation.CreateAuthorityOrderInput{
		AdminID: idfixture.Admin(7), Action: "/test/CreateAuthorityOrder", Agency: "臺北市政府", DocumentNo: documentNo, ReceivedAt: f.now, Kind: moderation.AuthorityRestrictProduct, Summary: "商品調取",
		Targets: []moderation.AuthorityTargetInput{{AccountID: targetAccountID, ProductIDs: []string{p.ID.String()}}},
	})
	requireAuthorityTargetProductError(t, err, p.ID)
	var count int
	if err := f.d.Pool().QueryRow(context.Background(), "SELECT count(*) FROM moderation.authority_orders WHERE document_no = $1", documentNo).Scan(&count); err != nil || count != 0 {
		t.Fatalf("orders=%d err=%v", count, err)
	}
}

func requireAuthorityTargetProductError(t *testing.T, err error, productID ids.ProductID) {
	t.Helper()
	var targetErr *moderation.AuthorityOrderTargetEventError
	var contentErr *catalog.TakedownContentError
	if !errors.As(err, &targetErr) || targetErr.TargetPosition != 0 || !errors.As(err, &contentErr) || contentErr.Kind != contentkind.Product || contentErr.ID != productID.UUID() {
		t.Fatalf("error=%v, target=%+v content=%+v, want target[0].product_ids rejection for %s", err, targetErr, contentErr, productID)
	}
}

func (f *visibilityFixture) exec(sql string, args ...any) {
	f.t.Helper()
	if _, err := f.d.Pool().Exec(context.Background(), sql, args...); err != nil {
		f.t.Fatalf("%v\n%s", err, sql)
	}
}

func (f *visibilityFixture) store() (storeID ids.StoreID, accountID ids.AccountID) {
	f.t.Helper()
	ctx := context.Background()
	var err error
	if accountID, err = sellerfixture.NewAccount(ctx, f.d, f.now); err != nil {
		f.t.Fatal(err)
	}
	if storeID, err = sellerfixture.ExposableStore(ctx, f.d, accountID, f.now, shippingfixture.DefaultProfile(f.d, func() time.Time { return f.now })); err != nil {
		f.t.Fatal(err)
	}
	return storeID, accountID
}

func (f *visibilityFixture) product(storeID ids.StoreID, accountID ids.AccountID, status catalog.ProductStatus, stock int32) catalog.Product {
	f.t.Helper()
	ctx := context.Background()
	f.seq++
	cats, err := f.catalog.Categories(ctx)
	if err != nil {
		f.t.Fatal(err)
	}
	var leaf ids.CategoryID
	for _, c := range cats {
		if c.IsLeaf() {
			leaf = c.ID
			break
		}
	}
	p, err := f.catalog.CreateProduct(ctx, storeID, media.Uploader{AccountID: accountID}, catalog.ProductInput{
		Title: fmt.Sprintf("商品 %d", f.seq), CategoryID: leaf, Gallery: []catalog.Image{{Token: stagedImage(f.t, f.media, accountID)}},
		Skus: []catalog.SkuInput{{Currency: "TWD", Price: 120, StockQty: stock}},
	}, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	steps := map[catalog.ProductStatus][]catalog.ProductStatus{
		catalog.StatusDraft:    nil,
		catalog.StatusActive:   {catalog.StatusActive},
		catalog.StatusArchived: {catalog.StatusActive, catalog.StatusArchived},
	}
	for _, to := range steps[status] {
		if p, err = f.catalog.SetProductStatus(ctx, storeID, p.ID, p.Version, to, nil); err != nil {
			f.t.Fatal(err)
		}
	}
	return p
}

func (f *visibilityFixture) productWithoutImages(storeID ids.StoreID, accountID ids.AccountID) catalog.Product {
	f.t.Helper()
	cats, err := f.catalog.Categories(context.Background())
	if err != nil {
		f.t.Fatal(err)
	}
	var leaf ids.CategoryID
	for _, c := range cats {
		if c.IsLeaf() {
			leaf = c.ID
			break
		}
	}
	f.seq++
	p, err := f.catalog.CreateProduct(context.Background(), storeID, media.Uploader{AccountID: accountID}, catalog.ProductInput{
		Title: fmt.Sprintf("無圖片商品 %d", f.seq), CategoryID: leaf, Skus: []catalog.SkuInput{{Currency: "TWD", Price: 120, StockQty: 5}},
	}, nil)
	if err != nil {
		f.t.Fatal(err)
	}
	return p
}

func (f *visibilityFixture) suspend(storeID ids.StoreID) moderation.Measure {
	f.t.Helper()
	review := f.now.Add(7 * 24 * time.Hour)
	r, err := f.moderation.CreateMeasure(context.Background(), moderation.CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(7), StoreID: storeID, Kind: moderation.MeasureSuspension, Statement: "風險", Note: "內部紀錄", ReviewBy: &review,
		Risk: &moderation.RiskBasis{Ground: seller.RiskFraud},
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return r.Measure
}

func (f *visibilityFixture) takedown(storeID ids.StoreID, productID ids.ProductID) moderation.Measure {
	f.t.Helper()
	r, err := f.moderation.CreateMeasure(context.Background(), moderation.CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(7), StoreID: storeID, Kind: moderation.MeasureContentTakedown, Statement: "商品下架", Note: "內部紀錄",
		Violation: &moderation.ViolationBasis{Finding: &moderation.NewFinding{Category: policy.Counterfeit, Severity: moderation.SeverityLow}},
		Takedown: &moderation.ContentTakedown{Contents: withImages(f.moderation, []moderation.TakedownContent{{
			ContentRef: contentkind.ContentRef{Kind: contentkind.Product, ID: productID.UUID()},
		}})},
	})
	if err != nil {
		f.t.Fatal(err)
	}
	return r.Measure
}

func evidenceSnapshotID(t *testing.T, measure moderation.Measure) uuid.UUID {
	t.Helper()
	if len(measure.Contents) != 1 || measure.Contents[0].EvidenceRef == nil || measure.Contents[0].EvidenceRef.OwnerKind != contentkind.EvidenceOwnerCatalog {
		t.Fatalf("商品措施沒有 catalog 證據快照參照：%+v", measure.Contents)
	}
	return measure.Contents[0].EvidenceRef.SnapshotID
}

func (f *visibilityFixture) revoke(m moderation.Measure) {
	f.t.Helper()
	var correction moderation.CorrectionInput
	if m.Derivation != nil && *m.Derivation == moderation.MeasureDerivationContentMatch {
		correction.Reason = moderation.CorrectionNoViolation
	}
	if _, err := f.moderation.RevokeMeasure(context.Background(), moderation.RevokeMeasureInput{Action: "test",
		MeasureID: m.ID, ExpectedVersion: m.Version, AdminID: idfixture.Admin(7), Reason: moderation.RevokeAdminCorrection, Correction: correction,
	}); err != nil {
		f.t.Fatal(err)
	}
}

func (f *visibilityFixture) deduct(p catalog.Product) error {
	f.seq++
	return f.catalog.DeductStock(context.Background(), fmt.Sprintf("deduct-%d", f.seq), []catalog.StockItem{{SkuID: p.Skus[0].ID, Quantity: 1}})
}

func (f *visibilityFixture) stockOf(p catalog.Product) int32 {
	f.t.Helper()
	snaps, err := f.catalog.CheckoutSnapshot(context.Background(), []ids.SkuID{p.Skus[0].ID})
	if err != nil {
		f.t.Fatal(err)
	}
	return snaps[p.Skus[0].ID].StockQty
}

func (f *visibilityFixture) expectBuyerVisibility(p catalog.Product, visible bool, label string) {
	f.t.Helper()
	ctx := context.Background()
	t := f.t
	sku := p.Skus[0].ID
	_, err := f.catalog.PublicProduct(ctx, p.ID, f.now)
	if visible != (err == nil) || (!visible && !errors.Is(err, catalog.ErrProductNotFound)) {
		t.Errorf("%s：公開頁 err=%v，預期可見=%v", label, err, visible)
	}
	page, err := f.catalog.ListPublicProducts(ctx, f.now, catalog.PublicFilter{StoreIDs: []ids.StoreID{p.StoreID}}, catalog.SortLatest, nil, 50)
	if err != nil {
		t.Fatal(err)
	}
	listed := false
	for _, it := range page.Items {
		listed = listed || it.ID == p.ID
	}
	if listed != visible {
		t.Errorf("%s：公開列表含有=%v，預期 %v", label, listed, visible)
	}
	of, err := f.catalog.ListPublicProductsOfStores(ctx, f.now, []ids.StoreID{p.StoreID}, nil, 50)
	if err != nil {
		t.Fatal(err)
	}
	followed := false
	for _, it := range of.Items {
		followed = followed || it.ID == p.ID
	}
	if followed != visible {
		t.Errorf("%s：追蹤動態含有=%v，預期 %v", label, followed, visible)
	}
	stores, err := f.catalog.StoresWithPublicProducts(ctx, f.now)
	if err != nil {
		t.Fatal(err)
	}
	hasStore := false
	for _, id := range stores {
		hasStore = hasStore || id == p.StoreID
	}
	if hasStore != visible {
		t.Errorf("%s：有公開商品的店家含有=%v，預期 %v", label, hasStore, visible)
	}
	public, err := f.catalog.ProductCards(ctx, f.now, []ids.ProductID{p.ID}, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := public[p.ID]; ok != visible {
		t.Errorf("%s：公開卡片存在=%v，預期 %v", label, ok, visible)
	}
	all, err := f.catalog.ProductCards(ctx, f.now, []ids.ProductID{p.ID}, true)
	if err != nil {
		t.Fatal(err)
	}
	if card, ok := all[p.ID]; !ok || card.Visible != visible {
		t.Errorf("%s：include_inactive 卡片 ok=%v visible=%v，預期仍回卡片且 visible=%v", label, ok, card.Visible, visible)
	}
	for name, read := range map[string]func(context.Context, []ids.SkuID) (map[ids.SkuID]catalog.SkuSnapshot, error){"CheckoutSnapshot": f.catalog.CheckoutSnapshot, "SkuCartInfo": f.catalog.SkuCartInfo} {
		snaps, err := read(ctx, []ids.SkuID{sku})
		if err != nil {
			t.Fatal(err)
		}
		if snap, ok := snaps[sku]; !ok || snap.Active != visible {
			t.Errorf("%s：%s ok=%v active=%v，預期 active=%v", label, name, ok, snap.Active, visible)
		}
	}
	purchases, err := f.catalog.Purchasability(ctx, map[ids.SkuID]int32{sku: 1})
	if err != nil {
		t.Fatal(err)
	}
	if ok := purchases[sku].Status == catalog.PurchaseOK; ok != visible {
		t.Errorf("%s：Purchasability ok=%v，預期 %v", label, ok, visible)
	}
	before := f.stockOf(p)
	err = f.deduct(p)
	switch {
	case visible && err != nil:
		t.Errorf("%s：可見商品扣庫存失敗：%v", label, err)
	case !visible && !errors.Is(err, catalog.ErrProductNotPurchasable):
		t.Errorf("%s：不可見商品扣庫存回 %v，預期 ErrProductNotPurchasable", label, err)
	}
	want := before
	if visible {
		want = before - 1
	}
	if after := f.stockOf(p); after != want {
		t.Errorf("%s：扣庫存後庫存 %d，預期 %d", label, after, want)
	}
}

func TestSuspendedStoreProductIsNotVisible(t *testing.T) {
	t.Parallel()
	f := newVisibilityFixture(t)
	storeID, accountID := f.store()
	p := f.product(storeID, accountID, catalog.StatusActive, 5)
	f.expectBuyerVisibility(p, true, "停權前")
	f.suspend(storeID)
	f.expectBuyerVisibility(p, false, "停權後")
}

func TestSuspendedStoreSkuIsNotPurchasableAtCheckout(t *testing.T) {
	t.Parallel()
	f := newVisibilityFixture(t)
	ctx := context.Background()
	storeID, accountID := f.store()
	p := f.product(storeID, accountID, catalog.StatusActive, 5)
	sku := p.Skus[0].ID
	f.suspend(storeID)
	snaps, err := f.catalog.CheckoutSnapshot(ctx, []ids.SkuID{sku})
	if err != nil {
		t.Fatal(err)
	}
	if snap := snaps[sku]; snap.Active || snap.StockQty != 5 {
		t.Fatalf("停權店家的 SKU 購物車快照必須 active=false 且仍讀得到庫存：%+v", snap)
	}
	if err := f.deduct(p); !errors.Is(err, catalog.ErrProductNotPurchasable) {
		t.Fatalf("停權店家的商品不能扣庫存：%v", err)
	}
	if got := f.stockOf(p); got != 5 {
		t.Fatalf("庫存不得被扣：%d", got)
	}
}

func TestProductUnderMeasureIsNotVisible(t *testing.T) {
	t.Parallel()
	f := newVisibilityFixture(t)
	storeID, accountID := f.store()
	p := f.product(storeID, accountID, catalog.StatusActive, 5)
	f.expectBuyerVisibility(p, true, "措施前")
	m := f.takedown(storeID, p.ID)
	f.expectBuyerVisibility(p, false, "措施中")
	other := f.product(storeID, accountID, catalog.StatusActive, 5)
	f.expectBuyerVisibility(other, true, "同店其他商品不受影響")
	f.revoke(m)
	f.expectBuyerVisibility(p, true, "撤銷後")
}

func TestArchivedProductPageStaysViewableButNotVisible(t *testing.T) {
	t.Parallel()
	f := newVisibilityFixture(t)
	ctx := context.Background()
	storeID, accountID := f.store()
	p := f.product(storeID, accountID, catalog.StatusArchived, 5)
	pub, err := f.catalog.PublicProduct(ctx, p.ID, f.now)
	if err != nil || pub.Status != catalog.StatusArchived {
		t.Fatalf("已下架商品的單筆頁仍可讀：%+v err=%v", pub, err)
	}
	page, err := f.catalog.ListPublicProducts(ctx, f.now, catalog.PublicFilter{StoreIDs: []ids.StoreID{storeID}}, catalog.SortLatest, nil, 50)
	if err != nil || len(page.Items) != 0 {
		t.Fatalf("已下架商品不在公開列表：%+v err=%v", page.Items, err)
	}
	cards, err := f.catalog.ProductCards(ctx, f.now, []ids.ProductID{p.ID}, true)
	if err != nil || !cards[p.ID].Visible {
		t.Fatalf("已下架商品的卡片仍可瀏覽（visible）：%+v err=%v", cards[p.ID], err)
	}
	if snaps, err := f.catalog.CheckoutSnapshot(ctx, []ids.SkuID{p.Skus[0].ID}); err != nil || snaps[p.Skus[0].ID].Active {
		t.Fatalf("已下架商品不可購買：%+v err=%v", snaps[p.Skus[0].ID], err)
	}
	if err := f.deduct(p); !errors.Is(err, catalog.ErrProductNotPurchasable) {
		t.Fatalf("已下架商品不能扣庫存：%v", err)
	}
	f.takedown(storeID, p.ID)
	if _, err := f.catalog.PublicProduct(ctx, p.ID, f.now); !errors.Is(err, catalog.ErrProductNotFound) {
		t.Fatalf("被措施下架的商品連單筆頁也看不到：%v", err)
	}
	if cards, err := f.catalog.ProductCards(ctx, f.now, []ids.ProductID{p.ID}, true); err != nil || cards[p.ID].Visible {
		t.Fatalf("被措施下架的卡片 visible 必須是 false：%+v err=%v", cards[p.ID], err)
	}
}

func TestMeasureCreatedHidesProductAndSellerCannotReactivate(t *testing.T) {
	t.Parallel()
	f := newVisibilityFixture(t)
	ctx := context.Background()
	storeID, accountID := f.store()
	p := f.product(storeID, accountID, catalog.StatusArchived, 5)
	measure := f.takedown(storeID, p.ID)
	if _, err := f.catalog.PublicProduct(ctx, p.ID, f.now); !errors.Is(err, catalog.ErrProductNotFound) {
		t.Fatalf("措施期間公開商品頁應為 NotFound：%v", err)
	}
	if _, err := f.catalog.SetProductStatus(ctx, storeID, p.ID, p.Version, catalog.StatusActive, nil); !errors.Is(err, catalog.ErrActiveMeasure) {
		t.Fatalf("措施期間切回 ACTIVE 應拒絕：%v", err)
	}
	in := catalog.ProductInput{Title: "措施期間仍可編輯", CategoryID: p.CategoryID, Gallery: p.Gallery, Skus: []catalog.SkuInput{{Currency: "TWD", Price: p.Skus[0].Price, StockQty: p.Skus[0].StockQty}}}
	updated, err := f.catalog.UpdateProduct(ctx, storeID, media.Uploader{AccountID: accountID}, p.ID, p.Version, in, nil)
	if err != nil || updated.Status != catalog.StatusArchived || updated.Title != in.Title {
		t.Fatalf("措施期間仍可編輯且狀態不變：product=%+v err=%v", updated, err)
	}
	snapshot, err := f.catalog.GetEvidenceSnapshot(ctx, evidenceSnapshotID(t, measure))
	if err != nil || snapshot.Content.Title != p.Title {
		t.Fatalf("建立時快照沒有保留原標題：snapshot=%+v err=%v", snapshot, err)
	}
}

func TestMeasureCreatedRegistersEligibleImageFingerprint(t *testing.T) {
	t.Parallel()
	f := newVisibilityFixture(t)
	storeID, accountID := f.store()
	p := f.product(storeID, accountID, catalog.StatusActive, 5)
	var hash pdq.Hash
	hash[0] = 8
	setFingerprint(t, f.d, p.Gallery[0].AssetID, hash, 80)
	measure := f.takedown(storeID, p.ID)
	var kind string
	var contentID uuid.UUID
	var rootMeasureID ids.MeasureID
	var applicableKinds []string
	var ownerID ids.AccountID
	var linked []uuid.UUID
	var storedHash []byte
	var quality int16
	var title string
	var endsAt *time.Time
	err := f.d.Conn(context.Background()).QueryRow(context.Background(), `
		SELECT content_kind, content_id, root_measure_id, applicable_kinds, owner_account_id, linked_account_ids, pdq_hash, pdq_quality, title, ends_at
FROM contentmatch.bank_entries WHERE measure_id = $1`, measure.ID).Scan(&kind, &contentID, &rootMeasureID, &applicableKinds, &ownerID, &linked, &storedHash, &quality, &title, &endsAt)
	if err != nil {
		t.Fatal(err)
	}
	if kind != "PRODUCT" || contentID != p.ID.UUID() || rootMeasureID != measure.ID || !slices.Equal(applicableKinds, []string{"PRODUCT"}) || ownerID != accountID || len(linked) != 0 || !slices.Equal(storedHash, hash[:]) || quality != 80 || title != p.Title || endsAt != nil {
		t.Fatalf("registered bank row = %s %s root:%s applicable:%v %s %v %x %d %q %v", kind, contentID, rootMeasureID, applicableKinds, ownerID, linked, storedHash, quality, title, endsAt)
	}
	f.revoke(measure)
	var count int
	if err := f.d.Conn(context.Background()).QueryRow(context.Background(), `SELECT count(*) FROM contentmatch.bank_entries WHERE measure_id = $1`, measure.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("revoked measure retained bank rows: %d", count)
	}
}

func TestMeasureCreatedSkipsLowQualityImageFingerprint(t *testing.T) {
	t.Parallel()
	f := newVisibilityFixture(t)
	storeID, accountID := f.store()
	p := f.product(storeID, accountID, catalog.StatusActive, 5)
	lowQualityAsset := f.confirmedImage(accountID)
	f.exec(`INSERT INTO catalog.product_images (product_id, kind, position, asset_id, object_key)
VALUES ($1, 'GALLERY', 1, $2, 'low-quality.jpg')`, p.ID, lowQualityAsset)
	var lowHash, eligibleHash pdq.Hash
	lowHash[0], eligibleHash[0] = 9, 10
	setFingerprint(t, f.d, p.Gallery[0].AssetID, eligibleHash, 50)
	setFingerprint(t, f.d, lowQualityAsset, lowHash, 49)
	measure := f.takedown(storeID, p.ID)
	var contentID uuid.UUID
	var quality int16
	var hash []byte
	if err := f.d.Conn(context.Background()).QueryRow(context.Background(), `SELECT content_id, pdq_quality, pdq_hash FROM contentmatch.bank_entries WHERE measure_id = $1`, measure.ID).Scan(&contentID, &quality, &hash); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := f.d.Conn(context.Background()).QueryRow(context.Background(), `SELECT count(*) FROM contentmatch.bank_entries WHERE measure_id = $1`, measure.ID).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 1 || contentID != p.ID.UUID() || quality != 50 || !slices.Equal(hash, eligibleHash[:]) {
		t.Fatalf("quality 49 must be skipped and quality 50 registered once: count=%d content=%s quality=%d hash=%x", count, contentID, quality, hash)
	}
}

func TestRevokeMakesActiveProductVisibleAgain(t *testing.T) {
	t.Parallel()
	f := newVisibilityFixture(t)
	ctx := context.Background()
	storeID, accountID := f.store()
	p := f.product(storeID, accountID, catalog.StatusActive, 5)
	measure := f.takedown(storeID, p.ID)
	f.revoke(measure)
	got, err := f.catalog.PublicProduct(ctx, p.ID, f.now)
	if err != nil || got.Status != catalog.StatusActive {
		t.Fatalf("撤銷後原 ACTIVE 商品應立即恢復可見：product=%+v err=%v", got, err)
	}
	snapshotID := evidenceSnapshotID(t, measure)
	snapshot, err := f.catalog.GetEvidenceSnapshot(ctx, snapshotID)
	var until time.Time
	if err == nil {
		err = f.d.Pool().QueryRow(ctx, "SELECT until FROM preservation.holds WHERE owner_module = 'catalog' AND subject_id = ($1::uuid)::text AND holder_kind = 'MEASURE' AND holder_id = $2", snapshotID, measure.ID).Scan(&until)
	}
	if err != nil || !until.Equal(f.now.Add(184*24*time.Hour)) || snapshot.Content.Title != p.Title {
		t.Fatalf("撤銷時間起算的集中保留期限錯誤：snapshot=%+v until=%v err=%v", snapshot, until, err)
	}
}

func TestMeasureForProductOfOtherStoreRollsBackWhole(t *testing.T) {
	t.Parallel()
	f := newVisibilityFixture(t)
	storeA, _ := f.store()
	storeB, accountB := f.store()
	p := f.product(storeB, accountB, catalog.StatusActive, 5)
	_, err := f.moderation.CreateMeasure(context.Background(), moderation.CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(7), StoreID: storeA, Kind: moderation.MeasureContentTakedown, Statement: "商品下架", Note: "內部紀錄",
		Violation: &moderation.ViolationBasis{Finding: &moderation.NewFinding{Category: policy.Counterfeit, Severity: moderation.SeverityLow}},
		Takedown:  &moderation.ContentTakedown{Contents: withImages(f.moderation, []moderation.TakedownContent{{ContentRef: contentkind.ContentRef{Kind: contentkind.Product, ID: p.ID.UUID()}}})},
	})
	var mismatch *catalog.TakedownContentError
	if !errors.As(err, &mismatch) || mismatch.Kind != contentkind.Product || mismatch.ID != p.ID.UUID() {
		t.Fatalf("跨店措施應在 catalog ownership check 失敗：%v", err)
	}
	content := contentkind.ContentRef{Kind: contentkind.Product, ID: p.ID.UUID()}
	err = f.d.InTx(context.Background(), func(ctx context.Context) error {
		_, err := f.catalog.ApplyTakedown(ctx, contentaction.Takedown{
			MeasureID: ids.New[ids.MeasureID](uuid.NewV7), StoreID: storeA, AccountID: accountB, PrimaryCategory: policy.Counterfeit, OccurredAt: f.now,
			Contents: []contentkind.ContentRef{content}, EvidenceSnapshots: map[contentkind.ContentRef]contentkind.EvidenceSnapshotRef{},
		})
		return err
	})
	mismatch = nil
	if !errors.As(err, &mismatch) || mismatch.ID != p.ID.UUID() {
		t.Fatalf("catalog 套用下架時要自己擋下別家店的商品：%v", err)
	}
	var count int64
	if err := f.d.Pool().QueryRow(context.Background(), "SELECT count(*) FROM moderation.measures WHERE store_id = $1 AND kind = 'CONTENT_TAKEDOWN'", storeA).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 0 {
		t.Fatalf("ownership check 失敗仍留下了措施：%d", count)
	}
}

func TestSnapshotEqualsContentAtCreationAndSurvivesEdits(t *testing.T) {
	t.Parallel()
	f := newVisibilityFixture(t)
	ctx := context.Background()
	storeID, accountID := f.store()
	p := f.product(storeID, accountID, catalog.StatusActive, 5)
	measure := f.takedown(storeID, p.ID)
	snapshotID := evidenceSnapshotID(t, measure)
	snapshot, err := f.catalog.GetEvidenceSnapshot(ctx, snapshotID)
	if err != nil {
		t.Fatal(err)
	}
	if snapshot.ContentVersion != p.Version || !snapshot.CapturedAt.Equal(f.now) || snapshot.Content.Title != p.Title || snapshot.Content.CategoryID != p.CategoryID || len(snapshot.Content.Skus) != 1 || snapshot.Content.Skus[0].Price != p.Skus[0].Price || len(snapshot.Content.Gallery) != 1 || snapshot.Content.Gallery[0].OriginalAssetID != p.Gallery[0].AssetID || snapshot.Content.Gallery[0].SecureAssetID.IsZero() {
		t.Fatalf("快照不等於措施建立當下的商品內容：snapshot=%+v product=%+v", snapshot, p)
	}
	in := catalog.ProductInput{
		Title: "編輯後標題", CategoryID: p.CategoryID, Gallery: p.Gallery,
		Description: []catalog.Block{{Kind: catalog.BlockParagraph, Text: "編輯後描述"}},
		Skus:        []catalog.SkuInput{{Currency: "TWD", Price: p.Skus[0].Price + 10, StockQty: p.Skus[0].StockQty}}, Hashtags: []string{"edited"},
	}
	if _, err := f.catalog.UpdateProduct(ctx, storeID, media.Uploader{AccountID: accountID}, p.ID, p.Version, in, nil); err != nil {
		t.Fatal(err)
	}
	after, err := f.catalog.GetEvidenceSnapshot(ctx, snapshotID)
	if err != nil || after.ContentVersion != snapshot.ContentVersion || after.Content.Title != p.Title || after.Content.Skus[0].Price != p.Skus[0].Price || len(after.Content.Description) != 0 {
		t.Fatalf("修改商品不應改變不可變快照：snapshot=%+v err=%v", after, err)
	}
}

func TestOriginalImageDeletedAfterEditButSecureCopyKept(t *testing.T) {
	t.Parallel()
	f := newVisibilityFixture(t)
	ctx := context.Background()
	storeID, accountID := f.store()
	p := f.product(storeID, accountID, catalog.StatusActive, 5)
	originalID := p.Gallery[0].AssetID
	original, err := f.objects.Get(ctx, p.Gallery[0].ObjectKey)
	if err != nil {
		t.Fatal(err)
	}
	content, err := io.ReadAll(original)
	if err != nil || len(content) == 0 {
		t.Fatalf("讀取公開原圖：%d bytes, %v", len(content), err)
	}
	if err := original.Close(); err != nil {
		t.Fatal(err)
	}
	measure := f.takedown(storeID, p.ID)
	f.processCopies(1)
	snapshot, err := f.catalog.GetEvidenceSnapshot(ctx, evidenceSnapshotID(t, measure))
	if err != nil {
		t.Fatal(err)
	}
	secureID := snapshot.Content.Gallery[0].SecureAssetID
	f.seq++
	in := catalog.ProductInput{Title: p.Title, CategoryID: p.CategoryID, Gallery: []catalog.Image{{Token: stagedImage(f.t, f.media, accountID)}}, Skus: []catalog.SkuInput{{Currency: "TWD", Price: p.Skus[0].Price, StockQty: p.Skus[0].StockQty}}}
	if _, err := f.catalog.UpdateProduct(ctx, storeID, media.Uploader{AccountID: accountID}, p.ID, p.Version, in, nil); err != nil {
		t.Fatal(err)
	}
	if !f.deleted(originalID) || f.assetState(secureID) != media.AssetActive {
		t.Fatalf("編輯後原圖應刪除、SECURE 副本仍保留：original=%s secure=%s", f.assetState(originalID), f.assetState(secureID))
	}
	status, err := f.media.CopyStatus(ctx, secureID)
	if err != nil || status != media.CopyCompleted {
		t.Fatalf("SECURE 副本未完成：status=%v err=%v", status, err)
	}
	reader, _, err := f.media.ReadSecure(ctx, secureID)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := reader.Close(); err != nil {
			t.Errorf("關閉 SECURE 副本讀取器：%v", err)
		}
	})
	got, err := io.ReadAll(reader)
	if err != nil || string(got) != string(content) {
		t.Fatalf("SECURE 副本不可讀或內容不同：%q err=%v", got, err)
	}
}

func TestSnapshotCleanupMarksCopiesDeletedAfterRetention(t *testing.T) {
	t.Parallel()
	f := newVisibilityFixture(t)
	ctx := context.Background()
	storeID, accountID := f.store()
	p := f.product(storeID, accountID, catalog.StatusActive, 5)
	measure := f.takedown(storeID, p.ID)
	snapshotID := evidenceSnapshotID(t, measure)
	snapshot, err := f.catalog.GetEvidenceSnapshot(ctx, snapshotID)
	if err != nil {
		t.Fatal(err)
	}
	secureID := snapshot.Content.Gallery[0].SecureAssetID
	f.now = f.now.Add(30 * 24 * time.Hour)
	f.revoke(measure)
	var until time.Time
	if err := f.d.Pool().QueryRow(ctx, "SELECT until FROM preservation.holds WHERE owner_module = 'catalog' AND subject_id = ($1::uuid)::text AND holder_kind = 'MEASURE' AND holder_id = $2", snapshotID, measure.ID).Scan(&until); err != nil || !until.Equal(f.now.Add(184*24*time.Hour)) {
		t.Fatalf("撤銷後集中 hold 未設定 184 天期限：until=%v err=%v", until, err)
	}
	f.now = until.Add(time.Nanosecond)
	count, err := f.catalog.RunEvidenceCleanup(ctx)
	if err != nil || count != 1 {
		t.Fatalf("清理快照數=%d err=%v，預期清理 1 筆", count, err)
	}
	if _, err := f.catalog.GetEvidenceSnapshot(ctx, snapshotID); !errors.Is(err, catalog.ErrEvidenceSnapshotNotFound) {
		t.Fatalf("過期快照仍存在：%v", err)
	}
	if !f.deleted(secureID) || f.deleted(p.Gallery[0].AssetID) {
		t.Fatalf("清理應標記副本刪除、保留公開原圖：copy=%s original=%s", f.assetState(secureID), f.assetState(p.Gallery[0].AssetID))
	}
}

func TestCleanupDeletesOnlySnapshotsWithoutActivePreservationHolds(t *testing.T) {
	t.Parallel()
	f := newVisibilityFixture(t)
	ctx := context.Background()
	storeID, accountID := f.store()
	firstProduct := f.product(storeID, accountID, catalog.StatusActive, 5)
	secondProduct := f.product(storeID, accountID, catalog.StatusActive, 5)
	firstMeasure := f.takedown(storeID, firstProduct.ID)
	secondMeasure := f.takedown(storeID, secondProduct.ID)
	firstSnapshotID := evidenceSnapshotID(t, firstMeasure)
	secondSnapshotID := evidenceSnapshotID(t, secondMeasure)
	firstSnapshot, err := f.catalog.GetEvidenceSnapshot(ctx, firstSnapshotID)
	if err != nil {
		t.Fatal(err)
	}
	secondSnapshot, err := f.catalog.GetEvidenceSnapshot(ctx, secondSnapshotID)
	if err != nil {
		t.Fatal(err)
	}
	firstCopy := firstSnapshot.Content.Gallery[0].SecureAssetID
	secondCopy := secondSnapshot.Content.Gallery[0].SecureAssetID
	registry := preservation.New(preservation.Deps{DB: f.d, Now: func() time.Time { return f.now }})
	if err := f.d.InTx(ctx, func(ctx context.Context) error {
		return registry.SetUntil(ctx, preservation.OwnerCatalog, preservation.Holder{Kind: preservation.HolderMeasure, ID: firstMeasure.ID.UUID()}, f.now.Add(-time.Hour))
	}); err != nil {
		t.Fatal(err)
	}
	f.exec(`UPDATE catalog.evidence_snapshots SET created_at = created_at - interval '2 hours'`)
	count, err := f.catalog.RunEvidenceCleanup(ctx)
	if err != nil || count != 1 {
		t.Fatalf("cleanup count=%d err=%v, want one expired-hold snapshot", count, err)
	}
	if _, err := f.catalog.GetEvidenceSnapshot(ctx, firstSnapshotID); !errors.Is(err, catalog.ErrEvidenceSnapshotNotFound) {
		t.Fatalf("expired snapshot remains: %v", err)
	}
	if _, err := f.catalog.GetEvidenceSnapshot(ctx, secondSnapshotID); err != nil {
		t.Fatalf("active-held snapshot was deleted: %v", err)
	}
	if !f.deleted(firstCopy) {
		t.Fatal("刪除的快照必須在同一 transaction 標記副本刪除")
	}
	if f.deleted(secondCopy) {
		t.Fatal("仍有 preservation hold 的快照副本必須保留")
	}
}

func TestSecureCopyDeletedOnlyBySnapshotPurge(t *testing.T) {
	t.Parallel()
	f := newVisibilityFixture(t)
	ctx := context.Background()
	storeID, accountID := f.store()
	p := f.product(storeID, accountID, catalog.StatusActive, 5)
	measure := f.takedown(storeID, p.ID)
	snapshotID := evidenceSnapshotID(t, measure)
	var source media.ConfirmedAsset
	var copyID ids.AssetID
	f.processCopies(1)
	var pngData bytes.Buffer
	if err := png.Encode(&pngData, image.NewRGBA(image.Rect(0, 0, 2, 2))); err != nil {
		t.Fatal(err)
	}
	staged, err := f.media.PutPublic(ctx, media.Uploader{AccountID: accountID}, bytes.NewReader(pngData.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if err := f.d.InTx(ctx, func(ctx context.Context) error {
		var err error
		source, err = f.media.Confirm(ctx, media.Uploader{AccountID: accountID}, staged.Token, media.VisibilityPublic)
		if err != nil {
			return err
		}
		copyID, err = f.media.CopyToSecure(ctx, media.Uploader{AccountID: accountID}, source.ID)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if n, err := f.media.ProcessCopies(ctx); err != nil || n != 1 {
		t.Fatalf("完成 SECURE 副本 = %d, %v", n, err)
	}
	if _, err := f.d.Pool().Exec(ctx, `UPDATE catalog.evidence_snapshots
		SET content = jsonb_set(jsonb_set(content, '{gallery,0,original_asset_id}', to_jsonb($1::text)), '{gallery,0,secure_asset_id}', to_jsonb($2::text))
		WHERE id = $3`, source.ID, copyID, snapshotID); err != nil {
		t.Fatal(err)
	}
	if _, err := f.d.Pool().Exec(ctx, `UPDATE media.staged_uploads SET expires_at = $2 WHERE asset_id = $1`, copyID, f.now.Add(-time.Hour)); err != nil {
		t.Fatal(err)
	}
	var referenced bool
	if err := f.d.Pool().QueryRow(ctx, `SELECT content->'gallery'->0->>'secure_asset_id' = $2 FROM catalog.evidence_snapshots WHERE id = $1`, snapshotID, copyID.String()).Scan(&referenced); err != nil || !referenced {
		t.Fatalf("active snapshot 不再引用 SECURE 副本：referenced=%v err=%v", referenced, err)
	}
	gc, err := f.media.CollectGarbage(ctx)
	if err != nil || gc.Claimed != 0 || gc.Deleted != 0 {
		t.Fatalf("live snapshot 引用的 SECURE 副本遭 upload reclaim：result=%+v err=%v", gc, err)
	}
	if got := mediaPhysicalState(t, f, copyID); got != "STAGED" {
		t.Fatalf("live snapshot 引用下 reclaim 後 SECURE 副本狀態 = %s，預期 STAGED", got)
	}
	cleanup := assembly.New(f.resources(events.NewBus())).Catalog
	if n, err := cleanup.RunEvidenceCleanup(ctx); err != nil || n != 0 {
		t.Fatalf("snapshot 有 active preservation hold 時 cleanup = %d, %v，預期保留", n, err)
	}
	if got := mediaPhysicalState(t, f, copyID); got != "STAGED" {
		t.Fatalf("active preservation hold 下 SECURE 複本狀態 = %s，預期 STAGED", got)
	}
	registry := preservation.New(preservation.Deps{DB: f.d, Now: func() time.Time { return f.now }})
	if err := f.d.InTx(ctx, func(ctx context.Context) error {
		return registry.SetUntil(ctx, preservation.OwnerCatalog, preservation.Holder{Kind: preservation.HolderMeasure, ID: measure.ID.UUID()}, f.now.Add(-time.Hour))
	}); err != nil {
		t.Fatal(err)
	}
	f.exec(`UPDATE catalog.evidence_snapshots SET created_at = created_at - interval '2 hours'`)
	if n, err := cleanup.RunEvidenceCleanup(ctx); err != nil || n != 1 {
		t.Fatalf("preservation hold 到期後 cleanup = %d, %v，預期刪除快照", n, err)
	}
	if _, err := cleanup.GetEvidenceSnapshot(ctx, snapshotID); !errors.Is(err, catalog.ErrEvidenceSnapshotNotFound) {
		t.Fatalf("purge 後快照仍存在：%v", err)
	}
	if n, err := f.media.ApplyDeletions(ctx); err != nil || n != 1 {
		t.Fatalf("套用 snapshot purge 的 media 刪除請求 = %d, %v", n, err)
	}
	if got := mediaPhysicalState(t, f, copyID); got != "DELETING" {
		t.Fatalf("snapshot purge 後 SECURE 複本狀態 = %s，預期 DELETING", got)
	}
}

func mediaPhysicalState(t *testing.T, f *visibilityFixture, id ids.AssetID) string {
	t.Helper()
	var state string
	if err := f.d.Pool().QueryRow(t.Context(), `SELECT state FROM media.assets WHERE id = $1`, id).Scan(&state); err != nil {
		t.Fatal(err)
	}
	return state
}

func TestActivationReadsShippingProfiles(t *testing.T) {
	t.Parallel()
	f := newVisibilityFixture(t)
	ctx := context.Background()
	storeID, accountID := f.store()
	if _, err := f.d.Pool().Exec(ctx, `DELETE FROM shipping.shipping_profiles WHERE store_id = $1`, storeID); err != nil {
		t.Fatal(err)
	}
	draft := f.product(storeID, accountID, catalog.StatusDraft, 5)
	if _, err := f.catalog.SetProductStatus(ctx, storeID, draft.ID, draft.Version, catalog.StatusActive, nil); apperr.KindOf(err) != apperr.KindFailedPrecondition {
		t.Fatalf("店家沒有運費設定時上架 err = %v，預期 failed_precondition", err)
	}
}

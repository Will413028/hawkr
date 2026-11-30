//go:build integration

package main

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/legacy/orderservice"
	"github.com/Will413028/hawkr/backend/internal/modules/accountsuspension"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/notification"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/fcm"
	"github.com/Will413028/hawkr/backend/internal/platform/gcis"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/resend"
	"github.com/Will413028/hawkr/backend/internal/platform/seal/sealtest"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

type lifecycleReviewOrders struct {
	buyerID int64
	storeID int64
	itemID  int64
	created time.Time
}

func (o *lifecycleReviewOrders) OrderForReview(_ context.Context, orderNo string) (orderservice.ReviewOrder, error) {
	return orderservice.ReviewOrder{
		OrderNo: orderNo, BuyerID: o.buyerID, StoreID: o.storeID, Status: review.OrderStatusCompleted, CompletedAt: o.created,
		Items: []orderservice.ReviewOrderItem{{OrderItemID: o.itemID, SkuName: "測試商品", Price: 100}},
	}, nil
}

func TestProductionLifecycleEventsRespectLockOrder(t *testing.T) {
	ctx := context.Background()
	d, checker := pg.NewDBWithChecker(t, testdb.Jobs(), testdb.Migrations(migrations()...))
	bus := events.NewBus()
	queue, err := jobs.NewInsertOnly(d)
	if err != nil {
		t.Fatal(err)
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	accounts := identity.New(identity.Deps{DB: d, Events: bus, Now: time.Now, Logger: logger})
	buyers := buyer.New(buyer.Deps{DB: d, Events: bus, Now: time.Now, Logger: logger})
	subscribeBuyerLifecycle(bus, buyers)
	med := media.NewFake()
	measureLookup := &sellerMeasureLookup{}
	catalogModule := newCatalog(d, bus, med, buyers, measureLookup.hasActive)
	box := newInbox(d, queue, logger)
	provider := payment.NewFake()
	provider.AutoActive = true
	payments, owners := newPayment(d, bus, queue, box, provider, nil, nil, logger)
	registry, err := gcis.New(gcis.Config{BaseURL: "https://example.test"})
	if err != nil {
		t.Fatal(err)
	}
	sellers := newSeller(d, bus, queue, accounts, med, noOrders{}, sellerProducts{catalog: catalogModule}, sealtest.MAC(t), payments, registry, logger)
	measureLookup.bind(sellers)
	owners.bind(sellers)
	subscribeSellerPayout(bus, sellers)
	subscribeSellerViews(bus, sellers)
	subscribeSellerRelay(bus, queue)
	subscribePaymentRelay(bus, queue)
	subscribeBuyerEvents(bus, queue)
	subscribeCatalogFavorites(bus, catalogModule)
	orders := &lifecycleReviewOrders{}
	socialModule := newSocial(d, bus, queue, buyers, sellers, med, socialProducts{catalog: catalogModule}, social.ScheduleAuthorizerFunc(func(context.Context, social.ScheduledPublish) error { return social.ErrScheduleDenied }), logger)
	reviewModule := newReview(d, bus, queue, buyers, sellers, catalogModule, med, orders, logger)
	imModule := newIM(d, bus, queue, buyers, sellers, med, imNoOrders{}, logger)
	crmModule := newCRM(d, bus, queue, buyers, sellers, logger)
	couponModule := newCoupon(d, sellers, buyers, bus)
	delegationDeps := delegation.Deps{DB: d, Identity: accounts, Seller: sellers, Social: socialModule, NewID: uuid.NewV7, Now: time.Now, Logger: logger}
	del := newDelegation(bus, delegationDeps)
	suspension := accountsuspension.New(accountsuspension.Deps{DB: d, Events: bus, Identity: accounts, Seller: sellers, Logger: logger})
	moderationModule := newModeration(d, bus, socialModule, reviewModule, imModule, sellers, buyers, suspension, med, logger)
	imageAIModule := newImageAI(d, imageai.Config{}, sellers, llm.DisabledImage().Generator(), nil, logger)
	notificationModule := newNotification(d, accounts, buyers, sellers, couponModule, moderation.NewCaseReader(d), queue, box, notificationProviders{
		push: fcm.NewFake(logger), mail: resend.NewFake(logger), suppression: notification.SuppressionKeys{Current: []byte(devSuppressionKey)},
	}, rpc.Images{}, logger)
	subscribeModuleEvents(moduleEventWiring{
		Bus: bus, DB: d, Logger: logger, Jobs: queue, Coupon: couponModule, Review: reviewModule, IM: imModule,
		CRM: crmModule, Social: socialModule, ImageAI: imageAIModule, Delegation: del,
		Moderation: moderationModule.Retention(), Notification: notificationModule,
	})

	buyerAccount := lifecycleAccount(t, ctx, accounts, "buyer-lock-order")
	buyerProfile, err := buyers.Profile(ctx, buyerAccount)
	if err != nil {
		t.Fatal(err)
	}
	sellerAccount := lifecycleAccount(t, ctx, accounts, "seller-lock-order")
	if _, err := sellers.Apply(ctx, seller.ApplyInput{
		AcceptedAgreements: seller.CurrentApplyAcceptances(), AccountID: sellerAccount, StoreName: "鎖順序測試店",
		ContactPhone: "0912345678", TownCode: "63000050", AddressDetail: "測試路一號",
	}); err != nil {
		t.Fatal(err)
	}
	store, err := sellers.CurrentStore(ctx, sellerAccount)
	if err != nil {
		t.Fatal(err)
	}
	post, err := socialModule.CreatePost(ctx, store, social.CreatePostInput{Body: "鎖順序測試貼文", ImageToken: "tok-lock-order"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := socialModule.PublishPost(ctx, store, post.ID, post.Version, nil); err != nil {
		t.Fatal(err)
	}
	*orders = lifecycleReviewOrders{buyerID: buyerProfile.BuyerID, storeID: store.StoreID, itemID: 1, created: time.Now().UTC()}
	if _, err := reviewModule.Submit(ctx, review.SubmitInput{BuyerID: buyerProfile.BuyerID, OrderNo: "LOCK-ORDER-REVIEW", OrderItemID: 1, Rating: 5, Content: "測試評價"}); err != nil {
		t.Fatal(err)
	}
	if _, err := moderationModule.SubmitReport(ctx, moderation.SubmitInput{
		ReporterBuyerID: buyerProfile.BuyerID, Target: moderation.Target{Kind: moderation.TargetPost, ContentID: post.ID},
		Category: policy.Spam, Description: "測試檢舉",
	}); err != nil {
		t.Fatal(err)
	}
	if err := payments.RequestAccount(ctx, store.StoreID, time.Now()); err != nil {
		t.Fatal(err)
	}
	if err := payments.EnsureAccount(ctx, store.StoreID, false); err != nil {
		t.Fatal(err)
	}
	if _, err := payments.SyncAccount(ctx, store.StoreID); err != nil {
		t.Fatal(err)
	}
	reviewBy := time.Now().Add(24 * time.Hour)
	suspended, err := sellers.CreateMeasure(ctx, seller.CreateMeasureInput{
		AdminID: 1, StoreID: store.StoreID, Kind: seller.MeasureSuspension, StatementToSeller: "風險措施", Note: "測試",
		ReviewBy: &reviewBy, Risk: &seller.RiskBasis{Ground: seller.RiskFraud},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sellers.RevokeMeasure(ctx, seller.RevokeMeasureInput{
		MeasureID: suspended.Measure.ID, AdminID: 1, ExpectedVersion: suspended.Measure.Version, Reason: seller.RevokeAdminCorrection,
	}); err != nil {
		t.Fatal(err)
	}
	snapshot := seller.ContentSnapshot{Body: post.Body, AuthoredAt: post.CreatedAt, Link: seller.ContentLink{PostID: post.ID}}
	takedown, err := sellers.CreateMeasure(ctx, seller.CreateMeasureInput{
		AdminID: 1, StoreID: store.StoreID, Kind: seller.MeasureContentTakedown, StatementToSeller: "內容處置", Note: "測試",
		Violation: &seller.ViolationBasis{Finding: &seller.NewFinding{Category: policy.Spam, Severity: seller.SeverityLow}},
		Takedown:  &seller.ContentTakedown{Contents: []seller.TakedownContent{{ContentRef: seller.ContentRef{Kind: seller.ContentPost, ID: post.ID}, Snapshot: &snapshot}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sellers.RevokeMeasure(ctx, seller.RevokeMeasureInput{
		MeasureID: takedown.Measure.ID, AdminID: 1, ExpectedVersion: takedown.Measure.Version, Reason: seller.RevokeAdminCorrection,
	}); err != nil {
		t.Fatal(err)
	}
	campaign, err := couponModule.CreateCampaign(ctx, coupon.CreateCampaignInput{
		CampaignSpec: coupon.CampaignSpec{Title: "鎖順序測試券", DiscountType: coupon.DiscountCash, DiscountAmount: 50, StartAt: time.Now().Add(-time.Hour), EndAt: time.Now().Add(24 * time.Hour)},
		TargetType:   coupon.TargetAll, Issuer: coupon.Issuer{StoreID: store.StoreID},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := couponModule.Claim(ctx, campaign.ID, buyerProfile.BuyerID); err != nil {
		t.Fatal(err)
	}
	if err := buyers.BeginDeletion(ctx, buyerProfile.BuyerID); err != nil {
		t.Fatal(err)
	}
	if err := buyers.CloseForDeletion(ctx, buyerProfile.BuyerID); err != nil {
		t.Fatal(err)
	}

	if _, err := imageAIModule.ConsumeQuota(ctx, store.StoreID); err != nil {
		t.Fatal(err)
	}
	if err := sellers.BeginDeletion(ctx, store.StoreID); err != nil {
		t.Fatal(err)
	}
	if err := sellers.CloseForDeletion(ctx, store.StoreID); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Pool().Exec(ctx, `UPDATE seller.store_closures SET closed_at = now() - interval '31 days' WHERE store_id = $1`, store.StoreID); err != nil {
		t.Fatal(err)
	}
	if _, err := sellers.PurgePII(ctx); err != nil {
		t.Fatal(err)
	}
	if errs := checker.Errors(); len(errs) != 0 {
		t.Fatalf("lockorder checker 無法分析 SQL：%v", errs)
	}
	if violations := checker.Violations(); len(violations) != 0 {
		t.Fatalf("事件訂閱執行時發生鎖順序倒退：%v", violations)
	}
}

func lifecycleAccount(t *testing.T, ctx context.Context, accounts *identity.Module, subject string) int64 {
	t.Helper()
	login, err := accounts.Login(ctx, identity.LoginInput{
		Identity: identity.ProviderIdentity{Provider: identity.ProviderGoogle, Subject: subject, Name: subject},
		Client:   identity.ClientApp,
	})
	if err != nil {
		t.Fatal(err)
	}
	return login.AccountID
}

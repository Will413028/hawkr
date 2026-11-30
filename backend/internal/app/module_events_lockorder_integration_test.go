//go:build integration

package app

import (
	"context"
	"io"
	"log/slog"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/httpapi/rpc"
	"github.com/Will413028/hawkr/backend/internal/legacy/buyerconsumer"
	"github.com/Will413028/hawkr/backend/internal/legacy/crmconsumer"
	"github.com/Will413028/hawkr/backend/internal/legacy/invoiceservice"
	"github.com/Will413028/hawkr/backend/internal/legacy/orderservice"
	"github.com/Will413028/hawkr/backend/internal/modules/accountdeletion"
	"github.com/Will413028/hawkr/backend/internal/modules/accountsuspension"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/crm"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/notification"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/fcm"
	"github.com/Will413028/hawkr/backend/internal/platform/gcis"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/platform/llm"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/resend"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/platform/seal/sealtest"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

type lifecycleReviewOrders struct {
	buyerID   int64
	storeID   int64
	itemID    int64
	productID uuid.UUID
	created   time.Time
}

type lifecycleDeletionOrders struct{}

func (lifecycleDeletionOrders) HasOpenOrders(context.Context, int64) (bool, error) {
	return false, nil
}

func (lifecycleDeletionOrders) HasOpenStoreOrders(context.Context, int64) (bool, error) {
	return false, nil
}

func (o *lifecycleReviewOrders) OrderForReview(_ context.Context, orderNo string) (orderservice.ReviewOrder, error) {
	return orderservice.ReviewOrder{
		OrderNo: orderNo, BuyerID: o.buyerID, StoreID: o.storeID, Status: review.OrderStatusCompleted, CompletedAt: o.created,
		Items: []orderservice.ReviewOrderItem{{OrderItemID: o.itemID, ProductID: o.productID, SkuName: "測試商品", Price: 100}},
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
	now := time.Now().UTC()
	clock := func() time.Time { return now }
	accounts := identity.New(identity.Deps{DB: d, Events: bus, Now: clock, Logger: logger})
	buyers := buyer.New(buyer.Deps{DB: d, Events: bus, Now: clock, Logger: logger})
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
	sellers := seller.New(seller.Deps{
		DB: d, Events: bus, Jobs: queue, Identity: accounts, Media: med, Orders: noOrders{},
		ProductStores: sellerProducts{catalog: catalogModule}, KYCMAC: sealtest.MAC(t), Payment: payments, Registry: registry, Now: clock, Logger: logger,
	})
	measureLookup.bind(sellers)
	owners.bind(sellers)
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
	deletion := accountdeletion.New(accountdeletion.Deps{
		DB: d, Identity: accounts, Buyer: buyers, Seller: sellers, Orders: lifecycleDeletionOrders{}, Now: clock, NewID: uuid.NewV7, Logger: logger,
	})
	imageAIModule := newImageAI(d, imageai.Config{}, sellers, llm.DisabledImage().Generator(), nil, logger)
	notificationModule := newNotification(d, accounts, buyers, sellers, couponModule, moderation.NewCaseReader(d), queue, box, notificationProviders{
		push: fcm.NewFake(logger), mail: resend.NewFake(logger), suppression: notification.SuppressionKeys{Current: []byte(devSuppressionKey)},
	}, rpc.Images{}, logger)
	calendar := bizcalendar.New(d, adminaudit.New(d, time.Now), bus)
	graph := assembleWorkerGraph(workerAssemblyDeps{
		Events: appEventWiring{
			moduleEventWiring: moduleEventWiring{
				Bus: bus, DB: d, Logger: logger, Jobs: queue, Coupon: couponModule, Review: reviewModule, IM: imModule,
				CRM: crmModule, Social: socialModule, ImageAI: imageAIModule, Delegation: del,
				Moderation: moderationModule.Retention(), Notification: notificationModule,
			},
			Buyer: buyers, Seller: sellers, Catalog: catalogModule, CalendarRelay: true,
		},
		DB: d, Queue: queue, Buyer: buyers, Model: llm.Model{}, Catalog: catalogModule,
		Sellers: sellers, Orders: procurementOrders{&fakeRfqOrders{}}, Coupon: couponModule, CRM: crmModule,
		Review: reviewModule, Jobs: queue, Calendar: calendar, Invoices: new(invoiceservice.Client), Logger: logger,
		BuyerConsumer: new(buyerconsumer.Consumer), CRMConsumer: new(crmconsumer.Consumer),
		BuyerConsumerRun: func(context.Context) {}, CRMConsumerRun: func(context.Context) {}, CouponConsumerRun: func(context.Context) {},
	})

	buyerAccount := lifecycleAccount(t, ctx, accounts, "buyer-lock-order")
	buyerProfile, err := buyers.Profile(ctx, buyerAccount)
	if err != nil {
		t.Fatal(err)
	}
	sellerAccount := lifecycleAccount(t, ctx, accounts, "seller-lock-order")
	if _, err := sellerfixture.ExposableStoreNamed(ctx, d, sellerAccount, clock(), "鎖順序測試店"); err != nil {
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
	if _, err := socialModule.CreateComment(ctx, social.Caller{BuyerID: buyerProfile.BuyerID}, social.CommentInput{PostID: post.ID, Body: "鎖順序測試留言"}); err != nil {
		t.Fatal(err)
	}
	if _, err := socialModule.CreateForumEntry(ctx, social.Caller{BuyerID: buyerProfile.BuyerID}, social.ForumInput{StoreID: store.StoreID, Body: "鎖順序測試討論"}); err != nil {
		t.Fatal(err)
	}
	*orders = lifecycleReviewOrders{buyerID: buyerProfile.BuyerID, storeID: store.StoreID, itemID: 1, productID: uuid.NewV7(), created: time.Now().UTC()}
	if _, err := reviewModule.Submit(ctx, review.SubmitInput{BuyerID: buyerProfile.BuyerID, OrderNo: "LOCK-ORDER-REVIEW", OrderItemID: 1, Rating: 5, Content: "測試評價"}); err != nil {
		t.Fatal(err)
	}
	chatMessage, err := imModule.Send(ctx, im.SendInput{
		Sender: im.Party{Kind: im.PartyBuyer, BuyerID: buyerProfile.BuyerID}, CounterpartID: store.StoreID,
		Type: im.TypeText, Text: "鎖順序測試訊息", RequestID: uuid.NewV4(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := crmModule.RecordOrderCompleted(ctx, crm.OrderCompleted{
		EventID: "lock-order-order-completed", OrderNo: "LOCK-ORDER-CRM", StoreID: store.StoreID, BuyerID: buyerProfile.BuyerID, Amount: 100,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := graph.procurement.SubmitTurn(ctx, procurement.SubmitTurnInput{
		BuyerID: buyerProfile.BuyerID, Message: "鎖順序測試需求", ClientRequestID: uuid.NewV7(), Locale: uitext.ZhTW,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := moderationModule.SubmitReport(ctx, moderation.SubmitInput{
		ReporterBuyerID: buyerProfile.BuyerID, Target: moderation.Target{Kind: moderation.TargetPost, ContentID: post.ID},
		Category: policy.Spam, Description: "測試檢舉",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := moderationModule.SubmitReport(ctx, moderation.SubmitInput{
		ReporterStoreID: store.StoreID, Target: moderation.Target{Kind: moderation.TargetChatMessage, ContentID: chatMessage.ID},
		Category: policy.Spam, Description: "店家測試檢舉",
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
	takedown, err := sellers.CreateMeasure(ctx, seller.CreateMeasureInput{
		AdminID: 1, StoreID: store.StoreID, Kind: seller.MeasureContentTakedown, StatementToSeller: "內容處置", Note: "測試",
		Violation: &seller.ViolationBasis{Finding: &seller.NewFinding{Category: policy.Spam, Severity: seller.SeverityLow}},
		Takedown:  &seller.ContentTakedown{Contents: []seller.TakedownContent{{ContentRef: seller.ContentRef{Kind: seller.ContentPost, ID: post.ID}}}},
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
	if _, err := deletion.Request(ctx, accountdeletion.RequestInput{AccountID: buyerAccount, Requester: accountdeletion.AccountOwner}); err != nil {
		t.Fatal(err)
	}

	if _, err := imageAIModule.ConsumeQuota(ctx, store.StoreID); err != nil {
		t.Fatal(err)
	}
	if _, err := deletion.Request(ctx, accountdeletion.RequestInput{AccountID: sellerAccount, Requester: accountdeletion.AccountOwner}); err != nil {
		t.Fatal(err)
	}
	now = now.Add(retention.Period(retention.StoreClosure) + time.Second)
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

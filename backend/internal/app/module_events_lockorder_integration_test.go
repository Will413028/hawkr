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
	"github.com/Will413028/hawkr/backend/internal/modules/accountsuspension"
	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/crm"
	"github.com/Will413028/hawkr/backend/internal/modules/delegation"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/imageai"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/media/mediatest"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/notification"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding"
	"github.com/Will413028/hawkr/backend/internal/modules/ordering"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/bizcalendar"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/platform/contentmatch/pdq"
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
	"github.com/Will413028/hawkr/backend/internal/testkit/orderfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

type lifecycleReviewOrders struct {
	buyerID   int64
	storeID   int64
	itemID    uuid.UUID
	productID uuid.UUID
	created   time.Time
}

type lifecycleDeletionOrders struct{}

func (lifecycleDeletionOrders) HasUnsettledOrders(context.Context, int64, int64) (bool, error) {
	return false, nil
}

func (lifecycleDeletionOrders) ListPaidStoreOrderIDs(context.Context, int64, uuid.UUID, int) ([]uuid.UUID, error) {
	return nil, nil
}

func (lifecycleDeletionOrders) CancelTerminatedStoreOrder(context.Context, int64, uuid.UUID) error {
	return nil
}

func (o *lifecycleReviewOrders) OrderForReview(_ context.Context, orderNo string) (ordering.ReviewOrder, error) {
	return ordering.ReviewOrder{
		OrderNo: orderNo, BuyerID: o.buyerID, StoreID: o.storeID, Status: ordering.StatusCompleted, CompletedAt: o.created,
		Items: []ordering.ReviewOrderItem{{OrderItemID: o.itemID, ProductID: &o.productID, SkuName: "測試商品", Price: 100}},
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
	accounts := identity.New(identity.Deps{Jobs: queue, DB: d, Events: bus, Now: clock, Logger: logger})
	buyers := sellerfixture.BuyerWithFakes(buyer.Deps{DB: d, Events: bus, Now: clock, Logger: logger}, sellerfixture.BuyerFakes{Jobs: queue, Media: mediatest.NewFake()})
	med := mediatest.NewFake()
	contentMatch := contentmatch.New(d, clock, uuid.NewV7)
	audit := adminaudit.New(d, clock)
	calendar := bizcalendar.New(d, audit)
	if _, err := d.Conn(ctx).Exec(ctx, `INSERT INTO bizcalendar.days (day, holiday, note)
SELECT d::date, EXTRACT(ISODOW FROM d)::int IN (6, 7), ''
FROM generate_series(date_trunc('year', $1::date)::date, (date_trunc('year', $1::date) + interval '2 years - 1 day')::date, '1 day'::interval) AS d
ON CONFLICT (day) DO NOTHING`, now); err != nil {
		t.Fatal(err)
	}
	box := newInbox(d, queue, logger)
	payments := sellerfixture.PaymentWithQueue(payment.Deps{DB: d, Events: bus, Inbox: box, Audit: adminaudit.New(d, time.Now), Provider: payment.NewAutoActiveFake(), Identity: accounts, Now: time.Now, Logger: logger}, queue)
	registry, err := gcis.New(gcis.Config{BaseURL: "https://example.test"})
	if err != nil {
		t.Fatal(err)
	}
	sellers := sellerfixture.SellerWithFakes(seller.Deps{DB: d, Events: bus, Identity: accounts, ProductStores: sellerProducts{catalog: catalog.NewReader(d, clock)}, KYCMAC: sealtest.MAC(t), Payment: payments, Now: clock, Logger: logger, Calendar: calendar, ContentMatch: contentMatch, Audit: audit}, sellerfixture.SellerFakes{Jobs: queue, Media: med, Registry: registry})
	catalogModule := newCatalogWithFakes(d, bus, med, buyers, sellers, queue, contentMatch, clock)
	orders := &lifecycleReviewOrders{}
	socialModule := socialWithFakes(d, bus, queue, buyers, sellers, med, med, catalogModule, logger)
	reviewModule := reviewWithFakes(d, bus, queue, buyers, sellers, catalogModule, med, orders, logger)
	imModule := imWithFakes(d, bus, queue, buyers, sellers, med, imNoOrders{}, logger)
	crmModule := newCRM(d, bus, queue, buyers, sellers, logger)
	couponModule := newCoupon(d, queue, sellers, buyers, bus)
	cartModule := newCart(d, queue, catalogModule, sellers, buyers)
	orderingModule := orderingWithFakes(ordering.Ports{Parties: accountParties(d), DB: d, Events: bus, Jobs: queue, Calendar: calendar, Buyers: buyers, Stores: sellers, Catalog: catalogModule, Cart: cartModule, Coupon: couponModule, Payments: payments, Media: med, Logger: logger})
	delegationDeps := delegation.Deps{Events: events.NewBus(), DB: d, Identity: accounts, Seller: seller.NewReader(d, time.Now), Social: socialModule, NewID: uuid.NewV7, Now: time.Now, Logger: logger}
	del := newDelegation(bus, delegationDeps)
	suspension := accountsuspension.New(accountsuspension.Deps{DB: d, Events: bus, Identity: accounts, Seller: sellers, Logger: logger})
	moderationModule := newModeration(d, bus, queue, socialModule, reviewModule, imModule, sellers, buyers, suspension, logger)
	deletion := offboarding.NewWithPorts(offboarding.Ports{
		DB: d, Identity: accounts, Buyer: buyers, Seller: sellers, Orders: lifecycleDeletionOrders{}, Ordering: lifecycleDeletionOrders{}, Events: bus, Jobs: queue, Now: clock, NewID: uuid.NewV7, Logger: logger,
	})
	imageAIModule := newImageAI(d, imageai.Config{}, sellers, llm.DisabledImage(), &media.Module{}, logger)
	notificationModule := newNotification(d, accounts, buyers, sellers, couponModule, moderation.NewCaseReader(d), queue, box, notificationProviders{
		push: fcm.NewFakeSender(fcm.NewFake(logger)), mail: resend.NewFakeSender(resend.NewFake(logger)), suppression: notification.SuppressionKeys{Current: []byte(devSuppressionKey)},
	}, rpc.Images{}, logger)
	procurementPorts := procurement.WorkerPortsOf(procurementWorkerDeps(d, queue, buyers, bus, llm.Model{}, catalogModule, sellers, orderingModule, nil, logger))
	procurementPorts.Media, procurementPorts.Buyers = med, buyers
	procurementModule := procurement.NewWithPorts(procurementPorts)
	assistantRetention := newAssistantRetention(d, queue, logger)
	if err := subscribeAppEvents(appEventWiring{
		moduleEventWiring: moduleEventWiring{
			Bus: bus, DB: d, Logger: logger, Coupon: couponModule, Cart: newCart(d, queue, catalogModule, sellers, buyers), Review: reviewModule, IM: imModule,
			CRM: crmModule, Social: socialModule, ImageAI: imageAIModule, Delegation: del,
			Moderation: moderationModule.Retention(), Assistant: assistantRetention, Notification: notificationModule, Ordering: orderingModule, Procurement: procurementSubscriberWithMedia(d, bus, queue, med, logger),
		},
		Buyer: buyers, Seller: sellers, Catalog: catalogModule, ContentMatch: contentMatch, Payment: payments, Offboarding: deletion,
	}); err != nil {
		t.Fatal(err)
	}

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
	reviewItemID := uuid.NewV7()
	*orders = lifecycleReviewOrders{buyerID: buyerProfile.BuyerID, storeID: store.StoreID, itemID: reviewItemID, productID: uuid.NewV7(), created: time.Now().UTC()}
	if _, err := reviewModule.Submit(ctx, review.SubmitInput{BuyerID: buyerProfile.BuyerID, OrderNo: "LOCK-ORDER-REVIEW", OrderItemID: reviewItemID, Rating: 5, Content: "測試評價"}); err != nil {
		t.Fatal(err)
	}
	chatMessage, err := imModule.Send(ctx, im.SendInput{
		Sender: im.Party{Kind: im.PartyBuyer, BuyerID: buyerProfile.BuyerID}, CounterpartID: store.StoreID,
		Type: im.TypeText, Text: "鎖順序測試訊息", RequestID: uuid.NewV4(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := orderfixture.Insert(ctx, d, orderfixture.Order{StoreID: store.StoreID, BuyerID: buyerProfile.BuyerID, Payable: 100, CompletedAt: time.Now().UTC()}); err != nil {
		t.Fatal(err)
	}
	if _, err := crmModule.SetCustomerType(ctx, store.StoreID, buyerProfile.BuyerID, crm.TypeVIP); err != nil {
		t.Fatal(err)
	}
	if _, err := procurementModule.SubmitTurn(ctx, procurement.SubmitTurnInput{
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
	if err := payments.RequestAccount(ctx, store.StoreID, store.AccountID, time.Now()); err != nil {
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
	matchRoot, err := sellers.CreateMeasure(ctx, seller.CreateMeasureInput{
		AdminID: 1, StoreID: store.StoreID, Kind: seller.MeasureContentTakedown, StatementToSeller: "比對來源內容處置", Note: "測試來源措施",
		Violation: &seller.ViolationBasis{Finding: &seller.NewFinding{Category: policy.Spam, Severity: seller.SeverityLow}},
		Takedown:  &seller.ContentTakedown{Contents: []seller.TakedownContent{{ContentRef: seller.ContentRef{Kind: seller.ContentPost, ID: uuid.NewV7()}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	register := func(entry seller.Measure, title string) contentmatch.Candidate {
		id := uuid.NewV7()
		var hash pdq.Hash
		hash[0] = 0x52
		registration := contentmatch.Registration{
			ID: id, MeasureID: entry.ID, RootMeasureID: matchRoot.Measure.ID, ApplicableKinds: []contentkind.Kind{contentkind.Post},
			ContentKind: contentkind.Post, ContentID: uuid.NewV7(), OwnerAccountID: sellerAccount, Fingerprint: hash, Quality: 91, Title: title, CreatedAt: now,
		}
		if err := d.InTx(ctx, func(tx context.Context) error { return contentMatch.Register(tx, d.Conn(tx), registration) }); err != nil {
			t.Fatal(err)
		}
		return contentmatch.Candidate{
			ID: id, MeasureID: entry.ID, RootMeasureID: matchRoot.Measure.ID, ContentKind: registration.ContentKind, ContentID: registration.ContentID,
			OwnerAccountID: sellerAccount, Fingerprint: hash, Quality: registration.Quality, Title: title,
		}
	}
	rootCandidate := register(matchRoot.Measure, "來源貼文")
	screenPost := func(body string, hash pdq.Hash) uuid.UUID {
		p, err := socialModule.CreatePost(ctx, store, social.CreatePostInput{Body: body, ImageToken: uuid.NewV7().String(), Publish: true}, nil)
		if err != nil {
			t.Fatal(err)
		}
		var asset uuid.UUID
		if err := d.Pool().QueryRow(ctx, `SELECT image_asset_id FROM social.posts WHERE id = $1`, p.ID).Scan(&asset); err != nil {
			t.Fatal(err)
		}
		med.Fingerprints[asset] = media.ImageFingerprint{Hash: hash, Quality: 88}
		if err := socialModule.ScreenPost(ctx, p.ID, nil); err != nil {
			t.Fatal(err)
		}
		return p.ID
	}
	automaticPost := screenPost("自動下架的重刊貼文", rootCandidate.Fingerprint)
	automaticTakedown, err := sellers.ActiveTakedownOfContent(ctx, seller.ContentRef{Kind: seller.ContentPost, ID: automaticPost})
	if err != nil || automaticTakedown == nil {
		t.Fatalf("social screen high confidence takedown = %v, %v", automaticTakedown, err)
	}
	automatic, err := sellers.CurrentMeasure(ctx, *automaticTakedown)
	if err != nil {
		t.Fatal(err)
	}
	childCandidate := register(automatic, "中間下架內容")
	lowPostHash := childCandidate.Fingerprint
	for i := range 20 {
		lowPostHash[8+i/8] ^= 1 << (i % 8)
	}
	repostID := screenPost(childCandidate.Title, lowPostHash)
	var pendingID uuid.UUID
	if err := d.Pool().QueryRow(ctx, `SELECT id FROM seller.match_reviews WHERE content_kind = 'POST' AND content_id = $1 AND status = 'OPEN'`, repostID).Scan(&pendingID); err != nil {
		t.Fatalf("social screen low confidence review: %v", err)
	}
	pendingReview, err := sellers.GetMatchReview(ctx, pendingID)
	if err != nil {
		t.Fatal(err)
	}
	if pendingReview.EntryMeasureID != childCandidate.MeasureID {
		t.Fatalf("social screen matched %+v, want the intermediate entry %s", pendingReview, childCandidate.MeasureID)
	}
	if _, err := sellers.ResolveMatchReview(ctx, seller.ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: 1, Action: "test.match_review.resolve"}, ReviewID: pendingReview.ID, ExpectedVersion: pendingReview.Version,
		Decision: seller.MatchReviewConfirm, Category: policy.Spam,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := sellers.RevokeMeasure(ctx, seller.RevokeMeasureInput{
		MeasureID: automatic.ID, AdminID: 1, ExpectedVersion: automatic.Version, Reason: seller.RevokeAdminCorrection,
	}); err != nil {
		t.Fatal(err)
	}
	reopened, err := sellers.GetMatchReview(ctx, pendingReview.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.Status != seller.MatchReviewOpen || reopened.MeasureID == nil {
		t.Fatalf("revoke did not reopen intermediate match review: %+v", reopened)
	}
	var productHash pdq.Hash
	productHash[1] = 0x77
	if err := d.InTx(ctx, func(tx context.Context) error {
		return contentMatch.Register(tx, d.Conn(tx), contentmatch.Registration{
			ID: uuid.NewV7(), MeasureID: matchRoot.Measure.ID, RootMeasureID: matchRoot.Measure.ID, ApplicableKinds: []contentkind.Kind{contentkind.Product},
			ContentKind: contentkind.Product, ContentID: uuid.NewV7(), OwnerAccountID: sellerAccount, Fingerprint: productHash, Quality: 91, Title: "鎖順序來源商品", CreatedAt: now,
		})
	}); err != nil {
		t.Fatal(err)
	}
	categories, err := catalogModule.Categories(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var leaf uuid.UUID
	for _, c := range categories {
		if c.IsLeaf() {
			leaf = c.ID
			break
		}
	}
	screenRepost := func(hash pdq.Hash) uuid.UUID {
		p, err := catalogModule.CreateProduct(ctx, store.StoreID, media.Uploader{ID: sellerAccount}, catalog.ProductInput{
			Title: "鎖順序來源商品", CategoryID: leaf, Gallery: []catalog.Image{{Token: uuid.NewV7().String()}}, Skus: []catalog.SkuInput{{Currency: "TWD", Price: 100}},
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
		med.Fingerprints[p.Gallery[0].AssetID] = media.ImageFingerprint{Hash: hash, Quality: 88}
		if _, err := catalogModule.SetProductStatus(ctx, store.StoreID, p.ID, p.Version, catalog.StatusActive, nil); err != nil {
			t.Fatal(err)
		}
		if err := catalogModule.ScreenProduct(ctx, p.ID); err != nil {
			t.Fatal(err)
		}
		return p.ID
	}
	autoProduct := screenRepost(productHash)
	if active, err := sellers.ActiveTakedownOfContent(ctx, seller.ContentRef{Kind: seller.ContentProduct, ID: autoProduct}); err != nil || active == nil {
		t.Fatalf("catalog screen high confidence takedown = %v, %v", active, err)
	}
	lowHash := productHash
	for i := range 20 {
		lowHash[2+i/8] ^= 1 << (i % 8)
	}
	pendingProduct := screenRepost(lowHash)
	if open, err := sellers.HasOpenMatchReview(ctx, seller.ContentRef{Kind: seller.ContentProduct, ID: pendingProduct}); err != nil || !open {
		t.Fatalf("catalog screen low confidence review = %v, %v", open, err)
	}
	campaign, err := couponModule.CreateCampaign(ctx, coupon.CreateCampaignInput{
		Currency:     "TWD",
		CampaignSpec: coupon.CampaignSpec{Title: "鎖順序測試券", DiscountType: coupon.DiscountCash, DiscountAmount: 50, StartAt: time.Now().Add(-time.Hour), EndAt: time.Now().Add(24 * time.Hour)},
		TargetType:   coupon.TargetMember, StoreID: store.StoreID, Issuer: coupon.Issuer{StoreID: store.StoreID},
	})
	if err != nil {
		t.Fatal(err)
	}
	spent, err := orderingModule.StoresWithSpending(ctx, buyerProfile.BuyerID)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := couponModule.Claim(ctx, campaign.ID, buyerProfile.BuyerID, coupon.NewMemberStores(buyerProfile.BuyerID, spent)); err != nil {
		t.Fatal(err)
	}
	quoteNow := time.Now().UTC()
	quotes := &quoteWorld{
		t: t, ctx: ctx, d: d, ordering: orderingModule, sellers: sellers, now: quoteNow,
		procurement: procurementServeWithMedia(procurementServeDeps(d, queue, buyers, sellers, orderingModule, nil, bus, logger), med),
		buyerID:     buyerProfile.BuyerID, storeID: store.StoreID, requestID: uuid.NewV7(), revisionID: uuid.NewV7(), unit: "PIECE",
	}
	quotes.publish()
	acceptIn := quotes.quote(defaultTerms)
	accepted := quotes.accept(acceptIn)
	quotes.exec(`UPDATE ordering.orders SET payment_due_at = now() - interval '1 hour' WHERE order_no = $1`, accepted.OrderNo)
	quotes.must(orderingModule.CancelExpiredPayments(ctx))
	acceptIn.ClientRequestID = uuid.NewV7()
	reaccepted := quotes.accept(acceptIn)
	quotes.pay(reaccepted)
	quotes.exec(`UPDATE ordering.orders SET handling_due_at = now() - interval '1 hour' WHERE order_no = $1`, reaccepted.OrderNo)
	quotes.must(orderingModule.CancelOverdueUnshipped(ctx))
	if state := quotes.acceptanceState(reaccepted.ID); state != "CANCELLED" {
		t.Fatalf("取消訂單後接受單 state = %s", state)
	}
	quotes.exec(`INSERT INTO assistant.sessions (app_name, user_id, id, created_at, updated_at) VALUES ('hawkr_ai', $1::bigint::text, 'lock-order', now(), now())`, buyerProfile.BuyerID)
	if _, err := deletion.Request(ctx, offboarding.RequestInput{AccountID: buyerAccount, Requester: offboarding.AccountOwner}); err != nil {
		t.Fatal(err)
	}

	quotes.must(d.InTx(ctx, func(ctx context.Context) error { return buyers.CloseForDeletion(ctx, buyerProfile.BuyerID) }))
	if n := quotes.count(`assistant.sessions WHERE id = 'lock-order'`); n != 1 {
		t.Fatalf("停用帳號時訂單助理對話要留到可清除，有 %d 段", n)
	}

	if err := accounts.ReleaseErasure(ctx, buyerAccount); err != nil {
		t.Fatal(err)
	}
	if n := quotes.count(`buyer.pub_erasable_buyers() b JOIN buyer.buyers a ON a.buyer_id = b.buyer_id WHERE a.pii_cleared_at IS NULL`); n != 1 {
		t.Fatalf("放行後可清除而未清的買家 = %d", n)
	}
	if err := buyers.EraseBuyer(ctx, buyerProfile.BuyerID); err != nil {
		t.Fatal(err)
	}
	quotes.must(assistantRetention.Erase(ctx, buyerProfile.BuyerID))
	if n := quotes.count(`assistant.sessions WHERE id = 'lock-order'`); n != 0 {
		t.Fatalf("可清除後訂單助理對話還有 %d 段", n)
	}
	if _, err := imageAIModule.ConsumeQuota(ctx, store.StoreID); err != nil {
		t.Fatal(err)
	}
	if _, err := deletion.Request(ctx, offboarding.RequestInput{AccountID: sellerAccount, Requester: offboarding.AccountOwner}); err != nil {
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

func procurementServeWithMedia(deps procurement.Deps, med *mediatest.Fake) *procurement.Module {
	ports := procurement.PortsOf(deps)
	ports.Media = med
	return procurement.NewWithPorts(ports)
}

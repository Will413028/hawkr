//go:build integration

package app

import (
	"context"
	"log/slog"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/assembly"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/contentmatch"
	"github.com/Will413028/hawkr/backend/internal/modules/coupon"
	"github.com/Will413028/hawkr/backend/internal/modules/crm"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/media"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/offboarding"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/procurement"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/contentkind"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/pdq"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/retention"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/orderfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/shippingfixture"
)

func TestProductionLifecycleEventsRespectLockOrder(t *testing.T) {
	ctx := context.Background()
	d, checker := pg.NewDBWithChecker(t, testdb.Jobs(), testdb.Migrations(migrations()...))
	bus := events.NewBus()
	now := time.Now().UTC()
	var ahead atomic.Int64
	clock := func() time.Time { return time.Now().UTC().Add(time.Duration(ahead.Load())) }
	r := clockedResources(t, d, bus, clock)
	r.Payment = payment.NewAutoActiveFake()
	m := assembly.New(r)
	serve := newTestServe(t, m, fakeModel())
	accounts, buyers, sellers, payments, med, contentMatch := m.Identity, m.Buyer, m.Seller, m.Payment, m.Media, m.ContentMatch
	catalogModule, couponModule, orderingModule, deletion := m.Catalog, m.Coupon, m.Ordering, m.Offboarding
	socialModule, reviewModule, imModule, crmModule := m.Social, m.Review, m.IM, m.CRM
	moderationModule, procurementModule, imageAIModule := serve.Moderation, serve.Procurement, m.ImageAI
	if _, err := d.Conn(ctx).Exec(ctx, `INSERT INTO bizcalendar.days (day, holiday, note)
SELECT d::date, EXTRACT(ISODOW FROM d)::int IN (6, 7), ''
FROM generate_series(date_trunc('year', $1::date)::date, (date_trunc('year', $1::date) + interval '2 years - 1 day')::date, '1 day'::interval) AS d
ON CONFLICT (day) DO NOTHING`, now); err != nil {
		t.Fatal(err)
	}
	subscribeAppEvents(m, serve.Moderation.Retention(), serve.Moderation.Sanctions())
	sanctioning := serve.Moderation
	repost := moderation.NewRepost(moderation.RepostDeps{DB: d, Jobs: m.Jobs, Catalog: m.Catalog, Social: m.Social, ContentMatch: m.ContentMatch, Sanctions: serve.Moderation.Sanctions(), Logger: slog.New(slog.DiscardHandler)})

	buyerAccount := lifecycleAccount(t, ctx, accounts, "buyer-lock-order")
	buyerProfile, err := buyers.Profile(ctx, buyerAccount)
	if err != nil {
		t.Fatal(err)
	}
	sellerAccount := lifecycleAccount(t, ctx, accounts, "seller-lock-order")
	if _, err := sellerfixture.ExposableStoreNamed(ctx, d, sellerAccount, clock(), "鎖順序測試店", shippingfixture.DefaultProfile(d, func() time.Time { return clock() })); err != nil {
		t.Fatal(err)
	}
	store, err := sellers.CurrentStore(ctx, sellerAccount)
	if err != nil {
		t.Fatal(err)
	}
	post, err := socialModule.CreatePost(ctx, store, social.CreatePostInput{Body: "鎖順序測試貼文", ImageToken: stagedImage(t, med, sellerAccount)}, nil)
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
	reviewItemID := ids.New[ids.OrderItemID](uuid.NewV7)
	reviewOrderID, err := orderfixture.Insert(ctx, d, orderfixture.Order{StoreID: store.StoreID, BuyerID: buyerProfile.BuyerID, Payable: 100, CompletedAt: time.Now().UTC()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Pool().Exec(ctx, `UPDATE ordering.orders SET order_no = 'LOCK-ORDER-REVIEW' WHERE id = $1`, reviewOrderID); err != nil {
		t.Fatal(err)
	}
	if err := orderfixture.Item(ctx, d, reviewOrderID, reviewItemID, ids.New[ids.ProductID](uuid.NewV7), "測試商品", 100); err != nil {
		t.Fatal(err)
	}
	if _, err := reviewModule.Submit(ctx, review.SubmitInput{BuyerID: buyerProfile.BuyerID, OrderNo: "LOCK-ORDER-REVIEW", OrderItemID: reviewItemID, Rating: 5, Content: "測試評價"}); err != nil {
		t.Fatal(err)
	}
	chatMessage, err := imModule.Send(ctx, im.SendInput{
		Sender: im.Party{Kind: im.PartyBuyer, BuyerID: buyerProfile.BuyerID}, Counterpart: im.StoreRef(store.StoreID),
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
	if _, err := moderationModule.SubmitReport(ctx, moderation.SubmitInput{RequestID: new(uuid.New()),
		ReporterBuyerID: buyerProfile.BuyerID, Target: moderation.Target{Kind: moderation.TargetPost, ContentID: post.ID},
		Category: policy.Spam, Description: "測試檢舉",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := moderationModule.SubmitReport(ctx, moderation.SubmitInput{RequestID: new(uuid.New()),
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
	suspended, err := sanctioning.CreateMeasure(ctx, moderation.CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(1), StoreID: store.StoreID, Kind: moderation.MeasureSuspension, Statement: "風險措施", Note: "測試",
		ReviewBy: &reviewBy, Risk: &moderation.RiskBasis{Ground: seller.RiskFraud},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sanctioning.RevokeMeasure(ctx, moderation.RevokeMeasureInput{Action: "test",
		MeasureID: suspended.Measure.ID, AdminID: idfixture.Admin(1), ExpectedVersion: suspended.Measure.Version, Reason: moderation.RevokeAdminCorrection,
	}); err != nil {
		t.Fatal(err)
	}
	takedown, err := sanctioning.CreateMeasure(ctx, moderation.CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(1), StoreID: store.StoreID, Kind: moderation.MeasureContentTakedown, Statement: "內容處置", Note: "測試",
		Violation: &moderation.ViolationBasis{Finding: &moderation.NewFinding{Category: policy.Spam, Severity: moderation.SeverityLow}},
		Takedown:  &moderation.ContentTakedown{Contents: withImages(sanctioning, []moderation.TakedownContent{{ContentRef: contentkind.ContentRef{Kind: contentkind.Post, ID: post.ID}}})},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := sanctioning.RevokeMeasure(ctx, moderation.RevokeMeasureInput{Action: "test",
		MeasureID: takedown.Measure.ID, AdminID: idfixture.Admin(1), ExpectedVersion: takedown.Measure.Version, Reason: moderation.RevokeAdminCorrection,
	}); err != nil {
		t.Fatal(err)
	}
	matchRoot, err := sanctioning.CreateMeasure(ctx, moderation.CreateMeasureInput{Action: "test",
		AdminID: idfixture.Admin(1), StoreID: store.StoreID, Kind: moderation.MeasureContentTakedown, Statement: "比對來源內容處置", Note: "測試來源措施",
		Violation: &moderation.ViolationBasis{Finding: &moderation.NewFinding{Category: policy.Spam, Severity: moderation.SeverityLow}},
		Takedown:  &moderation.ContentTakedown{Contents: []moderation.TakedownContent{{ContentRef: contentkind.ContentRef{Kind: contentkind.Post, ID: uuid.NewV7()}}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	register := func(entry moderation.Measure, title string) contentmatch.Candidate {
		id := ids.New[ids.BankEntryID](uuid.NewV7)
		var hash pdq.Hash
		hash[0] = 0x52
		registration := contentmatch.Registration{
			ID: id, MeasureID: entry.ID, RootMeasureID: matchRoot.Measure.ID, ApplicableKinds: []contentkind.Kind{contentkind.Post},
			ContentKind: contentkind.Post, ContentID: uuid.NewV7(), OwnerAccountID: sellerAccount, SnapshotID: uuid.NewV7(), AssetID: ids.New[ids.AssetID](uuid.NewV7), Fingerprint: hash, Quality: 91, Title: title, CreatedAt: now,
		}
		if err := d.InTx(ctx, func(tx context.Context) error { return contentMatch.Register(tx, registration) }); err != nil {
			t.Fatal(err)
		}
		return contentmatch.Candidate{
			ID: id, MeasureID: entry.ID, RootMeasureID: matchRoot.Measure.ID, ContentKind: registration.ContentKind, ContentID: registration.ContentID,
			OwnerAccountID: sellerAccount, Fingerprint: hash, Quality: registration.Quality, Title: title,
		}
	}
	rootCandidate := register(matchRoot.Measure, "來源貼文")
	screenPost := func(body string, hash pdq.Hash) uuid.UUID {
		p, err := socialModule.CreatePost(ctx, store, social.CreatePostInput{Body: body, ImageToken: stagedImage(t, med, sellerAccount), Publish: true}, nil)
		if err != nil {
			t.Fatal(err)
		}
		var asset ids.AssetID
		if err := d.Pool().QueryRow(ctx, `SELECT image_asset_id FROM social.posts WHERE id = $1`, p.ID).Scan(&asset); err != nil {
			t.Fatal(err)
		}
		setFingerprint(t, d, asset, hash, 88)
		if err := repost.Screen(ctx, moderation.RepostArgs{ContentKind: contentkind.Post, ContentID: p.ID}); err != nil {
			t.Fatal(err)
		}
		return p.ID
	}
	automaticPost := screenPost("自動下架的重刊貼文", rootCandidate.Fingerprint)
	automaticTakedown, err := sanctioning.ActiveTakedownOfContent(ctx, contentkind.ContentRef{Kind: contentkind.Post, ID: automaticPost})
	if err != nil || automaticTakedown == nil {
		t.Fatalf("social screen high confidence takedown = %v, %v", automaticTakedown, err)
	}
	automatic, err := sanctioning.CurrentMeasure(ctx, *automaticTakedown)
	if err != nil {
		t.Fatal(err)
	}
	childCandidate := register(automatic, "中間下架內容")
	lowPostHash := childCandidate.Fingerprint
	for i := range 20 {
		lowPostHash[8+i/8] ^= 1 << (i % 8)
	}
	repostID := screenPost(childCandidate.Title, lowPostHash)
	var pendingID ids.MatchReviewID
	if err := d.Pool().QueryRow(ctx, `SELECT id FROM moderation.match_reviews WHERE content_kind = 'POST' AND content_id = $1 AND status = 'OPEN'`, repostID).Scan(&pendingID); err != nil {
		t.Fatalf("social screen low confidence review: %v", err)
	}
	pendingReview, err := sanctioning.GetMatchReview(ctx, pendingID)
	if err != nil {
		t.Fatal(err)
	}
	if pendingReview.EntryMeasureID != childCandidate.MeasureID {
		t.Fatalf("social screen matched %+v, want the intermediate entry %s", pendingReview, childCandidate.MeasureID)
	}
	if _, err := sanctioning.ResolveMatchReview(ctx, chosenConfirmation(t, socialModule, catalogModule, sanctioning, moderation.ResolveMatchReviewInput{
		Actor: adminaudit.Actor{AdminID: idfixture.Admin(1), Action: "test.match_review.resolve"}, ReviewID: pendingReview.ID, ExpectedVersion: pendingReview.Version,
		Decision: moderation.MatchReviewConfirm, Category: policy.Spam,
	})); err != nil {
		t.Fatal(err)
	}
	if _, err := sanctioning.RevokeMeasure(ctx, moderation.RevokeMeasureInput{Action: "test",
		MeasureID: automatic.ID, AdminID: idfixture.Admin(1), ExpectedVersion: automatic.Version, Reason: moderation.RevokeAdminCorrection,
		Correction: moderation.CorrectionInput{Reason: moderation.CorrectionNoViolation},
	}); err != nil {
		t.Fatal(err)
	}
	reopened, err := sanctioning.GetMatchReview(ctx, pendingReview.ID)
	if err != nil {
		t.Fatal(err)
	}
	if reopened.Status != moderation.MatchReviewOpen || reopened.MeasureID == nil {
		t.Fatalf("revoke did not reopen intermediate match review: %+v", reopened)
	}
	var productHash pdq.Hash
	productHash[1] = 0x77
	if err := d.InTx(ctx, func(tx context.Context) error {
		return contentMatch.Register(tx, contentmatch.Registration{
			SnapshotID: uuid.NewV7(),
			AssetID:    ids.New[ids.AssetID](uuid.NewV7),
			ID:         ids.New[ids.BankEntryID](uuid.NewV7), MeasureID: matchRoot.Measure.ID, RootMeasureID: matchRoot.Measure.ID, ApplicableKinds: []contentkind.Kind{contentkind.Product},
			ContentKind: contentkind.Product, ContentID: uuid.NewV7(), OwnerAccountID: sellerAccount, Fingerprint: productHash, Quality: 91, Title: "鎖順序來源商品", CreatedAt: now,
		})
	}); err != nil {
		t.Fatal(err)
	}
	categories, err := catalogModule.Categories(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var leaf ids.CategoryID
	for _, c := range categories {
		if c.IsLeaf() {
			leaf = c.ID
			break
		}
	}
	screenRepost := func(hash pdq.Hash) ids.ProductID {
		p, err := catalogModule.CreateProduct(ctx, store.StoreID, media.Uploader{AccountID: sellerAccount}, catalog.ProductInput{
			Title: "鎖順序來源商品", CategoryID: leaf, Gallery: []catalog.Image{{Token: stagedImage(t, med, sellerAccount)}}, Skus: []catalog.SkuInput{{Currency: "TWD", Price: 100}},
		}, nil)
		if err != nil {
			t.Fatal(err)
		}
		setFingerprint(t, d, p.Gallery[0].AssetID, hash, 88)
		if _, err := catalogModule.SetProductStatus(ctx, store.StoreID, p.ID, p.Version, catalog.StatusActive, nil); err != nil {
			t.Fatal(err)
		}
		if err := repost.Screen(ctx, moderation.RepostArgs{ContentKind: contentkind.Product, ContentID: p.ID.UUID()}); err != nil {
			t.Fatal(err)
		}
		return p.ID
	}
	autoProduct := screenRepost(productHash)
	if active, err := sanctioning.ActiveTakedownOfContent(ctx, contentkind.ContentRef{Kind: contentkind.Product, ID: autoProduct.UUID()}); err != nil || active == nil {
		t.Fatalf("catalog screen high confidence takedown = %v, %v", active, err)
	}
	lowHash := productHash
	for i := range 20 {
		lowHash[2+i/8] ^= 1 << (i % 8)
	}
	pendingProduct := screenRepost(lowHash)
	var open bool
	if err := d.Pool().QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM moderation.match_reviews WHERE content_id = $1 AND status = 'OPEN')", pendingProduct).Scan(&open); err != nil || !open {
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
		procurement: procurementModule,
		buyerID:     buyerProfile.BuyerID, storeID: store.StoreID, requestID: ids.New[ids.ProcurementRequestID](uuid.NewV7), revisionID: ids.New[ids.RequestRevisionID](uuid.NewV7), unit: "PIECE",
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
	quotes.exec(`INSERT INTO assistant.sessions (app_name, user_id, id, created_at, updated_at) VALUES ('hawkr_ai', $1::uuid::text, 'lock-order', now(), now())`, buyerProfile.BuyerID)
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
	quotes.must(m.AssistantRetention.Erase(ctx, buyerProfile.BuyerID))
	if n := quotes.count(`assistant.sessions WHERE id = 'lock-order'`); n != 0 {
		t.Fatalf("可清除後訂單助理對話還有 %d 段", n)
	}
	if _, err := imageAIModule.ConsumeQuota(ctx, store.StoreID); err != nil {
		t.Fatal(err)
	}
	if _, err := deletion.Request(ctx, offboarding.RequestInput{AccountID: sellerAccount, Requester: offboarding.AccountOwner}); err != nil {
		t.Fatal(err)
	}
	ahead.Store(int64(retention.Period(retention.StoreClosure) + time.Second))
	if _, err := sellers.PurgePII(ctx); err != nil {
		t.Fatal(err)
	}
	if n := quotes.count(`seller.stores WHERE store_id = $1 AND retired_at IS NOT NULL`, store.StoreID); n != 1 {
		t.Fatalf("關店滿保存期後退場的店 = %d，預期 1；沒有退場就沒檢查到退場訂閱的鎖順序", n)
	}
	if errs := checker.Errors(); len(errs) != 0 {
		t.Fatalf("lockorder checker 無法分析 SQL：%v", errs)
	}
	if violations := checker.Violations(); len(violations) != 0 {
		t.Fatalf("事件訂閱執行時發生鎖順序倒退：%v", violations)
	}
}

func lifecycleAccount(t *testing.T, ctx context.Context, accounts *identity.Module, subject string) ids.AccountID {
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

//go:build integration

package notification

import (
	"context"
	"log/slog"
	"strconv"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/inbox"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/catalog"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/im"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/review"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/modules/social"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/postaladdr"
	"github.com/Will413028/hawkr/backend/internal/platform/seal/sealtest"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

var contentBase = time.Date(2026, 11, 23, 4, 30, 0, 0, time.UTC)

func contentClock() time.Time { return contentBase }

func codeOfStore(storeID ids.StoreID) int64 { return idfixture.Number(storeID.UUID()) + 9_000_000 }

type fakeStoreCodes struct{ missing map[ids.StoreID]bool }

func (f fakeStoreCodes) StoreCodes(_ context.Context, storeIDs []ids.StoreID) (map[ids.StoreID]int64, error) {
	out := map[ids.StoreID]int64{}
	for _, id := range storeIDs {
		if !f.missing[id] {
			out[id] = codeOfStore(id)
		}
	}
	return out, nil
}

func setupContent(t *testing.T, missing map[ids.StoreID]bool) *fixture {
	t.Helper()
	t.Parallel()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(
		sellerfixture.MediaMigration(),
		migrate.Module{Name: "identity", Dir: identity.Migrations()},
		migrate.Module{Name: "buyer", Dir: buyer.Migrations()},
		migrate.Module{Name: "seller", Dir: seller.Migrations()},
		sellerfixture.PaymentMigration(),
		migrate.Module{Name: "notification", Dir: Migrations()},
		migrate.Module{Name: preservation.Schema, Dir: preservation.Migrations()},
	))
	logs := &syncBuffer{}
	log := slog.New(slog.NewTextHandler(logs, nil))
	bus := events.NewBus()
	sellerfixture.FillStoreSubscribers(bus)
	id := identity.New(identity.Deps{NewID: uuid.NewV7, Preservation: preservation.New(preservation.Deps{DB: d, Now: time.Now}), Jobs: jobs.NewDiscard(), DB: d, Events: bus, Now: time.Now, Logger: log})
	owners := sellerfixture.NewProviders(t, d, contentClock, log)
	buyers := buyer.New(buyer.Deps{NewID: uuid.NewV7, Preservation: preservation.New(preservation.Deps{DB: d, Now: contentClock}), DB: d, Events: bus, Now: contentClock, Logger: log, Media: owners.Media, Jobs: owners.Jobs})
	events.Subscribe(bus, buyers.OnAccountCreated)
	sl := seller.New(seller.Deps{NewID: uuid.NewV7, Preservation: preservation.New(preservation.Deps{DB: d, Now: time.Now}), Buyer: buyers, KYCMAC: sealtest.MAC(t), DB: d, Events: bus, Identity: id, Now: time.Now, Logger: log, Payment: payment.New(payment.Deps{Preservation: preservation.New(preservation.Deps{DB: d, Now: time.Now}), Inbox: inbox.New(inbox.Deps{DB: d, Jobs: jobs.NewDiscard(), Now: time.Now, Logger: slog.Default()}), Identity: &identity.Module{}, DB: d, Audit: adminaudit.New(d, time.Now), Events: bus, Now: time.Now, Logger: log, Jobs: owners.Jobs}), Media: owners.Media, Jobs: owners.Jobs, Registry: owners.Registry})
	resolver := newResolver(buyers, sl, &fakeReporters{})
	rec := &recorder{}
	m := newModule(ports{
		Preservation:  preservation.New(preservation.Deps{DB: d, Now: contentClock}),
		StoreAccounts: partyfixture.DB(d).Stores,
		DB:            d, Identity: id, Buyer: buyers, Seller: sl, Resolver: resolver, StoreCodes: fakeStoreCodes{missing: missing}, Validity: noVouchers{}, Jobs: rec, Now: contentClock, NewID: uuid.NewV7, Logger: log,
	}, testRegistry{})
	events.Subscribe[social.CommentCreated](bus, m.OnCommentCreated)
	events.Subscribe[social.CommentReplied](bus, m.OnCommentRepliedToBuyer)
	events.Subscribe[social.CommentReplied](bus, m.OnCommentRepliedToStore)
	events.Subscribe[social.CommentLiked](bus, m.OnCommentLikedBuyerAuthor)
	events.Subscribe[social.CommentLiked](bus, m.OnCommentLikedStoreAuthor)
	events.Subscribe[social.PostLiked](bus, m.OnPostLiked)
	events.Subscribe[social.PostVisible](bus, m.OnPostVisible)
	events.Subscribe[buyer.SellerFollowed](bus, m.OnSellerFollowed)
	events.Subscribe[catalog.RestockTargeted](bus, m.OnRestockTargeted)
	events.Subscribe[review.ReviewCreated](bus, m.OnReviewCreated)
	events.Subscribe[im.MessageSent](bus, m.OnMessageSentToBuyer)
	events.Subscribe[im.MessageSent](bus, m.OnMessageSentToStore)
	return &fixture{db: d, identity: id, buyer: buyers, sellerMod: sl, bus: bus, jobs: rec, module: m, logs: logs, resolver: resolver}
}

func (f *fixture) publishEvent(t *testing.T, publish func(ctx context.Context) error) {
	t.Helper()
	if err := f.db.InTx(context.Background(), publish); err != nil {
		t.Fatal(err)
	}
	f.runAll(t, f.module.intake)
}

func (f *fixture) typeCount(t *testing.T, account ids.AccountID, typ string) int {
	return f.count(t, `SELECT count(*) FROM notification.inbox_items WHERE account_id = $1 AND type = $2`, account, typ)
}

type contentWorld struct {
	ownerAccount  ids.AccountID
	storeID       ids.StoreID
	buyerAAccount ids.AccountID
	buyerA        ids.BuyerID
	buyerB        ids.BuyerID
}

func newContentWorld(t *testing.T, f *fixture) contentWorld {
	t.Helper()
	owner, _ := f.newBuyer(t)
	aAccount, a := f.newBuyer(t)
	_, b := f.newBuyer(t)
	return contentWorld{ownerAccount: owner, storeID: f.openStore(t, owner), buyerAAccount: aAccount, buyerA: a, buyerB: b}
}

var (
	storeSide = func(id ids.StoreID) social.Actor { return social.Actor{Kind: social.ActorStore, ID: id.UUID()} }
	buyerSide = func(id uuid.UUID) social.Actor { return social.Actor{Kind: social.ActorBuyer, ID: id} }
)

func TestEachContentEventReachesItsRecipient(t *testing.T) {
	f := setupContent(t, nil)
	w := newContentWorld(t, f)
	ctx := context.Background()
	now := contentBase
	followerAccount, follower := f.newBuyer(t)
	if err := f.buyer.Follow(ctx, follower, w.storeID); err != nil {
		t.Fatal(err)
	}
	post, comment := uuid.NewV7(), uuid.NewV7()
	pub := func(e any) func(context.Context) error {
		return func(ctx context.Context) error {
			switch e := e.(type) {
			case social.CommentCreated:
				return events.Publish(ctx, f.bus, e)
			case social.CommentReplied:
				return events.Publish(ctx, f.bus, e)
			case social.CommentLiked:
				return events.Publish(ctx, f.bus, e)
			case social.PostLiked:
				return events.Publish(ctx, f.bus, e)
			case social.PostVisible:
				return events.Publish(ctx, f.bus, e)
			case buyer.SellerFollowed:
				return events.Publish(ctx, f.bus, e)
			case catalog.RestockTargeted:
				return events.Publish(ctx, f.bus, e)
			case review.ReviewCreated:
				return events.Publish(ctx, f.bus, e)
			case im.MessageSent:
				return events.Publish(ctx, f.bus, e)
			}
			panic("unknown event")
		}
	}
	cases := []struct {
		typ     string
		account ids.AccountID
		event   any
	}{
		{"comment_created", w.ownerAccount, social.CommentCreated{EventID: uuid.NewV7(), OccurredAt: now, CommentID: comment, PostID: post, StoreID: w.storeID, Actor: buyerSide(w.buyerB.UUID())}},
		{"comment_replied_buyer", w.buyerAAccount, social.CommentReplied{EventID: uuid.NewV7(), OccurredAt: now, CommentID: comment, PostID: post, StoreID: w.storeID, ReplyToActor: buyerSide(w.buyerA.UUID()), Actor: storeSide(w.storeID)}},
		{"comment_replied_store", w.ownerAccount, social.CommentReplied{EventID: uuid.NewV7(), OccurredAt: now, CommentID: comment, PostID: post, StoreID: w.storeID, ReplyToActor: storeSide(w.storeID), Actor: buyerSide(w.buyerB.UUID())}},
		{"comment_liked_buyer", w.buyerAAccount, social.CommentLiked{EventID: uuid.NewV7(), OccurredAt: now, CommentID: comment, PostID: post, StoreID: w.storeID, Author: buyerSide(w.buyerA.UUID()), Actor: buyerSide(w.buyerB.UUID())}},
		{"comment_liked_store", w.ownerAccount, social.CommentLiked{EventID: uuid.NewV7(), OccurredAt: now, CommentID: comment, PostID: post, StoreID: w.storeID, Author: storeSide(w.storeID), Actor: buyerSide(w.buyerB.UUID())}},
		{"post_liked", w.ownerAccount, social.PostLiked{EventID: uuid.NewV7(), OccurredAt: now, PostID: post, StoreID: w.storeID, BuyerID: w.buyerB}},
		{"store_followed", w.ownerAccount, buyer.SellerFollowed{EventID: uuid.NewV7(), OccurredAt: now, StoreID: w.storeID, BuyerID: w.buyerB}},
		{"review_created", w.ownerAccount, review.ReviewCreated{EventID: uuid.NewV7(), OccurredAt: now, ReviewID: uuid.NewV7(), BuyerID: w.buyerB, StoreID: w.storeID, ProductID: ids.From[ids.ProductID](uuid.UUID{15: 11})}},
		{"product_restocked", w.buyerAAccount, catalog.RestockTargeted{EventID: uuid.NewV7(), OccurredAt: now, BuyerID: w.buyerA, ProductID: ids.From[ids.ProductID](uuid.UUID{15: 11}), SKUID: ids.From[ids.SkuID](uuid.UUID{15: 21}), ProductName: "Apple", ImageKey: "public/apple"}},
		{"post_published_item", followerAccount, social.PostVisible{EventID: uuid.NewV7(), OccurredAt: now.Add(time.Hour), PostID: post, StoreID: w.storeID}},
	}
	for _, c := range cases {
		f.publishEvent(t, pub(c.event))
		if n := f.typeCount(t, c.account, c.typ); n != 1 {
			t.Errorf("%s：收件人有 %d 列，預期 1", c.typ, n)
		}
	}

	chatCases := []struct {
		typ     string
		account ids.AccountID
		sender  im.PartyKind
	}{
		{"chat_message_buyer", w.buyerAAccount, im.PartyStore},
		{"chat_message_store", w.ownerAccount, im.PartyBuyer},
	}
	for _, c := range chatCases {
		f.publishEvent(t, pub(im.MessageSent{EventID: uuid.NewV7(), OccurredAt: now, ConversationID: uuid.NewV7(), MessageID: uuid.NewV7(), Seq: 1, SenderKind: c.sender, BuyerID: w.buyerA, StoreID: w.storeID}))
		if n := f.typeCount(t, c.account, c.typ); n != 0 {
			t.Errorf("%s：聊天只推播，收件匣不該有列（%d）", c.typ, n)
		}
		if n := f.count(t, `SELECT count(*) FROM notification.deliveries d JOIN notification.intents i ON i.id = d.intent_id WHERE d.account_id = $1 AND d.channel = 'PUSH' AND i.type = $2`, c.account, c.typ); n != 1 {
			t.Errorf("%s：推播投遞 %d 筆，預期 1", c.typ, n)
		}
	}
}

func TestContentTypesSkipBlockedPairsInBothDirections(t *testing.T) {
	f := setupContent(t, nil)
	w := newContentWorld(t, f)
	ctx := context.Background()
	now := contentBase
	_, buyerC := f.newBuyer(t)
	_, buyerD := f.newBuyer(t)
	comment := func(actor uuid.UUID) {
		f.publishEvent(t, func(ctx context.Context) error {
			return events.Publish(ctx, f.bus, social.CommentCreated{EventID: uuid.NewV7(), OccurredAt: now, CommentID: uuid.NewV7(), PostID: uuid.NewV7(), StoreID: w.storeID, Actor: buyerSide(actor)})
		})
	}
	reply := func(recipient, actor uuid.UUID) {
		f.publishEvent(t, func(ctx context.Context) error {
			return events.Publish(ctx, f.bus, social.CommentReplied{EventID: uuid.NewV7(), OccurredAt: now, CommentID: uuid.NewV7(), PostID: uuid.NewV7(), StoreID: w.storeID, ReplyToActor: buyerSide(recipient), Actor: buyerSide(actor)})
		})
	}
	comment(w.buyerB.UUID())
	if n := f.typeCount(t, w.ownerAccount, "comment_created"); n != 1 {
		t.Fatalf("沒有封鎖時店家有 %d 列，預期 1", n)
	}
	ok(t)(f.buyer.BlockStore(ctx, w.buyerB, w.storeID))
	comment(w.buyerB.UUID())
	ok(t)(f.sellerMod.BlockBuyer(ctx, w.storeID, buyerC))
	comment(buyerC.UUID())
	if n := f.typeCount(t, w.ownerAccount, "comment_created"); n != 1 {
		t.Fatalf("買家封鎖店、店封鎖買家之後店家有 %d 列，預期仍是 1", n)
	}

	reply(w.buyerA.UUID(), buyerD.UUID())
	if n := f.typeCount(t, w.buyerAAccount, "comment_replied_buyer"); n != 1 {
		t.Fatalf("沒有封鎖時收件買家有 %d 列，預期 1", n)
	}
	ok(t)(f.buyer.BlockBuyer(ctx, w.buyerA, buyerD))
	reply(w.buyerA.UUID(), buyerD.UUID())
	if n := f.typeCount(t, w.buyerAAccount, "comment_replied_buyer"); n != 1 {
		t.Fatalf("買家封鎖買家之後有 %d 列，預期仍是 1", n)
	}
}

func TestFollowedStorePostFansOutToFollowersOnly(t *testing.T) {
	f := setupContent(t, nil)
	w := newContentWorld(t, f)
	ctx := context.Background()
	var accounts []ids.AccountID
	for range 3 {
		a, b := f.newBuyer(t)
		accounts = append(accounts, a)
		if err := f.buyer.Follow(ctx, b, w.storeID); err != nil {
			t.Fatal(err)
		}
		if len(accounts) == 3 {
			ok(t)(f.buyer.BlockStore(ctx, b, w.storeID))
		}
	}
	f.publishEvent(t, func(ctx context.Context) error {
		return events.Publish(ctx, f.bus, social.PostVisible{EventID: uuid.NewV7(), OccurredAt: contentBase.Add(time.Hour), PostID: uuid.NewV7(), StoreID: w.storeID})
	})
	for i, a := range accounts {
		want := 1
		if i == 2 {
			want = 0
		}
		if n := f.typeCount(t, a, "post_published_item"); n != want {
			t.Errorf("追蹤者 %d 有 %d 列，預期 %d", i, n, want)
		}
	}
	if n := f.typeCount(t, w.buyerAAccount, "post_published_item"); n != 0 {
		t.Errorf("沒有追蹤的買家收到 %d 列", n)
	}
}

func TestContentDeepLinkUsesTheStoreCodeAndLocalePrefix(t *testing.T) {
	f := setupContent(t, nil)
	w := newContentWorld(t, f)
	post := uuid.NewV7()
	f.publishEvent(t, func(ctx context.Context) error {
		return events.Publish(ctx, f.bus, social.CommentCreated{EventID: uuid.NewV7(), OccurredAt: contentBase, CommentID: uuid.NewV7(), PostID: post, StoreID: w.storeID, Actor: buyerSide(w.buyerB.UUID())})
	})
	r := Recipient{AccountID: w.ownerAccount, Audience: AudienceStore, StoreID: w.storeID}
	for l, prefix := range map[uitext.Locale]string{uitext.ZhTW: "", uitext.EN: "/en"} {
		page, err := f.module.ListInbox(context.Background(), r, nil, l, nil, 10)
		if err != nil || len(page.Items) != 1 {
			t.Fatalf("%s：%+v（%v）", l, page, err)
		}
		want := prefix + "/sellers/" + strconv.FormatInt(codeOfStore(w.storeID), 10) + "/posts"
		if page.Items[0].DeepLink != want {
			t.Errorf("%s 的深連結 = %q，預期 %q", l, page.Items[0].DeepLink, want)
		}
	}
}

func TestContentDeepLinkIsEmptyWhenTheStoreCodeDoesNotResolve(t *testing.T) {
	missing := map[ids.StoreID]bool{}
	f := setupContent(t, missing)
	w := newContentWorld(t, f)
	missing[w.storeID] = true
	f.publishEvent(t, func(ctx context.Context) error {
		return events.Publish(ctx, f.bus, social.PostLiked{EventID: uuid.NewV7(), OccurredAt: contentBase, PostID: uuid.NewV7(), StoreID: w.storeID, BuyerID: w.buyerB})
	})
	page, err := f.module.ListInbox(context.Background(), Recipient{AccountID: w.ownerAccount, Audience: AudienceStore, StoreID: w.storeID}, nil, uitext.EN, nil, 10)
	if err != nil || len(page.Items) != 1 || page.Items[0].DeepLink != "" {
		t.Fatalf("%+v（%v）", page, err)
	}
}

func TestRepublishingAPostDoesNotNotifyFollowersAgain(t *testing.T) {
	f := setupContent(t, nil)
	w := newContentWorld(t, f)
	account, b := f.newBuyer(t)
	if err := f.buyer.Follow(context.Background(), b, w.storeID); err != nil {
		t.Fatal(err)
	}
	post := uuid.NewV7()
	for i := range 2 {
		f.publishEvent(t, func(ctx context.Context) error {
			return events.Publish(ctx, f.bus, social.PostVisible{EventID: uuid.NewV7(), OccurredAt: contentBase.Add(time.Hour * time.Duration(i+1)), PostID: post, StoreID: w.storeID})
		})
	}
	if n := f.typeCount(t, account, "post_published_item"); n != 1 {
		t.Errorf("追蹤者有 %d 列，預期 1", n)
	}
	if n := f.count(t, `SELECT count(*) FROM notification.intents WHERE type = 'post_published'`); n != 1 {
		t.Errorf("母意圖 %d 個，預期 1", n)
	}
}

func TestReviewCreatedSkipsABuyerTheStoreBlocked(t *testing.T) {
	f := setupContent(t, nil)
	w := newContentWorld(t, f)
	publishReview := func(buyerID ids.BuyerID) {
		f.publishEvent(t, func(ctx context.Context) error {
			return events.Publish(ctx, f.bus, review.ReviewCreated{EventID: uuid.NewV7(), OccurredAt: contentBase, ReviewID: uuid.NewV7(), BuyerID: buyerID, StoreID: w.storeID, ProductID: ids.From[ids.ProductID](uuid.UUID{15: 11})})
		})
	}
	publishReview(w.buyerB)
	if n := f.typeCount(t, w.ownerAccount, "review_created"); n != 1 {
		t.Fatalf("沒有封鎖時店家有 %d 列，預期 1", n)
	}
	ok(t)(f.sellerMod.BlockBuyer(context.Background(), w.storeID, w.buyerA))
	publishReview(w.buyerA)
	if n := f.typeCount(t, w.ownerAccount, "review_created"); n != 1 {
		t.Errorf("店家封鎖買家之後有 %d 列，預期仍是 1", n)
	}
}

func TestProductRestockedStoresTheNameSnapshotAndLinksToTheProduct(t *testing.T) {
	f := setupContent(t, nil)
	w := newContentWorld(t, f)
	f.publishEvent(t, func(ctx context.Context) error {
		return events.Publish(ctx, f.bus, catalog.RestockTargeted{EventID: uuid.NewV7(), OccurredAt: contentBase, BuyerID: w.buyerA, ProductID: ids.From[ids.ProductID](uuid.UUID{15: 11}), SKUID: ids.From[ids.SkuID](uuid.UUID{15: 21}), ProductName: "Apple", ImageKey: "public/apple"})
	})
	if n := f.count(t, `SELECT count(*) FROM notification.inbox_items WHERE account_id = $1 AND type = 'product_restocked' AND params->>'product_name' = 'Apple' AND params->>'image_key' = 'public/apple'`, w.buyerAAccount); n != 1 {
		t.Fatalf("補貨收件匣 %d 列，預期 1", n)
	}
	page, err := f.module.ListInbox(context.Background(), Recipient{AccountID: w.buyerAAccount, Audience: AudienceBuyer}, nil, uitext.EN, nil, 10)
	if err != nil || len(page.Items) != 1 || page.Items[0].DeepLink != "/en/products/"+(uuid.UUID{15: 11}).String() {
		t.Fatalf("%+v（%v）", page, err)
	}
}

func TestAnInboxRowWithAnInvalidStoreIDDoesNotFailThePage(t *testing.T) {
	f := setupContent(t, nil)
	w := newContentWorld(t, f)
	post := uuid.NewV7()
	f.publishEvent(t, func(ctx context.Context) error {
		return events.Publish(ctx, f.bus, social.CommentCreated{EventID: uuid.NewV7(), OccurredAt: contentBase, CommentID: uuid.NewV7(), PostID: post, StoreID: w.storeID, Actor: buyerSide(w.buyerB.UUID())})
	})
	f.mustExec(t, `INSERT INTO notification.inbox_items (id, account_id, audience, store_id, type, params, occurred_at, created_at, updated_at)
		VALUES ($1, $2, 'STORE', $3, 'comment_created', $4::jsonb, $5, $5, $5)`,
		uuid.NewV7(), w.ownerAccount, w.storeID,
		`{"event_id":"`+uuid.NewV7().String()+`","occurred_at":"2026-11-23T04:30:00Z","comment_id":"`+uuid.NewV7().String()+`","post_id":"`+post.String()+`","store_id":"00000000-0000-0000-0000-000000000000","actor":{"side":"BUYER","id":"00000000-0000-7000-800b-000000000001"}}`,
		contentBase.Add(-time.Hour))
	page, err := f.module.ListInbox(context.Background(), Recipient{AccountID: w.ownerAccount, Audience: AudienceStore, StoreID: w.storeID}, nil, uitext.ZhTW, nil, 10)
	if err != nil || len(page.Items) != 2 {
		t.Fatalf("%+v（%v）", page, err)
	}
	links := 0
	for _, it := range page.Items {
		if it.DeepLink != "" {
			links++
		}
	}
	if links != 1 {
		t.Errorf("有連結的列 %d，預期 1（壞店號的那列留空）", links)
	}
}

func TestNewStoreCodesReadsStoreCodesFromTheRealSeller(t *testing.T) {
	f := setupContent(t, nil)
	ctx := context.Background()
	owner, err := sellerfixture.NewAccount(ctx, f.db, contentBase)
	if err != nil {
		t.Fatal(err)
	}
	exposed, err := sellerfixture.ExposableStore(ctx, f.db, owner, contentBase)
	if err != nil {
		t.Fatal(err)
	}
	other, err := sellerfixture.NewAccount(ctx, f.db, contentBase)
	if err != nil {
		t.Fatal(err)
	}
	hiddenStore, err := f.sellerMod.Apply(ctx, seller.ApplyInput{
		AcceptedAgreements: seller.CurrentApplyAcceptances(), AccountID: other, StoreName: "未公開測試店", ContactPhone: "0912345678", Address: &postaladdr.Address{RegionCode: "TW", AdministrativeArea: "63000", Locality: "63000050", Lines: []string{"測試路一號"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	hidden := hiddenStore.StoreID
	var code int64
	if err := f.db.Pool().QueryRow(context.Background(), `SELECT store_code FROM seller.stores WHERE store_id = $1`, exposed).Scan(&code); err != nil {
		t.Fatal(err)
	}
	got, err := newStoreCodes(f.sellerMod).StoreCodes(context.Background(), []ids.StoreID{exposed, hidden, exposed, idfixture.Store(987654321)})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || got[exposed] != code || code <= 0 {
		t.Errorf("StoreCodes = %v，預期只有 {%s: %d}", got, exposed, code)
	}
}

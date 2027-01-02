//go:build integration

package notification

import (
	"context"
	"errors"
	"log/slog"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/inbox"
	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"github.com/riverqueue/river/rivertype"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/intake"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/purge"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/seal/sealtest"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

func setupResolution(t *testing.T) *fixture {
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
	owners := sellerfixture.NewProviders(t, d, time.Now, log)
	buyers := buyer.New(buyer.Deps{NewID: uuid.NewV7, Preservation: preservation.New(preservation.Deps{DB: d, Now: time.Now}), DB: d, Events: bus, Now: time.Now, Logger: log, Media: owners.Media, Jobs: owners.Jobs})
	events.Subscribe(bus, buyers.OnAccountCreated)
	sl := seller.New(seller.Deps{NewID: uuid.NewV7, Preservation: preservation.New(preservation.Deps{DB: d, Now: time.Now}), Buyer: buyers, KYCMAC: sealtest.MAC(t), DB: d, Events: bus, Identity: id, Now: time.Now, Logger: log, Payment: payment.New(payment.Deps{Preservation: preservation.New(preservation.Deps{DB: d, Now: time.Now}), Inbox: inbox.New(inbox.Deps{DB: d, Jobs: jobs.NewDiscard(), Now: time.Now, Logger: slog.Default()}), Identity: &identity.Module{}, DB: d, Audit: adminaudit.New(d, time.Now), Events: bus, Now: time.Now, Logger: log, Jobs: owners.Jobs}), Media: owners.Media, Jobs: owners.Jobs, Registry: owners.Registry})
	resolver := newResolver(buyers, sl, &fakeReporters{})
	rec := &recorder{}
	m := newModule(ports{
		Preservation:  preservation.New(preservation.Deps{DB: d, Now: time.Now}),
		StoreAccounts: partyfixture.DB(d).Stores,
		DB:            d, Identity: id, Buyer: buyers, Seller: sl, Resolver: resolver, Validity: noVouchers{}, Jobs: rec, Now: time.Now, NewID: uuid.NewV7, Logger: log,
	}, testRegistry{})
	return &fixture{db: d, identity: id, buyer: buyers, sellerMod: sl, bus: bus, jobs: rec, module: m, logs: logs, resolver: resolver}
}

func (f *fixture) openStore(t *testing.T, account ids.AccountID) ids.StoreID {
	t.Helper()
	s, err := f.sellerMod.Apply(context.Background(), seller.ApplyInput{AcceptedAgreements: seller.CurrentApplyAcceptances(), AccountID: account, StoreName: "測試小店"})
	if err != nil {
		t.Fatal(err)
	}
	return s.StoreID
}

type storeCommentParams struct {
	EventID      string      `json:"event_id"`
	StoreID      ids.StoreID `json:"store_id"`
	ActorBuyerID ids.BuyerID `json:"actor_buyer_id"`
}

type buyerReplyParams struct {
	EventID          string         `json:"event_id"`
	RecipientBuyerID ids.BuyerID    `json:"recipient_buyer_id"`
	ActorSide        model.Audience `json:"actor_side"`
	ActorID          uuid.UUID      `json:"actor_id"`
}

type postParams struct {
	EventID string        `json:"event_id"`
	StoreID ids.StoreID   `json:"store_id"`
	At      time.Time     `json:"at"`
	Skip    []ids.BuyerID `json:"skip"`
}

type followerItemParams struct {
	StoreID ids.StoreID `json:"store_id"`
	BuyerID ids.BuyerID `json:"buyer_id"`
}

func plainText[P any](l uitext.Locale, _ P) (registry.Content, error) {
	return registry.Content{Title: uitext.TestMessage(l, "t"), Body: uitext.TestMessage(l, "b")}, nil
}

var (
	testStoreComment = registry.Define(registry.Definition[storeCommentParams]{
		Name: "test_store_comment", Audiences: []model.Audience{model.AudienceStore}, Category: model.CategoryOrder, Presentation: model.PresentationOrder,
		Channels:          []model.Channel{model.ChannelInbox},
		IdempotencySource: "test.StoreComment.EventID",
		IdempotencyKey:    func(p storeCommentParams) string { return p.EventID },
		OccurredAt:        func(storeCommentParams) time.Time { return epoch },
		Expand: func(ctx context.Context, r registry.Resolver, p storeCommentParams) (*registry.Expansion, error) {
			return registry.StoreRecipient(ctx, r, p.StoreID, registry.NewPrincipal(model.AudienceBuyer, p.ActorBuyerID.UUID()))
		},
		Text:    plainText[storeCommentParams],
		Example: storeCommentParams{EventID: "e", StoreID: idfixture.Store(1), ActorBuyerID: idfixture.Buyer(2)},
	})

	testBuyerReply = registry.Define(registry.Definition[buyerReplyParams]{
		Name: "test_buyer_reply", Audiences: []model.Audience{model.AudienceBuyer}, Category: model.CategoryLike, Presentation: model.PresentationSocial,
		Channels:          []model.Channel{model.ChannelInbox},
		IdempotencySource: "test.BuyerReply.EventID",
		IdempotencyKey:    func(p buyerReplyParams) string { return p.EventID },
		OccurredAt:        func(buyerReplyParams) time.Time { return epoch },
		Expand: func(ctx context.Context, r registry.Resolver, p buyerReplyParams) (*registry.Expansion, error) {
			return registry.BuyerRecipient(ctx, r, p.RecipientBuyerID, registry.NewPrincipal(p.ActorSide, p.ActorID))
		},
		Text:    plainText[buyerReplyParams],
		Example: buyerReplyParams{EventID: "e", RecipientBuyerID: idfixture.Buyer(1), ActorSide: model.AudienceStore, ActorID: idfixture.Store(2).UUID()},
	})

	testFollowPost = registry.Define(registry.Definition[postParams]{
		Name:              "test_follow_post",
		IdempotencySource: "test.FollowPost.EventID",
		IdempotencyKey:    func(p postParams) string { return p.EventID },
		OccurredAt:        func(p postParams) time.Time { return p.At },
		Broadcast: &registry.Broadcast[postParams]{
			Child: "test_follow_post_item",
			Targets: func(ctx context.Context, r registry.Resolver, p postParams, req registry.PageRequest) (registry.TargetPage, error) {
				page, err := r.StoreFollowers(ctx, p.StoreID, ids.From[ids.BuyerID](req.After), req.Limit, req.OccurredAt)
				if err != nil {
					return registry.TargetPage{}, err
				}
				var out []registry.Target
				for _, f := range page {
					if !slices.Contains(p.Skip, f.BuyerID) {
						out = append(out, registry.Target{ID: f.BuyerID.UUID(), Params: followerItemParams{StoreID: p.StoreID, BuyerID: f.BuyerID}})
					}
				}
				next, done := registry.FollowersCursor(page, req.After, req.Limit)
				return registry.TargetPage{Targets: out, Next: next, Done: done}, nil
			},
		},
		Example: postParams{EventID: "e", StoreID: idfixture.Store(1), At: epoch},
	})

	testFollowPostItem = registry.Define(registry.Definition[followerItemParams]{
		Name: "test_follow_post_item", Audiences: []model.Audience{model.AudienceBuyer}, Category: model.CategoryLike, Presentation: model.PresentationSocial,
		Channels: []model.Channel{model.ChannelInbox}, Spawned: true,
		Expand: func(ctx context.Context, r registry.Resolver, p followerItemParams) (*registry.Expansion, error) {
			return registry.BuyerRecipient(ctx, r, p.BuyerID, registry.StorePrincipal(p.StoreID))
		},
		Text:    plainText[followerItemParams],
		Example: followerItemParams{StoreID: idfixture.Store(1), BuyerID: idfixture.Buyer(2)},
	})
)

var resolutionTestTypes = func() map[string]registry.Entry {
	out := map[string]registry.Entry{}
	for _, e := range resolutionTestEntries() {
		out[e.Spec().Name] = e
	}
	return out
}()

func resolutionTestEntries() []registry.Entry {
	return []registry.Entry{testStoreComment, testBuyerReply, testFollowPost, testFollowPostItem}
}

func (f *fixture) buyerID(t *testing.T, account ids.AccountID) ids.BuyerID {
	t.Helper()
	p, err := f.buyer.Profile(context.Background(), account)
	if err != nil {
		t.Fatal(err)
	}
	return p.BuyerID
}

func (f *fixture) newBuyer(t *testing.T) (account ids.AccountID, buyerID ids.BuyerID) {
	t.Helper()
	account = f.newAccount(t)
	return account, f.buyerID(t, account)
}

func ok(t *testing.T) func(bool, error) {
	t.Helper()
	return func(_ bool, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
}

func (f *fixture) runAll(t *testing.T, svc *intake.Service) (pages []intake.FanoutArgs, processed int) {
	t.Helper()
	for {
		fan, _ := f.jobs.takeFanouts()
		proc := f.jobs.take()
		if len(fan) == 0 && len(proc) == 0 {
			return pages, processed
		}
		for _, a := range fan {
			if err := svc.Fanout(context.Background(), a); err != nil {
				t.Fatal(err)
			}
			pages = append(pages, a)
		}
		for _, a := range proc {
			if err := svc.Process(context.Background(), a.IntentID); err != nil {
				t.Fatal(err)
			}
			processed++
		}
	}
}

func (f *fixture) intakeWithChunk(chunk int) *intake.Service {
	return intake.New(intake.Deps{
		Preservation:  preservation.New(preservation.Deps{DB: f.db, Now: time.Now}),
		StoreAccounts: partyfixture.DB(f.db).Stores, DB: f.db, Accounts: f.identity, Buyers: f.buyer, Stores: f.sellerMod, Registry: testRegistry{}, Resolver: f.resolver, Jobs: f.jobs,
		FanoutChunk: chunk, Now: time.Now, NewID: uuid.NewV7, Logger: slog.New(slog.DiscardHandler),
	})
}

func TestStoreEventResolvesToTheOwnerAccountAndStore(t *testing.T) {
	f := setupResolution(t)
	ctx := context.Background()
	owner, ownerBuyer := f.newBuyer(t)
	_, actorBuyer := f.newBuyer(t)
	storeID := f.openStore(t, owner)

	f.accept(t, "test_store_comment", storeCommentParams{EventID: "c1", StoreID: storeID, ActorBuyerID: actorBuyer})
	f.run(t)
	var audience string
	var rowStore *ids.StoreID
	if err := f.db.Pool().QueryRow(ctx, `SELECT audience, store_id FROM notification.inbox_items WHERE account_id = $1`, owner).Scan(&audience, &rowStore); err != nil {
		t.Fatalf("店主沒有收件匣列：%v", err)
	}
	if audience != "STORE" || rowStore == nil || *rowStore != storeID {
		t.Fatalf("收件匣列的受眾與店 = %s %v，預期 STORE 與店 %s", audience, rowStore, storeID)
	}

	f.accept(t, "test_store_comment", storeCommentParams{EventID: "gone", StoreID: idfixture.OffsetStore(storeID, 1000), ActorBuyerID: actorBuyer})
	f.run(t)
	if n := f.count(t, `SELECT count(*) FROM notification.inbox_items`); n != 1 {
		t.Fatalf("查不到店家的意圖寫了列，共 %d 列", n)
	}
	if n := f.count(t, `SELECT count(*) FROM notification.intents WHERE idempotency_key = 'test_store_comment:gone' AND params = '{}'::jsonb`); n != 1 {
		t.Fatal("沒有收件人的意圖參數要清成 {}")
	}

	f.accept(t, "test_store_comment", storeCommentParams{EventID: "self", StoreID: storeID, ActorBuyerID: ownerBuyer})
	f.run(t)
	if n := f.inboxCount(t, owner); n != 1 {
		t.Fatalf("店主對自己的店留言又寫了列，共 %d 列", n)
	}

	closedOwner, _ := f.newBuyer(t)
	closedStore := f.openStore(t, closedOwner)
	if _, err := sellerfixture.Close(ctx, f.db, f.sellerMod, closedOwner); err != nil {
		t.Fatal(err)
	}
	f.accept(t, "test_store_comment", storeCommentParams{EventID: "closed", StoreID: closedStore, ActorBuyerID: actorBuyer})
	f.run(t)
	if n := f.inboxCount(t, closedOwner); n != 0 {
		t.Fatalf("已關閉的店仍收到 %d 列", n)
	}
	if n := f.count(t, `SELECT count(*) FROM notification.intents WHERE idempotency_key = 'test_store_comment:closed' AND params = '{}'::jsonb`); n != 1 {
		t.Fatal("已關閉的店的意圖參數要清成 {}")
	}
}

func TestNewResolverReadsStoresAndStoreBlocksFromTheRealSeller(t *testing.T) {
	f := setupResolution(t)
	ctx := context.Background()
	openOwner, _ := f.newBuyer(t)
	closedOwner, _ := f.newBuyer(t)
	_, blockedBuyer := f.newBuyer(t)
	_, otherBuyer := f.newBuyer(t)
	open, closed := f.openStore(t, openOwner), f.openStore(t, closedOwner)
	if _, err := sellerfixture.Close(ctx, f.db, f.sellerMod, closedOwner); err != nil {
		t.Fatal(err)
	}

	got, err := f.resolver.StoreAccounts(ctx, []ids.StoreID{open, closed, idfixture.OffsetStore(closed, int64(1000)), open})
	if err != nil || len(got) != 1 || got[open] != openOwner {
		t.Fatalf("StoreAccounts = %v（%v），預期只有店 %s → 帳號 %s", got, err, open, openOwner)
	}
	if _, err := f.resolver.StoreAccounts(ctx, []ids.StoreID{ids.StoreID{}}); err == nil {
		t.Error("店號 0 要回錯誤")
	}

	ok(t)(f.sellerMod.BlockBuyer(ctx, open, blockedBuyer))
	for name, c := range map[string]struct {
		buyer ids.BuyerID
		want  bool
	}{"店封鎖的買家": {blockedBuyer, true}, "沒被封鎖的買家": {otherBuyer, false}} {
		if blocked, err := f.resolver.StoreBlocksBuyer(ctx, open, c.buyer); err != nil || blocked != c.want {
			t.Errorf("%s：StoreBlocksBuyer = %v（%v），預期 %v", name, blocked, err, c.want)
		}
	}
	if blocked, err := f.resolver.StoreBlocksBuyer(ctx, closed, blockedBuyer); err != nil || blocked {
		t.Errorf("別間店沒有封鎖：%v（%v）", blocked, err)
	}
}

func TestBlockedPairsAreSkippedInBothDirections(t *testing.T) {
	f := setupResolution(t)
	a1, b1 := f.newBuyer(t)
	a2, b2 := f.newBuyer(t)
	owner7, _ := f.newBuyer(t)
	owner8, _ := f.newBuyer(t)
	owner9, _ := f.newBuyer(t)
	s7, s8, s9 := f.openStore(t, owner7), f.openStore(t, owner8), f.openStore(t, owner9)
	ctx := context.Background()

	reply := func(id string, recipient ids.BuyerID, side model.Audience, actor uuid.UUID) {
		f.accept(t, "test_buyer_reply", buyerReplyParams{EventID: id, RecipientBuyerID: recipient, ActorSide: side, ActorID: actor})
		f.run(t)
	}
	comment := func(id string, store ids.StoreID, actorBuyer ids.BuyerID) {
		f.accept(t, "test_store_comment", storeCommentParams{EventID: id, StoreID: store, ActorBuyerID: actorBuyer})
		f.run(t)
	}
	want := func(name string, account ids.AccountID, n int) {
		t.Helper()
		if got := f.inboxCount(t, account); got != n {
			t.Fatalf("%s：帳號 %s 有 %d 列，預期 %d", name, account, got, n)
		}
	}

	reply("bb-control", b1, model.AudienceBuyer, b2.UUID())
	want("買家對買家沒有封鎖", a1, 1)
	ok(t)(f.buyer.BlockBuyer(ctx, b1, b2))
	reply("bb-recipient-blocks", b1, model.AudienceBuyer, b2.UUID())
	want("收件買家封鎖 actor", a1, 1)
	reply("bb-actor-blocks", b2, model.AudienceBuyer, b1.UUID())
	want("actor 封鎖收件買家", a2, 0)

	comment("sb-control", s9, b1)
	want("店與買家沒有封鎖", owner9, 1)
	ok(t)(f.buyer.BlockStore(ctx, b1, s7))
	comment("sb-buyer-blocks-store", s7, b1)
	want("收件店被 actor 買家封鎖", owner7, 0)
	ok(t)(f.sellerMod.BlockBuyer(ctx, s8, b1))
	comment("sb-store-blocks-buyer", s8, b1)
	want("收件店封鎖 actor 買家", owner8, 0)

	reply("bs-control", b2, model.AudienceStore, s9.UUID())
	want("買家收件、actor 店沒有封鎖", a2, 1)
	ok(t)(f.buyer.BlockStore(ctx, b2, s7))
	reply("bs-recipient-blocks-store", b2, model.AudienceStore, s7.UUID())
	want("收件買家封鎖 actor 店", a2, 1)
	ok(t)(f.sellerMod.BlockBuyer(ctx, s8, b2))
	reply("bs-store-blocks-recipient", b2, model.AudienceStore, s8.UUID())
	want("actor 店封鎖收件買家", a2, 1)
}

func TestRetryAfterABlockDoesNotScrubAnAlreadyDeliveredIntent(t *testing.T) {
	f := setupResolution(t)
	ctx := context.Background()
	a1, b1 := f.newBuyer(t)
	_, b2 := f.newBuyer(t)

	f.accept(t, "test_buyer_reply", buyerReplyParams{EventID: "retry", RecipientBuyerID: b1, ActorSide: model.AudienceBuyer, ActorID: b2.UUID()})
	f.run(t)
	if n := f.inboxCount(t, a1); n != 1 {
		t.Fatalf("第一次處理寫了 %d 列，預期 1", n)
	}
	ok(t)(f.buyer.BlockBuyer(ctx, b2, b1))
	var intentID ids.NotificationIntentID
	if err := f.db.Pool().QueryRow(ctx, `SELECT id FROM notification.intents WHERE idempotency_key = 'test_buyer_reply:retry'`).Scan(&intentID); err != nil {
		t.Fatal(err)
	}
	if err := f.module.intake.Process(ctx, intentID); err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, `SELECT count(*) FROM notification.intents WHERE id = $1 AND params <> '{}'::jsonb`, intentID); n != 1 {
		t.Fatal("已經寫過收件匣的意圖在重試時被清掉參數")
	}
	if n := f.inboxCount(t, a1); n != 1 {
		t.Fatalf("重試後收件匣 %d 列，預期仍是 1", n)
	}
}

func TestProcessCancelsAnIntentWithAnInvalidBuyerID(t *testing.T) {
	f := setupResolution(t)
	f.accept(t, "test_buyer_reply", buyerReplyParams{EventID: "bad-id", RecipientBuyerID: ids.BuyerID{}, ActorSide: model.AudienceStore, ActorID: idfixture.Store(1).UUID()})
	jobs := f.jobs.take()
	if len(jobs) != 1 {
		t.Fatalf("排了 %d 個 job", len(jobs))
	}
	svc := intake.New(intake.Deps{
		Preservation:  preservation.New(preservation.Deps{DB: f.db, Now: time.Now}),
		StoreAccounts: partyfixture.DB(f.db).Stores, DB: f.db, Accounts: f.identity, Buyers: f.buyer, Stores: f.sellerMod, Registry: testRegistry{}, Resolver: noBuyersResolver{Resolver: f.resolver}, Jobs: f.jobs,
		Now: time.Now, NewID: uuid.NewV7, Logger: slog.New(slog.DiscardHandler),
	})
	err := svc.Process(context.Background(), jobs[0].IntentID)
	var cancel *rivertype.JobCancelError
	if !errors.As(err, &cancel) {
		t.Fatalf("Process = %v，預期 JobCancel（買家號碼的檢查要在 Expand 自己擋，不能靠買家模組拒絕）", err)
	}
	if !errors.Is(err, registry.ErrBadParams) {
		t.Fatalf("Process = %v，預期原因是 ErrBadParams", err)
	}
}

type noBuyersResolver struct{ registry.Resolver }

func (noBuyersResolver) BuyerAccounts(context.Context, []ids.BuyerID) (map[ids.BuyerID]ids.AccountID, error) {
	return map[ids.BuyerID]ids.AccountID{}, nil
}

func TestFanoutPagesFollowersAndRerunningCreatesNoDuplicates(t *testing.T) {
	f := setupResolution(t)
	svc := f.intakeWithChunk(2)
	ctx := context.Background()
	storeOwner, _ := f.newBuyer(t)
	storeID := f.openStore(t, storeOwner)
	var accounts []ids.AccountID
	var buyerIDs []ids.BuyerID
	for range 5 {
		a, b := f.newBuyer(t)
		accounts, buyerIDs = append(accounts, a), append(buyerIDs, b)
		if err := f.buyer.Follow(ctx, b, storeID); err != nil {
			t.Fatal(err)
		}
	}
	ok(t)(f.buyer.BlockStore(ctx, buyerIDs[3], storeID))
	slices.SortFunc(buyerIDs, ids.BuyerID.Compare)

	f.accept(t, "test_follow_post", postParams{EventID: "post-1", StoreID: storeID, At: time.Now().Add(time.Hour)})
	if n, _ := f.runAll(t, svc); len(n) != 3 {
		t.Fatalf("5 位追蹤者、一頁 2 位，預期 3 頁，實際 %d 頁", len(n))
	}
	var parent ids.NotificationIntentID
	if err := f.db.Pool().QueryRow(ctx, `SELECT id FROM notification.intents WHERE type = 'test_follow_post'`).Scan(&parent); err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, `SELECT count(*) FROM notification.intents`); n != 6 {
		t.Fatalf("意圖 %d 筆，預期母意圖 1 加子意圖 5", n)
	}
	if n := f.count(t, `SELECT count(*) FROM notification.inbox_items WHERE type = 'test_follow_post_item'`); n != 4 {
		t.Fatalf("收件匣 %d 列，預期 4（封鎖店的追蹤者略過）", n)
	}
	if n := f.inboxCount(t, accounts[3]); n != 0 {
		t.Fatalf("封鎖店的追蹤者仍有 %d 列", n)
	}

	a6, b6 := f.newBuyer(t)
	if err := f.buyer.Follow(ctx, b6, storeID); err != nil {
		t.Fatal(err)
	}
	if err := f.jobs.Enqueue(ctx, intake.FanoutArgs{IntentID: parent}, nil); err != nil {
		t.Fatal(err)
	}
	pages, processed := f.runAll(t, svc)
	if len(pages) != 4 || processed != 1 {
		t.Fatalf("重跑：%d 頁、%d 個 process；預期 4 頁（6 位追蹤者）、只有新追蹤者的 1 個 process", len(pages), processed)
	}
	if n := f.count(t, `SELECT count(*) FROM notification.intents`); n != 7 {
		t.Fatalf("重跑後意圖 %d 筆，預期 7", n)
	}
	if n := f.count(t, `SELECT count(*) FROM notification.inbox_items WHERE type = 'test_follow_post_item'`); n != 5 || f.inboxCount(t, a6) != 1 {
		t.Fatalf("重跑後收件匣 %d 列，預期 5（新追蹤者 1 列）", n)
	}
	for i, p := range pages {
		want := uuid.Nil()
		if i > 0 {
			want = pages[i-1].AfterID
		}
		if i > 0 && p.AfterID.Compare(want) <= 0 {
			t.Fatalf("第 %d 頁的游標 %s 沒有前進", i, p.AfterID)
		}
	}
}

func TestFanoutContinuesPastAPageThatTheTypeFilteredEmpty(t *testing.T) {
	f := setupResolution(t)
	svc := f.intakeWithChunk(2)
	ctx := context.Background()
	storeOwner, _ := f.newBuyer(t)
	storeID := f.openStore(t, storeOwner)
	var accounts []ids.AccountID
	var buyerIDs []ids.BuyerID
	for range 5 {
		a, b := f.newBuyer(t)
		accounts, buyerIDs = append(accounts, a), append(buyerIDs, b)
		if err := f.buyer.Follow(ctx, b, storeID); err != nil {
			t.Fatal(err)
		}
	}
	slices.SortFunc(buyerIDs, ids.BuyerID.Compare)
	skip := buyerIDs[:2]
	f.accept(t, "test_follow_post", postParams{EventID: "skip-first-page", StoreID: storeID, At: time.Now().Add(time.Hour), Skip: skip})
	pages, _ := f.runAll(t, svc)
	if len(pages) != 3 {
		t.Fatalf("5 位追蹤者、一頁 2 位，預期 3 頁，實際 %d 頁", len(pages))
	}
	if n := f.count(t, `SELECT count(*) FROM notification.inbox_items WHERE type = 'test_follow_post_item'`); n != 3 {
		t.Fatalf("收件匣 %d 列，預期 3（前兩位被型別濾掉）", n)
	}
	for i, a := range accounts {
		b, err := f.buyer.CurrentBuyerID(ctx, a)
		if err != nil {
			t.Fatal(err)
		}
		want := 1
		if slices.Contains(skip, b) {
			want = 0
		}
		if n := f.inboxCount(t, a); n != want {
			t.Errorf("追蹤者 %d（買家 %s）有 %d 列，預期 %d", i, b, n, want)
		}
	}
}

func TestFanoutSkipsLateFollowersAndClampsAnOversizedChunk(t *testing.T) {
	f := setupResolution(t)
	svc := f.intakeWithChunk(registry.MaxFollowerPage * 5)
	ctx := context.Background()
	storeOwner, _ := f.newBuyer(t)
	storeID := f.openStore(t, storeOwner)
	earlyAccount, earlyBuyer := f.newBuyer(t)
	if err := f.buyer.Follow(ctx, earlyBuyer, storeID); err != nil {
		t.Fatal(err)
	}
	eventAt := time.Now()
	lateAccount, lateBuyer := f.newBuyer(t)
	if err := f.buyer.Follow(ctx, lateBuyer, storeID); err != nil {
		t.Fatal(err)
	}

	f.accept(t, "test_follow_post", postParams{EventID: "late", StoreID: storeID, At: eventAt})
	f.runAll(t, svc)
	if n := f.inboxCount(t, earlyAccount); n != 1 {
		t.Fatalf("事件前就追蹤的買家有 %d 列，預期 1", n)
	}
	if n := f.inboxCount(t, lateAccount); n != 0 {
		t.Fatalf("事件後才追蹤的買家有 %d 列，預期 0", n)
	}
}

func TestAnIntentForAHeldDepartedRecipientKeepsItsParamsUntilReleased(t *testing.T) {
	f := setupResolution(t)
	ctx := context.Background()
	_, actorBuyer := f.newBuyer(t)
	owner, _ := f.newBuyer(t)
	storeID := f.openStore(t, owner)
	if _, err := sellerfixture.Close(ctx, f.db, f.sellerMod, owner); err != nil {
		t.Fatal(err)
	}
	registry := preservation.New(preservation.Deps{DB: f.db, Now: time.Now})
	holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}
	if err := f.db.InTx(ctx, func(ctx context.Context) error {
		return registry.PlaceSubject(ctx, preservation.Subject{Kind: preservation.SubjectStore, ID: storeID.UUID()}, holder, preservation.Indefinite())
	}); err != nil {
		t.Fatal(err)
	}
	f.accept(t, "test_store_comment", storeCommentParams{EventID: "held", StoreID: storeID, ActorBuyerID: actorBuyer})
	f.run(t)
	const kept = `SELECT count(*) FROM notification.intents WHERE idempotency_key = 'test_store_comment:held' AND params <> '{}'::jsonb`
	if f.inboxCount(t, owner) != 0 || f.count(t, `SELECT count(*) FROM notification.deliveries`) != 0 {
		t.Fatal("已停用的收件人不送也不建收件匣")
	}
	if n := f.count(t, kept+` AND recipient_account_id = $1 AND recipient_store_id = $2`, owner, storeID); n != 1 {
		t.Fatalf("保留中的意圖參數要留著並記下收件人：%d", n)
	}
	sweeper := purge.New(purge.Deps{Logger: slog.New(slog.DiscardHandler), Preservation: preservation.New(preservation.Deps{DB: f.db, Now: time.Now}), DB: f.db, Accounts: f.identity, Jobs: f.jobs, Now: time.Now, StoreAccounts: partyfixture.Each(noBuyerAccount, func(context.Context, ids.StoreID) (ids.AccountID, error) { return owner, nil }).Stores})
	if err := sweeper.Recipient(ctx, purge.RecipientArgs{AccountID: owner}); err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, kept); n != 1 {
		t.Fatal("解除前清除路徑也要留著")
	}
	if _, err := f.db.Pool().Exec(ctx, `UPDATE notification.intents SET created_at = now() - interval '200 days' WHERE idempotency_key = 'test_store_comment:held'`); err != nil {
		t.Fatal(err)
	}
	if _, err := sweeper.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, kept); n != 1 {
		t.Fatal("保留中的意圖過期也不刪")
	}
	if err := f.db.InTx(ctx, func(ctx context.Context) error { return registry.Release(ctx, preservation.OwnerSeller, holder) }); err != nil {
		t.Fatal(err)
	}
	if err := sweeper.Recipient(ctx, purge.RecipientArgs{AccountID: owner}); err != nil {
		t.Fatal(err)
	}
	if n := f.count(t, kept); n != 0 {
		t.Fatal("解除後要清掉參數")
	}
}

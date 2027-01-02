//go:build integration

package notification

import (
	"bytes"
	"context"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"

	"github.com/Will413028/hawkr/backend/internal/platform/jobs"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"github.com/jackc/pgx/v5"
	"github.com/riverqueue/river"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/intake"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/model"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/purge"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/registry"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/adminaudit"
	"github.com/Will413028/hawkr/backend/internal/platform/apperr"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/fcm"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/policy"
	"github.com/Will413028/hawkr/backend/internal/platform/resend"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/platform/uitext"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

type recorder struct {
	mu            sync.Mutex
	args          []intake.ProcessArgs
	fanouts       []intake.FanoutArgs
	fanoutOpts    []*river.InsertOpts
	deliveries    []intake.DeliverArgs
	purges        []purge.RecipientArgs
	tokenPurges   []purge.SuspendedTokensArgs
	deliverUnique []bool
}

func (r *recorder) Enqueue(_ context.Context, a river.JobArgs, opts *river.InsertOpts) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	switch a := a.(type) {
	case intake.ProcessArgs:
		r.args = append(r.args, a)
	case intake.FanoutArgs:
		r.fanouts = append(r.fanouts, a)
		r.fanoutOpts = append(r.fanoutOpts, opts)
	case purge.RecipientArgs:
		r.purges = append(r.purges, a)
	case purge.SuspendedTokensArgs:
		r.tokenPurges = append(r.tokenPurges, a)
	case intake.DeliverArgs:
		r.deliveries = append(r.deliveries, a)
		r.deliverUnique = append(r.deliverUnique, opts != nil && opts.UniqueOpts.ByArgs)
	default:
		panic("unknown job args")
	}
	return nil
}

func (r *recorder) deliverJobs() ([]intake.DeliverArgs, []bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]intake.DeliverArgs(nil), r.deliveries...), append([]bool(nil), r.deliverUnique...)
}

func (r *recorder) takePurges() []purge.RecipientArgs {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.purges
	r.purges = nil
	return out
}

func (r *recorder) takeTokenPurges() []purge.SuspendedTokensArgs {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.tokenPurges
	r.tokenPurges = nil
	return out
}

func (r *recorder) takeFanouts() ([]intake.FanoutArgs, []*river.InsertOpts) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out, opts := r.fanouts, r.fanoutOpts
	r.fanouts, r.fanoutOpts = nil, nil
	return out, opts
}

func (r *recorder) take() []intake.ProcessArgs {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := r.args
	r.args = nil
	return out
}

type likeParams struct {
	AccountID ids.AccountID `json:"account_id"`
	EventID   string        `json:"event_id"`
	PostID    string        `json:"post_id"`
	ActorID   ids.AccountID `json:"actor_id"`
	Note      string        `json:"note"`
	At        time.Time     `json:"at"`
}

type pushParams struct {
	AccountID ids.AccountID `json:"account_id"`
	EventID   string        `json:"event_id"`
}

var testPush = registry.Define(registry.Definition[pushParams]{
	Name: "test_push", Audiences: []model.Audience{model.AudienceBuyer}, Category: model.CategoryLike, Presentation: model.PresentationSocial,
	Channels:          []model.Channel{model.ChannelInbox, model.ChannelPush, model.ChannelEmail},
	IdempotencySource: "test.Push.EventID",
	IdempotencyKey:    func(p pushParams) string { return p.EventID },
	OccurredAt:        func(pushParams) time.Time { return epoch },
	Recipient:         func(p pushParams) registry.Recipient { return registry.Recipient{AccountID: p.AccountID} },
	Text: func(l uitext.Locale, _ pushParams) (registry.Content, error) {
		return registry.Content{Title: uitext.TestMessage(l, "t"), Body: uitext.TestMessage(l, "b")}, nil
	},
	Example: pushParams{AccountID: idfixture.Account(1), EventID: "e"},
})

const testImageKey = "public/product/p1/a.jpg"

var testPushImage = registry.Define(registry.Definition[pushParams]{
	Name: "test_push_image", Audiences: []model.Audience{model.AudienceBuyer}, Category: model.CategoryLike, Presentation: model.PresentationSocial,
	Channels:          []model.Channel{model.ChannelInbox, model.ChannelPush},
	IdempotencySource: "test.PushImage.EventID",
	IdempotencyKey:    func(p pushParams) string { return p.EventID },
	OccurredAt:        func(pushParams) time.Time { return epoch },
	Recipient:         func(p pushParams) registry.Recipient { return registry.Recipient{AccountID: p.AccountID} },
	ImageKey:          func(pushParams) string { return testImageKey },
	Text: func(l uitext.Locale, _ pushParams) (registry.Content, error) {
		return registry.Content{Title: uitext.TestMessage(l, "t"), Body: uitext.TestMessage(l, "b")}, nil
	},
	Example: pushParams{AccountID: idfixture.Account(1), EventID: "e"},
})

var testLike = registry.Define(registry.Definition[likeParams]{
	Name: "test_like", Audiences: []model.Audience{model.AudienceBuyer}, Category: model.CategoryLike, Presentation: model.PresentationSocial,
	Channels:          []model.Channel{model.ChannelInbox},
	IdempotencySource: "test.Like.EventID",
	IdempotencyKey:    func(p likeParams) string { return p.EventID },
	OccurredAt: func(p likeParams) time.Time {
		if p.At.IsZero() {
			return epoch
		}
		return p.At
	},
	Recipient:      func(p likeParams) registry.Recipient { return registry.Recipient{AccountID: p.AccountID} },
	Aggregatable:   true,
	AggregationKey: func(p likeParams) string { return "post:" + p.PostID },
	Actors:         func(p likeParams) []ids.AccountID { return []ids.AccountID{p.ActorID} },
	Text: func(l uitext.Locale, _ likeParams) (registry.Content, error) {
		return registry.Content{Title: uitext.TestMessage(l, "t"), Body: uitext.TestMessage(l, "b")}, nil
	},
	Example: likeParams{AccountID: idfixture.Account(1), EventID: "e", PostID: "p", ActorID: idfixture.Account(2)},
})

var testTwin = registry.Define(registry.Definition[likeParams]{
	Name: "test_agg_twin", Audiences: []model.Audience{model.AudienceBuyer}, Category: model.CategoryLike, Presentation: model.PresentationSocial,
	Channels:          []model.Channel{model.ChannelInbox},
	IdempotencySource: "test.Twin.EventID",
	IdempotencyKey:    func(p likeParams) string { return p.EventID },
	OccurredAt:        func(likeParams) time.Time { return epoch },
	Recipient:         func(p likeParams) registry.Recipient { return registry.Recipient{AccountID: p.AccountID} },
	Aggregatable:      true,
	AggregationKey:    func(p likeParams) string { return "post:" + p.PostID },
	Actors:            func(p likeParams) []ids.AccountID { return []ids.AccountID{p.ActorID} },
	Text: func(l uitext.Locale, _ likeParams) (registry.Content, error) {
		return registry.Content{Title: uitext.TestMessage(l, "t"), Body: uitext.TestMessage(l, "b")}, nil
	},
	Example: likeParams{AccountID: idfixture.Account(1), EventID: "e", PostID: "p", ActorID: idfixture.Account(2)},
})

type storeNoteParams struct {
	AccountID ids.AccountID `json:"account_id"`
	StoreID   ids.StoreID   `json:"store_id"`
	EventID   string        `json:"event_id"`
}

var testStoreNote = registry.Define(registry.Definition[storeNoteParams]{
	Name: "test_store_note", Audiences: []model.Audience{model.AudienceStore}, Category: model.CategoryOrder, Presentation: model.PresentationOrder,
	Channels:          []model.Channel{model.ChannelInbox, model.ChannelPush},
	IdempotencySource: "test.StoreNote.EventID",
	IdempotencyKey:    func(p storeNoteParams) string { return p.EventID },
	OccurredAt:        func(storeNoteParams) time.Time { return epoch },
	Recipient: func(p storeNoteParams) registry.Recipient {
		return registry.Recipient{AccountID: p.AccountID, StoreID: p.StoreID}
	},
	Text: func(l uitext.Locale, _ storeNoteParams) (registry.Content, error) {
		return registry.Content{Title: uitext.TestMessage(l, "t"), Body: uitext.TestMessage(l, "b")}, nil
	},
	Example: storeNoteParams{AccountID: idfixture.Account(1), StoreID: idfixture.Store(1), EventID: "e"},
})

var testStorePushOnly = registry.Define(registry.Definition[storeNoteParams]{
	Name: "test_store_push_only", Audiences: []model.Audience{model.AudienceStore}, Category: model.CategoryOrder, Presentation: model.PresentationOrder,
	Channels:          []model.Channel{model.ChannelPush},
	IdempotencySource: "test.StorePushOnly.EventID",
	IdempotencyKey:    func(p storeNoteParams) string { return p.EventID },
	OccurredAt:        func(storeNoteParams) time.Time { return epoch },
	Recipient: func(p storeNoteParams) registry.Recipient {
		return registry.Recipient{AccountID: p.AccountID, StoreID: p.StoreID}
	},
	Text: func(l uitext.Locale, _ storeNoteParams) (registry.Content, error) {
		return registry.Content{Title: uitext.TestMessage(l, "t"), Body: uitext.TestMessage(l, "b")}, nil
	},
	Example: storeNoteParams{AccountID: idfixture.Account(1), StoreID: idfixture.Store(1), EventID: "e"},
})

var testSuppressionKeys = SuppressionKeys{Current: []byte("test-suppression-key-current-0000000"), Previous: []byte("test-suppression-key-previous-000000")}

func testImageURL(key string) string { return "https://media.example/i/card/" + key }

type testRegistry struct{}

func (testRegistry) Lookup(name string) (registry.Entry, bool) {
	switch name {
	case "test_like":
		return testLike, true
	case "test_push":
		return testPush, true
	case "test_push_image":
		return testPushImage, true
	case "test_agg_twin":
		return testTwin, true
	case "test_store_note":
		return testStoreNote, true
	case "test_store_push_only":
		return testStorePushOnly, true
	}
	if e, ok := resolutionTestTypes[name]; ok {
		return e, true
	}
	return registry.Lookup(name)
}

func (testRegistry) All() []registry.Entry {
	return append(append(registry.All(), resolutionTestEntries()...), testLike, testPush, testPushImage, testTwin, testStoreNote, testStorePushOnly)
}

type fakeStores struct {
	mu      sync.Mutex
	retired map[ids.StoreID]bool
}

func (f *fakeStores) RequireNotRetired(ctx context.Context, storeID ids.StoreID) error {
	if _, ok := db.TxFrom(ctx); !ok {
		panic("RequireNotRetired 必須在 transaction 內呼叫")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if storeID.IsZero() || f.retired[storeID] {
		return apperr.DeveloperOnly(apperr.KindNotFound, "store retired")
	}
	return nil
}

func fakeStoreAccount(_ context.Context, storeID ids.StoreID) (ids.AccountID, error) {
	return idfixture.Account(idfixture.Number(idfixture.OffsetStore(storeID, int64(7000000)).UUID())), nil
}

func (f *fakeStores) retire(storeID ids.StoreID) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.retired[storeID] = true
}

type fixture struct {
	db           *db.DB
	identity     *identity.Module
	buyer        *buyer.Module
	stores       *fakeStores
	bus          *events.Bus
	jobs         *recorder
	module       *Module
	logs         *syncBuffer
	push         *fcm.Fake
	mail         *resend.Fake
	contacts     *fakeContacts
	resolver     registry.Resolver
	sellerMod    *seller.Module
	hook         *checkHook
	hookedStores *hookedStores
}

type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

func setupIntake(t *testing.T) *fixture {
	t.Helper()
	t.Parallel()
	d := pg.NewDB(t, testdb.Jobs(), testdb.Migrations(
		sellerfixture.MediaMigration(),
		migrate.Module{Name: adminaudit.Schema, Dir: adminaudit.Migrations()},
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
	id := identity.New(identity.Deps{NewID: uuid.NewV7, Preservation: preservation.New(preservation.Deps{DB: d, Now: time.Now}), Jobs: jobs.NewDiscard(), DB: d, Events: bus, Now: time.Now, Logger: log})
	owners := sellerfixture.NewProviders(t, d, time.Now, log)
	buyers := buyer.New(buyer.Deps{NewID: uuid.NewV7, Preservation: preservation.New(preservation.Deps{DB: d, Now: time.Now}), DB: d, Events: bus, Now: time.Now, Logger: log, Media: owners.Media, Jobs: owners.Jobs})
	events.Subscribe[identity.AccountCreated](bus, buyers.OnAccountCreated)
	stores := &fakeStores{retired: map[ids.StoreID]bool{}}
	rec := &recorder{}
	push, mail, contacts := fcm.NewFake(nil), resend.NewFake(nil), &fakeContacts{m: map[ids.AccountID]identity.ContactEmail{}}
	hook := &checkHook{}
	checked := &hookedStores{stores, hook}
	m := newModule(ports{
		Preservation: preservation.New(preservation.Deps{DB: d, Now: time.Now}),
		DB:           d, Identity: hookedAccounts{id, hook}, Buyer: hookedBuyers{buyers, hook}, Seller: checked, Validity: noVouchers{}, Jobs: rec, Now: time.Now, NewID: uuid.NewV7, Logger: log,
		Contacts: contacts, Locales: id, Push: push, Mail: mail, ImageURL: testImageURL, SuppressionKeys: testSuppressionKeys,
		StoreAccounts: partyfixture.Each(noBuyerAccount, fakeStoreAccount).Stores,
	}, testRegistry{})
	events.Subscribe[identity.AccountSuspended](bus, m.PurgeTokensOnSuspended)
	events.Subscribe[moderation.BuyerMeasureCreated](bus, m.OnBuyerMeasureCreated)
	events.Subscribe[moderation.BuyerMeasureRevised](bus, m.OnBuyerMeasureRevised)
	events.Subscribe[moderation.BuyerMeasureEnded](bus, m.OnBuyerMeasureEnded)
	events.Subscribe[identity.AccountErasable](bus, m.OnAccountErasable)
	events.Subscribe[identity.AccountDeleted](bus, m.PurgeTokensOnAccountDeleted)
	events.Subscribe[buyer.BuyerErasable](bus, m.OnBuyerErasable)
	events.Subscribe[seller.StoreRetired](bus, m.OnStoreRetired)
	return &fixture{db: d, identity: id, buyer: buyers, stores: stores, bus: bus, jobs: rec, module: m, logs: logs, push: push, mail: mail, contacts: contacts, hook: hook, hookedStores: checked}
}

func (f *fixture) newAccount(t *testing.T) ids.AccountID {
	t.Helper()
	id, err := f.identity.DevNewAccount(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return id
}

func (f *fixture) publish(t *testing.T, e any) {
	t.Helper()
	err := f.db.InTx(context.Background(), func(ctx context.Context) error {
		switch e := e.(type) {
		case identity.AccountSuspended:
			return events.Publish(ctx, f.bus, e)
		case moderation.BuyerMeasureCreated:
			return events.Publish(ctx, f.bus, e)
		case moderation.BuyerMeasureRevised:
			return events.Publish(ctx, f.bus, e)
		case moderation.BuyerMeasureEnded:
			return events.Publish(ctx, f.bus, e)
		}
		panic("unknown event")
	})
	if err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) accept(t *testing.T, typ string, p any) {
	t.Helper()
	err := f.db.InTx(context.Background(), func(ctx context.Context) error { return f.module.intake.Accept(ctx, typ, p) })
	if err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) run(t *testing.T) int {
	t.Helper()
	jobs := f.jobs.take()
	for _, j := range jobs {
		if err := f.module.intake.Process(context.Background(), j.IntentID); err != nil {
			t.Fatal(err)
		}
	}
	return len(jobs)
}

func (f *fixture) count(t *testing.T, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := f.db.Pool().QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func (f *fixture) intentParamsScrubbed(t *testing.T) {
	t.Helper()
	if n := f.count(t, `SELECT count(*) FROM notification.intents`); n == 0 {
		t.Fatal("沒有意圖列可檢查")
	}
	if n := f.count(t, `SELECT count(*) FROM notification.intents WHERE params <> '{}'::jsonb`); n != 0 {
		t.Fatalf("略過的意圖仍有 %d 筆參數沒清成 {}", n)
	}
}

func (f *fixture) inboxCount(t *testing.T, account ids.AccountID) int {
	return f.count(t, `SELECT count(*) FROM notification.inbox_items WHERE account_id = $1`, account)
}

func buyerMeasureCreated(account ids.AccountID, id ids.MeasureID, kind moderation.BuyerMeasureKind) moderation.BuyerMeasureCreated {
	return moderation.BuyerMeasureCreated{EventID: uuid.NewV7(), OccurredAt: epoch, MeasureID: id, BuyerID: idfixture.Buyer(1), AccountID: account, Kind: kind, Category: policy.Spam}
}

func suspended(account ids.AccountID, id ids.MeasureID) moderation.BuyerMeasureCreated {
	return buyerMeasureCreated(account, id, moderation.AccountSuspension)
}

func TestSuspendedEventCreatesTheInboxRow(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	sid := ids.New[ids.MeasureID](uuid.NewV7)
	f.publish(t, suspended(acct, sid))
	if got := f.inboxCount(t, acct); got != 0 {
		t.Fatalf("訂閱者只排意圖，不寫收件匣；現在有 %d 列", got)
	}
	if n := f.run(t); n != 1 {
		t.Fatalf("排入 %d 個 job，預期 1", n)
	}
	var typ, aud string
	var storeID *ids.StoreID
	var params string
	var readAt *time.Time
	err := f.db.Pool().QueryRow(context.Background(),
		`SELECT type, audience, store_id, params::text, read_at FROM notification.inbox_items WHERE account_id = $1`, acct).
		Scan(&typ, &aud, &storeID, &params, &readAt)
	if err != nil {
		t.Fatal(err)
	}
	if typ != "buyer_measure_issued" || aud != "BUYER" || storeID != nil || readAt != nil {
		t.Fatalf("收件匣列不對：%s %s %v %v", typ, aud, storeID, readAt)
	}
	e, _ := registry.Lookup(typ)
	r, err := e.Render(uitext.ZhTW, []byte(params))
	if err != nil || r.Title != "帳號已被停權" {
		t.Fatalf("參數快照組不出停權通知：%v %+v", err, r)
	}
	jobs, unique := f.jobs.deliverJobs()
	var deliveryID ids.DeliveryID
	if err := f.db.Pool().QueryRow(context.Background(), `SELECT id FROM notification.deliveries WHERE account_id = $1 AND channel = 'EMAIL'`, acct).Scan(&deliveryID); err != nil {
		t.Fatal(err)
	}
	if len(jobs) != 1 || jobs[0].DeliveryID != deliveryID || !unique[0] {
		t.Fatalf("渠道 job = %+v（唯一 %v），預期只有投遞紀錄 %s 一個、以參數唯一", jobs, unique, deliveryID)
	}
	if n := f.count(t, `SELECT count(*) FROM notification.deliveries WHERE account_id = $1 AND channel = 'EMAIL' AND status = 'PENDING'`, acct); n != 1 {
		t.Fatalf("email 投遞紀錄 %d 列，預期 1", n)
	}
	if n := f.count(t, `SELECT count(*) FROM notification.deliveries WHERE account_id = $1 AND channel = 'PUSH'`, acct); n != 0 {
		t.Fatalf("停權型別沒有推播渠道，卻有 %d 列", n)
	}
}

func TestBuyerMeasureEventsReachOnlyTheBuyerAudience(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	id := ids.New[ids.MeasureID](uuid.NewV7)
	f.publish(t, buyerMeasureCreated(acct, id, moderation.BuyerRestriction))
	f.publish(t, moderation.BuyerMeasureRevised{EventID: uuid.NewV7(), OccurredAt: epoch, MeasureID: id, BuyerID: idfixture.Buyer(1), AccountID: acct, Kind: moderation.BuyerRestriction, Revision: 2})
	f.publish(t, moderation.BuyerMeasureEnded{EventID: uuid.NewV7(), OccurredAt: epoch, MeasureID: id, BuyerID: idfixture.Buyer(1), AccountID: acct, Kind: moderation.BuyerRestriction, Cause: moderation.BuyerMeasureRevokedEnd})
	if n := f.count(t, `SELECT count(*) FROM notification.inbox_items`); n != 0 {
		t.Fatalf("訂閱者在事件的 transaction 內只排意圖，卻寫了 %d 列收件匣", n)
	}
	f.run(t)
	for _, typ := range []string{"buyer_measure_issued", "buyer_measure_revised", "buyer_measure_ended"} {
		if n := f.count(t, `SELECT count(*) FROM notification.inbox_items WHERE account_id = $1 AND type = $2 AND audience = 'BUYER' AND store_id IS NULL`, acct, typ); n != 1 {
			t.Fatalf("%s 的收件匣列 %d，預期 1", typ, n)
		}
	}
}

func TestAccountDeletionEndingAMeasureNotifiesNobody(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	f.publish(t, moderation.BuyerMeasureEnded{EventID: uuid.NewV7(), OccurredAt: epoch, MeasureID: ids.New[ids.MeasureID](uuid.NewV7), BuyerID: idfixture.Buyer(1), AccountID: acct, Kind: moderation.AccountSuspension, Cause: moderation.BuyerMeasureAccountClosed})
	if n := f.count(t, `SELECT count(*) FROM notification.intents`); n != 0 {
		t.Fatalf("刪帳號造成的結束寫了 %d 個意圖", n)
	}
}

func (f *fixture) intentID(t *testing.T, key string) ids.NotificationIntentID {
	t.Helper()
	var id ids.NotificationIntentID
	if err := f.db.Pool().QueryRow(context.Background(), `SELECT id FROM notification.intents WHERE idempotency_key = $1`, key).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return id
}

func (f *fixture) process(t *testing.T, intentID ids.NotificationIntentID) {
	t.Helper()
	if err := f.module.intake.Process(context.Background(), intentID); err != nil {
		t.Fatal(err)
	}
}

func TestRerunAfterTheInboxItemWasDeletedDoesNothing(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	f.mustExec(t, `INSERT INTO notification.preference_overrides (account_id, audience, category, channel, enabled, updated_at) VALUES ($1, 'BUYER', 'LIKE', 'PUSH', false, $2), ($1, 'BUYER', 'LIKE', 'EMAIL', false, $2)`, acct, epoch)
	f.accept(t, "test_push", pushParams{AccountID: acct, EventID: "rerun"})
	f.run(t)
	var items []ids.InboxItemID
	rows, err := f.db.Pool().Query(context.Background(), `SELECT id FROM notification.inbox_items WHERE account_id = $1`, acct)
	if err != nil {
		t.Fatal(err)
	}
	if items, err = pgx.CollectRows(rows, pgx.RowTo[ids.InboxItemID]); err != nil || len(items) != 1 {
		t.Fatalf("收件匣列 = %v, %v", items, err)
	}
	if err := f.module.BatchDeleteInboxItems(context.Background(), acct, items); err != nil {
		t.Fatal(err)
	}

	f.process(t, f.intentID(t, "test_push:rerun"))

	if n := f.inboxCount(t, acct); n != 0 {
		t.Fatalf("重跑重建了收件匣項目：%d", n)
	}
	if n := f.count(t, `SELECT count(*) FROM notification.intents WHERE params <> '{}'::jsonb`); n != 1 {
		t.Fatal("重跑清掉了參數")
	}
}

func TestOverlappingRunsOfOneIntentWriteItOnce(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	f.accept(t, "test_push", pushParams{AccountID: acct, EventID: "overlap"})
	id := f.intentID(t, "test_push:overlap")
	f.hook.arm("account", 0, func() { f.process(t, id) })

	f.process(t, id)

	if inbox, sent := f.inboxCount(t, acct), f.count(t, `SELECT count(*) FROM notification.deliveries WHERE account_id = $1`, acct); inbox != 1 || sent != 2 {
		t.Fatalf("收件匣 %d 列、投遞紀錄 %d 列，預期 1 與 2", inbox, sent)
	}
}

func TestOverlappingRunDoesNotRestoreADeletedInboxItem(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	f.accept(t, "test_push", pushParams{AccountID: acct, EventID: "overlap-deleted"})
	id := f.intentID(t, "test_push:overlap-deleted")
	f.hook.arm("account", 0, func() {
		f.process(t, id)
		if n := f.inboxCount(t, acct); n != 1 {
			t.Fatalf("先完成的執行寫了 %d 列收件匣，預期 1", n)
		}
		f.mustExec(t, `DELETE FROM notification.inbox_items WHERE account_id = $1`, acct)
	})

	f.process(t, id)

	if n := f.inboxCount(t, acct); n != 0 {
		t.Fatalf("重疊的執行重建了使用者刪掉的收件匣項目：%d", n)
	}
	if n := f.count(t, `SELECT count(*) FROM notification.deliveries WHERE account_id = $1`, acct); n != 2 {
		t.Fatalf("投遞紀錄 %d 列，預期 2", n)
	}
}

func TestOverlappingRunDoesNotDeliverAScrubbedIntent(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	f.accept(t, "test_push", pushParams{AccountID: acct, EventID: "scrubbed"})
	id := f.intentID(t, "test_push:scrubbed")
	f.hook.arm("account", 0, func() {
		f.mustExec(t, `UPDATE notification.intents SET params = '{}'::jsonb, recipient_account_id = NULL, recipient_store_id = NULL WHERE id = $1`, id)
	})

	f.process(t, id)

	if inbox, sent := f.inboxCount(t, acct), f.count(t, `SELECT count(*) FROM notification.deliveries WHERE account_id = $1`, acct); inbox != 0 || sent != 0 {
		t.Fatalf("參數已清掉的意圖仍寫了收件匣 %d 列、投遞紀錄 %d 列", inbox, sent)
	}
	if n := f.count(t, `SELECT count(*) FROM notification.intents WHERE id = $1 AND recipient_account_id IS NULL`, id); n != 1 {
		t.Fatal("參數已清掉的意圖又記下了收件人")
	}
}

func TestProcessDoesNothingWhenTheIntentExpiredMeanwhile(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	f.accept(t, "test_push", pushParams{AccountID: acct, EventID: "expired"})
	id := f.intentID(t, "test_push:expired")
	f.hook.arm("account", 0, func() { f.mustExec(t, `DELETE FROM notification.intents WHERE id = $1`, id) })

	f.process(t, id)

	if n := f.inboxCount(t, acct); n != 0 {
		t.Fatalf("意圖已刪除，收件匣 %d 列，預期 0", n)
	}
}

func TestProcessLeavesAnIntentAnotherRunClaimed(t *testing.T) {
	f := setupIntake(t)
	acct, other := f.newAccount(t), f.newAccount(t)
	f.accept(t, "test_push", pushParams{AccountID: acct, EventID: "other"})
	id := f.intentID(t, "test_push:other")
	f.hook.arm("account", 0, func() {
		f.mustExec(t, `UPDATE notification.intents SET recipient_account_id = $2 WHERE id = $1`, id, other)
	})

	f.process(t, id)

	if n := f.count(t, `SELECT count(*) FROM notification.intents WHERE id = $1 AND recipient_account_id = $2`, id, other); n != 1 {
		t.Fatal("已記下的收件人被覆寫")
	}
	if n := f.inboxCount(t, acct); n != 0 {
		t.Fatalf("收件匣 %d 列，預期 0", n)
	}
	if n := f.count(t, `SELECT count(*) FROM notification.deliveries WHERE account_id = $1`, acct); n != 0 {
		t.Fatalf("投遞紀錄 %d 列，預期 0", n)
	}
}

func TestASkippingRunDoesNotScrubAnIntentAnotherRunDelivered(t *testing.T) {
	f := setupIntake(t)
	ctx := context.Background()
	acct := f.newAccount(t)
	buyerID, err := f.buyer.CurrentBuyerID(ctx, acct)
	if err != nil {
		t.Fatal(err)
	}
	f.accept(t, "test_push", pushParams{AccountID: acct, EventID: "skipping"})
	id := f.intentID(t, "test_push:skipping")
	f.hook.arm("account", 0, func() {
		f.process(t, id)
		if err := f.buyer.BeginDeletion(ctx, buyerID); err != nil {
			t.Fatal(err)
		}
		if err := f.buyer.CloseForDeletion(ctx, buyerID); err != nil {
			t.Fatal(err)
		}
	})

	f.process(t, id)

	if n := f.count(t, `SELECT count(*) FROM notification.intents WHERE id = $1 AND params <> '{}'::jsonb`, id); n != 1 {
		t.Fatal("另一次執行已寫過收件人，參數不得清掉")
	}
}

func TestSameEventTwiceMakesOneIntentAndOneInboxRow(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	e := suspended(acct, ids.New[ids.MeasureID](uuid.NewV7))
	f.publish(t, e)
	f.publish(t, e)
	if n := f.count(t, `SELECT count(*) FROM notification.intents`); n != 1 {
		t.Fatalf("意圖 %d 個，預期 1", n)
	}
	if n := f.run(t); n != 1 {
		t.Fatalf("job %d 個，預期 1（重複事件不再排）", n)
	}
	var intentID ids.NotificationIntentID
	if err := f.db.Pool().QueryRow(context.Background(), `SELECT id FROM notification.intents`).Scan(&intentID); err != nil {
		t.Fatal(err)
	}
	if err := f.module.intake.Process(context.Background(), intentID); err != nil {
		t.Fatal(err)
	}
	if got := f.inboxCount(t, acct); got != 1 {
		t.Fatalf("收件匣 %d 列，預期 1", got)
	}
	if n := f.count(t, `SELECT count(*) FROM notification.deliveries WHERE account_id = $1`, acct); n != 1 {
		t.Fatalf("投遞紀錄 %d 列，預期 1", n)
	}
}

func TestPreferencesDisableOnlyDisableableCategories(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	f.mustExec(t, `INSERT INTO notification.preference_overrides (account_id, audience, category, channel, enabled, updated_at) VALUES ($1, 'BUYER', 'LIKE', 'INBOX', false, $2)`, acct, epoch)
	f.mustExec(t, `INSERT INTO notification.preference_overrides (account_id, audience, category, channel, enabled, updated_at) VALUES ($1, 'BUYER', 'ACCOUNT', 'INBOX', false, $2)`, acct, epoch)
	f.accept(t, "test_like", likeParams{AccountID: acct, EventID: "like-1", PostID: "p1", ActorID: idfixture.OffsetAccount(acct, 100)})
	f.publish(t, suspended(acct, ids.New[ids.MeasureID](uuid.NewV7)))
	f.run(t)
	if n := f.count(t, `SELECT count(*) FROM notification.inbox_items WHERE account_id = $1 AND type = 'test_like'`, acct); n != 0 {
		t.Fatalf("關掉的互動分類仍寫了 %d 列收件匣", n)
	}
	if n := f.count(t, `SELECT count(*) FROM notification.inbox_items WHERE account_id = $1 AND type = 'buyer_measure_issued'`, acct); n != 1 {
		t.Fatalf("不可關的分類收件匣 %d 列，預期 1", n)
	}
}

func (f *fixture) mustExec(t *testing.T, sql string, args ...any) {
	t.Helper()
	if _, err := f.db.Pool().Exec(context.Background(), sql, args...); err != nil {
		t.Fatal(err)
	}
}

func TestSelfNotificationIsSkipped(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	other := f.newAccount(t)
	f.accept(t, "test_like", likeParams{AccountID: acct, EventID: "self", PostID: "p1", ActorID: acct})
	f.run(t)
	if got := f.inboxCount(t, acct); got != 0 {
		t.Fatalf("自己讚自己仍寫了 %d 列", got)
	}
	f.intentParamsScrubbed(t)
	f.accept(t, "test_like", likeParams{AccountID: acct, EventID: "other", PostID: "p1", ActorID: other})
	f.run(t)
	if got := f.inboxCount(t, acct); got != 1 {
		t.Fatalf("別人的讚收件匣 %d 列，預期 1", got)
	}
}

func TestUnreadNotificationsWithTheSameAggregationKeyMerge(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	a, b, c := f.newAccount(t), f.newAccount(t), f.newAccount(t)
	f.accept(t, "test_like", likeParams{AccountID: acct, EventID: "l1", PostID: "p1", ActorID: a})
	f.accept(t, "test_like", likeParams{AccountID: acct, EventID: "l2", PostID: "p1", ActorID: b})
	f.accept(t, "test_like", likeParams{AccountID: acct, EventID: "l3", PostID: "p2", ActorID: a})
	f.run(t)
	if got := f.inboxCount(t, acct); got != 2 {
		t.Fatalf("p1 兩個讚合併、p2 另一列，共 2 列；現在 %d", got)
	}
	var actors []ids.AccountID
	if err := f.db.Pool().QueryRow(context.Background(),
		`SELECT actor_account_ids FROM notification.inbox_items WHERE account_id = $1 AND aggregation_key = 'test_like:post:p1'`, acct).Scan(&actors); err != nil {
		t.Fatal(err)
	}
	if want := slices.SortedFunc(slices.Values([]ids.AccountID{a, b}), ids.AccountID.Compare); !slices.Equal(actors, want) {
		t.Fatalf("合併後的 actor 是 %v，預期 %v", actors, want)
	}
	f.mustExec(t, `UPDATE notification.inbox_items SET read_at = $2 WHERE account_id = $1 AND aggregation_key = 'test_like:post:p1'`, acct, epoch)
	f.accept(t, "test_like", likeParams{AccountID: acct, EventID: "l4", PostID: "p1", ActorID: c})
	f.run(t)
	if got := f.inboxCount(t, acct); got != 3 {
		t.Fatalf("已讀之後的新讚應另開一列，共 3 列；現在 %d", got)
	}
}

func TestIntentArrivingAfterAccountDeletionWritesNothing(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	f.publish(t, suspended(acct, ids.New[ids.MeasureID](uuid.NewV7)))
	if err := f.identity.DeleteAccount(context.Background(), acct); err != nil {
		t.Fatal(err)
	}
	f.run(t)
	if got := f.inboxCount(t, acct); got != 0 {
		t.Fatalf("已刪除的帳號仍寫了 %d 列收件匣", got)
	}
	if n := f.count(t, `SELECT count(*) FROM notification.deliveries WHERE account_id = $1`, acct); n != 0 {
		t.Fatalf("已刪除的帳號仍寫了 %d 列投遞紀錄", n)
	}
	f.intentParamsScrubbed(t)
}

func TestIntentForAMissingAccountWritesNothingAndScrubsParams(t *testing.T) {
	f := setupIntake(t)
	missing := idfixture.Account(987654321)
	other := f.newAccount(t)
	f.accept(t, "test_like", likeParams{AccountID: missing, EventID: "m1", PostID: "p1", ActorID: other})
	f.run(t)
	if got := f.inboxCount(t, missing); got != 0 {
		t.Fatalf("不存在的帳號寫了 %d 列收件匣", got)
	}
	f.intentParamsScrubbed(t)
}

func TestDeliveryChannelsEachGetARecordAndAJobInTheSameTransaction(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	f.accept(t, "test_push", pushParams{AccountID: acct, EventID: "p1"})
	f.run(t)
	if n := f.count(t, `SELECT count(*) FROM notification.deliveries WHERE account_id = $1 AND status = 'PENDING'`, acct); n != 2 {
		t.Fatalf("推播與 email 各一筆 PENDING 投遞紀錄，現在 %d", n)
	}
	if n := f.inboxCount(t, acct); n != 1 {
		t.Fatalf("收件匣 %d 列，預期 1", n)
	}
	jobs, unique := f.jobs.deliverJobs()
	if len(jobs) != 2 || !unique[0] || !unique[1] || jobs[0].DeliveryID == jobs[1].DeliveryID {
		t.Fatalf("渠道 job = %+v（唯一 %v），預期兩筆紀錄各一個", jobs, unique)
	}
	for _, j := range jobs {
		if n := f.count(t, `SELECT count(*) FROM notification.deliveries WHERE id = $1 AND status = 'PENDING' AND channel IN ('PUSH', 'EMAIL')`, j.DeliveryID); n != 1 {
			t.Fatalf("渠道 job %s 沒有對應的 PENDING 投遞紀錄", j.DeliveryID)
		}
	}
	var intentID ids.NotificationIntentID
	if err := f.db.Pool().QueryRow(context.Background(), `SELECT id FROM notification.intents`).Scan(&intentID); err != nil {
		t.Fatal(err)
	}
	if err := f.module.intake.Process(context.Background(), intentID); err != nil {
		t.Fatal(err)
	}
	if again, _ := f.jobs.deliverJobs(); len(again) != 2 {
		t.Fatalf("重試後渠道 job %d 個，預期仍是 2", len(again))
	}
}

func TestRetryOfAMergedIntentDoesNotCreateARowAfterTheRowWasRead(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	a, b := f.newAccount(t), f.newAccount(t)
	f.accept(t, "test_like", likeParams{AccountID: acct, EventID: "A", PostID: "p1", ActorID: a})
	f.accept(t, "test_like", likeParams{AccountID: acct, EventID: "B", PostID: "p1", ActorID: b})
	f.run(t)
	if got := f.inboxCount(t, acct); got != 1 {
		t.Fatalf("A 寫入、B 合併，應該 1 列；現在 %d", got)
	}
	f.mustExec(t, `UPDATE notification.inbox_items SET read_at = $2 WHERE account_id = $1`, acct, epoch)
	var intentB ids.NotificationIntentID
	if err := f.db.Pool().QueryRow(context.Background(), `SELECT id FROM notification.intents WHERE idempotency_key = 'test_like:B'`).Scan(&intentB); err != nil {
		t.Fatal(err)
	}
	if err := f.module.intake.Process(context.Background(), intentB); err != nil {
		t.Fatal(err)
	}
	if got := f.inboxCount(t, acct); got != 1 {
		t.Fatalf("重試 B 後收件匣 %d 列，預期仍是 1", got)
	}
	if n := f.count(t, `SELECT count(*) FROM notification.inbox_item_intents`); n != 2 {
		t.Fatalf("兩個意圖都該有連結，現在 %d", n)
	}
}

func (f *fixture) inboxNote(t *testing.T, acct ids.AccountID) (note string, occurredAt time.Time) {
	t.Helper()
	if err := f.db.Pool().QueryRow(context.Background(),
		`SELECT params->>'note', occurred_at FROM notification.inbox_items WHERE account_id = $1`, acct).Scan(&note, &occurredAt); err != nil {
		t.Fatal(err)
	}
	return note, occurredAt
}

func TestMergeKeepsTheParamsOfTheNewerEventRegardlessOfProcessingOrder(t *testing.T) {
	older, newer := epoch.Add(time.Hour), epoch.Add(2*time.Hour)
	for name, order := range map[string][]string{"newer first": {"new", "old"}, "older first": {"old", "new"}} {
		t.Run(name, func(t *testing.T) {
			f := setupIntake(t)
			acct := f.newAccount(t)
			a, b := f.newAccount(t), f.newAccount(t)
			events := map[string]likeParams{
				"new": {AccountID: acct, EventID: "new", PostID: "p1", ActorID: a, Note: "newer", At: newer},
				"old": {AccountID: acct, EventID: "old", PostID: "p1", ActorID: b, Note: "older", At: older},
			}
			for _, k := range order {
				f.accept(t, "test_like", events[k])
			}
			f.run(t)
			note, at := f.inboxNote(t, acct)
			if note != "newer" || !at.Equal(newer) {
				t.Fatalf("參數 = %q、事件時間 %v，預期 newer、%v", note, at, newer)
			}
			var actors []ids.AccountID
			if err := f.db.Pool().QueryRow(context.Background(), `SELECT actor_account_ids FROM notification.inbox_items WHERE account_id = $1`, acct).Scan(&actors); err != nil {
				t.Fatal(err)
			}
			if len(actors) != 2 {
				t.Fatalf("actor 要取聯集，現在 %v", actors)
			}
		})
	}
}

func TestSameRawAggregationKeyOfTwoTypesStaysTwoRows(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	other := f.newAccount(t)
	f.accept(t, "test_like", likeParams{AccountID: acct, EventID: "l1", PostID: "p1", ActorID: other})
	f.accept(t, "test_agg_twin", likeParams{AccountID: acct, EventID: "t1", PostID: "p1", ActorID: other})
	f.run(t)
	if got := f.inboxCount(t, acct); got != 2 {
		t.Fatalf("不同型別、同名聚合鍵應各一列，現在 %d", got)
	}
}

func TestSkippedIntentsAreLogged(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	f.accept(t, "test_like", likeParams{AccountID: acct, EventID: "self", PostID: "p1", ActorID: acct})
	f.run(t)
	if !strings.Contains(f.logs.String(), "notification.skipped_self") || !strings.Contains(f.logs.String(), "type=test_like") || !strings.Contains(f.logs.String(), "intent_id=") {
		t.Fatalf("自我略過沒有記錄：%q", f.logs.String())
	}
	gone := f.newAccount(t)
	f.publish(t, suspended(gone, ids.New[ids.MeasureID](uuid.NewV7)))
	if err := f.identity.DeleteAccount(context.Background(), gone); err != nil {
		t.Fatal(err)
	}
	f.run(t)
	if !strings.Contains(f.logs.String(), "notification.skipped_account_deleted") {
		t.Fatalf("帳號已刪除的略過沒有記錄：%q", f.logs.String())
	}
	noBuyer := f.newAccount(t)
	f.mustExec(t, `DELETE FROM buyer.buyers WHERE account_id = $1`, noBuyer)
	f.accept(t, "test_like", likeParams{AccountID: noBuyer, EventID: "nb", PostID: "p1", ActorID: acct})
	f.run(t)
	warned := false
	for _, line := range strings.Split(f.logs.String(), "\n") {
		if strings.Contains(line, "level=WARN") && strings.Contains(line, "notification.skipped_buyer_missing") {
			warned = true
		}
	}
	if !warned {
		t.Fatalf("買家列不存在的略過沒有以 Warn 記錄：%q", f.logs.String())
	}
}

func TestListInboxUsesTheInjectedRegistry(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	f.accept(t, "test_like", likeParams{AccountID: acct, EventID: "e1", PostID: "p", ActorID: idfixture.OffsetAccount(acct, 1)})
	f.run(t)
	page, err := f.module.ListInbox(context.Background(), Recipient{AccountID: acct, Audience: AudienceBuyer}, nil, uitext.ZhTW, nil, 10)
	if err != nil || len(page.Items) != 1 || page.Total != 1 {
		t.Fatalf("測試型別的列沒列出來：%v %+v", err, page)
	}
}

func TestListInboxSkipsARowThatCannotRender(t *testing.T) {
	f := setupIntake(t)
	acct := f.newAccount(t)
	f.accept(t, "test_like", likeParams{AccountID: acct, EventID: "e1", PostID: "p", ActorID: idfixture.OffsetAccount(acct, 1)})
	f.accept(t, "test_push", pushParams{AccountID: acct, EventID: "e2"})
	f.run(t)
	var badID ids.InboxItemID
	if err := f.db.Pool().QueryRow(context.Background(),
		`UPDATE notification.inbox_items SET params = '"broken"'::jsonb WHERE account_id = $1 AND type = 'test_like' RETURNING id`, acct).Scan(&badID); err != nil {
		t.Fatal(err)
	}
	page, err := f.module.ListInbox(context.Background(), Recipient{AccountID: acct, Audience: AudienceBuyer}, nil, uitext.ZhTW, nil, 10)
	if err != nil {
		t.Fatalf("一列壞掉不該讓整份收件匣失敗：%v", err)
	}
	if len(page.Items) != 1 || page.Total != 2 {
		t.Fatalf("items = %d、total = %d，預期 1 與 2", len(page.Items), page.Total)
	}
	if out := f.logs.String(); !strings.Contains(out, badID.String()) || !strings.Contains(out, "test_like") {
		t.Fatalf("沒有記下壞掉的列：%s", out)
	}
}

func noBuyerAccount(_ context.Context, buyerID ids.BuyerID) (ids.AccountID, error) {
	return ids.AccountID{}, fmt.Errorf("notification 不查買家帳號，卻查了 %s", buyerID)
}

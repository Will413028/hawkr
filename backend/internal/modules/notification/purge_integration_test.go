//go:build integration

package notification

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"slices"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/partyfixture"

	"github.com/Will413028/hawkr/backend/internal/modules/buyer"
	"github.com/Will413028/hawkr/backend/internal/modules/identity"
	"github.com/Will413028/hawkr/backend/internal/modules/notification/internal/purge"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/events"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
)

type recipient struct {
	name     string
	account  ids.AccountID
	audience string
	storeID  ids.StoreID
	intents  []string
}

func (r recipient) inbox(t *testing.T, f *fixture) int {
	q := `SELECT count(*) FROM notification.inbox_items WHERE account_id = $1 AND audience = $2 AND store_id IS NOT DISTINCT FROM $3`
	return f.count(t, q, r.account, r.audience, r.storeIDOrNil())
}

func (r recipient) storeIDOrNil() *ids.StoreID {
	if r.storeID.IsZero() {
		return nil
	}
	return &r.storeID
}

func (r recipient) deliveries(t *testing.T, f *fixture) int {
	return f.count(t, `SELECT count(*) FROM notification.deliveries WHERE account_id = $1 AND audience = $2 AND store_id IS NOT DISTINCT FROM $3`,
		r.account, r.audience, r.storeIDOrNil())
}

func (r recipient) deliveriesWithText(t *testing.T, f *fixture) int {
	return f.count(t, `SELECT count(*) FROM notification.deliveries WHERE account_id = $1 AND audience = $2 AND store_id IS NOT DISTINCT FROM $3
		AND sent_title IS NOT NULL AND sent_body IS NOT NULL AND locale IS NOT NULL`, r.account, r.audience, r.storeIDOrNil())
}

func (r recipient) scrubbedIntents(t *testing.T, f *fixture) (scrubbed, total int) {
	for _, key := range r.intents {
		var params string
		if err := f.db.Pool().QueryRow(context.Background(), `SELECT params::text FROM notification.intents WHERE idempotency_key = $1`, key).Scan(&params); err != nil {
			t.Fatalf("%s 的意圖 %s：%v", r.name, key, err)
		}
		total++
		if params == "{}" {
			scrubbed++
		}
	}
	return scrubbed, total
}

func prefCount(t *testing.T, f *fixture, account ids.AccountID, audience string) int {
	return f.count(t, `SELECT count(*) FROM notification.preference_overrides WHERE account_id = $1 AND audience = $2`, account, audience)
}

func seedRecipients(t *testing.T, f *fixture) (a ids.AccountID, b ids.AccountID, rs map[string]recipient) {
	t.Helper()
	a, b = f.newAccount(t), f.newAccount(t)
	rs = map[string]recipient{
		"A/BUYER":   {name: "A/BUYER", account: a, audience: "BUYER", intents: []string{"test_like:a-like", "test_push:a-push"}},
		"A/STORE11": {name: "A/STORE11", account: a, audience: "STORE", storeID: idfixture.Store(11), intents: []string{"test_store_note:a-s11-note", "test_store_push_only:a-s11-only"}},
		"A/STORE12": {name: "A/STORE12", account: a, audience: "STORE", storeID: idfixture.Store(12), intents: []string{"test_store_note:a-s12-note", "test_store_push_only:a-s12-only"}},
		"B/BUYER":   {name: "B/BUYER", account: b, audience: "BUYER", intents: []string{"test_like:b-like", "test_push:b-push"}},
		"B/STORE21": {name: "B/STORE21", account: b, audience: "STORE", storeID: idfixture.Store(21), intents: []string{"test_store_note:b-s21-note", "test_store_push_only:b-s21-only"}},
	}
	actor := f.newAccount(t)
	f.accept(t, "test_like", likeParams{AccountID: a, EventID: "a-like", PostID: "p", ActorID: actor})
	f.accept(t, "test_push", pushParams{AccountID: a, EventID: "a-push"})
	f.accept(t, "test_like", likeParams{AccountID: b, EventID: "b-like", PostID: "p", ActorID: actor})
	f.accept(t, "test_push", pushParams{AccountID: b, EventID: "b-push"})
	for _, r := range []recipient{rs["A/STORE11"], rs["A/STORE12"], rs["B/STORE21"]} {
		suffix := fmt.Sprintf("s%d", idfixture.Number(r.storeID.UUID()))
		prefix := "a-"
		if r.account == b {
			prefix = "b-"
		}
		f.accept(t, "test_store_note", storeNoteParams{AccountID: r.account, StoreID: r.storeID, EventID: prefix + suffix + "-note"})
		f.accept(t, "test_store_push_only", storeNoteParams{AccountID: r.account, StoreID: r.storeID, EventID: prefix + suffix + "-only"})
	}
	f.run(t)
	f.mustExec(t, `UPDATE notification.deliveries SET status = 'SENT', sent_at = $1, locale = 'zh-TW', sent_title = '標題', sent_body = '內文'`, epoch)
	for _, acct := range []ids.AccountID{a, b} {
		for _, aud := range []string{"BUYER", "STORE"} {
			f.mustExec(t, `INSERT INTO notification.preference_overrides (account_id, audience, category, channel, enabled, updated_at) VALUES ($1, $2, 'LIKE', 'PUSH', false, $3)`, acct, aud, epoch)
		}
	}
	for name, r := range rs {
		if r.inbox(t, f) == 0 && r.audience != "STORE" {
			t.Fatalf("%s 沒有收件匣列，測試資料不對", name)
		}
		if r.deliveries(t, f) == 0 || r.deliveriesWithText(t, f) != r.deliveries(t, f) {
			t.Fatalf("%s 的投遞紀錄不對", name)
		}
	}
	return a, b, rs
}

func TestPurgeAfterEachDeletionEvent(t *testing.T) {
	type scenario struct {
		name      string
		publish   func(t *testing.T, f *fixture, a ids.AccountID) purge.RecipientArgs
		gone      []string
		prefsGone []string
	}
	scenarios := []scenario{
		{
			name: "AccountErasable",
			publish: func(t *testing.T, f *fixture, a ids.AccountID) purge.RecipientArgs {
				if err := f.identity.DeleteAccount(context.Background(), a); err != nil {
					t.Fatal(err)
				}
				if got := f.jobs.takePurges(); len(got) != 0 {
					t.Fatalf("停用帳號就排了清除：%+v", got)
				}
				publishErasure(t, f, identity.AccountErasable{AccountID: a, ErasableAt: epoch})
				return purge.RecipientArgs{AccountID: a}
			},
			gone:      []string{"A/BUYER", "A/STORE11", "A/STORE12"},
			prefsGone: []string{"A/BUYER", "A/STORE"},
		},
		{
			name: "BuyerErasable",
			publish: func(t *testing.T, f *fixture, a ids.AccountID) purge.RecipientArgs {
				ctx := context.Background()
				id, err := f.buyer.CurrentBuyerID(ctx, a)
				if err != nil {
					t.Fatal(err)
				}
				if err := f.buyer.BeginDeletion(ctx, id); err != nil {
					t.Fatal(err)
				}
				if err := f.buyer.CloseForDeletion(ctx, id); err != nil {
					t.Fatal(err)
				}
				if got := f.jobs.takePurges(); len(got) != 0 {
					t.Fatalf("停用買家就排了清除：%+v", got)
				}
				publishErasure(t, f, buyer.BuyerErasable{EventID: uuid.NewV7(), BuyerID: id, AccountID: a})
				return purge.RecipientArgs{AccountID: a, Audience: "BUYER"}
			},
			gone:      []string{"A/BUYER"},
			prefsGone: []string{"A/BUYER"},
		},
		{
			name: "StoreRetired",
			publish: func(t *testing.T, f *fixture, a ids.AccountID) purge.RecipientArgs {
				err := f.db.InTx(context.Background(), func(ctx context.Context) error {
					return events.Publish(ctx, f.bus, seller.StoreRetired{OccurredAt: epoch, EventID: uuid.NewV7(), StoreID: idfixture.Store(11), StoreCode: 1011, AccountID: a})
				})
				if err != nil {
					t.Fatal(err)
				}
				return purge.RecipientArgs{AccountID: a, Audience: "STORE", StoreID: idfixture.Store(11)}
			},
			gone:      []string{"A/STORE11"},
			prefsGone: nil,
		},
	}
	for _, sc := range scenarios {
		t.Run(sc.name, func(t *testing.T) {
			f := setupIntake(t)
			a, b, rs := seedRecipients(t, f)
			f.jobs.takePurges()
			deliveriesBefore := map[string]int{}
			inboxBefore := map[string]int{}
			for name, r := range rs {
				deliveriesBefore[name], inboxBefore[name] = r.deliveries(t, f), r.inbox(t, f)
			}
			want := sc.publish(t, f, a)
			jobs := f.jobs.takePurges()
			if len(jobs) != 1 || jobs[0] != want {
				t.Fatalf("排出的清除 job = %+v，預期只有 %+v", jobs, want)
			}
			if err := f.module.purge.Recipient(context.Background(), jobs[0]); err != nil {
				t.Fatal(err)
			}
			isGone := func(name string) bool {
				for _, g := range sc.gone {
					if g == name {
						return true
					}
				}
				return false
			}
			for name, r := range rs {
				scrubbed, total := r.scrubbedIntents(t, f)
				if isGone(name) {
					if n := r.inbox(t, f); n != 0 {
						t.Errorf("%s 的收件匣還有 %d 列", name, n)
					}
					if n := r.deliveriesWithText(t, f); n != 0 {
						t.Errorf("%s 還有 %d 筆投遞紀錄留著送出文字", name, n)
					}
					if n := r.deliveries(t, f); n != deliveriesBefore[name] {
						t.Errorf("%s 的投遞紀錄列從 %d 變成 %d；列要留著（D16）", name, deliveriesBefore[name], n)
					}
					if scrubbed != total {
						t.Errorf("%s 的意圖參數只清了 %d/%d", name, scrubbed, total)
					}
					continue
				}
				if n := r.inbox(t, f); n != inboxBefore[name] {
					t.Errorf("%s 不在範圍內，收件匣卻從 %d 變成 %d", name, inboxBefore[name], n)
				}
				if n := r.deliveriesWithText(t, f); n != deliveriesBefore[name] {
					t.Errorf("%s 不在範圍內，送出文字被清了（%d/%d 筆還在）", name, n, deliveriesBefore[name])
				}
				if scrubbed != 0 {
					t.Errorf("%s 不在範圍內，意圖參數被清了 %d/%d", name, scrubbed, total)
				}
			}
			for _, p := range []struct {
				key     string
				account ids.AccountID
				aud     string
			}{{"A/BUYER", a, "BUYER"}, {"A/STORE", a, "STORE"}, {"B/BUYER", b, "BUYER"}, {"B/STORE", b, "STORE"}} {
				gone := false
				for _, k := range sc.prefsGone {
					gone = gone || k == p.key
				}
				want := 1
				if gone {
					want = 0
				}
				if n := prefCount(t, f, p.account, p.aud); n != want {
					t.Errorf("%s 的偏好覆寫 %d 列，預期 %d", p.key, n, want)
				}
			}
			if err := f.module.purge.Recipient(context.Background(), jobs[0]); err != nil {
				t.Fatalf("重跑清除：%v", err)
			}
		})
	}
}

func TestIntentProcessedAfterBuyerDeletedOrStoreRetiredCreatesNothing(t *testing.T) {
	ctx := context.Background()
	t.Run("BuyerDeleted", func(t *testing.T) {
		f := setupIntake(t)
		gone, kept := f.newAccount(t), f.newAccount(t)
		id, err := f.buyer.CurrentBuyerID(ctx, gone)
		if err != nil {
			t.Fatal(err)
		}
		if err := f.buyer.BeginDeletion(ctx, id); err != nil {
			t.Fatal(err)
		}
		if err := f.buyer.CloseForDeletion(ctx, id); err != nil {
			t.Fatal(err)
		}
		f.accept(t, "test_push", pushParams{AccountID: gone, EventID: "after-close"})
		f.accept(t, "test_push", pushParams{AccountID: kept, EventID: "kept"})
		f.run(t)
		if n := f.inboxCount(t, gone); n != 0 {
			t.Fatalf("已關閉的買家仍寫了 %d 列收件匣", n)
		}
		if n := f.count(t, `SELECT count(*) FROM notification.deliveries WHERE account_id = $1`, gone); n != 0 {
			t.Fatalf("已關閉的買家仍寫了 %d 筆投遞紀錄", n)
		}
		if f.inboxCount(t, kept) != 1 || f.count(t, `SELECT count(*) FROM notification.deliveries WHERE account_id = $1`, kept) != 2 {
			t.Fatal("其他買家的通知要照常寫入")
		}
		if n := f.count(t, `SELECT count(*) FROM notification.intents WHERE params <> '{}'::jsonb`); n != 1 {
			t.Fatalf("買家關閉後才處理的意圖參數要清掉，還有 %d 筆非空（預期只剩寫入的那一筆）", n)
		}
	})
	t.Run("StoreRetired", func(t *testing.T) {
		f := setupIntake(t)
		acct := f.newAccount(t)
		f.stores.retire(idfixture.Store(11))
		f.accept(t, "test_store_note", storeNoteParams{AccountID: acct, StoreID: idfixture.Store(11), EventID: "after-retire"})
		f.accept(t, "test_store_note", storeNoteParams{AccountID: acct, StoreID: idfixture.Store(12), EventID: "other-store"})
		f.run(t)
		if n := f.count(t, `SELECT count(*) FROM notification.inbox_items WHERE account_id = $1 AND store_id = '00000000-0000-7000-800c-00000000000b'`, acct); n != 0 {
			t.Fatalf("已退場的店仍寫了 %d 列收件匣", n)
		}
		if n := f.count(t, `SELECT count(*) FROM notification.deliveries WHERE account_id = $1 AND store_id = '00000000-0000-7000-800c-00000000000b'`, acct); n != 0 {
			t.Fatalf("已退場的店仍寫了 %d 筆投遞紀錄", n)
		}
		if n := f.count(t, `SELECT count(*) FROM notification.inbox_items WHERE account_id = $1 AND store_id = '00000000-0000-7000-800c-00000000000c'`, acct); n != 1 {
			t.Fatalf("同帳號另一間店的通知要照常寫入：%d 列", n)
		}
		if n := f.count(t, `SELECT count(*) FROM notification.intents WHERE params <> '{}'::jsonb`); n != 1 {
			t.Fatalf("店家退場後才處理的意圖參數要清掉，還有 %d 筆非空（預期只剩另一間店的那一筆）", n)
		}
	})
}

func publishErasure[E any](t *testing.T, f *fixture, e E) {
	t.Helper()
	if err := f.db.InTx(context.Background(), func(ctx context.Context) error { return events.Publish(ctx, f.bus, e) }); err != nil {
		t.Fatal(err)
	}
}

func (f *fixture) holdSubject(t *testing.T, subject preservation.Subject) (release func()) {
	t.Helper()
	ctx := context.Background()
	registry := preservation.New(preservation.Deps{DB: f.db, Now: time.Now})
	holder := preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}
	if err := f.db.InTx(ctx, func(ctx context.Context) error {
		return registry.PlaceSubject(ctx, subject, holder, preservation.Indefinite())
	}); err != nil {
		t.Fatal(err)
	}
	owner := preservation.OwnerIdentity
	if subject.Kind == preservation.SubjectStore {
		owner = preservation.OwnerSeller
	}
	return func() {
		if err := f.db.InTx(ctx, func(ctx context.Context) error { return registry.Release(ctx, owner, holder) }); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRecipientPurgeKeepsHeldPartiesUntilReleased(t *testing.T) {
	ctx := context.Background()
	f := setupIntake(t)
	a, _, rs := seedRecipients(t, f)
	buyerSide, store11, store12 := rs["A/BUYER"], rs["A/STORE11"], rs["A/STORE12"]
	left := func(r recipient) int { return r.inbox(t, f) + r.deliveriesWithText(t, f) }
	before := map[string]int{"buyer": left(buyerSide), "11": left(store11), "12": left(store12)}
	purgeAll := func() {
		t.Helper()
		if err := f.module.purge.Recipient(ctx, purge.RecipientArgs{AccountID: a}); err != nil {
			t.Fatal(err)
		}
	}
	releaseAccount := f.holdSubject(t, preservation.Account(a))
	releaseStore := f.holdSubject(t, preservation.Store(idfixture.Store(11)))
	purgeAll()
	if left(buyerSide) != before["buyer"] || left(store11) != before["11"] || left(store12) != before["12"] || prefCount(t, f, a, "BUYER") != 1 {
		t.Fatal("帳號被保留時一列都不清")
	}
	releaseAccount()
	purgeAll()
	if left(buyerSide) != 0 || left(store12) != 0 || left(store11) != before["11"] || before["11"] == 0 || prefCount(t, f, a, "BUYER") != 0 {
		t.Fatalf("只留保留店家的列：buyer=%d 11=%d 12=%d", left(buyerSide), left(store11), left(store12))
	}
	if scrubbed, total := store11.scrubbedIntents(t, f); scrubbed != 0 || total == 0 {
		t.Fatalf("保留店家的意圖參數被清了 %d/%d", scrubbed, total)
	}
	releaseStore()
	releaseOwner := f.holdSubject(t, preservation.Account(idfixture.Account(7000011)))
	if err := f.module.purge.Recipient(ctx, purge.RecipientArgs{AccountID: a, Audience: "STORE", StoreID: idfixture.Store(11)}); err != nil {
		t.Fatal(err)
	}
	if left(store11) != before["11"] {
		t.Fatal("店主帳號被保留時店家範圍的清除要略過")
	}
	releaseOwner()
	purgeAll()
	if left(store11) != 0 {
		t.Fatalf("解除後補清：%d", left(store11))
	}
}

func TestRetentionSweepKeepsHeldPartiesRowsAndStillReachesTheOnesBehindThem(t *testing.T) {
	r := newRetentionFixture(t)
	ctx := context.Background()
	old := r.ago(300)
	r.f.mustExec(t, `INSERT INTO notification.inbox_items (id, account_id, audience, type, params, occurred_at, created_at, updated_at)
		SELECT uuidv7(), '00000000-0000-7000-800a-000000000001', 'BUYER', 'test_push', '{}', $1::timestamptz, $1, $1 FROM generate_series(1, 500)`, old)
	behind := r.inbox(t, 200)
	r.f.mustExec(t, `UPDATE notification.inbox_items SET account_id = '00000000-0000-7000-800a-000000000002' WHERE id = $1`, behind)
	heldIntent := r.intent(t, "held", 200)
	heldDelivery := r.delivery(t, heldIntent, 200)
	storeIntent := r.intent(t, "held-store", 200)
	storeDelivery := r.delivery(t, storeIntent, 200)
	r.f.mustExec(t, `UPDATE notification.deliveries SET account_id = '00000000-0000-7000-800a-000000000003', audience = 'STORE', store_id = '00000000-0000-7000-800c-00000000000b' WHERE id = $1`, storeDelivery)
	releaseAccount := r.f.holdSubject(t, preservation.Account(idfixture.Account(1)))
	releaseStore := r.f.holdSubject(t, preservation.Store(idfixture.Store(11)))
	kept := func() int {
		return r.f.count(t, `SELECT count(*) FROM notification.inbox_items WHERE account_id = '00000000-0000-7000-800a-000000000001'`)
	}

	if _, err := r.svc.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	if kept() != 500 || r.exists(t, "inbox_items", behind.UUID()) {
		t.Fatalf("保留的 500 列要留著、後面的要刪掉（剩 %d）", kept())
	}
	if !r.exists(t, "deliveries", heldDelivery.UUID()) || !r.exists(t, "intents", heldIntent.UUID()) {
		t.Fatal("被保留帳號的投遞紀錄與意圖被刪了")
	}
	if !r.exists(t, "deliveries", storeDelivery.UUID()) || !r.exists(t, "intents", storeIntent.UUID()) {
		t.Fatal("被保留店家的投遞紀錄與意圖被刪了")
	}
	releaseAccount()
	releaseStore()
	if _, err := r.svc.Sweep(ctx); err != nil {
		t.Fatal(err)
	}
	if kept() != 0 || r.exists(t, "deliveries", heldDelivery.UUID()) || r.exists(t, "deliveries", storeDelivery.UUID()) {
		t.Fatalf("解除後要刪掉（剩 %d）", kept())
	}
}

type retentionFixture struct {
	f   *fixture
	now time.Time
	svc *purge.Service
}

func newRetentionFixture(t *testing.T) *retentionFixture {
	f := setupIntake(t)
	now := time.Date(2027, 6, 1, 12, 0, 0, 0, time.UTC)
	return &retentionFixture{f: f, now: now, svc: purge.New(purge.Deps{Logger: slog.New(slog.DiscardHandler), Preservation: preservation.New(preservation.Deps{DB: f.db, Now: func() time.Time { return now }}), DB: f.db, Accounts: f.identity, Jobs: f.jobs, Now: func() time.Time { return now }, StoreAccounts: partyfixture.Each(noBuyerAccount, fakeStoreAccount).Stores})}
}

func (r *retentionFixture) ago(days int) time.Time {
	return r.now.Add(-time.Duration(days) * 24 * time.Hour)
}

func (r *retentionFixture) intent(t *testing.T, key string, ageDays int) ids.NotificationIntentID {
	id := ids.New[ids.NotificationIntentID](uuid.NewV7)
	r.f.mustExec(t, `INSERT INTO notification.intents (id, type, idempotency_key, params, occurred_at, created_at) VALUES ($1, 'test_push', $2, '{"x":1}', $3, $3)`, id, key, r.ago(ageDays))
	return id
}

func (r *retentionFixture) delivery(t *testing.T, intent ids.NotificationIntentID, ageDays int) ids.DeliveryID {
	id := ids.New[ids.DeliveryID](uuid.NewV7)
	r.f.mustExec(t, `INSERT INTO notification.deliveries (id, intent_id, account_id, audience, channel, status, created_at, updated_at) VALUES ($1, $2, '00000000-0000-7000-800a-000000000001', 'BUYER', 'PUSH', 'PENDING', $3, $3)`, id, intent, r.ago(ageDays))
	return id
}

func (r *retentionFixture) inbox(t *testing.T, updatedDays int, linked ...ids.NotificationIntentID) ids.InboxItemID {
	id := ids.New[ids.InboxItemID](uuid.NewV7)
	r.f.mustExec(t, `INSERT INTO notification.inbox_items (id, account_id, audience, type, params, occurred_at, created_at, updated_at) VALUES ($1, '00000000-0000-7000-800a-000000000001', 'BUYER', 'test_push', '{}', $2, $2, $3)`, id, r.ago(400), r.ago(updatedDays))
	for _, in := range linked {
		r.f.mustExec(t, `INSERT INTO notification.inbox_item_intents (intent_id, inbox_item_id) VALUES ($1, $2)`, in, id)
	}
	return id
}

func (r *retentionFixture) exists(t *testing.T, table string, id uuid.UUID) bool {
	return r.f.count(t, fmt.Sprintf(`SELECT count(*) FROM notification.%s WHERE id = $1`, table), id) == 1
}

func TestRetentionSweepDeletesExpiredRowsOnly(t *testing.T) {
	r := newRetentionFixture(t)
	oldIntentOldDelivery := r.intent(t, "k-old-old", 181)
	oldDelivery := r.delivery(t, oldIntentOldDelivery, 181)
	oldIntentNoDelivery := r.intent(t, "k-old-none", 181)
	oldIntentYoungDelivery := r.intent(t, "k-old-young", 181)
	youngDelivery := r.delivery(t, oldIntentYoungDelivery, 179)
	youngIntent := r.intent(t, "k-young", 179)
	youngIntentDelivery := r.delivery(t, youngIntent, 179)
	oldInbox := r.inbox(t, 181)
	youngInbox := r.inbox(t, 179, oldIntentNoDelivery)

	swept, err := r.svc.Sweep(context.Background())
	if err != nil {
		t.Fatalf("清除要成功（過期意圖還有年輕的投遞紀錄時不能出錯）：%v", err)
	}
	if swept.Deliveries != 1 || swept.Intents != 2 || swept.InboxItems != 1 {
		t.Fatalf("清除列數 = %+v，預期 投遞 1、意圖 2、收件匣 1", swept)
	}
	for _, c := range []struct {
		name  string
		table string
		id    uuid.UUID
		want  bool
	}{
		{"過期投遞", "deliveries", oldDelivery.UUID(), false},
		{"過期意圖（投遞也過期）", "intents", oldIntentOldDelivery.UUID(), false},
		{"過期意圖（沒有投遞）", "intents", oldIntentNoDelivery.UUID(), false},
		{"過期意圖（投遞年輕）", "intents", oldIntentYoungDelivery.UUID(), true},
		{"年輕投遞（意圖過期）", "deliveries", youngDelivery.UUID(), true},
		{"年輕意圖", "intents", youngIntent.UUID(), true},
		{"年輕意圖的投遞", "deliveries", youngIntentDelivery.UUID(), true},
		{"過期收件匣", "inbox_items", oldInbox.UUID(), false},
		{"updated_at 179 天的收件匣（created_at 更早）", "inbox_items", youngInbox.UUID(), true},
	} {
		if got := r.exists(t, c.table, c.id); got != c.want {
			t.Errorf("%s：存在 = %v，預期 %v", c.name, got, c.want)
		}
	}
	if n := r.f.count(t, `SELECT count(*) FROM notification.inbox_item_intents`); n != 0 {
		t.Errorf("意圖被刪時連結要跟著刪，還剩 %d 筆", n)
	}
	again, err := r.svc.Sweep(context.Background())
	if err != nil || again != (purge.Swept{}) {
		t.Fatalf("重跑 = %+v、%v，預期什麼都不刪", again, err)
	}
}

func TestRetentionSweepChecksHoldsAgainstTheIntentRecipient(t *testing.T) {
	r := newRetentionFixture(t)
	held, free := idfixture.Account(1), idfixture.Account(2)
	record := func(intent ids.NotificationIntentID, account any, store any) {
		r.f.mustExec(t, `UPDATE notification.intents SET recipient_account_id = $2, recipient_store_id = $3 WHERE id = $1`, intent, account, store)
	}
	inbox := func(account ids.AccountID, intent ids.NotificationIntentID) {
		r.f.mustExec(t, `UPDATE notification.inbox_items SET account_id = $2 WHERE id = $1`, r.inbox(t, 179, intent), account)
	}
	linkedHeld := r.intent(t, "linked-held", 200)
	inbox(held, linkedHeld)
	record(linkedHeld, held, nil)
	linkedFree := r.intent(t, "linked-free", 200)
	inbox(free, linkedFree)
	record(linkedFree, free, nil)
	linkedStoreHeld := r.intent(t, "linked-store-held", 200)
	inbox(free, linkedStoreHeld)
	record(linkedStoreHeld, free, idfixture.Store(11))
	unlinkedHeld := r.intent(t, "unlinked-held", 200)
	record(unlinkedHeld, held, nil)
	unlinkedFree := r.intent(t, "unlinked-free", 200)
	record(unlinkedFree, free, nil)
	unlinkedStoreHeld := r.intent(t, "unlinked-store-held", 200)
	record(unlinkedStoreHeld, free, idfixture.Store(11))
	nobody := r.intent(t, "nobody", 200)
	releaseAccount := r.f.holdSubject(t, preservation.Account(held))
	releaseStore := r.f.holdSubject(t, preservation.Store(idfixture.Store(11)))
	cases := []struct {
		name string
		id   uuid.UUID
		want bool
	}{
		{"有收件匣連結且帳號被保留", linkedHeld.UUID(), true},
		{"有收件匣連結且沒被保留", linkedFree.UUID(), false},
		{"有收件匣連結且店家被保留", linkedStoreHeld.UUID(), true},
		{"沒有收件匣且帳號被保留", unlinkedHeld.UUID(), true},
		{"沒有收件匣且沒被保留", unlinkedFree.UUID(), false},
		{"沒有收件匣且店家被保留", unlinkedStoreHeld.UUID(), true},
		{"沒有收件人", nobody.UUID(), false},
	}

	if _, err := r.svc.Sweep(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if got := r.exists(t, "intents", c.id); got != c.want {
			t.Errorf("%s：存在 = %v，預期 %v", c.name, got, c.want)
		}
	}
	releaseAccount()
	releaseStore()
	if _, err := r.svc.Sweep(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		if r.exists(t, "intents", c.id) {
			t.Errorf("%s：解除保全後要刪掉", c.name)
		}
	}
}

func (r *retentionFixture) processedThenDeletedFromInbox(t *testing.T, account ids.AccountID, audience, category, typ, key string, p any) {
	t.Helper()
	ctx := context.Background()
	for _, ch := range []string{"PUSH", "EMAIL"} {
		r.f.mustExec(t, `INSERT INTO notification.preference_overrides (account_id, audience, category, channel, enabled, updated_at) VALUES ($1, $2, $3, $4, false, $5) ON CONFLICT DO NOTHING`, account, audience, category, ch, epoch)
	}
	r.f.accept(t, typ, p)
	r.f.run(t)
	var items []ids.InboxItemID
	rows, err := r.f.db.Pool().Query(ctx, `SELECT l.inbox_item_id FROM notification.inbox_item_intents l JOIN notification.intents i ON i.id = l.intent_id WHERE i.idempotency_key = $1`, typ+":"+key)
	if err != nil {
		t.Fatal(err)
	}
	items, err = pgx.CollectRows(rows, pgx.RowTo[ids.InboxItemID])
	if err != nil || len(items) != 1 {
		t.Fatalf("收件匣列 = %v, %v", items, err)
	}
	if err := r.f.module.BatchDeleteInboxItems(ctx, account, items); err != nil {
		t.Fatal(err)
	}
	if n := r.f.count(t, `SELECT (SELECT count(*) FROM notification.inbox_item_intents l JOIN notification.intents i ON i.id = l.intent_id WHERE i.idempotency_key = $1)
		+ (SELECT count(*) FROM notification.deliveries d JOIN notification.intents i ON i.id = d.intent_id WHERE i.idempotency_key = $1)`, typ+":"+key); n != 0 {
		t.Fatalf("刪掉收件匣項目後不該還有連結或投遞紀錄：%d", n)
	}
	r.f.mustExec(t, `UPDATE notification.intents SET created_at = $2 WHERE idempotency_key = $1`, typ+":"+key, r.ago(200))
}

func (r *retentionFixture) intentsWithParams(t *testing.T, typ, key string) int {
	return r.f.count(t, `SELECT count(*) FROM notification.intents WHERE idempotency_key = $1 AND params <> '{}'::jsonb`, typ+":"+key)
}

func TestExpiryKeepsAHeldIntentAfterTheRecipientDeletedTheInboxItem(t *testing.T) {
	cases := []struct {
		name    string
		process func(t *testing.T, r *retentionFixture, account ids.AccountID) (typ string)
		subject func(account ids.AccountID) preservation.Subject
	}{
		{"帳號被保留", func(t *testing.T, r *retentionFixture, account ids.AccountID) string {
			r.processedThenDeletedFromInbox(t, account, "BUYER", "LIKE", "test_push", "gone", pushParams{AccountID: account, EventID: "gone"})
			return "test_push"
		}, preservation.Account},
		{"店家被保留", func(t *testing.T, r *retentionFixture, account ids.AccountID) string {
			r.processedThenDeletedFromInbox(t, account, "STORE", "ORDER", "test_store_note", "gone", storeNoteParams{AccountID: account, StoreID: idfixture.Store(11), EventID: "gone"})
			return "test_store_note"
		}, func(ids.AccountID) preservation.Subject { return preservation.Store(idfixture.Store(11)) }},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRetentionFixture(t)
			account := r.f.newAccount(t)
			typ := c.process(t, r, account)
			release := r.f.holdSubject(t, c.subject(account))

			if _, err := r.svc.Sweep(context.Background()); err != nil {
				t.Fatal(err)
			}
			if r.intentsWithParams(t, typ, "gone") != 1 {
				t.Fatal("保全中的意圖過期也不刪")
			}
			release()
			if _, err := r.svc.Sweep(context.Background()); err != nil {
				t.Fatal(err)
			}
			if r.intentsWithParams(t, typ, "gone") != 0 {
				t.Fatal("解除保全後要刪掉")
			}
		})
	}
}

func TestExpiryDeletesAnUnheldIntentAfterTheRecipientDeletedTheInboxItem(t *testing.T) {
	r := newRetentionFixture(t)
	account := r.f.newAccount(t)
	r.processedThenDeletedFromInbox(t, account, "BUYER", "LIKE", "test_push", "gone", pushParams{AccountID: account, EventID: "gone"})

	swept, err := r.svc.Sweep(context.Background())

	if err != nil || swept.Intents != 1 || r.intentsWithParams(t, "test_push", "gone") != 0 {
		t.Fatalf("Sweep = %+v, %v：沒有保全時照常過期刪除", swept, err)
	}
}

func TestErasureClearsTheRecipientOfAnIntentWhoseInboxItemWasDeleted(t *testing.T) {
	r := newRetentionFixture(t)
	ctx := context.Background()
	account := r.f.newAccount(t)
	r.processedThenDeletedFromInbox(t, account, "BUYER", "LIKE", "test_push", "gone", pushParams{AccountID: account, EventID: "gone"})
	if err := r.f.identity.DeleteAccount(ctx, account); err != nil {
		t.Fatal(err)
	}
	r.f.mustExec(t, `UPDATE identity.accounts SET erasable_at = deleted_at WHERE id = $1`, account)
	r.f.jobs.takePurges()
	args := purge.RecipientArgs{AccountID: account}

	if err := r.f.module.purge.Recipient(ctx, args); err != nil {
		t.Fatal(err)
	}

	if n := r.f.count(t, `SELECT count(*) FROM notification.intents WHERE idempotency_key = 'test_push:gone'
		AND params = '{}'::jsonb AND recipient_account_id IS NULL AND recipient_store_id IS NULL`); n != 1 {
		t.Fatalf("參數與收件人都要清空：%d", n)
	}
	if queued := departedSweep(t, r.f); len(queued) != 0 {
		t.Fatalf("清完之後又排了 %+v", queued)
	}
}

func departedPage(t *testing.T, f *fixture, c purge.DepartedCursor) *purge.DepartedCursor {
	t.Helper()
	next, err := f.module.purge.SweepDepartedPage(context.Background(), c)
	if err != nil {
		t.Fatal(err)
	}
	if next == nil {
		return nil
	}
	saved, err := json.Marshal(next)
	if err != nil {
		t.Fatal(err)
	}
	var restored purge.DepartedCursor
	if err := json.Unmarshal(saved, &restored); err != nil {
		t.Fatal(err)
	}
	return &restored
}

func departedSweep(t *testing.T, f *fixture) []purge.RecipientArgs {
	t.Helper()
	for c := departedPage(t, f, purge.DepartedCursor{}); c != nil; c = departedPage(t, f, *c) {
	}
	got := f.jobs.takePurges()
	slices.SortFunc(got, func(x, y purge.RecipientArgs) int {
		return cmp.Or(x.AccountID.Compare(y.AccountID), cmp.Compare(x.Audience, y.Audience), x.StoreID.Compare(y.StoreID))
	})
	return slices.Compact(got)
}

func TestDepartedSweepQueuesPurgesForRecipientsThatStillHoldData(t *testing.T) {
	f := setupIntake(t)
	ctx := context.Background()
	a, b, _ := seedRecipients(t, f)
	owner, err := sellerfixture.NewAccount(ctx, f.db, epoch)
	if err != nil {
		t.Fatal(err)
	}
	storeID, err := sellerfixture.ExposableStore(ctx, f.db, owner, epoch)
	if err != nil {
		t.Fatal(err)
	}
	f.accept(t, "test_store_note", storeNoteParams{AccountID: b, StoreID: storeID, EventID: "b-real-store-note"})
	f.run(t)
	f.jobs.takePurges()
	drain := func(want ...purge.RecipientArgs) {
		t.Helper()
		got := departedSweep(t, f)
		if !slices.Equal(got, want) {
			t.Fatalf("排出的清除 job = %+v，預期 %+v", got, want)
		}
		for _, args := range got {
			if err := f.module.purge.Recipient(ctx, args); err != nil {
				t.Fatal(err)
			}
		}
		if again := departedSweep(t, f); len(again) != 0 {
			t.Fatalf("清完之後又排了 %+v", again)
		}
	}

	drain()

	id, err := f.buyer.CurrentBuyerID(ctx, a)
	if err != nil {
		t.Fatal(err)
	}
	if err := f.buyer.BeginDeletion(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := f.buyer.CloseForDeletion(ctx, id); err != nil {
		t.Fatal(err)
	}
	f.mustExec(t, `WITH closure AS (INSERT INTO seller.store_closures (store_id, closed_at) VALUES ($1::uuid, $2::timestamptz) RETURNING store_id, closed_at),
		reason AS (INSERT INTO seller.store_closure_reasons (store_id, closed_at, kind, source_id, requested_at, cancel_unshipped_orders)
			SELECT store_id, closed_at, 'ACCOUNT_OWNER', '00000000-0000-0000-0000-000000000000', closed_at, FALSE FROM closure)
		UPDATE seller.stores SET status = 'CLOSED', current_closed_at = $2, description = NULL, prize = NULL, website_url = NULL, logo_key = NULL, logo_asset_id = NULL, cover_key = NULL, cover_asset_id = NULL, retired_at = $2 WHERE store_id = $1`, storeID, epoch)
	f.jobs.takePurges()
	drain(purge.RecipientArgs{AccountID: b, Audience: "STORE", StoreID: storeID})

	if err := f.identity.DeleteAccount(ctx, a); err != nil {
		t.Fatal(err)
	}
	f.jobs.takePurges()
	drain()
	f.mustExec(t, `UPDATE identity.accounts SET erasable_at = deleted_at WHERE id = $1`, a)
	drain(purge.RecipientArgs{AccountID: a})
}

func TestDepartedSweepResumesFromItsSavedCursorOntoTheNextPage(t *testing.T) {
	f := setupIntake(t)
	ctx := context.Background()
	gone, stays := f.newAccount(t), f.newAccount(t)
	f.mustExec(t, `INSERT INTO notification.preference_overrides (account_id, audience, category, channel, enabled, updated_at)
		SELECT ('00000000-0000-7000-800a-' || lpad(to_hex(n), 12, '0'))::uuid, 'BUYER', 'LIKE', 'PUSH', false, $1::timestamptz FROM generate_series(1000, 1499) n
		UNION ALL SELECT n, 'BUYER', 'LIKE', 'PUSH', false, $1::timestamptz FROM unnest(ARRAY[$2::uuid, $3::uuid]) n`, epoch, gone, stays)
	if err := f.identity.DeleteAccount(ctx, gone); err != nil {
		t.Fatal(err)
	}
	f.mustExec(t, `UPDATE identity.accounts SET erasable_at = deleted_at WHERE id = $1`, gone)
	f.jobs.takePurges()

	next := departedPage(t, f, purge.DepartedCursor{})
	if next == nil || next.Stores || next.AfterAccountID != idfixture.Account(1499) {
		t.Fatalf("第一頁的游標 = %+v", next)
	}
	if got := f.jobs.takePurges(); len(got) != 0 {
		t.Fatalf("第一頁排了 %+v", got)
	}
	departedPage(t, f, *next)
	if got, want := f.jobs.takePurges(), []purge.RecipientArgs{{AccountID: gone}}; !slices.Equal(got, want) {
		t.Fatalf("第二頁排了 %+v，預期 %+v", got, want)
	}
}

type heldIntent struct {
	f      *fixture
	intent ids.NotificationIntentID
	owner  ids.AccountID
	store  *ids.StoreID
}

func newHeldIntent(t *testing.T, store *ids.StoreID) *heldIntent {
	t.Helper()
	f := setupIntake(t)
	s := &heldIntent{f: f, intent: ids.New[ids.NotificationIntentID](uuid.NewV7), owner: f.newAccount(t), store: store}
	audience := "BUYER"
	if store != nil {
		audience = "STORE"
	}
	f.mustExec(t, `INSERT INTO notification.intents (id, type, idempotency_key, params, occurred_at, created_at, recipient_account_id, recipient_store_id) VALUES ($1, 'test_push', 'held', '{"x":1}', $2, $2, $3, $4)`, s.intent, epoch, s.owner, store)
	item := uuid.NewV7()
	f.mustExec(t, `INSERT INTO notification.inbox_items (id, account_id, audience, store_id, type, params, actor_account_ids, occurred_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, 'test_push', '{"x":1}', '{00000000-0000-7000-800a-000000000005}', $5, $5, $5)`, item, s.owner, audience, store, epoch)
	f.mustExec(t, `INSERT INTO notification.inbox_item_intents (intent_id, inbox_item_id) VALUES ($1, $2)`, s.intent, item)
	f.mustExec(t, `INSERT INTO notification.deliveries (id, intent_id, account_id, audience, store_id, channel, status, locale, sent_title, sent_body, sent_at, created_at, updated_at)
		VALUES ($1, $2, $3, $4, $5, 'PUSH', 'SENT', 'zh-TW', 't', 'b', $6, $6, $6)`, uuid.NewV7(), s.intent, s.owner, audience, store, epoch)
	return s
}

func (s *heldIntent) params(t *testing.T) int {
	return s.f.count(t, `SELECT count(*) FROM notification.intents WHERE id = $1 AND params <> '{}'::jsonb`, s.intent)
}

func (s *heldIntent) content(t *testing.T) int {
	return s.f.count(t, `SELECT (SELECT count(*) FROM notification.inbox_items WHERE account_id = $1 AND (params <> '{}'::jsonb OR actor_account_ids <> '{}'))
		+ (SELECT count(*) FROM notification.deliveries WHERE account_id = $1 AND sent_title IS NOT NULL)`, s.owner)
}

func heldIntentCases() []struct {
	name    string
	store   *ids.StoreID
	subject func(s *heldIntent) preservation.Subject
} {
	store := idfixture.Store(11)
	account := func(s *heldIntent) preservation.Subject { return preservation.Account(s.owner) }
	return []struct {
		name    string
		store   *ids.StoreID
		subject func(s *heldIntent) preservation.Subject
	}{
		{"買家收件人的帳號被保留", nil, account},
		{"店家收件人的店主帳號被保留", &store, account},
		{"店家收件人的店家被保留", &store, func(*heldIntent) preservation.Subject { return preservation.Store(idfixture.Store(11)) }},
	}
}

func TestIntentParamsStayWhileTheRecipientIsHeld(t *testing.T) {
	for _, c := range heldIntentCases() {
		t.Run(c.name, func(t *testing.T) {
			ctx := context.Background()
			s := newHeldIntent(t, c.store)
			if err := s.f.identity.DeleteAccount(ctx, s.owner); err != nil {
				t.Fatal(err)
			}
			s.f.mustExec(t, `UPDATE identity.accounts SET erasable_at = deleted_at WHERE id = $1`, s.owner)
			release := s.f.holdSubject(t, c.subject(s))
			args := purge.RecipientArgs{AccountID: s.owner}
			for range 2 {
				if err := s.f.module.purge.Recipient(ctx, args); err != nil {
					t.Fatal(err)
				}
				if s.params(t) != 1 || s.content(t) != 2 {
					t.Fatalf("收件人被保留時參數與內容都不清：參數 %d、內容 %d", s.params(t), s.content(t))
				}
			}
			release()
			s.f.jobs.takePurges()
			queued := departedSweep(t, s.f)
			if !slices.Equal(queued, []purge.RecipientArgs{args}) {
				t.Fatalf("解除後補清要找得到本人：%+v", queued)
			}
			if err := s.f.module.purge.Recipient(ctx, queued[0]); err != nil {
				t.Fatal(err)
			}
			if s.params(t) != 0 || s.content(t) != 0 || s.f.inboxCount(t, s.owner) != 0 {
				t.Fatalf("解除後要清掉：參數 %d、內容 %d、收件匣 %d", s.params(t), s.content(t), s.f.inboxCount(t, s.owner))
			}
			if again := departedSweep(t, s.f); len(again) != 0 {
				t.Fatalf("清完之後又排了 %+v", again)
			}
		})
	}
}

func TestIntentParamsAreClearedAtOnceWithoutAHold(t *testing.T) {
	s := newHeldIntent(t, nil)
	if err := s.f.module.purge.Recipient(context.Background(), purge.RecipientArgs{AccountID: s.owner}); err != nil {
		t.Fatal(err)
	}
	if s.params(t) != 0 || s.f.inboxCount(t, s.owner) != 0 {
		t.Fatalf("沒有保留時立即清：參數 %d、收件匣 %d", s.params(t), s.f.inboxCount(t, s.owner))
	}
}

func TestExpiryKeepsADeliveredIntentWhileItsRecipientIsHeld(t *testing.T) {
	for _, c := range heldIntentCases() {
		t.Run(c.name, func(t *testing.T) {
			ctx := context.Background()
			s := newHeldIntent(t, c.store)
			later := func() time.Time { return epoch.Add(200 * 24 * time.Hour) }
			svc := purge.New(purge.Deps{Logger: slog.New(slog.DiscardHandler), Preservation: preservation.New(preservation.Deps{DB: s.f.db, Now: later}), DB: s.f.db, Accounts: s.f.identity, Jobs: s.f.jobs, Now: later, StoreAccounts: partyfixture.Each(noBuyerAccount, func(context.Context, ids.StoreID) (ids.AccountID, error) { return s.owner, nil }).Stores})
			release := s.f.holdSubject(t, c.subject(s))
			if _, err := svc.Sweep(ctx); err != nil {
				t.Fatal(err)
			}
			if s.params(t) != 1 {
				t.Fatal("收件人被保留時到期也不刪意圖")
			}
			release()
			if _, err := svc.Sweep(ctx); err != nil {
				t.Fatal(err)
			}
			if s.params(t) != 0 {
				t.Fatal("解除後到期清除要刪掉意圖")
			}
		})
	}
}

func TestRetentionSweepCountsNothingWhenTheRerunFindsTheRowsGone(t *testing.T) {
	r := newRetentionFixture(t)
	ctx := context.Background()
	r.inbox(t, 200)
	testdb.BetweenAttempts(t, r.f.db, "notification.inbox_items", "40001", func() {
		if _, err := r.f.db.Conn(ctx).Exec(ctx, "DELETE FROM notification.inbox_items"); err != nil {
			t.Error(err)
		}
	})

	swept, err := r.svc.Sweep(ctx)

	if err != nil || swept != (purge.Swept{}) {
		t.Fatalf("Sweep = %+v, %v：沒有 commit 的那次不得算進筆數", swept, err)
	}
}

func TestPurgingAStoreIntentWaitsForAHoldOnTheStoreBeingPlaced(t *testing.T) {
	store := idfixture.Store(11)
	s := newHeldIntent(t, &store)
	registry := preservation.New(preservation.Deps{DB: s.f.db, Now: time.Now})
	waited := testdb.WaitsBehind(t, s.f.db, func(ctx context.Context) error {
		return registry.PlaceSubject(ctx, preservation.Store(store), preservation.Holder{Kind: preservation.HolderAuthorityOrder, ID: uuid.NewV7()}, preservation.Indefinite())
	}, func(ctx context.Context) error {
		return s.f.module.purge.Recipient(ctx, purge.RecipientArgs{AccountID: s.owner})
	})
	if !waited || s.params(t) != 1 {
		t.Fatalf("清除要等正在登記的保留並留住參數：waited=%v params=%d", waited, s.params(t))
	}
}

func TestPurgeKeepsTheInboxRowOfAnIntentWrittenAfterTheIntentStep(t *testing.T) {
	ctx := context.Background()
	s := newHeldIntent(t, nil)
	s.f.mustExec(t, `CREATE FUNCTION notification.test_late_intent() RETURNS trigger LANGUAGE plpgsql AS $f$
	BEGIN
		INSERT INTO notification.intents (id, type, idempotency_key, params, occurred_at, created_at, recipient_account_id)
		VALUES (uuidv7(), OLD.type, 'late', '{"x":2}', OLD.occurred_at, OLD.created_at, OLD.recipient_account_id);
		INSERT INTO notification.inbox_item_intents (intent_id, inbox_item_id)
		SELECT i.id, l.inbox_item_id FROM notification.intents i, notification.inbox_item_intents l WHERE i.idempotency_key = 'late' AND l.intent_id = OLD.id;
		RETURN NULL;
	END $f$`)
	s.f.mustExec(t, `CREATE TRIGGER test_late_intent AFTER UPDATE ON notification.intents FOR EACH ROW WHEN (OLD.idempotency_key = 'held') EXECUTE FUNCTION notification.test_late_intent()`)
	args := purge.RecipientArgs{AccountID: s.owner}

	if err := s.f.module.purge.Recipient(ctx, args); err != nil {
		t.Fatal(err)
	}
	if s.f.inboxCount(t, s.owner) != 1 || s.content(t) != 0 {
		t.Fatalf("還連著未清參數的收件匣列只清內容：收件匣 %d、內容 %d", s.f.inboxCount(t, s.owner), s.content(t))
	}
	if err := s.f.module.purge.Recipient(ctx, args); err != nil {
		t.Fatal(err)
	}
	if n := s.f.count(t, `SELECT count(*) FROM notification.intents WHERE params <> '{}'::jsonb`); n != 0 || s.f.inboxCount(t, s.owner) != 0 {
		t.Fatalf("下一次清除要清掉：參數 %d、收件匣 %d", n, s.f.inboxCount(t, s.owner))
	}
}

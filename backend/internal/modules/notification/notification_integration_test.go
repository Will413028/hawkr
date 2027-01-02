//go:build integration

package notification

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

func setup(t *testing.T) *db.DB {
	t.Helper()
	return pg.NewDB(t, testdb.Migrations(migrate.Module{Name: "notification", Dir: Migrations()}))
}

var epoch = time.Date(2026, 11, 23, 0, 0, 0, 0, time.UTC)

func exec(t *testing.T, d *db.DB, sql string, args ...any) error {
	t.Helper()
	_, err := d.Pool().Exec(context.Background(), sql, args...)
	return err
}

func mustExec(t *testing.T, d *db.DB, sql string, args ...any) {
	t.Helper()
	if err := exec(t, d, sql, args...); err != nil {
		t.Fatal(err)
	}
}

func wantConstraint(t *testing.T, err error, code, name string) {
	t.Helper()
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) || pgErr.Code != code || pgErr.ConstraintName != name {
		t.Fatalf("預期違反 %s（%s），實際：%v", name, code, err)
	}
}

func newIntent(t *testing.T, d *db.DB, key string) uuid.UUID {
	t.Helper()
	id := uuid.NewV7()
	mustExec(t, d, `INSERT INTO notification.intents (id, type, idempotency_key, params, occurred_at, created_at) VALUES ($1, 'buyer_measure_issued', $2, '{}', $3, $3)`, id, key, epoch)
	return id
}

func TestIntentIdempotencyKeyIsUnique(t *testing.T) {
	t.Parallel()
	d := setup(t)
	newIntent(t, d, "buyer_measure_issued:x")
	err := exec(t, d, `INSERT INTO notification.intents (id, type, idempotency_key, params, occurred_at, created_at) VALUES ($1, 'buyer_measure_issued', 'buyer_measure_issued:x', '{}', $2, $2)`, uuid.NewV7(), epoch)
	wantConstraint(t, err, "23505", "intents_idempotency_key_key")
}

func TestDeliveryIsUniquePerIntentRecipientAndChannel(t *testing.T) {
	t.Parallel()
	d := setup(t)
	intent := newIntent(t, d, "k")
	insert := func(channel string) error {
		return exec(t, d, `INSERT INTO notification.deliveries (id, intent_id, account_id, audience, channel, status, created_at, updated_at)
			VALUES ($1, $2, '00000000-0000-7000-800a-000000000007', 'BUYER', $3, 'PENDING', $4, $4)`, uuid.NewV7(), intent, channel, epoch)
	}
	if err := insert("EMAIL"); err != nil {
		t.Fatal(err)
	}
	if err := insert("PUSH"); err != nil {
		t.Fatal(err)
	}
	wantConstraint(t, insert("EMAIL"), "23505", "deliveries_recipient_channel_key")
	wantConstraint(t, insert("INBOX"), "23514", "deliveries_channel_check")
}

func TestRecipientShapeIsEnforced(t *testing.T) {
	t.Parallel()
	d := setup(t)
	insert := func(audience string, storeID *ids.StoreID) error {
		return exec(t, d, `INSERT INTO notification.inbox_items (id, account_id, audience, store_id, type, params, occurred_at, created_at, updated_at)
			VALUES ($1, '00000000-0000-7000-800a-000000000007', $2, $3, 'buyer_measure_issued', '{}', $4, $4, $4)`, uuid.NewV7(), audience, storeID, epoch)
	}
	store := idfixture.Store(9)
	if err := insert("BUYER", nil); err != nil {
		t.Fatal(err)
	}
	if err := insert("STORE", &store); err != nil {
		t.Fatal(err)
	}
	wantConstraint(t, insert("BUYER", &store), "23514", "inbox_items_store_check")
	wantConstraint(t, insert("STORE", nil), "23514", "inbox_items_store_check")
	wantConstraint(t, insert("SELLER", &store), "23514", "inbox_items_audience_check")
}

func TestUnreadAggregationKeyIsUniquePerRecipient(t *testing.T) {
	t.Parallel()
	d := setup(t)
	insert := func(account ids.AccountID) error {
		return exec(t, d, `INSERT INTO notification.inbox_items (id, account_id, audience, type, params, aggregation_key, occurred_at, created_at, updated_at)
			VALUES ($1, $2, 'BUYER', 'buyer_measure_issued', '{}', 'like:1', $3, $3, $3)`, uuid.NewV7(), account, epoch)
	}
	if err := insert(idfixture.Account(7)); err != nil {
		t.Fatal(err)
	}
	if err := insert(idfixture.Account(8)); err != nil {
		t.Fatalf("不同收件人不互相影響：%v", err)
	}
	wantConstraint(t, insert(idfixture.Account(7)), "23505", "inbox_items_unread_aggregation")
	mustExec(t, d, `UPDATE notification.inbox_items SET read_at = $1 WHERE account_id = '00000000-0000-7000-800a-000000000007'`, epoch)
	if err := insert(idfixture.Account(7)); err != nil {
		t.Fatalf("已讀之後可以另開一列：%v", err)
	}
}

func TestDeviceTokenIsBoundToOneAccount(t *testing.T) {
	t.Parallel()
	d := setup(t)
	mustExec(t, d, `INSERT INTO notification.device_tokens (token, account_id, app, last_registered_at) VALUES ('t1', '00000000-0000-7000-800a-000000000007', 'BUYER', $1)`, epoch)
	wantConstraint(t, exec(t, d, `INSERT INTO notification.device_tokens (token, account_id, app, last_registered_at) VALUES ('t1', '00000000-0000-7000-800a-000000000008', 'BUYER', $1)`, epoch), "23505", "device_tokens_pkey")
	wantConstraint(t, exec(t, d, `INSERT INTO notification.device_tokens (token, account_id, app, last_registered_at) VALUES ('t2', '00000000-0000-7000-800a-000000000007', 'WEB', $1)`, epoch), "23514", "device_tokens_app_check")
}

func TestIntentLinksFollowEitherSideButNeverDeleteTheInboxItem(t *testing.T) {
	t.Parallel()
	d := setup(t)
	intent := newIntent(t, d, "k")
	item := uuid.NewV7()
	mustExec(t, d, `INSERT INTO notification.inbox_items (id, account_id, audience, type, params, aggregation_key, occurred_at, created_at, updated_at)
		VALUES ($1, '00000000-0000-7000-800a-000000000007', 'BUYER', 'buyer_measure_issued', '{}', 'like:1', $2, $2, $2)`, item, epoch)
	mustExec(t, d, `INSERT INTO notification.inbox_item_intents (intent_id, inbox_item_id) VALUES ($1, $2)`, intent, item)
	wantConstraint(t, exec(t, d, `INSERT INTO notification.inbox_item_intents (intent_id, inbox_item_id) VALUES ($1, $2)`, intent, item), "23505", "inbox_item_intents_pkey")

	count := func(q string, args ...any) int {
		var n int
		if err := d.Pool().QueryRow(context.Background(), q, args...).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	mustExec(t, d, `DELETE FROM notification.intents WHERE id = $1`, intent)
	if count(`SELECT count(*) FROM notification.inbox_items WHERE id = $1`, item) != 1 || count(`SELECT count(*) FROM notification.inbox_item_intents`) != 0 {
		t.Fatal("意圖被清除後，收件匣列要留著、連結要刪掉")
	}
	intent2 := newIntent(t, d, "k2")
	mustExec(t, d, `INSERT INTO notification.inbox_item_intents (intent_id, inbox_item_id) VALUES ($1, $2)`, intent2, item)
	mustExec(t, d, `DELETE FROM notification.inbox_items WHERE id = $1`, item)
	if count(`SELECT count(*) FROM notification.inbox_item_intents`) != 0 || count(`SELECT count(*) FROM notification.intents WHERE id = $1`, intent2) != 1 {
		t.Fatal("收件匣列被清除後，連結要刪掉、意圖要留著")
	}
}

func TestTwoStoresOfOneAccountAreSeparateRecipients(t *testing.T) {
	t.Parallel()
	d := setup(t)
	intent := newIntent(t, d, "k")
	insertItem := func(store ids.StoreID) error {
		return exec(t, d, `INSERT INTO notification.inbox_items (id, account_id, audience, store_id, type, params, aggregation_key, occurred_at, created_at, updated_at)
			VALUES ($1, '00000000-0000-7000-800a-000000000007', 'STORE', $2, 'buyer_measure_issued', '{}', 'follow:1', $3, $3, $3)`, uuid.NewV7(), store, epoch)
	}
	if err := insertItem(idfixture.Store(9)); err != nil {
		t.Fatal(err)
	}
	if err := insertItem(idfixture.Store(10)); err != nil {
		t.Fatalf("同帳號的另一間店是另一個收件人：%v", err)
	}
	wantConstraint(t, insertItem(idfixture.Store(9)), "23505", "inbox_items_unread_aggregation")

	insertDelivery := func(audience string, store *ids.StoreID) error {
		return exec(t, d, `INSERT INTO notification.deliveries (id, intent_id, account_id, audience, store_id, channel, status, created_at, updated_at)
			VALUES ($1, $2, '00000000-0000-7000-800a-000000000007', $3, $4, 'PUSH', 'PENDING', $5, $5)`, uuid.NewV7(), intent, audience, store, epoch)
	}
	s9, s10 := idfixture.Store(9), idfixture.Store(10)
	if err := insertDelivery("STORE", &s9); err != nil {
		t.Fatal(err)
	}
	if err := insertDelivery("STORE", &s10); err != nil {
		t.Fatalf("同帳號的另一間店各有自己的投遞列：%v", err)
	}
	wantConstraint(t, insertDelivery("STORE", &s9), "23505", "deliveries_recipient_channel_key")
	if err := insertDelivery("BUYER", nil); err != nil {
		t.Fatal(err)
	}
	wantConstraint(t, insertDelivery("BUYER", nil), "23505", "deliveries_recipient_channel_key")
}

func TestBuyerAndStoreIdentitiesOfOneAccountDoNotCollide(t *testing.T) {
	t.Parallel()
	d := setup(t)
	mustExec(t, d, `INSERT INTO notification.inbox_items (id, account_id, audience, type, params, aggregation_key, occurred_at, created_at, updated_at)
		VALUES ($1, '00000000-0000-7000-800a-000000000007', 'BUYER', 'buyer_measure_issued', '{}', 'k:1', $2, $2, $2)`, uuid.NewV7(), epoch)
	mustExec(t, d, `INSERT INTO notification.inbox_items (id, account_id, audience, store_id, type, params, aggregation_key, occurred_at, created_at, updated_at)
		VALUES ($1, '00000000-0000-7000-800a-000000000007', 'STORE', '00000000-0000-7000-800c-000000000009', 'buyer_measure_issued', '{}', 'k:1', $2, $2, $2)`, uuid.NewV7(), epoch)
}

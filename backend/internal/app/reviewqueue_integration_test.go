//go:build integration

package app

import (
	"context"
	"crypto/sha256"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"github.com/jackc/pgx/v5"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/payment"
	"github.com/Will413028/hawkr/backend/internal/modules/reviewqueue"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/db"
	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/sellerfixture"
	"github.com/Will413028/hawkr/backend/internal/testkit/shippingfixture"
)

func newReviewQueueFixture(t *testing.T) (*db.DB, *reviewqueue.Module) {
	t.Helper()
	d := pg.NewDB(t, testdb.Migrations(migrations()...))
	return d, reviewqueue.New(reviewqueue.Deps{DB: d})
}

var reviewQueueReporterSeq atomic.Int64

var reviewQueueBase = time.Date(2026, 10, 1, 4, 0, 0, 0, time.UTC)

func reviewQueueMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func reviewQueueSeedStore(t *testing.T, d *db.DB, n int, name string) ids.StoreID {
	t.Helper()
	ctx := context.Background()
	accountID, err := sellerfixture.NewAccount(ctx, d, reviewQueueBase)
	reviewQueueMust(t, err)
	id, err := sellerfixture.ExposableStoreNamed(ctx, d, accountID, reviewQueueBase, name+fmt.Sprint(n), shippingfixture.DefaultProfile(d, func() time.Time { return reviewQueueBase }))
	reviewQueueMust(t, err)
	return id
}

func reviewQueueSeedDeadlineCase(t *testing.T, d *db.DB, storeID ids.StoreID, limit time.Duration, opened time.Time) {
	t.Helper()
	ctx := context.Background()
	_, err := d.Conn(ctx).Exec(ctx, `INSERT INTO moderation.cases (id, target_kind, content_id, subject_store_id, severity, due_at, opened_at)
		VALUES ($1, 'POST', $2, $3, 'HIGH', $4, $5)`, uuid.NewV7(), uuid.NewV7(), storeID, opened.Add(limit), opened)
	reviewQueueMust(t, err)
}

func reviewQueueSeedOrder(t *testing.T, d *db.DB, no int, received, due time.Time) uuid.UUID {
	t.Helper()
	ctx := context.Background()
	accountID, err := sellerfixture.NewAccount(ctx, d, received)
	reviewQueueMust(t, err)
	module := moderationAt(t, d, func() time.Time { return received })
	result, err := module.CreateAuthorityOrder(ctx, moderation.CreateAuthorityOrderInput{
		AdminID: idfixture.Admin(1), Action: "/test/CreateAuthorityOrder", Agency: "測試機關", DocumentNo: fmt.Sprintf("測字第%d號", no), ReceivedAt: received,
		Kind: moderation.AuthorityOther, Summary: "測試", Targets: []moderation.AuthorityTargetInput{{AccountID: accountID}}, DueAt: &due,
	})
	reviewQueueMust(t, err)
	return result.Order.ID.UUID()
}

func reviewQueueWorld(t *testing.T, d *db.DB) {
	t.Helper()
	store := reviewQueueSeedStore(t, d, 1, "範例小農")
	other := reviewQueueSeedStore(t, d, 2, "晴空果園")
	T := reviewQueueBase
	for range 4 {
		reviewQueueSeedDeadlineCase(t, d, store, 72*time.Hour, T)
		reviewQueueSeedOrder(t, d, int(T.Unix()), T, T.Add(72*time.Hour))
	}
	for range 3 {
		reviewQueueSeedDeadlineCase(t, d, other, 72*time.Hour, T)
	}
	reviewQueueSeedDeadlineCase(t, d, store, 72*time.Hour, T.Add(time.Hour))
	reviewQueueSeedDeadlineCase(t, d, other, 4*time.Hour, T.Add(68*time.Hour))
	reviewQueueSeedDeadlineCase(t, d, other, 4*time.Hour, T.Add(68*time.Hour))
	reviewQueueSeedDeadlineCase(t, d, store, 4*time.Hour, T.Add(2*time.Hour))
	reviewQueueSeedOrder(t, d, 100, T.Add(-24*time.Hour), T.Add(6*time.Hour))
	reviewQueueSeedOrder(t, d, 101, T.Add(2*time.Hour), T.Add(6*time.Hour))
	reviewQueueSeedOrder(t, d, 102, T.Add(2*time.Hour), T.Add(6*time.Hour))
	reviewQueueSeedOrder(t, d, 103, T.Add(100*time.Hour), T.Add(240*time.Hour))
	reviewQueueSeedDeadlineCase(t, d, store, 72*time.Hour, T.Add(500*time.Hour))
}

func reviewQueueReference(t *testing.T, d *db.DB, now time.Time) []reviewqueue.Item {
	t.Helper()
	ctx := context.Background()
	rows, err := d.Conn(ctx).Query(ctx, `SELECT kind, item_id, store_id, store_name, start_at, due_at
		FROM (SELECT kind, item_id, store_id, store_name, start_at, due_at FROM seller.pub_review_items($1::timestamptz)
		UNION ALL SELECT kind, item_id, store_id, NULL::text, start_at, due_at FROM moderation.pub_review_items($1::timestamptz)) v`, now)
	reviewQueueMust(t, err)
	defer rows.Close()
	var out []reviewqueue.Item
	for rows.Next() {
		var (
			kind, id string
			store    *ids.StoreID
			name     *string
			it       reviewqueue.Item
		)
		reviewQueueMust(t, rows.Scan(&kind, &id, &store, &name, &it.Start, &it.Due))
		it.Kind, it.ItemID, it.StoreID = reviewqueue.Kind(kind), id, store
		if name != nil {
			it.StoreName = *name
		}
		out = append(out, it)
	}
	reviewQueueMust(t, rows.Err())
	slices.SortFunc(out, func(a, b reviewqueue.Item) int {
		return reviewQueueCmpAll(a.Due.Compare(b.Due), a.Start.Compare(b.Start), strings.Compare(string(a.Kind), string(b.Kind)), strings.Compare(a.ItemID, b.ItemID))
	})
	return out
}

func reviewQueueCmpAll(cs ...int) int {
	for _, c := range cs {
		if c != 0 {
			return c
		}
	}
	return 0
}

func reviewQueueIdent(items []reviewqueue.Item) []string {
	out := make([]string, len(items))
	for i, it := range items {
		out[i] = fmt.Sprintf("%s|%s|%s|%s", it.Due.UTC().Format(time.RFC3339Nano), it.Start.UTC().Format(time.RFC3339Nano), it.Kind, it.ItemID)
	}
	return out
}

func reviewQueuePageAll(t *testing.T, m *reviewqueue.Module, now time.Time, kinds []reviewqueue.Kind, size int32) ([]reviewqueue.Item, int) {
	t.Helper()
	var (
		all   []reviewqueue.Item
		after *reviewqueue.Cursor
		pages int
	)
	for {
		page, err := m.List(context.Background(), now, kinds, after, size)
		reviewQueueMust(t, err)
		pages++
		if pages > 1000 {
			t.Fatal("翻頁沒有結束")
		}
		all = append(all, page...)
		if int32(len(page)) < size {
			return all, pages
		}
		c := reviewqueue.CursorOf(page[len(page)-1])
		after = &c
	}
}

func TestListPagesWithoutGapsOrDuplicates(t *testing.T) {
	t.Parallel()
	d, m := newReviewQueueFixture(t)
	reviewQueueWorld(t, d)
	now := reviewQueueBase.Add(24 * time.Hour)
	want := reviewQueueReference(t, d, now)
	if len(want) < 20 {
		t.Fatalf("資料集只有 %d 列，翻頁的測試沒有意義", len(want))
	}
	kindsSeen := map[reviewqueue.Kind]bool{}
	ties := 0
	for i, it := range want {
		kindsSeen[it.Kind] = true
		if i > 0 && want[i-1].Due.Equal(it.Due) && want[i-1].Start.Equal(it.Start) {
			ties++
		}
	}
	if len(kindsSeen) < 2 || ties < 5 {
		t.Fatalf("資料集沒有跨種類或沒有 (期限, 開始) 都相同的列：種類 %d、相同 %d", len(kindsSeen), ties)
	}
	for _, size := range []int32{1, 2, 3, 7} {
		got, pages := reviewQueuePageAll(t, m, now, reviewqueue.Kinds(), size)
		if !slices.Equal(reviewQueueIdent(got), reviewQueueIdent(want)) {
			t.Errorf("每頁 %d：逐頁讀完的序列與全序不同\n got: %v\nwant: %v", size, reviewQueueIdent(got), reviewQueueIdent(want))
		}
		if wantPages := len(want)/int(size) + 1; pages != wantPages {
			t.Errorf("每頁 %d：%d 頁，預期 %d 頁", size, pages, wantPages)
		}
	}
	all, err := m.List(context.Background(), now, reviewqueue.Kinds(), nil, int32(len(want)))
	reviewQueueMust(t, err)
	if !slices.Equal(reviewQueueIdent(all), reviewQueueIdent(want)) {
		t.Errorf("一次讀完的序列與全序不同")
	}
	for i := range all {
		if all[i].StoreName != want[i].StoreName || (all[i].StoreID == nil) != (want[i].StoreID == nil) || (all[i].StoreID != nil && *all[i].StoreID != *want[i].StoreID) {
			t.Errorf("第 %d 列的店家 %v/%q，來源 %v/%q", i, all[i].StoreID, all[i].StoreName, want[i].StoreID, want[i].StoreName)
		}
	}
}

func TestListFiltersByKinds(t *testing.T) {
	t.Parallel()
	d, m := newReviewQueueFixture(t)
	reviewQueueWorld(t, d)
	now := reviewQueueBase.Add(24 * time.Hour)
	want := reviewQueueReference(t, d, now)
	ctx := context.Background()
	for _, k := range reviewqueue.Kinds() {
		var wantKind []reviewqueue.Item
		for _, it := range want {
			if it.Kind == k {
				wantKind = append(wantKind, it)
			}
		}
		got, pages := reviewQueuePageAll(t, m, now, []reviewqueue.Kind{k}, 3)
		if !slices.Equal(reviewQueueIdent(got), reviewQueueIdent(wantKind)) {
			t.Errorf("%s：篩選的序列與全部裡那一種不同（%d 頁）\n got: %v\nwant: %v", k, pages, reviewQueueIdent(got), reviewQueueIdent(wantKind))
		}
	}
	both, err := m.List(ctx, now, []reviewqueue.Kind{reviewqueue.ModerationCase, reviewqueue.AuthorityOrder}, nil, 1000)
	reviewQueueMust(t, err)
	if len(both) != len(want) {
		t.Errorf("兩種合起來 %d 列，這份資料集只有這兩種，預期 %d 列", len(both), len(want))
	}
	none, err := m.List(ctx, now, nil, nil, 10)
	reviewQueueMust(t, err)
	if len(none) != 0 {
		t.Errorf("空的 kinds 回了 %d 列", len(none))
	}
}

func TestListRejectsInvalidInput(t *testing.T) {
	t.Parallel()
	_, m := newReviewQueueFixture(t)
	ctx := context.Background()
	good := reviewqueue.Cursor{Due: reviewQueueBase, Start: reviewQueueBase, Kind: reviewqueue.ModerationCase, ID: "x"}
	for name, call := range map[string]func() error{
		"limit 0":  func() error { _, err := m.List(ctx, reviewQueueBase, reviewqueue.Kinds(), nil, 0); return err },
		"limit 負數": func() error { _, err := m.List(ctx, reviewQueueBase, reviewqueue.Kinds(), nil, -1); return err },
		"空字串的種類":   func() error { _, err := m.List(ctx, reviewQueueBase, []reviewqueue.Kind{""}, nil, 10); return err },
		"未知的種類":    func() error { _, err := m.List(ctx, reviewQueueBase, []reviewqueue.Kind{"BOGUS"}, nil, 10); return err },
		"游標沒有時間": func() error {
			c := good
			c.Due = time.Time{}
			_, err := m.List(ctx, reviewQueueBase, reviewqueue.Kinds(), &c, 10)
			return err
		},
		"游標的種類空": func() error {
			c := good
			c.Kind = ""
			_, err := m.List(ctx, reviewQueueBase, reviewqueue.Kinds(), &c, 10)
			return err
		},
		"游標的 ID 空": func() error {
			c := good
			c.ID = ""
			_, err := m.List(ctx, reviewQueueBase, reviewqueue.Kinds(), &c, 10)
			return err
		},
		"游標的時間不是 µs": func() error {
			c := good
			c.Start = reviewQueueBase.Add(1)
			_, err := m.List(ctx, reviewQueueBase, reviewqueue.Kinds(), &c, 10)
			return err
		},
	} {
		if err := call(); err == nil {
			t.Errorf("%s：沒有回錯", name)
		}
	}
	if _, err := m.List(ctx, reviewQueueBase, reviewqueue.Kinds(), &good, 10); err != nil {
		t.Errorf("有效的游標被拒絕：%v", err)
	}
}

func TestKindsMatchTheSource(t *testing.T) {
	t.Parallel()
	d, _ := newReviewQueueFixture(t)
	ctx := context.Background()
	fns := []string{
		"moderation.review_case_inquiry_overdue", "moderation.review_authority_order",
		"moderation.review_authority_target_notice", "moderation.review_measure_appeal", "moderation.review_measure_lift_request", "moderation.review_measure_review",
		"seller.review_kyc_application", "moderation.review_content_match", "payment.pub_review_items", "moderation.review_moderation_case",
	}
	var sourceKinds []string
	for _, fn := range fns {
		var def string
		reviewQueueMust(t, d.Conn(ctx).QueryRow(ctx, `SELECT pg_get_functiondef(($1||'(timestamptz)')::regprocedure)`, fn).Scan(&def))
		rest, found := def, 0
		for {
			i := strings.Index(rest, "SELECT '")
			if i < 0 {
				break
			}
			j := strings.Index(rest[i+8:], "'")
			if j < 0 {
				t.Fatalf("%s：讀不到 kind 字面值", fn)
			}
			sourceKinds = append(sourceKinds, rest[i+8:i+8+j])
			found++
			rest = rest[i+8+j:]
			if fn != "payment.pub_review_items" {
				break
			}
		}
		if found == 0 {
			t.Fatalf("%s：讀不到 kind 字面值", fn)
		}
	}
	composed, err := os.ReadFile("../modules/reviewqueue/db/queries/items.sql")
	reviewQueueMust(t, err)
	for _, m := range regexp.MustCompile(`SELECT '([A-Z_]+)'::text`).FindAllStringSubmatch(string(composed), -1) {
		sourceKinds = append(sourceKinds, m[1])
	}
	slices.Sort(sourceKinds)
	var known []string
	for _, k := range reviewqueue.Kinds() {
		known = append(known, string(k))
	}
	slices.Sort(known)
	if !slices.Equal(sourceKinds, known) {
		t.Errorf("seller、payment 與 moderation 的函式發布的 kind %v，模組認得的 %v", sourceKinds, known)
	}
}

func newReviewQueueICUFixture(t *testing.T) (*db.DB, *reviewqueue.Module) {
	t.Helper()
	ctx := context.Background()
	adminURL := pg.NewURL(t)
	admin, err := pgx.Connect(ctx, adminURL)
	reviewQueueMust(t, err)
	t.Cleanup(func() { _ = admin.Close(context.WithoutCancel(ctx)) })
	name := fmt.Sprintf("icu_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, `CREATE DATABASE `+name+` TEMPLATE template0 ENCODING 'UTF8' LOCALE_PROVIDER icu ICU_LOCALE 'en-US'`); err != nil {
		t.Skipf("這個 Postgres 不能建立 ICU 預設 collation 的 database：%v", err)
	}
	t.Cleanup(func() {
		_, _ = admin.Exec(context.WithoutCancel(ctx), `DROP DATABASE `+name+` WITH (FORCE)`)
	})
	u, err := url.Parse(adminURL)
	reviewQueueMust(t, err)
	u.Path = "/" + name
	d, err := db.Open(ctx, db.Config{URL: u.String(), MaxConns: 5, ConnectRetryBudget: 10 * time.Second})
	reviewQueueMust(t, err)
	t.Cleanup(d.Close)
	reviewQueueMust(t, migrate.Apply(ctx, d, []migrate.Module{{Name: "seller", Dir: seller.Migrations()}, {Name: "payment", Dir: payment.Migrations()}, {Name: "moderation", Dir: moderation.Migrations()}}))
	return d, reviewqueue.New(reviewqueue.Deps{DB: d})
}

func TestOrderingIsBytewiseNotLocale(t *testing.T) {
	t.Parallel()
	d, m := newReviewQueueICUFixture(t)
	ctx := context.Background()
	_, err := d.Conn(ctx).Exec(ctx, `
		CREATE OR REPLACE FUNCTION seller.pub_review_items(at TIMESTAMPTZ) RETURNS SETOF seller.pub_review_item
		LANGUAGE sql STABLE
		BEGIN ATOMIC
		    SELECT 'KYC_APPLICATION'::text, v.id::text, NULL::uuid, NULL::uuid, NULL::uuid, NULL::uuid, NULL::smallint, NULL::uuid,
		           NULL::uuid, NULL::uuid, NULL::uuid, NULL::uuid, NULL::uuid, NULL::text, at, at
		    FROM (VALUES ('B'), ('a'), ('A'), ('b'), ('a-1'), ('a/1'), ('ab'), ('Ab'), ('_x'), ('1')) AS v(id);
		END`)
	reviewQueueMust(t, err)
	var locale, bytewise []string
	for _, q := range []struct {
		dst   *[]string
		order string
	}{{&locale, `ORDER BY item_id`}, {&bytewise, `ORDER BY item_id COLLATE "C"`}} {
		rows, err := d.Conn(ctx).Query(ctx, `SELECT item_id FROM seller.pub_review_items($1::timestamptz) `+q.order, reviewQueueBase)
		reviewQueueMust(t, err)
		for rows.Next() {
			var s string
			reviewQueueMust(t, rows.Scan(&s))
			*q.dst = append(*q.dst, s)
		}
		reviewQueueMust(t, rows.Err())
	}
	if slices.Equal(locale, bytewise) {
		t.Fatalf("語言排序與位元組順序相同（%v），測試沒有鑑別力", locale)
	}
	want := slices.Clone(bytewise)
	slices.Sort(want)
	if !slices.Equal(bytewise, want) {
		t.Fatalf("COLLATE \"C\" 的順序 %v 不是位元組順序 %v", bytewise, want)
	}
	for _, size := range []int32{1, 2, 3, 7} {
		got, _ := reviewQueuePageAll(t, m, reviewQueueBase, []reviewqueue.Kind{reviewqueue.KYCApplication}, size)
		ids := make([]string, len(got))
		for i, it := range got {
			ids[i] = it.ItemID
		}
		if !slices.Equal(ids, want) {
			t.Errorf("每頁 %d：逐頁讀完 %v，位元組順序 %v", size, ids, want)
		}
	}
}

func TestPaymentItemsAreMergedIntoTheQueue(t *testing.T) {
	t.Parallel()
	d, m := newReviewQueueFixture(t)
	ctx := context.Background()
	_, err := d.Conn(ctx).Exec(ctx, `INSERT INTO payment.accounts (store_id, owner_account_id, provider, requirement_collection, create_failed_at, created_at, updated_at)
		VALUES ('00000000-0000-7000-800c-00000000002a', '00000000-0000-7000-800a-00000000002a', 'fake', 'PROVIDER', $1, $1, $1)`, reviewQueueBase)
	reviewQueueMust(t, err)
	items, err := m.List(ctx, reviewQueueBase.Add(time.Hour), reviewqueue.Kinds(), nil, 10)
	reviewQueueMust(t, err)
	if len(items) != 1 || items[0].Kind != reviewqueue.PaymentAccountCreateFailed || items[0].ItemID != idfixture.Store(42).String() || items[0].StoreID == nil || *items[0].StoreID != idfixture.Store(42) ||
		items[0].StoreName != "" || !items[0].Due.Equal(reviewQueueBase.Add(24*time.Hour)) {
		t.Fatalf("items=%+v", items)
	}
}

func TestPaymentPurgeStuckItemsAreMergedIntoTheQueue(t *testing.T) {
	t.Parallel()
	d, m := newReviewQueueFixture(t)
	ctx := context.Background()
	_, err := d.Conn(ctx).Exec(ctx, `INSERT INTO payment.accounts (store_id, owner_account_id, provider, requirement_collection, create_called_at, purge_pending_at, purge_blocked_at, purge_blocked_reason, created_at, updated_at)
		VALUES ('00000000-0000-7000-800c-00000000002b', '00000000-0000-7000-800a-00000000002b', 'fake', 'PROVIDER', $1, $1, $1, 'provider_refused：test', $1, $1)`, reviewQueueBase)
	reviewQueueMust(t, err)
	items, err := m.List(ctx, reviewQueueBase.Add(time.Hour), reviewqueue.Kinds(), nil, 10)
	reviewQueueMust(t, err)
	if len(items) != 1 || items[0].Kind != reviewqueue.PaymentAccountPurgeStuck || items[0].ItemID != idfixture.Store(43).String() || items[0].StoreID == nil || *items[0].StoreID != idfixture.Store(43) ||
		!items[0].Start.Equal(reviewQueueBase) || !items[0].Due.Equal(reviewQueueBase.Add(24*time.Hour)) {
		t.Fatalf("items=%+v", items)
	}
}

func reviewQueueSeedRefundWork(t *testing.T, d *db.DB) (refund, duplicate uuid.UUID) {
	t.Helper()
	ctx := context.Background()
	paymentID, orderID, attemptID := uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	refund, duplicate = uuid.NewV7(), uuid.NewV7()
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{`INSERT INTO payment.payments (id, buyer_id, amount, currency, provider, description, status, external_payment_id, external_charge_id, paid_at, created_at, updated_at)
			VALUES ($1, '00000000-0000-7000-800b-000000000001', 100, 'TWD', 'fake', '測試', 'SUCCEEDED', 'pi_review', 'ch_review', $2, $2, $2)`, []any{paymentID, reviewQueueBase}},
		{`INSERT INTO payment.payment_orders (id, payment_id, order_no, store_id, amount, currency, created_at) VALUES ($1, $2, 'RQ-1', '00000000-0000-7000-800c-00000000002c', 100, 'TWD', $3)`, []any{orderID, paymentID, reviewQueueBase}},
		{`INSERT INTO payment.refunds (id, payment_order_id, request_key, amount, currency, status, created_at, updated_at, status_changed_at)
			VALUES ($1, $2, 'k', 10, 'TWD', 'NEEDS_ACTION', $3, $4, $3)`, []any{refund, orderID, reviewQueueBase, reviewQueueBase.Add(10 * time.Hour)}},
		{`INSERT INTO payment.refund_attempts (id, refund_id, created_at) VALUES ($1, $2, $3)`, []any{attemptID, refund, reviewQueueBase}},
		{`INSERT INTO payment.refund_duplicates (id, refund_id, attempt_id, found_at) VALUES ($1, $2, $3, $4)`, []any{duplicate, refund, attemptID, reviewQueueBase.Add(2 * time.Hour)}},
	} {
		_, err := d.Conn(ctx).Exec(ctx, q.sql, q.args...)
		reviewQueueMust(t, err)
	}
	return refund, duplicate
}

func TestRefundsWaitingForActionAndOpenDuplicatesAreInTheQueueUntilHandled(t *testing.T) {
	t.Parallel()
	d, m := newReviewQueueFixture(t)
	ctx := context.Background()
	refund, duplicate := reviewQueueSeedRefundWork(t, d)
	items, err := m.List(ctx, reviewQueueBase.Add(time.Hour), reviewqueue.Kinds(), nil, 10)
	reviewQueueMust(t, err)
	want := []struct {
		kind  reviewqueue.Kind
		id    string
		start time.Time
	}{
		{reviewqueue.PaymentRefundNeedsAction, refund.String(), reviewQueueBase},
		{reviewqueue.PaymentRefundDuplicate, duplicate.String(), reviewQueueBase.Add(2 * time.Hour)},
	}
	if len(items) != len(want) {
		t.Fatalf("items=%+v", items)
	}
	for i, w := range want {
		got := items[i]
		if got.Kind != w.kind || got.ItemID != w.id || got.StoreID == nil || *got.StoreID != idfixture.Store(44) || got.OrderNo == nil || *got.OrderNo != "RQ-1" ||
			!got.Start.Equal(w.start) || !got.Due.Equal(w.start.Add(24*time.Hour)) {
			t.Errorf("第 %d 項=%+v", i, got)
		}
	}
	_, err = d.Conn(ctx).Exec(ctx, "UPDATE payment.refunds SET status = 'SUCCEEDED' WHERE id = $1", refund)
	reviewQueueMust(t, err)
	_, err = d.Conn(ctx).Exec(ctx, "UPDATE payment.refund_duplicates SET resolution = 'ABSORBED', resolved_at = $2 WHERE id = $1", duplicate, reviewQueueBase)
	reviewQueueMust(t, err)
	items, err = m.List(ctx, reviewQueueBase.Add(time.Hour), reviewqueue.Kinds(), nil, 10)
	reviewQueueMust(t, err)
	if len(items) != 0 {
		t.Fatalf("處理完仍在待辦：%+v", items)
	}
}

type reviewQueueCase struct {
	id       ids.CaseID
	opened   time.Time
	reports  int
	target   string
	decision string
}

func reviewQueueSeedCase(t *testing.T, d *db.DB, c reviewQueueCase, contentID *uuid.UUID, buyerID *ids.BuyerID) {
	t.Helper()
	ctx := context.Background()
	var subjectStore *ids.StoreID
	if buyerID == nil {
		subjectStore = new(idfixture.Store(1))
	}
	due := c.opened.Add(72 * time.Hour)
	switch c.decision {
	case "":
		_, err := d.Conn(ctx).Exec(ctx, `INSERT INTO moderation.cases (id, target_kind, content_id, subject_buyer_id, subject_store_id, severity, due_at, opened_at)
			VALUES ($1, $2, $3, $4, $5, 'MEDIUM', $6, $7)`, c.id, c.target, contentID, buyerID, subjectStore, due, c.opened)
		reviewQueueMust(t, err)
	case "VIOLATION", "NO_VIOLATION":
		_, err := d.Conn(ctx).Exec(ctx, `INSERT INTO moderation.cases (id, target_kind, content_id, subject_buyer_id, subject_store_id, severity, due_at, opened_at, decision, decided_by_admin_id, closed_at)
			VALUES ($1, $2, $3, $4, $5, 'MEDIUM', $6, $7::timestamptz, $8, '00000000-0000-7000-8000-000000000001', $7::timestamptz + interval '1 hour')`,
			c.id, c.target, contentID, buyerID, subjectStore, due, c.opened, c.decision)
		reviewQueueMust(t, err)
	default:
		t.Fatalf("不認得的決定 %q", c.decision)
	}
	owner, snapshotID := "SOCIAL", uuid.NewV7()
	if buyerID != nil {
		owner = "BUYER"
		hash := sha256.Sum256([]byte(c.id.String()))
		_, err := d.Conn(ctx).Exec(ctx, `INSERT INTO buyer.evidence_snapshots
			(id, capture_id, content_kind, content_id, buyer_id, captured_at, content, content_sha256, created_at)
			VALUES ($1, $2, 'BUYER', $3, $3, $4, '{"display_name":"測試買家"}'::jsonb, $5, $4)`, snapshotID, c.id, *buyerID, c.opened, hash[:])
		reviewQueueMust(t, err)
	} else {
		hash := sha256.Sum256([]byte(c.id.String()))
		_, err := d.Conn(ctx).Exec(ctx, `INSERT INTO social.evidence_snapshots
			(id, capture_id, content_kind, content_id, store_id, author_kind, author_id, captured_at, content, content_sha256, created_at)
			VALUES ($1, $2, $3, $4, '00000000-0000-7000-800c-000000000001', 'STORE', '00000000-0000-7000-800c-000000000001', $5, '{"body":"測試內容"}'::jsonb, $6, $5)`, snapshotID, c.id, c.target, *contentID, c.opened, hash[:])
		reviewQueueMust(t, err)
	}
	_, err := d.Conn(ctx).Exec(ctx, `INSERT INTO preservation.holds (subject_kind, owner_module, subject_id, holder_kind, holder_id, placed_at) VALUES ('EVIDENCE_SNAPSHOT', $1, ($2::uuid)::text, 'REPORT_CASE', $3, $4)`, map[string]string{"SOCIAL": "social", "BUYER": "buyer"}[owner], snapshotID, c.id, c.opened)
	reviewQueueMust(t, err)
	for i := 0; i < c.reports; i++ {
		reportID, at := uuid.NewV7(), c.opened.Add(time.Duration(i)*time.Minute)
		_, err := d.Conn(ctx).Exec(ctx, `INSERT INTO moderation.reports (id, case_id, reporter_buyer_id, created_at) VALUES ($1, $2, $3, $4)`,
			reportID, c.id, idfixture.Buyer(reviewQueueReporterSeq.Add(1)), at)
		reviewQueueMust(t, err)
		_, err = d.Conn(ctx).Exec(ctx, `INSERT INTO moderation.report_submissions (report_id, seq, category, evidence_owner_kind, evidence_snapshot_id, created_at)
			VALUES ($1, 0, 'SPAM', $2, $3, $4)`, reportID, owner, snapshotID, at)
		reviewQueueMust(t, err)
	}
}

func reviewQueueModerationWorld(t *testing.T, d *db.DB) (open, other []reviewQueueCase) {
	t.Helper()
	post, comment, entry, reused := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	buyerA, buyerB := idfixture.Buyer(501), idfixture.Buyer(502)
	mk := func(opened time.Time, reports int, target, decision string) reviewQueueCase {
		return reviewQueueCase{id: ids.New[ids.CaseID](uuid.NewV7), opened: opened, reports: reports, target: target, decision: decision}
	}
	openOne := mk(reviewQueueBase.Add(1*time.Hour), 1, "POST", "")
	openMany := mk(reviewQueueBase.Add(2*time.Hour), 4, "COMMENT", "")
	closedViolation := mk(reviewQueueBase.Add(3*time.Hour), 2, "FORUM_ENTRY", "VIOLATION")
	closedNo := mk(reviewQueueBase.Add(4*time.Hour), 1, "COMMENT", "NO_VIOLATION")
	reopened := mk(reviewQueueBase.Add(30*time.Hour), 2, "FORUM_ENTRY", "")
	buyerOpen := mk(reviewQueueBase.Add(5*time.Hour), 3, "BUYER", "")
	buyerClosed := mk(reviewQueueBase.Add(6*time.Hour), 1, "BUYER", "NO_VIOLATION")
	buyerReopened := mk(reviewQueueBase.Add(40*time.Hour), 1, "BUYER", "")
	reviewQueueSeedCase(t, d, openOne, &post, nil)
	reviewQueueSeedCase(t, d, openMany, &comment, nil)
	reviewQueueSeedCase(t, d, closedViolation, &entry, nil)
	reviewQueueSeedCase(t, d, closedNo, &reused, nil)
	reviewQueueSeedCase(t, d, reopened, &entry, nil)
	reviewQueueSeedCase(t, d, buyerOpen, nil, &buyerA)
	reviewQueueSeedCase(t, d, buyerClosed, nil, &buyerB)
	reviewQueueSeedCase(t, d, buyerReopened, nil, &buyerB)
	return []reviewQueueCase{openOne, openMany, reopened, buyerOpen, buyerReopened}, []reviewQueueCase{closedViolation, closedNo, buyerClosed}
}

func TestModerationCasesAreInTheQueueExactlyWhenOpen(t *testing.T) {
	t.Parallel()
	d, m := newReviewQueueFixture(t)
	ctx := context.Background()
	open, other := reviewQueueModerationWorld(t, d)
	now := reviewQueueBase.Add(100 * time.Hour)
	items, err := m.List(ctx, now, []reviewqueue.Kind{reviewqueue.ModerationCase}, nil, 100)
	reviewQueueMust(t, err)
	got := map[string]reviewqueue.Item{}
	for _, it := range items {
		got[it.ItemID] = it
	}
	if len(got) != len(items) || len(items) != len(open) {
		t.Fatalf("待辦 %d 件，預期進行中的 %d 件：%+v", len(items), len(open), items)
	}
	for _, c := range open {
		it, ok := got[c.id.String()]
		if !ok {
			t.Errorf("進行中的案件 %s（%s、%d 筆檢舉）不在待辦", c.id, c.target, c.reports)
			continue
		}
		due := c.opened.Add(72 * time.Hour)
		if it.Kind != reviewqueue.ModerationCase || it.CaseID == nil || *it.CaseID != c.id || it.StoreID != nil || it.StoreName != "" ||
			!it.Due.Equal(due) || !it.Start.Equal(due.Add(-24*time.Hour)) {
			t.Errorf("案件 %s 的列 %+v，預期期限 %v、開始 %v", c.id, it, due, due.Add(-24*time.Hour))
		}
	}
	for _, c := range other {
		if _, ok := got[c.id.String()]; ok {
			t.Errorf("結案的案件 %s（%s）在待辦裡", c.id, c.decision)
		}
	}
	for i := 1; i < len(items); i++ {
		if items[i-1].Due.After(items[i].Due) {
			t.Errorf("沒有依期限排序：%v", reviewQueueIdent(items))
		}
	}
}

func TestModerationCaseDeadlineDoesNotDependOnAt(t *testing.T) {
	t.Parallel()
	d, m := newReviewQueueFixture(t)
	ctx := context.Background()
	open, _ := reviewQueueModerationWorld(t, d)
	for _, at := range []time.Time{reviewQueueBase.Add(-time.Hour), reviewQueueBase.Add(3 * time.Hour), reviewQueueBase.Add(1000 * time.Hour)} {
		items, err := m.List(ctx, at, []reviewqueue.Kind{reviewqueue.ModerationCase}, nil, 100)
		reviewQueueMust(t, err)
		if len(items) != len(open) {
			t.Errorf("at=%v：待辦 %d 件，預期 %d", at, len(items), len(open))
		}
	}
}

func TestCrossSourceKeysetPagingWithModeration(t *testing.T) {
	t.Parallel()
	d, m := newReviewQueueFixture(t)
	ctx := context.Background()
	store := reviewQueueSeedStore(t, d, 1, "範例小農")
	open, _ := reviewQueueModerationWorld(t, d)
	reviewQueueSeedDeadlineCase(t, d, store, 72*time.Hour, reviewQueueBase.Add(1*time.Hour))
	reviewQueueSeedDeadlineCase(t, d, store, 72*time.Hour, reviewQueueBase.Add(2*time.Hour))
	reviewQueueSeedDeadlineCase(t, d, store, 4*time.Hour, reviewQueueBase.Add(69*time.Hour))
	for i, at := range []time.Time{reviewQueueBase.Add(49 * time.Hour), reviewQueueBase.Add(50 * time.Hour)} {
		_, err := d.Conn(ctx).Exec(ctx, `INSERT INTO payment.accounts (store_id, owner_account_id, provider, requirement_collection, create_failed_at, created_at, updated_at)
			VALUES ($1::uuid, $3::uuid, 'fake', 'PROVIDER', $2, $2, $2)`, idfixture.Store(int64(900+i)), at, idfixture.Account(int64(900+i)))
		reviewQueueMust(t, err)
	}
	now := reviewQueueBase.Add(200 * time.Hour)
	var want []reviewqueue.Item
	want = append(want, reviewQueueReference(t, d, now)...)
	rows, err := d.Conn(ctx).Query(ctx, `SELECT kind, item_id, start_at, due_at FROM payment.pub_review_items($1::timestamptz)`, now)
	reviewQueueMust(t, err)
	for rows.Next() {
		var kind, id string
		var it reviewqueue.Item
		reviewQueueMust(t, rows.Scan(&kind, &id, &it.Start, &it.Due))
		it.Kind, it.ItemID = reviewqueue.Kind(kind), id
		want = append(want, it)
	}
	reviewQueueMust(t, rows.Err())
	rows.Close()
	slices.SortFunc(want, func(a, b reviewqueue.Item) int {
		return reviewQueueCmpAll(a.Due.Compare(b.Due), a.Start.Compare(b.Start), strings.Compare(string(a.Kind), string(b.Kind)), strings.Compare(a.ItemID, b.ItemID))
	})
	if len(want) != 3+2+len(open) {
		t.Fatalf("參考序列 %d 列，預期 %d：%v", len(want), 3+2+len(open), reviewQueueIdent(want))
	}
	for _, size := range []int32{1, 2, 3, 5} {
		got, _ := reviewQueuePageAll(t, m, now, reviewqueue.Kinds(), size)
		if !slices.Equal(reviewQueueIdent(got), reviewQueueIdent(want)) {
			t.Errorf("每頁 %d 筆：\n得到 %v\n預期 %v", size, reviewQueueIdent(got), reviewQueueIdent(want))
		}
		seen := map[string]bool{}
		for _, it := range got {
			k := string(it.Kind) + "/" + it.ItemID
			if seen[k] {
				t.Errorf("每頁 %d 筆：%s 重複", size, k)
			}
			seen[k] = true
		}
	}
}

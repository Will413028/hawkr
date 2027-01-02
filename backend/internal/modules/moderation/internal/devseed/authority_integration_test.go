//go:build integration

package devseed_test

import (
	"context"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/Will413028/hawkr/backend/internal/platform/ids"
	"github.com/Will413028/hawkr/backend/internal/testkit/idfixture"

	"github.com/Will413028/hawkr/backend/internal/modules/moderation"
	"github.com/Will413028/hawkr/backend/internal/modules/moderation/internal/devseed"
	"github.com/Will413028/hawkr/backend/internal/modules/preservation"
	"github.com/Will413028/hawkr/backend/internal/modules/seller"
	"github.com/Will413028/hawkr/backend/internal/platform/migrate"
	"github.com/Will413028/hawkr/backend/internal/platform/testdb"
)

var pg *testdb.Server

func TestMain(m *testing.M) { testdb.Main(m, &pg) }

func TestClearingTheSeedDeletesWholeAuthorityOrdersAndNeverLeavesAGap(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := pg.NewDB(t, testdb.Migrations(migrate.Module{Name: "seller", Dir: seller.Migrations()}, migrate.Module{Name: preservation.Schema, Dir: preservation.Migrations()}, migrate.Module{Name: "moderation", Dir: moderation.Migrations()}))
	now := time.Date(2026, 10, 1, 4, 0, 0, 0, time.UTC)
	var seedStore, otherStore ids.StoreID
	for i, dst := range []*ids.StoreID{&seedStore, &otherStore} {
		if err := d.Pool().QueryRow(ctx, `INSERT INTO seller.stores (store_id, store_code, account_id, store_name, currency, created_at, updated_at) VALUES (uuidv7(), $1, $2, '店', 'TWD', $3, $3) RETURNING store_id`,
			i+1, idfixture.Account(int64(100+i)), now).Scan(dst); err != nil {
			t.Fatal(err)
		}
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := d.Pool().Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	const order = `INSERT INTO moderation.authority_orders (id, agency, document_no, received_at, kind, summary, due_at, hold_until, registered_at, registered_by_admin_id)
		VALUES ($1::uuid, 'x', 'y', $2::timestamptz, 'DATA_REQUEST', 's', $2::timestamptz + interval '1 hour', $2::timestamptz + interval '184 days', $2::timestamptz, '00000000-0000-7000-8000-00000000001f')`
	const bothID, otherID = "00000000-0000-7000-8000-000000000001", "00000000-0000-7000-8000-000000000002"
	exec(order, bothID, now)
	exec(order, otherID, now)
	exec(`INSERT INTO moderation.authority_order_targets (order_id, position, account_id) VALUES ($1, 0, '00000000-0000-7000-800a-000000000064'), ($1, 1, '00000000-0000-7000-800a-000000000065')`, bothID)
	exec(`INSERT INTO moderation.authority_order_targets (order_id, position, account_id) VALUES ($1, 0, '00000000-0000-7000-800a-000000000065')`, otherID)
	exec(`INSERT INTO moderation.authority_order_prepurged_stores (order_id, store_id) VALUES ($1, $2)`, bothID, seedStore)

	if _, err := d.Pool().Exec(ctx, `INSERT INTO moderation.authority_order_targets (order_id, position, account_id) VALUES ($1, 3, '00000000-0000-7000-800a-000000000066')`, bothID); err == nil {
		t.Fatal("位置缺號必須被資料庫擋下")
	}
	if _, err := d.Pool().Exec(ctx, `DELETE FROM moderation.authority_order_targets WHERE order_id = $1 AND position = 0`, bothID); err == nil {
		t.Fatal("刪掉中間的位置必須被資料庫擋下")
	}

	if err := devseed.New(d).Clear(ctx, []ids.StoreID{seedStore}); err != nil {
		t.Fatal(err)
	}
	var remaining []string
	rows, err := d.Pool().Query(ctx, `SELECT order_id::text || '/' || position FROM moderation.authority_order_targets ORDER BY 1`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		remaining = append(remaining, s)
	}
	if len(remaining) != 1 || remaining[0] != otherID+"/0" {
		t.Fatalf("只剩沒碰到種子的來函的對象：%v", remaining)
	}
	var orders, prepurged int
	if err := d.Pool().QueryRow(ctx, `SELECT (SELECT count(*) FROM moderation.authority_orders), (SELECT count(*) FROM moderation.authority_order_prepurged_stores)`).Scan(&orders, &prepurged); err != nil {
		t.Fatal(err)
	}
	if orders != 1 || prepurged != 0 {
		t.Fatalf("碰到種子的整份來函消失：orders=%d prepurged=%d", orders, prepurged)
	}
}

func TestMixedAuthorityOrdersListsOnlyTheOrdersReachingBeyondTheSeed(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := pg.NewDB(t, testdb.Migrations(migrate.Module{Name: "seller", Dir: seller.Migrations()}, migrate.Module{Name: preservation.Schema, Dir: preservation.Migrations()}, migrate.Module{Name: "moderation", Dir: moderation.Migrations()}))
	now := time.Date(2026, 10, 1, 4, 0, 0, 0, time.UTC)
	var seedStore, otherStore ids.StoreID
	for i, dst := range []*ids.StoreID{&seedStore, &otherStore} {
		if err := d.Pool().QueryRow(ctx, `INSERT INTO seller.stores (store_id, store_code, account_id, store_name, currency, created_at, updated_at) VALUES (uuidv7(), $1, $2, '店', 'TWD', $3, $3) RETURNING store_id`,
			i+1, idfixture.Account(int64(100+i)), now).Scan(dst); err != nil {
			t.Fatal(err)
		}
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := d.Pool().Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	var oldStore uuid.UUID
	closeTx, err := d.Pool().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err := closeTx.QueryRow(ctx, `INSERT INTO seller.stores (store_id, store_code, account_id, store_name, currency, status, current_closed_at, created_at, updated_at) VALUES (uuidv7(), 3, '00000000-0000-7000-800a-000000000064', '舊店', 'TWD', 'CLOSED', $1, $1, $1) RETURNING store_id`,
		now).Scan(&oldStore); err != nil {
		t.Fatal(err)
	}
	if _, err := closeTx.Exec(ctx, `WITH closure AS (INSERT INTO seller.store_closures (store_id, closed_at) VALUES ($1, $2))
		INSERT INTO seller.store_closure_reasons (store_id, closed_at, kind, source_id, requested_at, cancel_unshipped_orders) VALUES ($1, $2, 'ACCOUNT_OWNER', '00000000-0000-0000-0000-000000000000', $2, false)`, oldStore, now); err != nil {
		t.Fatal(err)
	}
	if err := closeTx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	const order = `INSERT INTO moderation.authority_orders (id, agency, document_no, received_at, kind, summary, due_at, hold_until, registered_at, registered_by_admin_id)
		VALUES ($1::uuid, 'x', 'y', $2::timestamptz, 'DATA_REQUEST', 's', $2::timestamptz + interval '1 hour', $2::timestamptz + interval '184 days', $2::timestamptz, '00000000-0000-7000-8000-00000000001f')`
	const (
		pureID     = "00000000-0000-7000-8000-000000000001"
		targetsID  = "00000000-0000-7000-8000-000000000002"
		measureID  = "00000000-0000-7000-8000-000000000003"
		findingID  = "00000000-0000-7000-8000-000000000004"
		untouchID  = "00000000-0000-7000-8000-000000000005"
		oldStintID = "00000000-0000-7000-8000-000000000006"
		measureUID = "00000000-0000-7000-8000-0000000000a1"
		violation  = "00000000-0000-7000-8000-0000000000b1"
	)
	for _, id := range []string{pureID, targetsID, measureID, findingID, untouchID, oldStintID} {
		exec(order, id, now)
	}
	exec(`INSERT INTO moderation.authority_order_targets (order_id, position, account_id) VALUES ($1, 0, '00000000-0000-7000-800a-000000000064')`, pureID)
	exec(`INSERT INTO moderation.authority_order_targets (order_id, position, account_id) VALUES ($1, 0, '00000000-0000-7000-800a-000000000064'), ($1, 1, '00000000-0000-7000-800a-000000000065')`, targetsID)
	for _, id := range []string{measureID, findingID} {
		exec(`INSERT INTO moderation.authority_order_targets (order_id, position, account_id) VALUES ($1, 0, '00000000-0000-7000-800a-000000000064')`, id)
	}
	exec(`INSERT INTO moderation.authority_order_targets (order_id, position, account_id) VALUES ($1, 0, '00000000-0000-7000-800a-000000000065')`, untouchID)
	exec(`INSERT INTO moderation.authority_order_targets (order_id, position, account_id, store_id) VALUES ($1, 0, '00000000-0000-7000-800a-000000000064', NULL), ($1, 1, '00000000-0000-7000-800a-000000000064', $2)`, oldStintID, oldStore)

	tx, err := d.Pool().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`INSERT INTO moderation.measures (id, account_id, store_id, kind, basis, risk_ground, review_by, statement, starts_at, current_revision, created_by_admin_id, created_at, updated_at, source_authority_order_id)
		 VALUES ('` + measureUID + `', '00000000-0000-7000-800a-000000000064', '` + oldStore.String() + `', 'SUSPENSION', 'RISK', 'FRAUD', '2026-10-20T00:00:00Z', 's', '2026-10-01T04:00:00Z', 1, '00000000-0000-7000-8000-00000000001f', '2026-10-01T04:00:00Z', '2026-10-01T04:00:00Z', '` + measureID + `')`,
		`INSERT INTO moderation.measure_revisions (measure_id, revision, statement, admin_id, created_at) VALUES ('` + measureUID + `', 1, 's', '00000000-0000-7000-8000-00000000001f', '2026-10-01T04:00:00Z')`,
	} {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			t.Fatal(err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	tx, err = d.Pool().Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	for _, stmt := range []string{
		`INSERT INTO moderation.measures (id, account_id, store_id, kind, basis, lead_finding_id, statement, starts_at, ends_at, current_revision, created_by_admin_id, created_at, updated_at)
		 VALUES ('00000000-0000-7000-8000-0000000000a2', '00000000-0000-7000-800a-000000000064', '` + oldStore.String() + `', 'SUSPENSION', 'VIOLATION', '` + violation + `', 's', '2026-10-01T04:00:00Z', '2026-10-08T04:00:00Z', 1, '00000000-0000-7000-8000-00000000001f', '2026-10-01T04:00:00Z', '2026-10-01T04:00:00Z')`,
		`INSERT INTO moderation.measure_revisions (measure_id, revision, statement, ends_at, admin_id, created_at) VALUES ('00000000-0000-7000-8000-0000000000a2', 1, 's', '2026-10-08T04:00:00Z', '00000000-0000-7000-8000-00000000001f', '2026-10-01T04:00:00Z')`,
		`INSERT INTO moderation.violations (id, store_id, account_id, category, severity, origin_measure_id, created_by_admin_id, created_at, updated_at)
		 VALUES ('` + violation + `', '` + oldStore.String() + `', '00000000-0000-7000-800a-000000000064', 'FRAUD', 'LOW', '00000000-0000-7000-8000-0000000000a2', '00000000-0000-7000-8000-00000000001f', '2026-10-01T04:00:00Z', '2026-10-01T04:00:00Z')`,
		`INSERT INTO moderation.measure_findings (measure_id, violation_id) VALUES ('00000000-0000-7000-8000-0000000000a2', '` + violation + `')`,
		`INSERT INTO moderation.finding_authority_orders (violation_id, order_id) VALUES ('` + violation + `', '` + findingID + `')`,
	} {
		if _, err := tx.Exec(ctx, stmt); err != nil {
			t.Fatalf("%s：%v", stmt, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		t.Fatal(err)
	}

	mixed, err := devseed.New(d).MixedAuthorityOrders(ctx, []ids.StoreID{seedStore})
	if err != nil {
		t.Fatal(err)
	}
	msg := strings.Join(mixed, "\n")
	for _, id := range []string{targetsID, measureID, findingID, oldStintID} {
		if !strings.Contains(msg, id) {
			t.Errorf("拒絕訊息要列出混合的來函 %s：%s", id, msg)
		}
	}
	for _, id := range []string{pureID, untouchID} {
		if strings.Contains(msg, id) {
			t.Errorf("純種子或沒碰到種子的來函不該被列出 %s：%s", id, msg)
		}
	}
	var orders, targets int
	if err := d.Pool().QueryRow(ctx, `SELECT (SELECT count(*) FROM moderation.authority_orders), (SELECT count(*) FROM moderation.authority_order_targets)`).Scan(&orders, &targets); err != nil {
		t.Fatal(err)
	}
	if orders != 6 || targets != 8 {
		t.Fatalf("檢查混合來函不寫任何資料：orders=%d targets=%d", orders, targets)
	}
}
